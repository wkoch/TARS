package memoria

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
)

type rt func(*http.Request) (*http.Response, error)

func (f rt) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respJSON(corpo string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(corpo)), Header: http.Header{}}
}

const modeloTexto = "~anthropic/claude-haiku-latest"
const modeloJev = "~typesafe/jev-latest"

// simulada responde ao chat com texto fixo e ao Jev com o que decidir mandar.
type simulada struct {
	chats, decisoes int
	texto           string
	decidir         func(perguntas map[string]any) map[string]any
}

func motorSimulado(t *testing.T, s *simulada) (*Motor, *sql.DB) {
	t.Helper()
	db := banco(t)
	dados.GravarConfig(db, map[string]string{"ia.ativa": "true", "ia.modelos_aprovados": modeloTexto + "\n" + modeloJev,
		"ia.modelo_memoria": modeloTexto, "ia.modelo_triagem": modeloJev, "memoria.teto_dia_usd": "0.15"})
	cli := ia.Novo(db, func() (string, error) { return "chave-de-teste", nil })
	cli.UsarEsperas([]time.Duration{time.Millisecond})
	cli.UsarTransporte(rt(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ia.CaminhoDecisoes) {
			s.decisoes++
			var corpo struct {
				Questions map[string]any `json:"questions"`
			}
			b, _ := io.ReadAll(r.Body)
			json.Unmarshal(b, &corpo)
			res, _ := json.Marshal(map[string]any{"answers": s.decidir(corpo.Questions), "usage": map[string]any{"prompt_tokens": 50, "cost": 0.000002}})
			return respJSON(string(res)), nil
		}
		s.chats++
		res, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": s.texto}}}, "usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 30, "cost": 0.00003}})
		return respJSON(string(res)), nil
	}))
	return NovoMotor(db, cli, nil), db
}

func conversaCom(t *testing.T, db *sql.DB, msgs ...string) int64 {
	t.Helper()
	velho := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	r, _ := db.Exec(`INSERT INTO conversa(criada_em) VALUES (?)`, velho)
	conv, _ := r.LastInsertId()
	for i, m := range msgs {
		autor := "dono"
		if i%2 == 1 {
			autor = "tars"
		}
		if _, err := db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto) VALUES (?,?,?,?)`, conv, velho, autor, m); err != nil {
			t.Fatal(err)
		}
	}
	return conv
}

// Uma mensagem nova já é lembrada, sem IA; o que é apagado sai do índice.
func TestEpisodioNaHoraSemIA(t *testing.T) {
	s := &simulada{}
	m, db := motorSimulado(t, s)
	conversaCom(t, db, "O orçamento da reforma do auditório ficou em 48 mil.")
	var r struct {
		Episodios []episodio `json:"episodios"`
	}
	json.Unmarshal([]byte(m.Lembrar("orcamento auditorio", "", false)), &r)
	if len(r.Episodios) != 1 || !strings.Contains(r.Episodios[0].Trecho, "48 mil") || s.chats+s.decisoes != 0 {
		t.Fatalf("episódios %+v, chamadas %d", r.Episodios, s.chats+s.decisoes)
	}
	db.Exec(`DELETE FROM conversa_msg`)
	r.Episodios = nil
	json.Unmarshal([]byte(m.Lembrar("orcamento auditorio", "", false)), &r)
	if len(r.Episodios) != 0 {
		t.Fatal("o apagado continuou no índice")
	}
}

func TestMemorizarReforcaEEsquecerArquiva(t *testing.T) {
	m, db := motorSimulado(t, &simulada{})
	out := m.Memorizar("O dono prefere relatórios em tópicos curtos.", "preferencia", "", 0)
	if !strings.Contains(out, `"ok":true`) {
		t.Fatal(out)
	}
	if out = m.Memorizar("o dono prefere relatórios em tópicos curtos", "preferencia", "", 0); !strings.Contains(out, "ja_existia") {
		t.Fatalf("duplicou: %s", out)
	}
	var id int64
	db.QueryRow(`SELECT id FROM lembranca`).Scan(&id)
	if !strings.Contains(m.Lembrar("relatórios", "", false), "tópicos curtos") {
		t.Fatal("lembrar não achou")
	}
	m.Esquecer(id)
	if strings.Contains(m.Lembrar("relatórios", "", false), "tópicos curtos") {
		t.Fatal("a arquivada saiu na busca normal")
	}
	if !strings.Contains(m.Lembrar("relatórios", "", true), "tópicos curtos") {
		t.Fatal("a arquivada não volta com incluir_arquivo")
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM lembranca`).Scan(&n)
	if n != 1 {
		t.Fatal("esquecer apagou")
	}
}

// O bloco nunca passa do orçamento, e as quentes vão sempre.
func TestBlocoTemTetoEQuentesSempre(t *testing.T) {
	m, db := motorSimulado(t, &simulada{decidir: func(q map[string]any) map[string]any {
		out := map[string]any{}
		for k := range q {
			out[k] = map[string]any{"type": "score", "score": 0.5}
		}
		return out
	}})
	quente, _, _ := m.criar("O dono chama a diretora de Dra. Helena.", "pessoa", "", "dono", 0)
	for i := 0; i < 80; i++ {
		m.criar("Contrato de manutenção número "+string(rune('A'+i%26))+strings.Repeat("x", i)+" vence no fim do ano fiscal.", "fato", "", "dono", 0)
	}
	m.usar([]int64{quente}, UsoEdicao)
	if err := m.RecalcularCalor(time.Now()); err != nil {
		t.Fatal(err)
	}
	dados.GravarConfig(db, map[string]string{"memoria.orcamento_tokens": "120"})
	bloco, tok := m.Bloco(context.Background(), "qual contrato de manutenção vence?", "")
	if tok > 120 || !strings.Contains(bloco, "Dra. Helena") {
		t.Fatalf("tokens %d, bloco: %s", tok, bloco)
	}
	dados.GravarConfig(db, map[string]string{"memoria.pausada": "1"})
	if b, _ := m.Bloco(context.Background(), "contrato", ""); b != "" {
		t.Fatal("com a memória pausada o bloco veio")
	}
}

// Com muitas candidatas o Jev reordena; sem o Jev vale a ordem do FTS × calor.
func TestReordenacaoPeloJev(t *testing.T) {
	var preferida string
	s := &simulada{decidir: func(q map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range q {
			nota := 0.1
			if strings.Contains(v.(map[string]any)["instructions"].(string), "Zeta") {
				nota, preferida = 0.95, k
			}
			out[k] = map[string]any{"type": "score", "score": nota}
		}
		return out
	}}
	m, db := motorSimulado(t, s)
	var cands []Lembranca
	for _, nome := range []string{"Alfa", "Beta", "Zeta"} {
		id, _, _ := m.criar("O fornecedor "+nome+" de impressoras atende às terças.", "fato", "", "dono", 0)
		cands = append(cands, Lembranca{ID: id, Texto: nome})
	}
	r := m.reordenar(context.Background(), "impressoras", cands)
	if r[0].Texto != "Zeta" || preferida == "" || s.decisoes != 1 {
		t.Fatalf("ordem %v, decisões %d", r, s.decisoes)
	}
	dados.GravarConfig(db, map[string]string{"ia.modelo_triagem": ""})
	if r = m.reordenar(context.Background(), "impressoras", cands); r[0].Texto != "Alfa" || s.decisoes != 1 {
		t.Fatal("sem o Jev a ordem mudou ou houve chamada")
	}
}

// Extração: o "nada durável" do Jev impede o modelo de texto; com sim, as
// operações criam, reforçam e substituem (a substituída fica guardada).
func TestExtracaoDasConversas(t *testing.T) {
	duravel := 0.1
	s := &simulada{decidir: func(q map[string]any) map[string]any {
		return map[string]any{"duravel": map[string]any{"type": "noul", "noul": duravel}}
	}}
	m, db := motorSimulado(t, s)
	conversaCom(t, db, "Que horas são?", "São dez horas.")
	if n, err := m.Consolidar(context.Background(), time.Now()); err != nil || n != 0 || s.chats != 0 || s.decisoes != 1 {
		t.Fatalf("sem nada durável: n=%d err=%v chats=%d", n, err, s.chats)
	}
	antiga, _, _ := m.criar("O dono faz a reunião de equipe às segundas.", "procedimento", "", "conversa", 0)
	reforco, _, _ := m.criar("O dono prefere relatórios em tópicos.", "preferencia", "", "conversa", 0)
	duravel = 0.9
	conversaCom(t, db, "A reunião de equipe agora é às quartas. E continuo preferindo relatórios em tópicos.", "Anotado.")
	ops, _ := json.Marshal(map[string]any{"operacoes": []map[string]any{
		{"op": "substituir", "id": antiga, "texto": "O dono faz a reunião de equipe às quartas."},
		{"op": "reforcar", "id": reforco},
		{"op": "criar", "texto": "A Ana cuida das compras do setor.", "tipo": "pessoa", "escopo": "pessoa:Ana"},
		{"op": "corrigir", "id": 9999, "texto": "id inventado não vale"},
	}})
	s.texto = "Aqui está:\n" + string(ops)
	n, err := m.Consolidar(context.Background(), time.Now())
	if err != nil || n != 3 || s.chats != 1 {
		t.Fatalf("n=%d err=%v chats=%d", n, err, s.chats)
	}
	var estado string
	var por int64
	db.QueryRow(`SELECT estado, COALESCE(substituida_por,0) FROM lembranca WHERE id = ?`, antiga).Scan(&estado, &por)
	var novoTexto string
	db.QueryRow(`SELECT texto FROM lembranca WHERE id = ?`, por).Scan(&novoTexto)
	if estado != "substituida" || !strings.Contains(novoTexto, "quartas") {
		t.Fatalf("substituição: %s → %q", estado, novoTexto)
	}
	var escopo string
	db.QueryRow(`SELECT escopo FROM lembranca WHERE texto LIKE 'A Ana%'`).Scan(&escopo)
	if escopo != "pessoa:Ana" {
		t.Fatalf("escopo %q", escopo)
	}
	// Nada novo: nada a fazer.
	if n, _ := m.Consolidar(context.Background(), time.Now()); n != 0 || s.chats != 1 {
		t.Fatal("leu de novo a mesma conversa")
	}
	// Resposta fora do formato: descartada e registrada.
	conversaCom(t, db, "O dono gosta de café sem açúcar.", "Certo.")
	s.texto = "não sei"
	if n, _ := m.Consolidar(context.Background(), time.Now()); n != 0 {
		t.Fatal("aplicou resposta inválida")
	}
	var invalidas int
	db.QueryRow(`SELECT COUNT(*) FROM chamada_ia WHERE status = 'json_invalido'`).Scan(&invalidas)
	if invalidas != 1 {
		t.Fatal("a resposta inválida não ficou registrada")
	}
}

func TestCalorFaixasEArquivo(t *testing.T) {
	m, db := motorSimulado(t, &simulada{})
	var ids []int64
	for i := 0; i < 14; i++ {
		id, _, _ := m.criar("Lembrança de teste número "+strings.Repeat("i", i+1), "fato", "", "dono", 0)
		ids = append(ids, id)
	}
	for i, id := range ids {
		for k := 0; k <= i; k++ {
			m.usar([]int64{id}, UsoContexto)
		}
	}
	velha, _, _ := m.criar("Uma coisa esquecida há muito tempo.", "fato", "", "dono", 0)
	antigo := time.Now().AddDate(0, 0, -200).UTC().Format(time.RFC3339)
	db.Exec(`UPDATE lembranca SET criada_em = ?, ultimo_uso = NULL WHERE id = ?`, antigo, velha)
	if err := m.RecalcularCalor(time.Now()); err != nil {
		t.Fatal(err)
	}
	c := ContarLembrancas(db)
	if c["quente"] != Quentes || c["morna"] != 2 || c["arquivada"] != 1 {
		t.Fatalf("faixas: %v", c)
	}
	var estado string
	db.QueryRow(`SELECT estado FROM lembranca WHERE id = ?`, ids[0]).Scan(&estado)
	if estado != "morna" {
		t.Fatalf("a menos usada ficou %s", estado)
	}
}
