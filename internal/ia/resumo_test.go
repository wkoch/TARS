package ia

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"tars/internal/dados"
)

// O resumo só recebe o anterior e o delta, e conta como finalidade memoria.
func TestResumirConversaMandaSoODelta(t *testing.T) {
	var corpo string
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		corpo = string(b)
		return resp(200, `{"choices":[{"message":{"content":"O dono pediu para delegar o item 12 à Ana até sexta."}}],"usage":{"prompt_tokens":80,"completion_tokens":20,"cost":0.00002}}`), nil
	}))
	dados.GravarConfig(c.db, map[string]string{"ia.modelos_aprovados": modeloOK, "ia.modelo_memoria": modeloOK, "memoria.teto_dia_usd": "0.15"})
	novoResumo, err := c.ResumirConversa(context.Background(), "Falaram do relatório mensal.", []Mensagem{
		{"role": "user", "content": "Delegue o item 12 para a Ana, cobrar sexta."},
		{"role": "assistant", "content": "Proponho delegar o item 12 à Ana."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(novoResumo, "item 12") {
		t.Fatalf("resumo: %q", novoResumo)
	}
	if !strings.Contains(corpo, "relatório mensal") || !strings.Contains(corpo, "Delegue o item 12") {
		t.Fatalf("pedido sem o anterior ou sem o delta: %s", corpo)
	}
	if linhas(t, c, `WHERE finalidade = 'memoria'`) != 1 {
		t.Fatal("a chamada não ficou registrada como memória")
	}
	// Sem nada saindo da janela, nada vai à IA.
	if r, err := c.ResumirConversa(context.Background(), "igual", nil); err != nil || r != "igual" {
		t.Fatalf("sem delta: %q %v", r, err)
	}
	if linhas(t, c, `WHERE finalidade = 'memoria'`) != 1 {
		t.Fatal("chamou a IA sem delta")
	}
}

func TestResumoParaNoTetoDaMemoria(t *testing.T) {
	chamou := false
	c := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		chamou = true
		return resp(200, respChat), nil
	}))
	dados.GravarConfig(c.db, map[string]string{"ia.modelos_aprovados": modeloOK, "ia.modelo_memoria": modeloOK, "memoria.teto_dia_usd": "0.15"})
	c.db.Exec(`INSERT INTO chamada_ia(em, finalidade, modelo, status, custo_usd) VALUES (?, 'memoria', ?, 'ok', 0.2)`, dados.Agora(), modeloOK)
	_, err := c.ResumirConversa(context.Background(), "", []Mensagem{{"role": "user", "content": "oi"}})
	if !errors.Is(err, ErrTetoMemoria) || chamou {
		t.Fatalf("passou do teto: err=%v chamou=%v", err, chamou)
	}
}

func TestCortarPalavras(t *testing.T) {
	longo := strings.Repeat("palavra ", 200)
	if n := len(strings.Fields(CortarPalavras(longo, PalavrasResumo))); n != PalavrasResumo {
		t.Fatalf("%d palavras", n)
	}
}
