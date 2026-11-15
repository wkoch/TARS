package biblioteca

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func origemTeste(t *testing.T) (*Repositorio, string, int64) {
	t.Helper()
	r := repoProjetosTeste(t)
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "manual.md"), []byte("# Manual\nConteudoprimeiro sintético."), 0600); e != nil {
		t.Fatal(e)
	}
	if e := r.ConfigurarOrigem(1, dir, true); e != nil {
		t.Fatal(e)
	}
	if e := r.SincronizarProjeto(context.Background(), 1); e != nil {
		t.Fatal(e)
	}
	ds, _ := r.ListarProjeto(1, "", "", false)
	return r, dir, ds[0].ID
}
func TestRAGSobDemandaLimitaHoraEManualForca(t *testing.T) {
	r, dir, id := origemTeste(t)
	ctx := context.Background()
	p := filepath.Join(dir, "manual.md")
	os.WriteFile(p, []byte("# Manual\nConteudosegundo sintético."), 0600)
	if e := r.AtualizarProjeto(ctx, 1, false); e != nil {
		t.Fatal(e)
	}
	d, _ := r.Obter(id)
	if d.Numero != 1 {
		t.Fatal("varreu antes da hora")
	}
	if e := r.AtualizarProjeto(ctx, 1, true); e != nil {
		t.Fatal(e)
	}
	d, _ = r.Obter(id)
	if d.Numero != 2 {
		t.Fatal("manual não forçou")
	}
	os.WriteFile(p, []byte("# Manual\nConteudoterceiro sintético."), 0600)
	r.DB.Exec(`UPDATE projeto_biblioteca SET verificado_em=? WHERE projeto_id=1`, time.Now().Add(-time.Hour-time.Minute).Format(time.RFC3339))
	if e := r.AtualizarProjeto(ctx, 1, false); e != nil {
		t.Fatal(e)
	}
	d, _ = r.Obter(id)
	if d.Numero != 3 {
		t.Fatal("não conferiu após uma hora")
	}
}
func TestFalhaRAGNaoRepeteAntesDaHora(t *testing.T) {
	r, dir, _ := origemTeste(t)
	r.DB.Exec(`UPDATE projeto_biblioteca SET verificado_em=''`)
	os.Rename(dir, dir+"-fora")
	defer os.Rename(dir+"-fora", dir)
	if e := r.AtualizarProjeto(context.Background(), 1, false); e == nil {
		t.Fatal("não falhou")
	}
	o, _ := r.OrigemProjeto(1)
	if o.Erro == "" {
		t.Fatal("erro perdido")
	}
	if e := r.AtualizarProjeto(context.Background(), 1, false); e == nil {
		t.Fatal("aceitou contexto sem conferir origem")
	}
	o2, _ := r.OrigemProjeto(1)
	if o2.VerificadoEm != o.VerificadoEm {
		t.Fatal("repetiu tentativa antes da hora")
	}
}
func TestEditarOrigemExigeAprovacaoSnapshotEPreservaHistorico(t *testing.T) {
	r, dir, id := origemTeste(t)
	ctx := context.Background()
	a, e := r.PrepararArquivoOrigem(id)
	if e != nil {
		t.Fatal(e)
	}
	b := []byte("# Manual\nAlteração aprovada.")
	c := ConfirmacaoOrigem{Diretorio: a.Diretorio, SHA256: a.SHA256}
	if e = r.AlterarArquivoOrigem(ctx, id, c, b); e == nil {
		t.Fatal("editou sem aprovação")
	}
	c.Autorizada = true
	c.SHA256 = "invalido"
	if e = r.AlterarArquivoOrigem(ctx, id, c, b); e == nil {
		t.Fatal("editou outro snapshot")
	}
	c.SHA256 = a.SHA256
	if e = r.AlterarArquivoOrigem(ctx, id, c, b); e != nil {
		t.Fatal(e)
	}
	atual, _ := os.ReadFile(filepath.Join(dir, "manual.md"))
	if string(atual) != string(b) {
		t.Fatal("não alterou origem")
	}
	old, e := r.Conteudo(id, 1)
	if e != nil || old == string(b) {
		t.Fatal("perdeu versão anterior")
	}
	d, _ := r.Obter(id)
	if d.Numero != 2 {
		t.Fatal(d)
	}
	var n int
	r.DB.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo='biblioteca_arquivo_editado'`).Scan(&n)
	if n != 1 {
		t.Fatal("evento ausente")
	}
	if e = r.AlterarArquivoOrigem(ctx, id, c, []byte("tentativa velha")); e == nil {
		t.Fatal("repetiu snapshot velho")
	}
}
func TestApagarOrigemExigeAprovacaoMantemCopias(t *testing.T) {
	r, dir, id := origemTeste(t)
	ctx := context.Background()
	a, _ := r.PrepararArquivoOrigem(id)
	c := ConfirmacaoOrigem{Diretorio: a.Diretorio, SHA256: a.SHA256}
	if e := r.ApagarArquivoOrigem(ctx, id, c); e == nil {
		t.Fatal("apagou sem aprovação")
	}
	os.WriteFile(filepath.Join(dir, "manual.md"), []byte("Mudou fora do app"), 0600)
	c.Autorizada = true
	if e := r.ApagarArquivoOrigem(ctx, id, c); e == nil {
		t.Fatal("apagou arquivo alterado")
	}
	a, _ = r.PrepararArquivoOrigem(id)
	c.SHA256 = a.SHA256
	if e := r.ApagarArquivoOrigem(ctx, id, c); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(dir, "manual.md")); !os.IsNotExist(e) {
		t.Fatal("arquivo ainda existe")
	}
	if b, e := r.Conteudo(id, 2); e != nil || b != "Mudou fora do app" {
		t.Fatal("não preservou original real", b, e)
	}
	ts, _ := BuscarProjeto(r.DB, "Mudou", "", 8, 1)
	if len(ts) != 0 {
		t.Fatal("arquivo apagado ainda no RAG")
	}
}
func TestOrigemMudouOuPausouNaoAutorizaEscrita(t *testing.T) {
	r, _, id := origemTeste(t)
	a, _ := r.PrepararArquivoOrigem(id)
	outro := t.TempDir()
	os.WriteFile(filepath.Join(outro, "manual.md"), []byte(a.Texto), 0600)
	if e := r.ConfigurarOrigem(1, outro, true); e != nil {
		t.Fatal(e)
	}
	if e := r.AlterarArquivoOrigem(context.Background(), id, ConfirmacaoOrigem{Diretorio: a.Diretorio, SHA256: a.SHA256, Autorizada: true}, []byte("Outra")); e == nil {
		t.Fatal("usou raiz alterada")
	}
	r.DB.Exec(`UPDATE projeto_biblioteca SET ativa=0`)
	if _, e := r.PrepararArquivoOrigem(id); e == nil {
		t.Fatal("escreveu na origem pausada")
	}
}
func TestCriarArquivoNaoSobrescreveEIndexaSoProjeto(t *testing.T) {
	r := repoProjetosTeste(t)
	dir := t.TempDir()
	r.ConfigurarOrigem(1, dir, true)
	ctx := context.Background()
	id, e := r.CriarArquivoOrigem(ctx, 1, "", "manual.md", Metadados{}, []byte("Manual novo sintético"))
	if e != nil || id == 0 {
		t.Fatal(id, e)
	}
	if _, e = r.CriarArquivoOrigem(ctx, 1, "", "manual.md", Metadados{}, []byte("Sobrescrita indevida")); e == nil {
		t.Fatal("sobrescreveu existente")
	}
	ts, _ := Buscar(r.DB, "Manual", "", 8)
	if len(ts) != 0 {
		t.Fatal("novo documento vazou para principal")
	}
	if _, e = r.CriarArquivoOrigem(ctx, 1, "", "../fora.md", Metadados{}, []byte("Texto")); e == nil {
		t.Fatal("escapou raiz")
	}
}
func TestPastasOrigemConfirmacaoRenomeiaMapeamentoEApagaSoVazia(t *testing.T) {
	r := repoProjetosTeste(t)
	dir := t.TempDir()
	r.ConfigurarOrigem(1, dir, true)
	if e := r.CriarPastaOrigem(1, "", "Guias"); e != nil {
		t.Fatal(e)
	}
	id, e := r.CriarArquivoOrigem(context.Background(), 1, "Guias", "portal.md", Metadados{}, []byte("Guia preservado"))
	if e != nil {
		t.Fatal(e)
	}
	a, e := r.PrepararPastaOrigem(context.Background(), 1, "Guias")
	if e != nil {
		t.Fatal(e)
	}
	c := ConfirmacaoOrigem{Diretorio: a.Diretorio, SHA256: a.SHA256}
	if e = r.AlterarPastaOrigem(context.Background(), 1, "Guias", "Manuais", "renomear", c); e == nil {
		t.Fatal("renomeou sem aprovação")
	}
	c.Autorizada = true
	if e = r.AlterarPastaOrigem(context.Background(), 1, "Guias", "Manuais", "renomear", c); e != nil {
		t.Fatal(e)
	}
	d, _ := r.Obter(id)
	if d.Pasta != "Manuais" || d.Origem != filepath.Join(a.Diretorio, "Manuais", "portal.md") {
		t.Fatal(d)
	}
	a, _ = r.PrepararPastaOrigem(context.Background(), 1, "Manuais")
	c.SHA256 = a.SHA256
	if e = r.AlterarPastaOrigem(context.Background(), 1, "Manuais", "", "apagar", c); e == nil {
		t.Fatal("apagou pasta cheia")
	}
	if _, e = r.PrepararPastaOrigem(context.Background(), 1, ""); e == nil {
		t.Fatal("permitiu apagar raiz")
	}
	if e = r.CriarPastaOrigem(1, "", "Vazia"); e != nil {
		t.Fatal(e)
	}
	a, _ = r.PrepararPastaOrigem(context.Background(), 1, "Vazia")
	c.SHA256 = a.SHA256
	if e = r.AlterarPastaOrigem(context.Background(), 1, "Vazia", "", "apagar", c); e != nil {
		t.Fatal(e)
	}
}
func TestConfigurarNaoFazVarredura(t *testing.T) {
	r := repoProjetosTeste(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("Não importar sozinho"), 0600)
	r.ConfigurarOrigem(1, dir, true)
	var n int
	r.DB.QueryRow(`SELECT COUNT(*) FROM documento`).Scan(&n)
	if n != 0 {
		t.Fatal("configurar varreu arquivos")
	}
	o, _ := r.OrigemProjeto(1)
	if o.VerificadoEm != "" {
		t.Fatal("conferiu sem demanda")
	}
}

func TestPausarPastaDesconectada(t *testing.T) {
	r, dir, _ := origemTeste(t)
	fora := dir + "-fora"
	if e := os.Rename(dir, fora); e != nil {
		t.Fatal(e)
	}
	defer os.Rename(fora, dir)
	if e := r.ConfigurarOrigem(1, dir, false); e != nil {
		t.Fatal(e)
	}
	o, _ := r.OrigemProjeto(1)
	if o.Ativa {
		t.Fatal("pasta continuou ativa")
	}
}

func TestPausarOrigemAusentePorAliasDoAncestral(t *testing.T) {
	r := repoProjetosTeste(t)
	pai := t.TempDir()
	alias := filepath.Join(t.TempDir(), "atalho")
	if e := os.Symlink(pai, alias); e != nil {
		t.Skip("sistema não permite criar link simbólico", e)
	}
	real := filepath.Join(pai, "origem")
	if e := os.Mkdir(real, 0700); e != nil {
		t.Fatal(e)
	}
	informado := filepath.Join(alias, "origem")
	if e := r.ConfigurarOrigem(1, informado, true); e != nil {
		t.Fatal(e)
	}
	if e := os.Rename(real, filepath.Join(pai, "fora")); e != nil {
		t.Fatal(e)
	}
	if e := r.ConfigurarOrigem(1, informado, false); e != nil {
		t.Fatal(e)
	}
	o, e := r.OrigemProjeto(1)
	if e != nil || o.Ativa {
		t.Fatal(o, e)
	}
}
