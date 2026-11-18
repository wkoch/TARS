package transferencia

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tars/internal/acesso"
	"tars/internal/dados"
)

func TestLimpezaPreservaPreviaValidaEPendenciaConfirmada(t *testing.T) {
	dir := t.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	guarda, err := acesso.Novo(db)
	if err != nil {
		t.Fatal(err)
	}
	agora := time.Now().Truncate(time.Second)
	guarda.UsarRelogio(func() time.Time { return agora })
	guarda.UsarIteracoes(1000)
	if err := guarda.Criar("senha fictícia"); err != nil {
		t.Fatal(err)
	}
	novaSessao := func() string {
		t.Helper()
		token, err := guarda.NovaSessao()
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	viva, encerrada := novaSessao(), novaSessao()
	zip := filepath.Join(dir, "original.zip")
	if _, err := Exportar(t.Context(), db, dir, zip); err != nil {
		t.Fatal(err)
	}
	raiz := filepath.Join(dir, ".importacoes")
	preparar := func(token string) string {
		t.Helper()
		p, err := PrepararDaSessao(t.Context(), dir, zip, acesso.ReferenciaSessao(token))
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	ativa, abandonada, confirmada := preparar(viva), preparar(encerrada), preparar(encerrada)
	legada, antiga := preparar(""), preparar("")
	velha := agora.Add(-acesso.Validade)
	if err := os.Chtimes(filepath.Join(raiz, antiga, "preparado.json"), velha, velha); err != nil {
		t.Fatal(err)
	}
	if err := Agendar(dir, confirmada); err != nil {
		t.Fatal(err)
	}
	if err := guarda.EncerrarSessao(encerrada); err != nil {
		t.Fatal(err)
	}
	verificar := func(id string, existe bool) {
		t.Helper()
		_, err := os.Stat(filepath.Join(raiz, id))
		if (existe && err != nil) || (!existe && !errors.Is(err, os.ErrNotExist)) {
			t.Fatalf("prévia %s: esperava existência=%v, erro=%v", id, existe, err)
		}
	}
	// Mesmo que uma sessão tenha acabado, um diário em recuperação tem prioridade.
	diario := filepath.Join(dir, "restauracao.json")
	if err := os.WriteFile(diario, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LimparPrevias(dir, db, agora, true); err != nil {
		t.Fatal(err)
	}
	verificar(abandonada, true)
	if err := os.Remove(diario); err != nil {
		t.Fatal(err)
	}
	if err := LimparPrevias(dir, db, agora, true); err != nil {
		t.Fatal(err)
	}
	verificar(ativa, true)
	verificar(abandonada, false)
	verificar(confirmada, true)
	verificar(legada, true)
	verificar(antiga, false)
	if err := LimparPrevias(dir, db, agora.Add(acesso.Validade+time.Second), false); err != nil {
		t.Fatal(err)
	}
	verificar(ativa, false)
	verificar(confirmada, true)
	if p, err := Pendente(dir); err != nil || p.ID != confirmada {
		t.Fatal("a pendência confirmada deve sobreviver", err)
	}
	if _, err := os.Stat(zip); err != nil {
		t.Fatal("o ZIP original deve permanecer", err)
	}
}

func TestLimpezaDeExtracaoEmCursoSoNaProximaAbertura(t *testing.T) {
	dir := t.TempDir()
	db, err := dados.Abrir(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	raiz := filepath.Join(dir, ".importacoes")
	parcial := filepath.Join(raiz, strings.Repeat("b", 32))
	manual := filepath.Join(raiz, strings.Repeat("c", 32), "biblioteca", "pessoal")
	for _, caminho := range []string{parcial, manual} {
		if err := os.MkdirAll(caminho, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(parcial, "tars.db"), []byte("incompleto"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LimparPrevias(dir, db, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parcial); err != nil {
		t.Fatal("extração em curso deve permanecer", err)
	}
	if err := LimparPrevias(dir, db, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parcial); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("extração interrompida continuou na pasta", err)
	}
	if _, err := os.Stat(manual); err != nil {
		t.Fatal("pasta alheia removida", err)
	}
}
