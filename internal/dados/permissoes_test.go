package dados

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDadosEBackupRestritosAoDono(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permissões POSIX")
	}
	dir := filepath.Join(t.TempDir(), "dados")
	if err := DiretorioPrivado(dir); err != nil {
		t.Fatal(err)
	}
	caminho := filepath.Join(dir, "tars.db")
	db, err := Abrir(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := Backup(db, dir, 2); err != nil {
		t.Fatal(err)
	}
	entradas, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{caminho, filepath.Join(dir, "backups", entradas[0].Name())} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %o", p, info.Mode().Perm())
		}
	}
	for _, p := range []string{dir, filepath.Join(dir, "backups")} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("%s: %o", p, info.Mode().Perm())
		}
	}
}
