package main

import (
	"context"
	"path/filepath"
	"tars/internal/dados"
	"testing"
)

func TestCLIavaliarSemCasosNaoAbreServidorNemChamaIA(t *testing.T) {
	dir := t.TempDir()
	if err := executarContexto(context.Background(), []string{"--dados", dir, "--avaliar", "~typesafe/jev-latest", "--limite", "3"}); err != nil {
		t.Fatal(err)
	}
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM chamada_ia`).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
func TestCLIbenchmarkRecusaModeloForaAntesDeChaveOuRede(t *testing.T) {
	if err := executarContexto(context.Background(), []string{"ia-benchmark", "--dados", t.TempDir(), "--modelos", "modelo/fora"}); err == nil {
		t.Fatal("aceitou modelo fora da lista")
	}
}
