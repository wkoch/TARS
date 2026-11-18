package dados

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAuditoriaBackupIncompletoNaoPublicaSnapshot(t *testing.T) {
	dir := t.TempDir()
	db, err := Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := DiretorioPrivado(filepath.Join(dir, "backups")); err != nil {
		t.Fatal(err)
	}
	anterior := filepath.Join(dir, "backups", "tars-20000101.db")
	if err := os.WriteFile(anterior, []byte("backup anterior"), 0600); err != nil {
		t.Fatal(err)
	}
	// Uma origem inválida faz a cópia falhar depois de VACUUM INTO.
	if err := os.WriteFile(filepath.Join(dir, "biblioteca"), []byte("não é uma pasta"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Backup(db, dir, 1); err == nil {
		t.Fatal("a falha da biblioteca precisa ser informada")
	}
	arquivos, err := filepath.Glob(filepath.Join(dir, "backups", "tars-*.db"))
	if err != nil || len(arquivos) != 1 || arquivos[0] != anterior {
		t.Fatalf("backup incompleto apareceu como utilizável: %v, erro=%v", arquivos, err)
	}
}

func TestRetencaoPreservaCopiasComNomeDoDono(t *testing.T) {
	dir := t.TempDir()
	db, err := Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pasta := filepath.Join(dir, "backups")
	for _, p := range []string{filepath.Join(dir, "biblioteca"), filepath.Join(pasta, "biblioteca-guardada")} {
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	manuais := []string{"tars-0000-copia.db", filepath.Join("biblioteca-guardada", "documento.txt")}
	legados := []string{"tars-20000101T1630.db", "tars-20000101T163052.db", "tars-20000101T163052.123456789.db"}
	for _, nome := range append(append([]string{}, manuais...), legados...) {
		if err := os.WriteFile(filepath.Join(pasta, nome), []byte("exemplo"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Backup(db, dir, 1); err != nil {
		t.Fatal(err)
	}
	for _, nome := range manuais {
		if b, err := os.ReadFile(filepath.Join(pasta, nome)); err != nil || string(b) != "exemplo" {
			t.Fatal("perdeu cópia manual", nome, err)
		}
	}
	for _, nome := range legados {
		if _, err := os.Stat(filepath.Join(pasta, nome)); !os.IsNotExist(err) {
			t.Fatal("a retenção deve continuar funcionando para nomes históricos", nome, err)
		}
	}
}

func TestAuditoriaBackupPreservaSenhaSemReativarSessoes(t *testing.T) {
	dir := t.TempDir()
	db, err := Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := GravarConfig(db, map[string]string{
		"acesso.hash": "hash de teste", "acesso.sal": "sal de teste", "acesso.iteracoes": "1000",
		"acesso.segredo": "segredo fictício", "acesso.sessao.hash-de-teste": "9999999999",
	}); err != nil {
		t.Fatal(err)
	}
	if err := Backup(db, dir, 1); err != nil {
		t.Fatal(err)
	}
	arquivos, err := filepath.Glob(filepath.Join(dir, "backups", "tars-*.db"))
	if err != nil || len(arquivos) != 1 {
		t.Fatalf("snapshots: %d, erro=%v", len(arquivos), err)
	}
	copia, err := Abrir(arquivos[0])
	if err != nil {
		t.Fatal(err)
	}
	defer copia.Close()
	cfg, err := ObterConfig(copia)
	if err != nil || cfg["acesso.hash"] != "hash de teste" || cfg["acesso.sal"] != "sal de teste" || cfg["acesso.iteracoes"] != "1000" || cfg["acesso.segredo"] != "" || cfg["acesso.sessao.hash-de-teste"] != "" {
		t.Fatalf("backup não preservou somente os dados necessários para entrar, erro=%v", err)
	}
	var sessao int
	if err := db.QueryRow(`SELECT COUNT(*) FROM config WHERE chave GLOB 'acesso.sessao.*'`).Scan(&sessao); err != nil || sessao != 1 {
		t.Fatalf("o backup alterou a sessão da instalação: %d, erro=%v", sessao, err)
	}
}
