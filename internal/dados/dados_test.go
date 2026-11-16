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
	if err := db.QueryRow(`SELECT COUNT(*) FROM fonte`).Scan(&n); err != nil || n != 6 { // imap, notas, manual, eprotocolo, workflow e ia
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
	if _, err := Abrir(filepath.Join(t.TempDir(), "nao-existe", "x.db")); err == nil {
		t.Fatal("caminho inválido deveria falhar")
	}
	dir := t.TempDir()
	if _, err := Abrir(dir); err == nil {
		t.Fatal("abrir diretório como banco deveria falhar")
	}
	db, err := Abrir(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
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

func TestMigracoesV011(t *testing.T) {
	db, err := Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg, err := ObterConfig(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg["usuario.nome"]; !ok {
		t.Fatal("sem usuario.nome na config")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM feriado`).Scan(&n); err != nil || n != 26 {
		t.Fatalf("feriados = %d, err = %v (queria 26)", n, err)
	}
	var nome string
	if err := db.QueryRow(`SELECT nome FROM feriado WHERE data = '2026-11-20'`).Scan(&nome); err != nil || nome != "Consci\u00eancia Negra" {
		t.Fatalf("feriado 2026-11-20 = %q", nome)
	}
}

func TestSomarDiasUteis(t *testing.T) {
	fer := map[string]bool{"2026-10-12": true}
	if got := SomarDiasUteis("2026-10-06", 5, fer); got != "2026-10-14" {
		t.Fatalf("5 uteis apos 06/10 = %s, queria 2026-10-14", got)
	}
	if got := SomarDiasUteis("2026-10-06", 1, fer); got != "2026-10-07" {
		t.Fatalf("1 util apos 06/10 = %s", got)
	}
	if got := SomarDiasUteis("2026-10-09", 1, map[string]bool{}); got != "2026-10-12" {
		t.Fatalf("sex->seg = %s", got)
	}
	if got := SomarDiasUteis("2026-10-09", 0, map[string]bool{}); got != "2026-10-09" {
		t.Fatalf("n=0 deveria devolver o inicio, veio %s", got)
	}
	if got := SomarDiasUteis("2026-10-10", 1, map[string]bool{}); got != "2026-10-12" {
		t.Fatalf("sab->seg = %s", got)
	}
	if got := SomarDiasUteis("invalida", 3, map[string]bool{}); got != "invalida" {
		t.Fatalf("invalida deveria voltar igual, veio %s", got)
	}
}

func TestCarregarFeriados(t *testing.T) {
	db, err := Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	fer, err := CarregarFeriados(db)
	if err != nil {
		t.Fatal(err)
	}
	if !fer["2027-01-01"] || fer["2026-01-02"] {
		t.Fatalf("feriados errados: %v", len(fer))
	}
	db.Close()
	if _, err := CarregarFeriados(db); err == nil {
		t.Fatal("banco fechado deveria falhar")
	}
}

// A migração 0053 troca as cores antigas de projeto, documento e tag pelas novas.
func TestMigracaoCoresSemSinal(t *testing.T) {
	db, err := Abrir(filepath.Join(t.TempDir(), "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sqlBytes, err := migracoesFS.ReadFile("migracoes/0053_cores_sem_sinal.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO projeto(nome, cor, criado_em, atualizado_em) VALUES ('P', '#2A55B8', 'x', 'x'), ('Q', '#ffffff', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(sqlBytes)); err != nil {
		t.Fatal(err)
	}
	var p, q string
	_ = db.QueryRow(`SELECT cor FROM projeto WHERE nome = 'P'`).Scan(&p)
	_ = db.QueryRow(`SELECT cor FROM projeto WHERE nome = 'Q'`).Scan(&q)
	if p != "#5f6d7d" || q != "#ffffff" {
		t.Fatalf("cores depois da migração: %q %q", p, q)
	}
}
