package memoria

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
)

// TestRealBenchmarkMemoria roda o benchmark de memória com a rede de verdade,
// nos modelos de texto aprovados por padrão. Só roda com
// TARS_OPENROUTER_TEST_KEY (chave descartável) e `-run Real`.
func TestRealBenchmarkMemoria(t *testing.T) {
	k := os.Getenv("TARS_OPENROUTER_TEST_KEY")
	if k == "" {
		t.Skip("sem TARS_OPENROUTER_TEST_KEY")
	}
	db := banco(t)
	dados.GravarConfig(db, map[string]string{"ia.ativa": "true"})
	cli := ia.Novo(db, func() (string, error) { return k, nil })
	cfg, _ := dados.ObterConfig(db)
	var modelos []string
	for _, m := range ia.Aprovados(cfg) {
		if !strings.Contains(m, "typesafe") {
			modelos = append(modelos, m)
		}
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancelar()
	var est EstadoBenchmark
	if err := RodarBenchmark(ctx, db, cli, modelos, &est); err != nil {
		t.Fatal(err)
	}
	total := 0.0
	for _, r := range UltimoBenchmark(db) {
		total += r.Custo
		t.Logf("%-34s %d/%d certos, %d inválidas, US$%.5f, aprovado=%v", r.Modelo, r.Acertos, r.Casos, r.Invalidas, r.Custo, r.Aprovado())
	}
	t.Logf("custo total US$%.4f; modelo escolhido: %s", total, cli.ModeloMemoria(ctx))
}
