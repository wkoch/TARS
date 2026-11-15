package ia

import (
	"context"
	"strings"
	"testing"
)

type memoriaFalsa struct {
	guardadas []string
	bloco     string
	perfil    string
}

func (m *memoriaFalsa) Perfil(alvo string) string { return m.perfil }

func (m *memoriaFalsa) Bloco(ctx context.Context, pedido, contexto string) (string, int) {
	return m.bloco, len(m.bloco) / 4
}
func (m *memoriaFalsa) Lembrar(q, escopo string, arq bool) string { return `{"lembrancas":[]}` }
func (m *memoriaFalsa) Memorizar(texto, tipo, escopo string, planoID int64) string {
	m.guardadas = append(m.guardadas, texto)
	return `{"ok":true,"id":1}`
}
func (m *memoriaFalsa) Esquecer(id int64) string     { return `{"ok":true}` }
func (m *memoriaFalsa) FichaProjeto(id int64) string { return `{}` }
func (m *memoriaFalsa) Mapa() string                 { return `{}` }
func (m *memoriaFalsa) FichaPessoa(n string) string  { return `{}` }

// "Lembre que…" grava na hora e não vira ação do plano; o bloco de memória vai
// no prompt do sistema e seus tokens ficam medidos.
func TestMemorizarNaHoraEBlocoNoSistema(t *testing.T) {
	r := &roteiro{voltas: []string{
		chamadasDeFerramenta(`memorizar|{"texto":"O dono prefere reuniões curtas.","tipo":"preferencia"}`),
		texto2("Anotado."),
	}}
	ag, cli := agenteDe(t, r)
	mem := &memoriaFalsa{bloco: "MEMÓRIA (teste):\n- O dono chama a diretora de Dra. Helena."}
	ag.UsarMemoria(mem)
	id, err := ag.Pedir(context.Background(), "Lembre que prefiro reuniões curtas")
	if err != nil {
		t.Fatal(err)
	}
	if len(mem.guardadas) != 1 {
		t.Fatal("memorizar não rodou na hora")
	}
	var acoes, memTok int
	cli.db.QueryRow(`SELECT COUNT(*) FROM plano_acao WHERE plano_id = ?`, id).Scan(&acoes)
	cli.db.QueryRow(`SELECT MAX(memoria_tokens) FROM chamada_ia WHERE plano_id = ?`, id).Scan(&memTok)
	if acoes != 0 || memTok == 0 {
		t.Fatalf("ações %d, tokens de memória %d", acoes, memTok)
	}
	sistema := r.corpos[0]["messages"].([]any)[0].(map[string]any)["content"].(string)
	if !strings.Contains(sistema, "Dra. Helena") || !strings.Contains(sistema, "use memorizar") {
		t.Fatalf("sistema sem a memória: %s", sistema)
	}
}
