package openrouter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoteamentoZDRERespostaContabilizada(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer chave-ficticia" {
			t.Error("chave ausente")
		}
		if r.Header.Get("X-OpenRouter-Cache") != "false" {
			t.Error("cache de respostas deve estar desativado")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/key":
			_, _ = w.Write([]byte(`{"data":{"is_management_key":false}}`))
		case "/api/v1/chat/completions":
			var req struct {
				Modelo    string     `json:"model"`
				Mensagens []Mensagem `json:"messages"`
				Provider  map[string]any
				Plugins   []struct {
					ID      string
					Enabled bool
				}
				Usage map[string]bool
				Max   int `json:"max_completion_tokens"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			if req.Modelo != Modelo || req.Provider["zdr"] != true || req.Provider["data_collection"] != "deny" || req.Provider["require_parameters"] != true {
				t.Errorf("roteamento inválido: %+v", req.Provider)
			}
			if len(req.Mensagens) != 1 || !req.Usage["include"] || req.Max != maxSaida || req.Provider["max_price"] == nil || len(req.Plugins) == 0 {
				t.Error("faltam parâmetros de orçamento ou privacidade")
			}
			for _, p := range req.Plugins {
				if p.Enabled {
					t.Error("plugin de processamento ativado")
				}
			}
			w.Header().Set("X-Generation-Id", "gen-ficticia")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Atividade em andamento."}}],"usage":{"cost":0.0000031234}}`))
		case "/api/v1/generation":
			if r.URL.Query().Get("id") != "gen-ficticia" {
				t.Error("geração errada")
			}
			_, _ = w.Write([]byte(`{"data":{"total_cost":3.1234e-6}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	c := Novo()
	c.base = s.URL + "/api/v1"
	ctx := context.Background()
	if err := c.Validar(ctx, "chave-ficticia"); err != nil {
		t.Fatal(err)
	}
	r, err := c.Responder(ctx, "chave-ficticia", []Mensagem{{Papel: "user", Texto: "Consulta fictícia"}})
	if err != nil || r.ID != "gen-ficticia" || r.Custo == nil || *r.Custo != 3124 || r.Texto == "" {
		t.Fatalf("resposta: %+v %v", r, err)
	}
	custo, err := c.CustoGeracao(ctx, "chave-ficticia", r.ID)
	if err != nil || custo == nil || *custo != 3124 {
		t.Fatalf("custo: %v %v", custo, err)
	}
}

func TestOpenRouterNaoRepeteRequisicaoRecusada(t *testing.T) {
	chamadas := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chamadas++
		http.Error(w, "não existe endpoint elegível", http.StatusNotFound)
	}))
	defer s.Close()
	c := Novo()
	c.base = s.URL
	r, err := c.Responder(context.Background(), "chave-ficticia", nil)
	if err == nil || !r.Recusada || r.Custo != nil || chamadas != 1 {
		t.Fatalf("recusa: %+v %v chamadas=%d", r, err, chamadas)
	}
}

func TestOpenRouterDistingueSemCustoDeCobrancaZero(t *testing.T) {
	for _, c := range []struct {
		valor    json.Number
		esperado *int64
	}{
		{"", nil}, {"0", new(int64)}, {"-0.01", nil}, {"1e999999", nil}, {"1000001", nil}, {"3.1e-10", new(int64)},
	} {
		if c.valor == "3.1e-10" {
			*c.esperado = 1
		}
		v := custoNano(c.valor)
		if (v == nil) != (c.esperado == nil) || v != nil && *v != *c.esperado {
			t.Errorf("%q: %v (esperava %v)", c.valor, v, c.esperado)
		}
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key":
			_, _ = w.Write([]byte(`{"data":{"is_management_key":true}}`))
		case "/chat/completions":
			w.Header().Set("X-Generation-Id", "geracao-pendente")
			_, _ = w.Write([]byte(`{"choices":[],"usage":{"cost":null}}`))
		case "/generation":
			_, _ = w.Write([]byte(`{"data":{"total_cost":null}}`))
		}
	}))
	defer s.Close()
	c := Novo()
	c.base = s.URL
	ctx := context.Background()
	if err := c.Validar(ctx, "teste"); err == nil {
		t.Fatal("chave de administração não serve para inferência")
	}
	r, err := c.Responder(ctx, "teste", nil)
	if err == nil || r.Recusada || r.ID != "geracao-pendente" || r.Custo != nil {
		t.Fatalf("custo incerto: %+v %v", r, err)
	}
	if _, err = c.CustoGeracao(ctx, "teste", "geracao-pendente"); err == nil {
		t.Fatal("custo ausente tratado como gratuito")
	}
	if Reserva([]Mensagem{{Texto: "texto"}}) <= Reserva(nil) {
		t.Fatal("tamanho do prompt não afetou a reserva")
	}
}
