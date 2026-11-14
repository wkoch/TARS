package biblioteca

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"tars/internal/dados"
	"testing"
)

func TestVersoesBuscaArquivoEBackup(t *testing.T) {
	dir := t.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Novo(db, dir)
	id, err := r.Enviar(context.Background(), 0, Metadados{Tags: []string{"Contratos"}}, "contrato.md", "", []byte("# Contrato\n## Cláusula\nMulta no prazo de entrega. <script>alert(1)</script>"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Enviar(context.Background(), id, Metadados{}, "contrato.md", "", []byte("# Contrato\n## Cláusula\nMulta no prazo de entrega. <script>alert(1)</script>")); err == nil || !strings.Contains(err.Error(), "igual à versão 1") {
		t.Fatal(err)
	}
	for _, q := range []string{"contrato", "multa", "clausula", `"prazo de entrega"`} {
		ts, err := Buscar(db, q, "Contratos", 30)
		if err != nil || len(ts) != 1 {
			t.Fatalf("%s: %+v %v", q, ts, err)
		}
	}
	if ts, err := Buscar(db, "contratação", "", 30); err != nil || len(ts) != 0 {
		t.Fatalf("radical indevido: %v %v", ts, err)
	}
	if _, err := r.Enviar(context.Background(), id, Metadados{}, "novo.txt", "atualização", []byte("Texto substituído")); err != nil {
		t.Fatal(err)
	}
	if ts, _ := Buscar(db, "multa", "", 30); len(ts) != 0 {
		t.Fatal("versão anterior indexada")
	}
	if old, err := r.Conteudo(id, 1); err != nil || !strings.Contains(old, "Multa") {
		t.Fatal(old, err)
	}
	if err := r.Apagar(id); err == nil {
		t.Fatal("apagou ativo")
	}
	if err := r.Arquivar(id, true); err != nil {
		t.Fatal(err)
	}
	if ts, _ := Buscar(db, "substituído", "", 30); len(ts) != 0 {
		t.Fatal("arquivado indexado")
	}
	if err := r.Arquivar(id, false); err != nil {
		t.Fatal(err)
	}
	if err := dados.Backup(db, dir, 2); err != nil {
		t.Fatal(err)
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "backups", "biblioteca-*", "1", "2", "conteudo.md"))
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	if b, err := os.ReadFile(paths[0]); err != nil || string(b) != "Texto substituído" {
		t.Fatal(string(b), err)
	}
	if err := r.Arquivar(id, true); err != nil {
		t.Fatal(err)
	}
	if err := r.Apagar(id); err != nil {
		t.Fatal(err)
	}
}
func TestTrechos(t *testing.T) {
	ts := Dividir("# Contrato\n## Cláusula 5\n### Multas\n"+strings.Repeat("a", 3000), 1200, 150)
	if len(ts) != 3 {
		t.Fatal(len(ts))
	}
	for _, v := range ts {
		if v.Secao != "Contrato > Cláusula 5 > Multas" {
			t.Fatal(v)
		}
	}
	if len([]rune(ts[0].Texto)) != 1200 {
		t.Fatal(ts[0])
	}
}

func TestRestaurarBancoEArquivosDoBackup(t *testing.T) {
	dir := t.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Novo(db, dir)
	id, err := r.Enviar(context.Background(), 0, Metadados{}, "manual.md", "", []byte("Texto recuperável"))
	if err != nil {
		t.Fatal(err)
	}
	if err := dados.Backup(db, dir, 2); err != nil {
		t.Fatal(err)
	}
	bancos, _ := filepath.Glob(filepath.Join(dir, "backups", "tars-*.db"))
	pastas, _ := filepath.Glob(filepath.Join(dir, "backups", "biblioteca-*"))
	if len(bancos) != 1 || len(pastas) != 1 {
		t.Fatal(bancos, pastas)
	}
	destino := t.TempDir()
	b, err := os.ReadFile(bancos[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destino, "tars.db"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := filepath.WalkDir(pastas[0], func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(pastas[0], p)
		if err != nil {
			return err
		}
		alvo := filepath.Join(destino, "biblioteca", rel)
		if d.IsDir() {
			return os.MkdirAll(alvo, 0700)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(alvo, b, 0600)
	}); err != nil {
		t.Fatal(err)
	}
	restaurado, err := dados.Abrir(filepath.Join(destino, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restaurado.Close()
	novo := Novo(restaurado, destino)
	md, err := novo.Conteudo(id, 1)
	if err != nil || md != "Texto recuperável" {
		t.Fatal(md, err)
	}
	ts, err := Buscar(restaurado, "recuperavel", "", 30)
	if err != nil || len(ts) != 1 {
		t.Fatal(ts, err)
	}
}

func TestRenomearTagPreservaDocumentoEBuscaEContextoDoPrompt(t *testing.T) {
	dir := t.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Novo(db, dir)
	if _, err := r.Enviar(context.Background(), 0, Metadados{Tags: []string{"Antiga"}}, "manual.txt", "", []byte("Entrega sintética")); err != nil {
		t.Fatal(err)
	}
	tags, err := r.Tags()
	if err != nil || len(tags) != 1 {
		t.Fatal(tags, err)
	}
	if _, err := db.Exec(`INSERT INTO prompt(nome,texto,recorrencia,contexto,criado_em,atualizado_em) VALUES ('Resumo','Entrega','0 8 * * *','biblioteca:Antiga','x','x')`); err != nil {
		t.Fatal(err)
	}
	if err := r.EditarTag(tags[0].ID, "Nova", "#22643e"); err != nil {
		t.Fatal(err)
	}
	var contexto string
	if err := db.QueryRow(`SELECT contexto FROM prompt`).Scan(&contexto); err != nil || contexto != "biblioteca:Nova" {
		t.Fatal(contexto, err)
	}
	if ts, err := Buscar(db, "entrega", "Nova", 30); err != nil || len(ts) != 1 {
		t.Fatal(ts, err)
	}
	if err := r.ApagarTag(tags[0].ID); err == nil {
		t.Fatal("apagou tag usada por documento")
	}
}
