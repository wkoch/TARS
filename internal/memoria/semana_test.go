package memoria

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

// O dono manda à lixeira tudo o que a triagem acha descartável acima de 0,6:
// o limiar desce até lá, no máximo 0,1 por semana, e cada passo fica anotado.
func TestLimiarAprendidoComPassoEPiso(t *testing.T) {
	db := banco(t)
	for i := 0; i < 60; i++ {
		id := emailDe(t, db, "x@exemplo.invalid")
		d := 0.3 + float64(i%7)*0.1 // 0,3 a 0,9
		db.Exec(`INSERT INTO sugestao(item_id, criada_em, modelo, descartavel) VALUES (?, ?, 'jev', ?)`, id, dados.Agora(), d)
		r := "tarefa"
		if d >= 0.6-1e-9 {
			r = "lixeira"
		}
		db.Exec(`INSERT INTO habito_obs(sinal, item_id, resultado, em) VALUES ('destino', ?, ?, ?)`, id, r, dados.Agora())
	}
	aj, err := AprenderLimiares(db)
	if err != nil {
		t.Fatal(err)
	}
	var desc AjusteLimiar
	for _, a := range aj {
		if a.Pergunta == "descartavel" {
			desc = a
		}
	}
	if desc.Antes != 0.8 || desc.Depois != 0.7 || desc.AcertoDepois <= desc.AcertoAntes {
		t.Fatalf("primeira semana: %+v", desc)
	}
	AprenderLimiares(db)
	if v := LimiarDescartavel(db); v != 0.6 {
		t.Fatalf("segunda semana: %v", v)
	}
	var n, ev int
	db.QueryRow(`SELECT COUNT(*) FROM jev_limiar`).Scan(&n)
	db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'jev_limiar'`).Scan(&ev)
	if n != 2 || ev != 2 {
		t.Fatalf("registros %d, eventos %d", n, ev)
	}
	// Mesmo que o melhor fosse 0,3, não desce de 0,5.
	db.Exec(`UPDATE habito_obs SET resultado = 'lixeira'`)
	for i := 0; i < 3; i++ {
		AprenderLimiares(db)
	}
	if v := LimiarDescartavel(db); v != 0.5 {
		t.Fatalf("passou do piso: %v", v)
	}
}

func TestLimiarSemDadosNaoMexe(t *testing.T) {
	db := banco(t)
	aj, _ := AprenderLimiares(db)
	for _, a := range aj {
		if a.Depois != a.Antes {
			t.Fatalf("mexeu sem dados: %+v", a)
		}
	}
}

// Revisão: "igual" junta (a mais nova fica), "reforça" só aquece, "diferente" não mexe.
func TestRevisaoSemanal(t *testing.T) {
	s := &simulada{}
	m, db := motorSimulado(t, s)
	a, _, _ := m.criar("O dono prefere reuniões de manhã cedo.", "preferencia", "", "dono", 0)
	b, _, _ := m.criar("O dono gosta de reuniões cedo, de manhã.", "preferencia", "", "dono", 0)
	s.decidir = func(q map[string]any) map[string]any {
		out := map[string]any{}
		for k := range q {
			out[k] = map[string]any{"type": "choice", "choice": "igual", "probabilities": map[string]any{"igual": 0.9}}
		}
		return out
	}
	notas, _ := json.Marshal(map[string]any{"notas": []map[string]any{{"par": 1, "texto": "O dono prefere reuniões de manhã cedo."}}})
	s.texto = string(notas)
	n, err := m.Revisar(context.Background(), time.Now())
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var ea, eb string
	var por int64
	db.QueryRow(`SELECT estado, COALESCE(substituida_por,0) FROM lembranca WHERE id = ?`, a).Scan(&ea, &por)
	db.QueryRow(`SELECT estado FROM lembranca WHERE id = ?`, b).Scan(&eb)
	if ea != "substituida" || por != b || eb == "substituida" {
		t.Fatalf("a=%s (por %d) b=%s", ea, por, eb)
	}
	// Sem o Jev, só as idênticas se juntam, e sem chamar o modelo.
	dados.GravarConfig(db, map[string]string{"ia.modelo_triagem": ""})
	c, _, _ := m.criar("O contrato de limpeza vence em março.", "fato", "", "dono", 0)
	m.criar("O contrato de vigilância vence em junho.", "fato", "", "dono", 0)
	chats := s.chats
	if n, _ := m.Revisar(context.Background(), time.Now()); n != 0 || s.chats != chats {
		t.Fatal("sem o Jev juntou o que não era idêntico")
	}
	var ec string
	db.QueryRow(`SELECT estado FROM lembranca WHERE id = ?`, c).Scan(&ec)
	if ec == "substituida" {
		t.Fatal("substituiu sem motivo")
	}
}

func TestMetricasDaSemana(t *testing.T) {
	db := banco(t)
	tx, _ := db.Begin()
	for i := 0; i < 4; i++ {
		acima := "[]"
		if i == 3 {
			acima = "[1,2,3,4,5,6,7]"
		}
		dados.RegistrarEvento(tx, "escolha_feita", nil, nil, "", "1", "usuario", fmt.Sprintf(`{"score":10,"acima":%s}`, acima))
	}
	dados.RegistrarEvento(tx, "habito_aceito", nil, nil, "proposto", "ativo", "usuario", `{"sinal":"destino"}`)
	dados.RegistrarEvento(tx, "habito_recusado", nil, nil, "proposto", "recusado", "usuario", `{"sinal":"destino"}`)
	tx.Commit()
	x := CalcularMetricas(db, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if x.PrioridadeCerta() != 75 || x.AceiteHabitos() != 50 || x.AceitePlanos() != -1 {
		t.Fatalf("métricas: %+v", x)
	}
}

// O benchmark acerta com respostas certas e escolhe o mais barato que passou.
func TestBenchmarkDeMemoria(t *testing.T) {
	respostas := []string{
		`{"operacoes":[{"op":"criar","texto":"O dono quer relatórios em tópicos curtos.","tipo":"preferencia","escopo":"global"}]}`,
		`{"operacoes":[]}`,
		`{"operacoes":[{"op":"substituir","id":7,"texto":"O dono faz a reunião de equipe às quartas."}]}`,
		`{"resumo":"Troca das impressoras por locação.","decisoes":["Locação por 36 meses"],"riscos":["Entrega pode atrasar"],"pessoas":[{"nome":"Marina","papel":"homologa"}],"vocabulario":[]}`,
		`{"operacoes":[{"op":"criar","email":41,"texto":"A Ana aprova compras acima de 10 mil.","tipo":"pessoa"}]}`,
	}
	i := 0
	s := &simulada{}
	m, db := motorSimulado(t, s)
	_ = m
	s.texto = ""
	cli := m.cli
	var est EstadoBenchmark
	// O modelo "bom" responde certo; o "ruim" devolve texto qualquer.
	casos := CasosMemoria()
	for _, c := range casos {
		if !c.Conferir(respostas[i]) {
			t.Fatalf("a resposta certa do caso %q não passa", c.Nome)
		}
		i++
	}
	if casos[0].Conferir(`não sei`) || casos[3].Conferir(`{"resumo":"Entrega em 12/12.","decisoes":["36 meses"],"pessoas":[{"nome":"Marina"}]}`) {
		t.Fatal("resposta errada passou")
	}
	s.texto = "resposta qualquer"
	if err := RodarBenchmark(context.Background(), db, cli, []string{modeloTexto}, &est); err != nil {
		t.Fatal(err)
	}
	r := UltimoBenchmark(db)
	if len(r) != 1 || r[0].Acertos != 0 || r[0].Aprovado() {
		t.Fatalf("resultado: %+v", r)
	}
	db.Exec(`INSERT INTO memoria_benchmark(rodada, modelo, casos, acertos, custo_usd, em) VALUES ('9999', ?, 5, 5, 0.01, ?)`, modeloTexto, dados.Agora())
	dados.GravarConfig(db, map[string]string{"ia.modelo_memoria": ""})
	if got := cli.ModeloMemoria(context.Background()); got != modeloTexto {
		t.Fatalf("modelo de memória: %q", got)
	}
	if !strings.Contains(fmt.Sprint(est.Total), "5") {
		t.Fatalf("estado: %+v", est.Total)
	}
}
