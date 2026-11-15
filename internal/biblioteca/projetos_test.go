package biblioteca

import (
	"context"
	"os"
	"path/filepath"
	"tars/internal/dados"
	"testing"
)

func repoProjetosTeste(t *testing.T) *Repositorio {
	t.Helper()
	dir := t.TempDir()
	db, e := dados.Abrir(filepath.Join(dir, "tars.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	_, e = db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES(1,'Projeto Aurora','x','x'),(2,'Projeto Horizonte','x','x')`)
	if e != nil {
		t.Fatal(e)
	}
	return Novo(db, dir)
}
func TestIndiceBibliotecaIsolaProjetoEPrincipal(t *testing.T) {
	r := repoProjetosTeste(t)
	for _, id := range []int64{0, 1, 2} {
		_, e := r.Enviar(context.Background(), 0, Metadados{ProjetoID: id}, "procedimentos.md", "", []byte("# Procedimentos\nPalavrachave exclusiva"))
		if e != nil {
			t.Fatal(e)
		}
	}
	for _, id := range []int64{0, 1, 2} {
		ts, e := BuscarProjeto(r.DB, "Palavrachave", "", 8, id)
		if e != nil || len(ts) != 1 {
			t.Fatal(id, len(ts), e)
		}
		d, _ := r.Obter(ts[0].DocumentoID)
		if d.ProjetoID != id {
			t.Fatal("vazou projeto", id, d.ProjetoID)
		}
		ds, e := r.ListarProjeto(id, "", "", false)
		if e != nil || len(ds) != 1 {
			t.Fatal(ds, e)
		}
	}
}
func TestMonitorImportaVersoesPreservaOrigemEHistorico(t *testing.T) {
	r := repoProjetosTeste(t)
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "Manuais"), 0700)
	p := filepath.Join(dir, "Manuais", "portal.md")
	um := []byte("# Portal\nPalavraum sintética")
	dois := []byte("# Portal\nPalavradois sintética")
	os.WriteFile(p, um, 0600)
	if e := r.ConfigurarOrigem(1, dir, true); e != nil {
		t.Fatal(e)
	}
	sync := func() {
		t.Helper()
		if e := r.SincronizarProjeto(context.Background(), 1); e != nil {
			t.Fatal(e)
		}
	}
	sync()
	sync()
	ds, _ := r.ListarProjeto(1, "", "", false)
	if len(ds) != 1 || ds[0].Numero != 1 || ds[0].Pasta != "Manuais" {
		t.Fatal(ds)
	}
	if b, _ := os.ReadFile(p); string(b) != string(um) {
		t.Fatal("alterou origem")
	}
	os.WriteFile(p, dois, 0600)
	sync()
	d, _ := r.Obter(ds[0].ID)
	if d.Numero != 2 {
		t.Fatal(d)
	}
	ts, _ := BuscarProjeto(r.DB, "Palavraum", "", 8, 1)
	if len(ts) != 0 {
		t.Fatal("conteúdo velho ativo")
	}
	os.Remove(p)
	sync()
	ts, _ = BuscarProjeto(r.DB, "Palavradois", "", 8, 1)
	if len(ts) != 0 {
		t.Fatal("arquivo ausente ainda no RAG")
	}
	if _, e := r.Conteudo(d.ID, 1); e != nil {
		t.Fatal("perdeu histórico", e)
	}
	os.WriteFile(p, um, 0600)
	sync()
	d, _ = r.Obter(d.ID)
	if d.Numero != 1 || d.Ausente {
		t.Fatal("não reconheceu retorno à versão anterior", d)
	}
	ts, _ = BuscarProjeto(r.DB, "Palavraum", "", 8, 1)
	if len(ts) != 1 {
		t.Fatal("retorno não reindexado")
	}
	if e := r.ConfigurarOrigem(1, r.Dir, true); e == nil {
		t.Fatal("monitorou próprios dados")
	}
}
func TestMonitorPastaIndisponivelNaoEsvaziaIndice(t *testing.T) {
	r := repoProjetosTeste(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "manual.md"), []byte("Documento preservado"), 0600)
	r.ConfigurarOrigem(1, dir, true)
	if e := r.SincronizarProjeto(context.Background(), 1); e != nil {
		t.Fatal(e)
	}
	os.Rename(dir, dir+"-ausente")
	defer os.Rename(dir+"-ausente", dir)
	if e := r.SincronizarProjeto(context.Background(), 1); e == nil {
		t.Fatal("não registrou indisponibilidade")
	}
	ts, _ := BuscarProjeto(r.DB, "preservado", "", 8, 1)
	if len(ts) != 1 {
		t.Fatal("apagou índice")
	}
}
func TestMonitorNaoSegueSymlink(t *testing.T) {
	r := repoProjetosTeste(t)
	dir := t.TempDir()
	fora := filepath.Join(t.TempDir(), "externo.md")
	os.WriteFile(fora, []byte("Texto externo"), 0600)
	if e := os.Symlink(fora, filepath.Join(dir, "link.md")); e != nil {
		t.Skip("sistema sem permissão de symlink")
	}
	r.ConfigurarOrigem(1, dir, true)
	if e := r.SincronizarProjeto(context.Background(), 1); e != nil {
		t.Fatal(e)
	}
	ds, _ := r.ListarProjeto(1, "", "", false)
	if len(ds) != 0 {
		t.Fatal("leu fora da raiz")
	}
}
func TestPastasVirtuaisRenomeiaDescendentesSemMudarProjeto(t *testing.T) {
	r := repoProjetosTeste(t)
	if e := r.CriarPasta(1, "", "Manuais"); e != nil {
		t.Fatal(e)
	}
	r.CriarPasta(1, "Manuais", "Operação")
	id, e := r.Enviar(context.Background(), 0, Metadados{ProjetoID: 1, Pasta: "Manuais/Operação"}, "manual.md", "", []byte("Manual sintético"))
	if e != nil {
		t.Fatal(e)
	}
	if e = r.RenomearPasta(1, "Manuais", "Guias"); e != nil {
		t.Fatal(e)
	}
	d, _ := r.Obter(id)
	if d.Pasta != "Guias/Operação" || d.ProjetoID != 1 {
		t.Fatal(d)
	}
	if e = r.MoverDocumento(id, 2, ""); e == nil {
		t.Fatal("moveu entre projetos")
	}
	if e = r.CriarPasta(1, "", "../fora"); e == nil {
		t.Fatal("aceitou caminho externo")
	}
}
