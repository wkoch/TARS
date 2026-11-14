package ia

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"tars/internal/dados"
	"testing"
)

func TestFalhaContabilizacaoPausaInclusiveReserva(t *testing.T) {
	n := 0
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) { n++; return resp(200, respChat), nil }))
	dados.GravarConfig(c.db, map[string]string{"ia.fallback_modelo": "google/gemini-3.8-flash", "ia.fallback_mais_caro": "true"})
	if _, err := c.db.Exec(`CREATE TRIGGER rejeitar_chamada BEFORE INSERT ON chamada_ia BEGIN SELECT RAISE(ABORT,'falha simulada'); END`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "teste"}); !errors.Is(err, ErrContabilizacao) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatalf("gastou depois da falha: %d", n)
	}
	cfg, _ := dados.ObterConfig(c.db)
	if cfg["ia.ativa"] != "false" {
		t.Fatal("IA não desligou")
	}
	if a := c.Aviso(); a == nil || a.Tipo != "falha" {
		t.Fatalf("falha sem aviso: %+v", a)
	}
	reiniciado := Novo(c.db, func() (string, error) { return "falsa", nil })
	if reiniciado.Ativa() {
		t.Fatal("reiniciou ligada")
	}
}
func TestFalhaAoSomarGastosNaoEnvia(t *testing.T) {
	n := 0
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) { n++; return resp(200, respChat), nil }))
	if _, err := c.db.Exec(`DROP TABLE chamada_ia`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Gasto(); err == nil {
		t.Fatal("erro de consulta virou zero")
	}
	if _, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "teste"}); !errors.Is(err, ErrContabilizacao) {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("enviou sem conhecer gasto")
	}
}
func TestMascaraObrigatoriaMesmoComConfiguracaoAntiga(t *testing.T) {
	raw := ""
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		raw = string(b)
		return resp(200, respChat), nil
	}))
	dados.GravarConfig(c.db, map[string]string{"ia.mascarar": "false"})
	if _, err := c.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "CPF 123.456.789-09, pessoa@example.org"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "123.456.789-09") || strings.Contains(raw, "pessoa@example.org") {
		t.Fatal(raw)
	}
}
func TestMascaraNoRetornoDeFerramentas(t *testing.T) {
	raw := ""
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		raw = string(b)
		return resp(200, respChat), nil
	}))
	corpo := map[string]any{"model": modeloOK, "messages": []any{map[string]any{"role": "assistant", "content": "CPF 123.456.789-09", "tool_calls": []any{map[string]any{"id": "call-12345678909", "type": "function", "function": map[string]any{"name": "criar_projeto", "arguments": `{"nome":"Pessoa 123.456.789-09"}`}}}}}}
	var saida any
	if err := c.enviar(context.Background(), CaminhoChat, "falsa", corpo, &saida); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "Pessoa 123.456.789-09") || !strings.Contains(raw, "call-12345678909") {
		t.Fatal(raw)
	}
}
