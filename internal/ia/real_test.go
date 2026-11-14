package ia

import (
	"context"
	"os"
	"testing"
	"time"

	"tars/internal/dados"
)

// Testes com a rede de verdade. Só rodam com TARS_OPENROUTER_TEST_KEY definida (uma chave
// descartável, com limite de crédito baixo) e `-run Real`; sem a variável, são pulados.
func chaveReal(t *testing.T) string {
	t.Helper()
	k := os.Getenv("TARS_OPENROUTER_TEST_KEY")
	if k == "" {
		t.Skip("sem TARS_OPENROUTER_TEST_KEY")
	}
	return k
}

func clienteReal(t *testing.T) *Cliente {
	k := chaveReal(t)
	db, err := dados.Abrir(t.TempDir() + "/real.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dados.GravarConfig(db, map[string]string{"ia.ativa": "true"})
	return Novo(db, func() (string, error) { return k, nil })
}

func TestRealChatComRetencaoZero(t *testing.T) {
	c := clienteReal(t)
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	r, err := c.Chat(ctx, Pedido{Finalidade: "teste", Modelo: "~anthropic/claude-haiku-latest", Usuario: "Responda apenas: ok", MaxTokens: 200})
	if err != nil {
		t.Fatal(err)
	}
	if r.Provedor == "" || r.CustoUSD <= 0 || r.Texto == "" {
		t.Fatalf("resposta real: %+v", r)
	}
	t.Logf("modelo=%s provedor=%s custo=US$%.6f %dms", r.Modelo, r.Provedor, r.CustoUSD, r.Duracao.Milliseconds())
}

func TestRealJevDecisoes(t *testing.T) {
	c := clienteReal(t)
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	r, err := c.Decidir(ctx, "teste", "~typesafe/jev-latest",
		[]string{"Assunto: URGENTE. O sistema de protocolo está fora do ar e o prazo vence sexta-feira."},
		map[string]Pergunta{
			"prazo":    {Tipo: "noul", Instrucoes: "A mensagem menciona um prazo?", Criterios: map[string]string{"true": "Há prazo", "false": "Não há prazo"}},
			"urgencia": {Tipo: "score", Instrucoes: "Quão urgente é?", Criterios: []string{"Nenhuma", "Baixa", "Média", "Alta", "Crítica"}},
			"acao":     {Tipo: "choice", Instrucoes: "Qual a próxima ação?", Criterios: map[string]string{"responder": "Responder", "decidir": "Decidir", "ler": "Só ler"}},
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if *r.Respostas["prazo"].Noul < 0.5 || *r.Respostas["urgencia"].Score < 2 || r.CustoUSD <= 0 {
		t.Fatalf("o Jev devia ver prazo e urgência: %+v", r)
	}
	t.Logf("jev=%s custo=US$%.7f %dms urgência=%.2f", r.Modelo, r.CustoUSD, r.Duracao.Milliseconds(), *r.Respostas["urgencia"].Score)
}
