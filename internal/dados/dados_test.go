package dados

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAbrirAplicaMigracaoEConfig(t *testing.T) {
	db, err := Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM fonte`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("fontes = %d, err = %v", n, err)
	}
	cfg, err := ObterConfig(db)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["imap.porta"] != "993" || cfg["backup.manter"] != "14" {
		t.Fatalf("config padrão incompleta: %v", cfg["imap.porta"])
	}
	var v int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migracao`).Scan(&v); err != nil || v < 1 {
		t.Fatalf("migração não registrada")
	}
}

func TestAbrirIdempotente(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 2; i++ {
		db, err := Abrir(dir + "/a.db")
		if err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
}

func TestHojeEAgora(t *testing.T) {
	if len(Hoje()) != 10 {
		t.Fatalf("hoje = %q", Hoje())
	}
	if _, err := time.Parse(time.RFC3339, Agora()); err != nil {
		t.Fatalf("agora = %q", Agora())
	}
	if Local() == nil {
		t.Fatal("fuso nil")
	}
}

func TestGravarConfig(t *testing.T) {
	db, err := Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := GravarConfig(db, map[string]string{"imap.host": "x", "peso.prazo": "10"}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := ObterConfig(db)
	if cfg["imap.host"] != "x" || cfg["peso.prazo"] != "10" {
		t.Fatalf("não gravou: %v", cfg["imap.host"])
	}
}

func TestRegistrarEventoExigeTx(t *testing.T) {
	if err := RegistrarEvento(nil, "x", nil, nil, "", "", "u", "{}"); err == nil {
		t.Fatal("sem tx deveria falhar")
	}
	db, err := Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, _ := db.Begin()
	if err := RegistrarEvento(tx, "sync_ok", nil, nil, "", "", "imap", ""); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	var dados string
	_ = db.QueryRow(`SELECT dados FROM evento`).Scan(&dados)
	if dados != "{}" {
		t.Fatalf("dados = %q", dados)
	}
}

func TestBackupEPoda(t *testing.T) {
	db, err := Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	dir := t.TempDir()
	pasta := filepath.Join(dir, "backups")
	if err := os.MkdirAll(pasta, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, nome := range []string{"tars-20200101-0000.db", "tars-20210101-0000.db", "tars-20220101-0000.db"} {
		f, err := os.Create(filepath.Join(pasta, nome))
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if err := Backup(db, dir, 2); err != nil {
		t.Fatal(err)
	}
	entradas, _ := os.ReadDir(pasta)
	if len(entradas) != 2 {
		t.Fatalf("backups = %d, queria 2", len(entradas))
	}
	for _, e := range entradas {
		if e.Name() == "tars-20200101-0000.db" || e.Name() == "tars-20210101-0000.db" {
			t.Fatalf("era para podar os antigos, restou %s", e.Name())
		}
	}
	if err := Backup(db, dir, 0); err != nil {
		t.Fatal(err)
	}
	entradas, _ = os.ReadDir(pasta)
	if len(entradas) != 1 {
		t.Fatalf("manter=0 deveria virar 1, veio %d", len(entradas))
	}
}

func TestAbrirErros(t *testing.T) {
	if _, err := Abrir("/proc/nao/existe/de jeito nenhum/x.db"); err == nil {
		t.Fatal("caminho inválido deveria falhar")
	}
	dir := t.TempDir()
	if _, err := Abrir(dir); err == nil {
		t.Fatal("abrir diretório como banco deveria falhar")
	}
	if _, err := Abrir(dir + "/a.db"); err != nil {
		t.Fatal(err)
	}
}

func TestObterConfigErro(t *testing.T) {
	db, err := Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := ObterConfig(db); err == nil {
		t.Fatal("banco fechado deveria falhar")
	}
}

func TestErrosInternos(t *testing.T) {
	db, err := Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DROP TABLE config`); err != nil {
		t.Fatal(err)
	}
	if _, err := ObterConfig(db); err == nil {
		t.Fatal("sem tabela config deveria falhar")
	}
	if err := GravarConfig(db, map[string]string{"a": "b"}); err == nil {
		t.Fatal("gravar sem tabela deveria falhar")
	}
	if _, err := db.Exec(`DROP TABLE evento`); err != nil {
		t.Fatal(err)
	}
	tx, _ := db.Begin()
	if err := RegistrarEvento(tx, "x", nil, nil, "", "", "u", "{}"); err == nil {
		t.Fatal("evento sem tabela deveria falhar")
	}
	tx.Rollback()
	if _, err := db.Exec(`DROP TABLE schema_migracao`); err != nil {
		t.Fatal(err)
	}
	if _, err := ObterConfig(db); err == nil {
		t.Fatal("deveria falhar")
	}
}

func TestFatiar(t *testing.T) {
	stmts := fatiar("-- comentário\n\nCREATE TABLE a(x);\n\nINSERT INTO a VALUES (1);\n")
	if len(stmts) != 2 {
		t.Fatalf("fatiou %d", len(stmts))
	}
	if len(fatiar("")) != 0 {
		t.Fatal("vazio deveria dar 0")
	}
	if len(fatiar("SELECT 1")) != 1 {
		t.Fatal("sem ponto-e-vírgula deveria dar 1")
	}
}
