package ia

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"tars/internal/dados"
)

// roteiro devolve, volta a volta, o que o "modelo" responde.
type roteiro struct {
	voltas []string
	i      int
	corpos []map[string]any
}

func (r *roteiro) rt() http.RoundTripper {
	return falso(func(req *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(req.Body)
		var corpo map[string]any
		json.Unmarshal(b, &corpo)
		r.corpos = append(r.corpos, corpo)
		if r.i >= len(r.voltas) {
			return resp(200, `{"choices":[{"message":{"content":"fim"}}],"usage":{"cost":0.0001}}`), nil
		}
		v := r.voltas[r.i]
		r.i++
		return resp(200, v), nil
	})
}

func chamadasDeFerramenta(cs ...string) string {
	var tcs []string
	for i, c := range cs {
		nome, args, _ := strings.Cut(c, "|")
		tcs = append(tcs, `{"id":"c`+string(rune('0'+i))+`","type":"function","function":{"name":"`+nome+`","arguments":`+quote(args)+`}}`)
	}
	return `{"choices":[{"message":{"content":"","tool_calls":[` + strings.Join(tcs, ",") + `]}}],"provider":"Amazon Bedrock","usage":{"prompt_tokens":100,"completion_tokens":30,"cost":0.0003}}`
}

func texto2(t string) string {
	return `{"choices":[{"message":{"content":` + quote(t) + `}}],"provider":"Amazon Bedrock","usage":{"prompt_tokens":100,"completion_tokens":30,"cost":0.0002}}`
}

func agenteDe(t *testing.T, r *roteiro) (*Agente, *Cliente) {
	t.Helper()
	cli := novo(t, r.rt())
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_forte": "~anthropic/claude-sonnet-latest"})
	return NovoAgente(cli), cli
}

func TestAgenteLeNaHoraEPropoeEscritaSemExecutar(t *testing.T) {
	r := &roteiro{voltas: []string{
		chamadasDeFerramenta(`buscar_itens|{"sem_projeto":true}`),
		chamadasDeFerramenta(
			`criar_projeto|{"alias":"portal","nome":"Migração do portal","descricao":"troca do portal"}`,
			`criar_tarefa|{"projeto":"@portal","titulo":"Levantar requisitos","prazo":"2026-12-01"}`,
			`ligar_itens|{"projeto":"@portal","item_ids":[1,2]}`,
			`criar_tarefa|{"projeto":"@inexistente","titulo":"Vai falhar na validação"}`,
			`fechar_dia|{}`,
		),
		texto2("Achei 2 chamados sobre o portal e proponho um projeto."),
	}}
	ag, cli := agenteDe(t, r)
	cli.db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('chamado','manual','a','Portal fora do ar','novo','x','x','x','x')`)
	cli.db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('chamado','manual','b','Homologar portal','novo','x','x','x','x')`)
	id, err := ag.Pedir(context.Background(), "Organize os itens soltos em projetos")
	if err != nil {
		t.Fatal(err)
	}
	var estado, resposta string
	cli.db.QueryRow(`SELECT estado, resposta FROM plano WHERE id = ?`, id).Scan(&estado, &resposta)
	if estado != "pendente" || !strings.Contains(resposta, "2 chamados") {
		t.Fatalf("plano: %s %q", estado, resposta)
	}
	// Só 3 ações válidas viraram proposta; as inválidas voltaram como erro ao modelo.
	rows, _ := cli.db.Query(`SELECT ferramenta, resumo, estado FROM plano_acao WHERE plano_id = ? ORDER BY ordem`, id)
	var got []string
	for rows.Next() {
		var f, res, est string
		rows.Scan(&f, &res, &est)
		got = append(got, f+"|"+res+"|"+est)
	}
	rows.Close()
	if len(got) != 3 || !strings.HasPrefix(got[0], "criar_projeto|Criar o projeto “Migração do portal”|pendente") ||
		!strings.Contains(got[1], "Criar a tarefa “Levantar requisitos” no projeto Migração do portal, prazo 2026-12-01") ||
		!strings.Contains(got[2], "Ligar 2 itens ao projeto Migração do portal: “Portal fora do ar”, “Homologar portal”") {
		t.Fatalf("ações: %v", got)
	}
	// Nada foi executado: nenhum projeto nem tarefa foi criado, nenhum item ligado.
	var n int
	cli.db.QueryRow(`SELECT COUNT(*) FROM projeto`).Scan(&n)
	var lig int
	cli.db.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id IS NOT NULL OR tipo = 'tarefa'`).Scan(&lig)
	if n != 0 || lig != 0 {
		t.Fatalf("a IA não executa nada: projetos %d, ligados %d", n, lig)
	}
	// A leitura rodou na hora e voltou ao modelo; os erros de validação também.
	b, _ := json.Marshal(r.corpos[1]["messages"])
	if !strings.Contains(string(b), "Portal fora do ar") {
		t.Fatalf("o resultado da leitura devia voltar ao modelo: %s", b)
	}
	b, _ = json.Marshal(r.corpos[2]["messages"])
	if !strings.Contains(string(b), "alias @inexistente não foi criado") || !strings.Contains(string(b), "ferramenta desconhecida: fechar_dia") {
		t.Fatalf("os erros voltam ao modelo: %s", b)
	}
	// Pedido com ferramentas, retenção zero e modelo forte; custo ligado ao plano.
	c0 := r.corpos[0]
	prov := c0["provider"].(map[string]any)
	if c0["model"] != "~anthropic/claude-sonnet-latest" || prov["zdr"] != true || prov["data_collection"] != "deny" || c0["tools"] == nil {
		t.Fatalf("pedido: %v", c0)
	}
	var custo float64
	cli.db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia WHERE plano_id = ? AND finalidade = 'agente'`, id).Scan(&custo)
	if custo < 0.0007 {
		t.Fatalf("as 3 voltas custam juntas ~0,0008, veio %v", custo)
	}
}

func TestCatalogoNaoTemFerramentasProibidas(t *testing.T) {
	nomes := strings.Join(NomesDoCatalogo(), ",")
	// Desde 15/11/2026 a IA pode propor o dia (abrir, pôr no dia, trocar linha, marcar feito);
	// fechar o dia, motivos, configuração, segredos, e-mail e apagar continuam fora.
	for _, proibida := range []string{"fechar", "resolver_escolha", "motivo_", "config", "senha", "chave", "token", "justificativa", "lixeira", "email", "mover_email", "apagar", "excluir", "enviar"} {
		if strings.Contains(nomes, proibida) {
			t.Errorf("o catálogo não pode ter %q: %s", proibida, nomes)
		}
	}
	if len(NomesDoCatalogo()) != len(FerramentasEscrita)+len(FerramentasLeitura)+len(FerramentasMemoria) {
		t.Fatal("o catálogo enviado ao modelo é exatamente as listas oficiais")
	}
}

func TestValidarAcaoRecusaEntradaRuim(t *testing.T) {
	cli := novo(t, nil)
	al := map[string]string{}
	ruins := []struct {
		f string
		a map[string]any
	}{
		{"criar_projeto", map[string]any{"alias": "a b", "nome": "X"}},
		{"criar_projeto", map[string]any{"alias": "x", "nome": ""}},
		{"criar_projeto", map[string]any{"alias": "x", "nome": "Ok", "prazo": "amanhã"}},
		{"criar_tarefa", map[string]any{"projeto": "99", "titulo": "x"}},
		{"criar_tarefa", map[string]any{"projeto": "@nao", "titulo": "x"}},
		{"ligar_itens", map[string]any{"projeto": "@nao", "item_ids": []any{1.0}}},
		{"editar_projeto", map[string]any{"id": 99.0, "nome": "x"}},
		{"mudar_estado", map[string]any{"id": 99.0, "estado": "concluido"}},
		{"mudar_estado", map[string]any{"id": 1.0, "estado": "no_foco"}},
		{"editar_item", map[string]any{"id": 99.0, "prazo": "2026-01-01"}},
		{"apagar_tudo", map[string]any{}},
	}
	for _, r := range ruins {
		if _, _, err := ValidarAcao(cli.db, r.f, r.a, al); err == nil {
			t.Errorf("%s %v devia ser recusado", r.f, r.a)
		}
	}
	if _, _, err := ValidarAcao(cli.db, "criar_projeto", map[string]any{"alias": "@ok", "nome": "Bom"}, al); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ValidarAcao(cli.db, "criar_projeto", map[string]any{"alias": "ok", "nome": "Repetido"}, al); err == nil {
		t.Fatal("alias repetido no mesmo plano")
	}
}

func TestAgenteRecusaJevSemChaveEPedidoVazio(t *testing.T) {
	r := &roteiro{}
	ag, cli := agenteDe(t, r)
	if _, err := ag.Pedir(context.Background(), "   "); err == nil {
		t.Fatal("pedido vazio")
	}
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_forte": "~typesafe/jev-latest"})
	if _, err := ag.Pedir(context.Background(), "organize"); err == nil || len(r.corpos) != 0 {
		t.Fatalf("o Jev não serve de modelo forte e nada deve sair: %v", err)
	}
	var n int
	cli.db.QueryRow(`SELECT COUNT(*) FROM plano`).Scan(&n)
	if n != 0 {
		t.Fatalf("plano vazio não deve ficar: %d", n)
	}
}

func TestAgenteLimitaVoltas(t *testing.T) {
	loop := chamadasDeFerramenta(`listar_projetos|{}`)
	r := &roteiro{voltas: []string{loop, loop, loop, loop, loop, loop, loop, loop}}
	ag, _ := agenteDe(t, r)
	ag.Pedir(context.Background(), "continue para sempre")
	if len(r.corpos) != maxVoltas {
		t.Fatalf("no máximo %d voltas, vieram %d", maxVoltas, len(r.corpos))
	}
}
