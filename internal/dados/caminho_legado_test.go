package dados

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaminhoLegadoPreservaDadosAntesDeAbrir(t *testing.T) {
	base := t.TempDir()
	antigo := filepath.Join(base, "Trabalho")
	db, err := Abrir(antigo)
	if err != nil {
		t.Fatal(err)
	}
	if err := GravarConfig(db, map[string]string{"usuario.nome": "Dono fictício"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "Trabalho#1")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	literal := filepath.Join(dir, "tars.db")
	if err := os.WriteFile(literal, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if novo, err := Abrir(literal); err == nil {
		novo.Close()
		t.Fatal("abriu uma instalação vazia apesar da existência do histórico")
	} else if !strings.Contains(err.Error(), "versão anterior") {
		t.Fatal(err)
	}
	info, err := os.Stat(literal)
	if err != nil || info.Size() != 0 {
		t.Fatal("alterou o arquivo literal", err)
	}
	db, err = Abrir(antigo)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var nome string
	if err := db.QueryRow(`SELECT valor FROM config WHERE chave='usuario.nome'`).Scan(&nome); err != nil || nome != "Dono fictício" {
		t.Fatal("alterou a instalação anterior", err)
	}
}
