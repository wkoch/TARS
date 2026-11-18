package ia

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"tars/internal/dados"
)

type falso func(r *http.Request) (*http.Response, error)

func (f falso) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func resp(status int, corpo string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(corpo)), Header: http.Header{}}
}

func novo(t *testing.T, rt http.RoundTripper) *Cliente {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/ia.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dados.GravarConfig(db, map[string]string{"ia.ativa": "true"})
	c := Novo(db, func() (string, error) { return "chave-de-teste", nil })
	c.UsarEsperas([]time.Duration{time.Millisecond, time.Millisecond})
	if rt != nil {
		c.UsarTransporte(rt)
	}
	return c
}

const modeloOK = "~anthropic/claude-haiku-latest"

const respChat = `{"choices":[{"message":{"content":"ok"}}],"provider":"Amazon Bedrock","model":"anthropic/claude-haiku","usage":{"prompt_tokens":12,"completion_tokens":3,"cost":0.000004}}`

func linhas(t *testing.T, c *Cliente, onde string) int {
	t.Helper()
	var n int
	if err := c.db.QueryRow(`SELECT COUNT(*) FROM chamada_ia ` + onde).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestChatGravaChamadaEMontaPedidoSeguro(t *testing.T) {
	var corpo map[string]any
	var auth, url string
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		auth, url = r.Header.Get("Authorization"), r.URL.String()
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &corpo)
		return resp(200, respChat), nil
	}))
	r, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK,
		Usuario: "CPF 123.456.789-09, e-mail fulano@x.org, protocolo 99.001.234-5"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Texto != "ok" || r.Provedor != "Amazon Bedrock" || r.TokensIn != 12 || r.CustoUSD != 0.000004 {
		t.Fatalf("resposta: %+v", r)
	}
	if url != BaseOpenRouter+CaminhoChat || auth != "Bearer chave-de-teste" {
		t.Fatalf("url/auth: %s %s", url, auth)
	}
	prov, _ := corpo["provider"].(map[string]any)
	if prov["zdr"] != true || prov["data_collection"] != "deny" {
		t.Fatalf("o pedido tem de exigir retenção zero: %v", corpo["provider"])
	}
	for _, proibida := range []string{"tools", "tool_choice", "functions", "plugins"} {
		if _, ok := corpo[proibida]; ok {
			t.Errorf("o pedido não pode levar %q", proibida)
		}
	}
	b, _ := json.Marshal(corpo)
	s := string(b)
	if strings.Contains(s, "123.456.789-09") || strings.Contains(s, "fulano@x.org") || !strings.Contains(s, "99.001.234-5") {
		t.Fatalf("máscara: %s", s)
	}
	var modelo, prov2, status string
	var custo float64
	c.db.QueryRow(`SELECT modelo, provedor, status, custo_usd FROM chamada_ia`).Scan(&modelo, &prov2, &status, &custo)
	if modelo != modeloOK || prov2 != "Amazon Bedrock" || status != "ok" || custo != 0.000004 {
		t.Fatalf("registro: %s %s %s %v", modelo, prov2, status, custo)
	}
}

func TestRepeteEm429EParaEm400(t *testing.T) {
	n := 0
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		n++
		if n <= 2 {
			return resp(429, `{"error":"limite"}`), nil
		}
		return resp(200, respChat), nil
	}))
	if _, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "x"}); err != nil {
		t.Fatal(err)
	}
	if n != 3 || linhas(t, c, "WHERE status = 'ok'") != 1 || linhas(t, c, "") != 1 {
		t.Fatalf("429 duas vezes e depois 200: %d tentativas, %d linhas", n, linhas(t, c, ""))
	}
	n = 0
	c2 := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		n++
		return resp(400, `{"error":"ruim"}`), nil
	}))
	if _, err := c2.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "x"}); err == nil {
		t.Fatal("400 devia dar erro")
	}
	if n != 1 || linhas(t, c2, "WHERE status = 'erro'") != 1 {
		t.Fatalf("400: %d tentativas", n)
	}
}

func TestDiagnosticoHTTPGuardaApenasStatus(t *testing.T) {
	for _, status := range []int{400, 401, 429, 503} {
		const privado = "conteúdo fictício do provedor"
		c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
			return resp(status, privado), nil
		}))
		_, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "oi"})
		var salvo string
		if e := c.db.QueryRow(`SELECT erro FROM chamada_ia WHERE status='erro'`).Scan(&salvo); e != nil {
			t.Fatal(e)
		}
		esperado := fmt.Sprintf("OpenRouter respondeu %d", status)
		if err == nil || err.Error() != esperado || salvo != esperado {
			t.Fatalf("o diagnóstico %d deve conter somente o status", status)
		}
	}
}

func TestRespostaInterrompidaNaoRegistraSucesso(t *testing.T) {
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		body := io.MultiReader(strings.NewReader(respChat), iotest.ErrReader(io.ErrUnexpectedEOF))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
	}))
	_, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "oi"})
	if err == nil || linhas(t, c, "WHERE status='erro'") != 1 || linhas(t, c, "WHERE status='ok'") != 0 {
		t.Fatal("uma falha de leitura da resposta deve aparecer no histórico da chamada")
	}
}

func TestTetoNaoEnviaNada(t *testing.T) {
	chamou := false
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) { chamou = true; return resp(200, respChat), nil }))
	dados.GravarConfig(c.db, map[string]string{"ia.teto_dia_usd": "0.50"})
	c.registrar("prompt", modeloOK, "x", usoResp{Cost: 0.60}, time.Second, "ok", "", nil, nil)
	_, err := c.Chat(context.Background(), Pedido{Finalidade: "prompt", Modelo: modeloOK, Usuario: "x"})
	if !errors.Is(err, ErrTeto) || chamou || linhas(t, c, "WHERE status = 'teto'") != 1 {
		t.Fatalf("teto: err=%v chamou=%v", err, chamou)
	}
	if a := c.Aviso(); a == nil || a.Tipo != "teto" {
		t.Fatalf("devia haver a faixa de teto: %+v", a)
	}
	if cu := c.Custo(); cu == nil || cu.Tom != "teto" {
		t.Fatalf("custo no teto: %+v", cu)
	}
}

func TestRecusasAntesDeGastar(t *testing.T) {
	chamou := false
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) { chamou = true; return resp(200, respChat), nil }))
	if _, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: "openai/qualquer-um", Usuario: "x"}); !errors.Is(err, ErrModeloFora) {
		t.Fatalf("modelo fora da lista: %v", err)
	}
	dados.GravarConfig(c.db, map[string]string{"ia.ativa": "false"})
	if _, err := c.Chat(context.Background(), Pedido{Finalidade: "triagem", Modelo: modeloOK, Usuario: "x"}); !errors.Is(err, ErrDesligada) {
		t.Fatalf("desligada: %v", err)
	}
	c.chave = func() (string, error) { return "", nil }
	if _, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "x"}); !errors.Is(err, ErrSemChave) {
		t.Fatalf("sem chave: %v", err)
	}
	if chamou {
		t.Fatal("nada devia ter saído")
	}
}

func TestTransporteRecusaOutroHost(t *testing.T) {
	tr := transporteSeguro{base: falso(func(r *http.Request) (*http.Response, error) { return resp(200, "{}"), nil })}
	req, _ := http.NewRequest("POST", "https://example.com/x", nil)
	if _, err := tr.RoundTrip(req); !errors.Is(err, ErrHostNaoPermite) {
		t.Fatalf("outro host devia ser recusado: %v", err)
	}
	req, _ = http.NewRequest("POST", BaseOpenRouter+CaminhoChat, nil)
	if _, err := tr.RoundTrip(req); err != nil {
		t.Fatalf("openrouter.ai devia passar: %v", err)
	}
}

func TestMascarar(t *testing.T) {
	casos := map[string]string{
		"CPF 123.456.789-09 e 12345678909":            "CPF [CPF] e [CPF]",
		"CNPJ 12.345.678/0001-95":                     "CNPJ [CNPJ]",
		"fale com a.b+c@exemplo.gov.br":               "fale com [EMAIL]",
		"ligue (41) 99876-5432 ou 4132345678":         "ligue [TELEFONE] ou [TELEFONE]",
		"protocolo 99.001.234-5 e 12.345.678-9":       "protocolo 99.001.234-5 e 12.345.678-9",
		"processo 99.001.234-5 do CPF 111.222.333-44": "processo 99.001.234-5 do CPF [CPF]",
	}
	for in, quer := range casos {
		if got := Mascarar(in); got != quer {
			t.Errorf("Mascarar(%q) = %q, queria %q", in, got, quer)
		}
	}
}

func TestFaixaDeFalhaNuncaSilenciosa(t *testing.T) {
	c := novo(t, nil)
	if c.Aviso() != nil {
		t.Fatal("sem chamadas, sem faixa")
	}
	c.registrar("triagem", modeloOK, "", usoResp{}, 0, "erro", "OpenRouter respondeu 503", nil, nil)
	c.registrar("triagem", modeloOK, "", usoResp{}, 0, "json_invalido", "resposta sem choices", nil, nil)
	a := c.Aviso()
	if a == nil || a.Tipo != "falha" || a.Modelo != modeloOK || !strings.Contains(a.Texto, "falhou 2 vezes") || !strings.Contains(a.Texto, "resposta sem choices") {
		t.Fatalf("faixa: %+v", a)
	}
	for i := 0; i < 2; i++ {
		c.registrar("triagem", modeloOK, "x", usoResp{}, 0, "ok", "", nil, nil)
	}
	if c.Aviso() == nil {
		t.Fatal("2 acertos seguidos ainda não limpam a faixa")
	}
	c.registrar("triagem", modeloOK, "x", usoResp{}, 0, "ok", "", nil, nil)
	if c.Aviso() != nil {
		t.Fatal("3 acertos seguidos limpam a faixa")
	}
	// Falha de um modelo não é limpa pelo acerto de outro.
	c.registrar("triagem", "google/gemini-3.8-flash", "", usoResp{}, 0, "erro", "timeout", nil, nil)
	for i := 0; i < 5; i++ {
		c.registrar("triagem", modeloOK, "x", usoResp{}, 0, "ok", "", nil, nil)
	}
	if a := c.Aviso(); a == nil || a.Modelo != "google/gemini-3.8-flash" {
		t.Fatalf("a falha do outro modelo continua: %+v", a)
	}
	// IA desligada: nada de faixa nem de custo.
	dados.GravarConfig(c.db, map[string]string{"ia.ativa": "false"})
	if c.Aviso() != nil || c.Custo() != nil {
		t.Fatal("desligada não mostra nada")
	}
}

func TestCustoDiaEMesEUso(t *testing.T) {
	c := novo(t, nil)
	agora := time.Date(2026, 11, 14, 15, 0, 0, 0, dados.Local())
	c.UsarRelogio(func() time.Time { return agora })
	c.registrar("triagem", modeloOK, "x", usoResp{Cost: 0.25}, time.Second, "ok", "", nil, nil)
	c.UsarRelogio(func() time.Time { return agora.AddDate(0, 0, -3) })
	c.registrar("prompt", "google/gemini-3.8-flash", "x", usoResp{Cost: 0.5}, time.Second, "ok", "", nil, nil)
	c.UsarRelogio(func() time.Time { return agora })
	cu := c.Custo()
	if cu.Dia != "0,25" || cu.Mes != "0,75" || cu.Tom != "" {
		t.Fatalf("custo: %+v", cu)
	}
	dados.GravarConfig(c.db, map[string]string{"ia.teto_dia_usd": "0.30"})
	if c.Custo().Tom != "aviso" {
		t.Fatalf("80%% do teto devia dar aviso: %+v", c.Custo())
	}
	u := c.Uso()
	if len(u.PorFinalidade) != 2 || len(u.PorModelo) != 2 || len(u.Ultimas) != 2 {
		t.Fatalf("uso: %+v", u)
	}
}

func TestDecidirValidaFormato(t *testing.T) {
	const bom = `{"model":"typesafe/jev-1.14","provider":"TypeSafe","answers":{
	 "prazo":{"type":"noul","noul":0.98},
	 "urgencia":{"type":"score","score":3.55,"probabilities":{"3":0.45,"4":0.55},"confidence":0.62},
	 "acao":{"type":"choice","choice":"responder","probabilities":{"responder":0.49,"decidir":0.45},"confidence":0.36}},
	 "usage":{"input_tokens":552,"output_tokens":111,"cost":0.0000232}}`
	var corpo map[string]any
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != CaminhoDecisoes {
			t.Errorf("caminho: %s", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &corpo)
		return resp(200, bom), nil
	}))
	perguntas := map[string]Pergunta{
		"prazo":    {Tipo: "noul", Instrucoes: "Tem prazo?", Criterios: map[string]string{"true": "sim", "false": "não"}},
		"urgencia": {Tipo: "score", Instrucoes: "Urgência?", Criterios: []string{"Nenhuma", "Baixa", "Média", "Alta", "Crítica"}},
		"acao":     {Tipo: "choice", Instrucoes: "Ação?", Criterios: map[string]string{"responder": "r", "decidir": "d"}},
	}
	dados.GravarConfig(c.db, map[string]string{"ia.modelos_aprovados": "~typesafe/jev-latest"})
	r, err := c.Decidir(context.Background(), "triagem", "~typesafe/jev-latest", []string{"fulano@x.org pede resposta até sexta"}, perguntas, nil)
	if err != nil {
		t.Fatal(err)
	}
	if *r.Respostas["prazo"].Noul != 0.98 || r.Respostas["acao"].Choice != "responder" || *r.Respostas["urgencia"].Score != 3.55 || r.CustoUSD != 0.0000232 {
		t.Fatalf("respostas: %+v", r)
	}
	if b, _ := json.Marshal(corpo); strings.Contains(string(b), "fulano@x.org") || corpo["provider"].(map[string]any)["zdr"] != true {
		t.Fatalf("estado mascarado e zdr: %s", b)
	}
	// Resposta sem uma das perguntas: json_invalido, e a chamada fica registrada.
	c2 := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		return resp(200, `{"answers":{"prazo":{"type":"noul","noul":0.1}},"usage":{"cost":0.00001}}`), nil
	}))
	dados.GravarConfig(c2.db, map[string]string{"ia.modelos_aprovados": "~typesafe/jev-latest"})
	if _, err := c2.Decidir(context.Background(), "triagem", "~typesafe/jev-latest", []string{"x"}, perguntas, nil); err == nil {
		t.Fatal("resposta incompleta devia falhar")
	}
	if linhas(t, c2, "WHERE status = 'json_invalido'") != 1 {
		t.Fatal("devia registrar json_invalido")
	}
}

func TestReservaSoSeConfiguradaESemFicarMaisCara(t *testing.T) {
	const modeloReserva = "~anthropic/claude-sonnet-latest"
	chamadas := map[string]int{}
	rt := falso(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == CaminhoModelos {
			return resp(200, `{"data":[{"id":"~anthropic/claude-haiku-latest","pricing":{"prompt":"0.0000001","completion":"0.0000005"}},{"id":"~anthropic/claude-sonnet-latest","pricing":{"prompt":"0.000002","completion":"0.00001"}},{"id":"google/gemini-3.8-flash","pricing":{"prompt":"0.0000008","completion":"0.000004"}}]}`), nil
		}
		b, _ := io.ReadAll(r.Body)
		var corpo map[string]any
		json.Unmarshal(b, &corpo)
		m := corpo["model"].(string)
		chamadas[m]++
		if m == modeloOK {
			return resp(500, `{"error":"caiu"}`), nil
		}
		return resp(200, respChat), nil
	})
	cache := cachePrecos
	cachePrecos = nil
	defer func() { cachePrecos = cache }()
	c := novo(t, rt)
	c.UsarEsperas(nil)
	p := Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "x"}
	// Sem reserva configurada: falha, e a falha fica registrada para a faixa.
	if _, err := c.Chat(context.Background(), p); err == nil || chamadas[modeloReserva] != 0 {
		t.Fatalf("sem reserva: %v %v", err, chamadas)
	}
	if a := c.Aviso(); a == nil || a.Tipo != "falha" {
		t.Fatalf("a falha aparece na faixa: %+v", a)
	}
	// Reserva mais cara (sonnet > haiku): recusada por padrão.
	dados.GravarConfig(c.db, map[string]string{"ia.fallback_modelo": modeloReserva})
	if _, err := c.Chat(context.Background(), p); err == nil || chamadas[modeloReserva] != 0 {
		t.Fatalf("reserva mais cara não entra: %v %v", err, chamadas)
	}
	// Liberada pelo dono: entra, e a resposta diz que foi a reserva.
	dados.GravarConfig(c.db, map[string]string{"ia.fallback_mais_caro": "true"})
	r, err := c.Chat(context.Background(), p)
	if err != nil || !r.Reserva || chamadas[modeloReserva] != 1 {
		t.Fatalf("liberada: %v %+v %v", err, r, chamadas)
	}
	// Mais barata que o principal: entra sem liberação (principal = sonnet, reserva = flash).
	dados.GravarConfig(c.db, map[string]string{"ia.fallback_mais_caro": "false", "ia.fallback_modelo": "google/gemini-3.8-flash"})
	c.registrar("teste", "x", "", usoResp{}, 0, "ok", "", nil, nil)
	rt2 := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == CaminhoModelos {
			return resp(200, `{"data":[{"id":"~anthropic/claude-sonnet-latest","pricing":{"prompt":"0.000002","completion":"0.00001"}},{"id":"google/gemini-3.8-flash","pricing":{"prompt":"0.0000008","completion":"0.000004"}}]}`), nil
		}
		b, _ := io.ReadAll(r.Body)
		var corpo map[string]any
		json.Unmarshal(b, &corpo)
		if corpo["model"] == "~anthropic/claude-sonnet-latest" {
			return resp(500, `{"error":"caiu"}`), nil
		}
		return resp(200, respChat), nil
	}))
	rt2.UsarEsperas(nil)
	cachePrecos = nil
	dados.GravarConfig(rt2.db, map[string]string{"ia.fallback_modelo": "google/gemini-3.8-flash"})
	r2, err := rt2.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: "~anthropic/claude-sonnet-latest", Usuario: "x"})
	if err != nil || !r2.Reserva {
		t.Fatalf("reserva mais barata: %v %+v", err, r2)
	}
	// Teto não aciona a reserva.
	dados.GravarConfig(rt2.db, map[string]string{"ia.teto_dia_usd": "0.000001"})
	rt2.registrar("teste", modeloOK, "x", usoResp{Cost: 1}, 0, "ok", "", nil, nil)
	if _, err := rt2.Chat(context.Background(), Pedido{Finalidade: "prompt", Modelo: "~anthropic/claude-sonnet-latest", Usuario: "x"}); !errors.Is(err, ErrTeto) {
		t.Fatalf("teto: %v", err)
	}
}
