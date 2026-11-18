package biblioteca

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tars/internal/dados"
)

func TestAuditoriaRecuperaExclusaoAoReabrir(t *testing.T) {
	for _, caso := range []struct {
		nome               string
		rename, commit, rm bool
	}{
		{nome: "antes de mover"},
		{nome: "movido sem commit", rename: true},
		{nome: "commit sem limpeza", rename: true, commit: true},
		{nome: "limpeza concluída", rename: true, commit: true, rm: true},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			dir := t.TempDir()
			arquivoBanco := filepath.Join(dir, "tars.db")
			db, err := dados.Abrir(arquivoBanco)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			repo := Novo(db, dir)
			conteudo := []byte("Documento fictício da biblioteca.")
			id, err := repo.Enviar(context.Background(), 0, Metadados{}, "nota.txt", "", conteudo)
			if err != nil {
				t.Fatal(err)
			}
			if err := repo.Arquivar(id, true); err != nil {
				t.Fatal(err)
			}
			pasta := filepath.Dir(repo.pasta(id, 1))
			marcador := pasta + sufixoExclusao
			if caso.rename {
				if err := os.Rename(pasta, marcador); err != nil {
					t.Fatal(err)
				}
			}
			if caso.commit {
				if _, err := db.Exec(`DELETE FROM documento WHERE id=?`, id); err != nil {
					t.Fatal(err)
				}
			}
			if caso.rm {
				if err := os.RemoveAll(marcador); err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			dbReaberto, err := dados.Abrir(arquivoBanco)
			if err != nil {
				t.Fatal(err)
			}
			defer dbReaberto.Close()
			repo = Novo(dbReaberto, dir)
			for range 2 {
				if err := repo.RecuperarExclusoes(); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := os.Lstat(marcador); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("marcador ainda presente, err=%v", err)
			}
			b, err := os.ReadFile(filepath.Join(repo.pasta(id, 1), "original.txt"))
			if caso.commit {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("arquivo excluído reapareceu, err=%v", err)
				}
				var salvo int64
				if err := dbReaberto.QueryRow(`SELECT id FROM documento WHERE id=?`, id).Scan(&salvo); err != sql.ErrNoRows {
					t.Fatalf("registro excluído reapareceu: %d, erro=%v", salvo, err)
				}
			} else if err != nil || sha256.Sum256(b) != sha256.Sum256(conteudo) {
				t.Fatalf("arquivo original não foi recuperado intacto: %v", err)
			}
		})
	}
}

func TestAuditoriaRecuperacaoPreservaPastasEmConflito(t *testing.T) {
	repo := repoProjetosTeste(t)
	base := filepath.Join(repo.Dir, "biblioteca")
	for _, nome := range []string{"42", "42.apagar", "meus-arquivos.apagar"} {
		if err := os.MkdirAll(filepath.Join(base, nome), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.RecuperarExclusoes(); err == nil {
		t.Fatal("esperava informar o conflito")
	}
	for _, nome := range []string{"42", "42.apagar", "meus-arquivos.apagar"} {
		if _, err := os.Lstat(filepath.Join(base, nome)); err != nil {
			t.Errorf("pasta %s deveria continuar presente: %v", nome, err)
		}
	}
}
