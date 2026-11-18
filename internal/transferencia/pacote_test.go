package transferencia

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tars/internal/biblioteca"
	"tars/internal/dados"
)

func TestTransferenciaCompleta(t *testing.T) {
	ctx := context.Background()
	origem := t.TempDir()
	db, err := dados.Abrir(filepath.Join(origem, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO config(chave,valor) VALUES ('acesso.teste','material-de-sessao-que-nao-pode-viajar-ABC123'); INSERT INTO evento(em,tipo,origem) VALUES ('2026-10-01','teste','usuario')`); err != nil {
		t.Fatal(err)
	}
	repo := biblioteca.Novo(db, origem)
	id, err := repo.Enviar(ctx, 0, biblioteca.Metadados{Titulo: "Manual fictício", Cor: "#2a55b8"}, "manual.md", "Primeira", []byte("# Manual\n\nConteúdo sintético."))
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.Enviar(ctx, id, biblioteca.Metadados{}, "manual.md", "Revisão", []byte("# Manual\n\nSegunda versão."))
	if err != nil {
		t.Fatal(err)
	}
	arq := filepath.Join(t.TempDir(), "backup.zip")
	m, err := Exportar(ctx, db, origem, arq)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(arq)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "tars.db" {
			r, _ := f.Open()
			b, _ := io.ReadAll(r)
			r.Close()
			if bytes.Contains(b, []byte("material-de-sessao-que-nao-pode-viajar-ABC123")) {
				t.Fatal("material de sessão permaneceu nas páginas do backup")
			}
		}
	}
	zr.Close()
	if m.Quantidades.Versoes != 2 {
		t.Fatal(m)
	}
	destino := t.TempDir()
	atual, err := dados.Abrir(filepath.Join(destino, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = atual.Exec(`UPDATE config SET valor='Instalação anterior' WHERE chave='usuario.nome'`); err != nil {
		t.Fatal(err)
	}
	atual.Close()
	p, err := Preparar(ctx, destino, arq)
	if err != nil {
		t.Fatal(err)
	}
	if err = Agendar(destino, p.ID); err != nil {
		t.Fatal(err)
	}
	if err = AplicarPendente(ctx, destino); err != nil {
		t.Fatal(err)
	}
	restaurado, err := dados.Abrir(filepath.Join(destino, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restaurado.Close()
	var n int
	restaurado.QueryRow(`SELECT COUNT(*) FROM config WHERE chave LIKE 'acesso.%'`).Scan(&n)
	if n != 0 {
		t.Fatal("levou autenticação")
	}
	restaurado.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo='teste'`).Scan(&n)
	if n != 1 {
		t.Fatal("perdeu histórico")
	}
	if _, err = os.Stat(filepath.Join(destino, "biblioteca", "1", "1", "original.md")); err != nil {
		t.Fatal(err)
	}
	backups, err := ListarBackups(destino)
	if err != nil || len(backups) != 1 {
		t.Fatalf("backup prévio: %v %v", backups, err)
	}
	if _, err = Preparar(ctx, t.TempDir(), filepath.Join(destino, "backups", backups[0])); err != nil {
		t.Fatal("backup prévio não é importável:", err)
	}
}
func TestRecusaCaminhoEEsquema(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "malicioso.zip")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	w, _ := z.Create("../fora")
	w.Write([]byte("x"))
	z.Close()
	f.Close()
	if _, err := Preparar(context.Background(), dir, p); err == nil {
		t.Fatal("aceitou traversal")
	}
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TRIGGER estranho AFTER INSERT ON config BEGIN DELETE FROM item; END`); err != nil {
		t.Fatal(err)
	}
	if _, err = Exportar(context.Background(), db, dir, filepath.Join(dir, "nao.zip")); err == nil {
		t.Fatal("aceitou esquema alterado")
	}
}
func TestRecuperaTrocaInterrompida(t *testing.T) {
	dir := t.TempDir()
	id := "1234567890abcdef1234567890abcdef"
	rollback := filepath.Join(dir, ".restauracao", id)
	os.MkdirAll(rollback, 0700)
	os.WriteFile(filepath.Join(rollback, "tars.db"), []byte("original"), 0600)
	os.WriteFile(filepath.Join(dir, "tars.db"), []byte("novo"), 0600)
	j := restauracao{ID: id, BancoAnterior: true}
	if err := gravarJSON(filepath.Join(dir, "restauracao.json"), j); err != nil {
		t.Fatal(err)
	}
	if err := AplicarPendente(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "tars.db"))
	if string(b) != "original" {
		t.Fatal("não recuperou original")
	}
}

func TestRestauracaoPreservaBancoComLeituraWALAtiva(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "tars.db")
	db, err := dados.Abrir(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	zip := filepath.Join(t.TempDir(), "exemplo.zip")
	if _, err := Exportar(ctx, db, dir, zip); err != nil {
		t.Fatal(err)
	}
	p, err := Preparar(ctx, dir, zip)
	if err != nil {
		t.Fatal(err)
	}
	if err := Agendar(dir, p.ID); err != nil {
		t.Fatal(err)
	}
	leitor, err := abrir(caminho, true)
	if err != nil {
		t.Fatal(err)
	}
	defer leitor.Close()
	tx, err := leitor.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var valor string
	if err := tx.QueryRow(`SELECT valor FROM config WHERE chave='usuario.nome'`).Scan(&valor); err != nil {
		t.Fatal(err)
	}
	if err := dados.GravarConfig(db, map[string]string{"usuario.nome": "Dono fictício"}); err != nil {
		t.Fatal(err)
	}
	if err := AplicarPendente(ctx, dir); err != nil {
		t.Fatal(err)
	}
	r, err := UltimoResultado(dir)
	if err != nil || r.Aplicada || !strings.Contains(r.Mensagem, "continua em uso") {
		t.Fatalf("restauração com leitor ativo: %+v, %v", r, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := leitor.QueryRow(`SELECT valor FROM config WHERE chave='usuario.nome'`).Scan(&valor); err != nil || valor != "Dono fictício" {
		t.Fatal("a alteração confirmada no WAL devia permanecer", err)
	}
}

func TestRecusaArquivosAdulteradosSemMudarInstalacao(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	original := filepath.Join(t.TempDir(), "original.zip")
	if _, err = Exportar(ctx, db, dir, original); err != nil {
		t.Fatal(err)
	}
	for _, modo := range []string{"hash", "duplicado", "link", "manifesto"} {
		t.Run(modo, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "adulterado.zip")
			f, _ := os.Create(p)
			w := zip.NewWriter(f)
			z, _ := zip.OpenReader(original)
			for _, entrada := range z.File {
				r, _ := entrada.Open()
				b, _ := io.ReadAll(r)
				r.Close()
				if modo == "hash" && entrada.Name == "tars.db" {
					b[0] ^= 1
				}
				if modo == "manifesto" && entrada.Name == "manifesto.json" {
					b = []byte(`{}`)
				}
				h := zip.FileHeader{Name: entrada.Name, Method: zip.Deflate}
				if modo == "link" && entrada.Name == "tars.db" {
					h.SetMode(os.ModeSymlink | 0600)
				}
				out, _ := w.CreateHeader(&h)
				out.Write(b)
				if modo == "duplicado" && entrada.Name == "tars.db" {
					out, _ = w.Create(entrada.Name)
					out.Write(b)
				}
			}
			z.Close()
			w.Close()
			f.Close()
			if _, err = Preparar(ctx, dir, p); err == nil {
				t.Fatal("aceitou backup adulterado")
			}
			var n int
			if err = db.QueryRow(`SELECT COUNT(*) FROM projeto`).Scan(&n); err != nil || n != 0 {
				t.Fatal("alterou instalação", n, err)
			}
		})
	}
}
func TestAgendamentoRecusaPreviaAlterada(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	arq := filepath.Join(t.TempDir(), "backup.zip")
	if _, err = Exportar(ctx, db, dir, arq); err != nil {
		t.Fatal(err)
	}
	p, err := Preparar(ctx, dir, arq)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, ".importacoes", p.ID, "tars.db"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("alterado"))
	f.Close()
	if err = Agendar(dir, p.ID); err == nil {
		t.Fatal("agendou dados diferentes da prévia")
	}
	pendente, _ := Pendente(dir)
	if pendente.ID != "" {
		t.Fatal("gravou pendência inválida")
	}
}

func TestFalhaNaTrocaRecuperaELiberaProximaAbertura(t *testing.T) {
	ctx := context.Background()
	origem := t.TempDir()
	db, err := dados.Abrir(filepath.Join(origem, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	arq := filepath.Join(t.TempDir(), "backup.zip")
	if _, err = Exportar(ctx, db, origem, arq); err != nil {
		t.Fatal(err)
	}
	db.Close()
	destino := t.TempDir()
	atual, err := dados.Abrir(filepath.Join(destino, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = atual.Exec(`UPDATE config SET valor='Anterior preservado' WHERE chave='usuario.nome'`); err != nil {
		t.Fatal(err)
	}
	atual.Close()
	p, err := Preparar(ctx, destino, arq)
	if err != nil {
		t.Fatal(err)
	}
	if err = Agendar(destino, p.ID); err != nil {
		t.Fatal(err)
	}
	// Força a falha depois da troca do banco, ao mover uma biblioteca vazia.
	if err = os.Remove(filepath.Join(destino, ".importacoes", p.ID, "biblioteca")); err != nil {
		t.Fatal(err)
	}
	if err = AplicarPendente(ctx, destino); err != nil {
		t.Fatal(err)
	}
	atual, err = dados.Abrir(filepath.Join(destino, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer atual.Close()
	var nome string
	atual.QueryRow(`SELECT valor FROM config WHERE chave='usuario.nome'`).Scan(&nome)
	if nome != "Anterior preservado" {
		t.Fatal("perdeu banco anterior", nome)
	}
	pendente, _ := Pendente(destino)
	if pendente.ID != "" {
		t.Fatal("repetiria uma restauração falha")
	}
	resultado, err := UltimoResultado(destino)
	if err != nil || resultado.Aplicada || resultado.Mensagem == "" {
		t.Fatal(resultado, err)
	}
	if err = AplicarPendente(ctx, destino); err != nil {
		t.Fatal("bloqueou próxima abertura", err)
	}
}

func TestBackupComCaminhoRelativo(t *testing.T) {
	// No Windows, o checkout e a pasta temporária podem estar em unidades diferentes.
	t.Chdir(t.TempDir())
	ctx := context.Background()
	dir := t.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	arq := filepath.Join(t.TempDir(), "backup.zip")
	if _, err = Exportar(ctx, db, dir, arq); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(cwd, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Preparar(ctx, rel, arq); err != nil {
		t.Fatal("pasta de destino relativa não funciona", err)
	}
}

func TestBackupPausaMonitorSemAlterarInstalacaoAtual(t *testing.T) {
	dir := t.TempDir()
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES(1,'Projeto sintético','x','x'); INSERT INTO projeto_biblioteca(projeto_id,diretorio,ativa) VALUES(1,'pasta-sintetica-a-reconfirmar',1)`); err != nil {
		t.Fatal(err)
	}
	destino := filepath.Join(t.TempDir(), "backup.zip")
	if _, err = Exportar(context.Background(), db, dir, destino); err != nil {
		t.Fatal(err)
	}
	p, err := Preparar(context.Background(), dir, destino)
	if err != nil {
		t.Fatal(err)
	}
	copia, err := abrir(filepath.Join(dir, ".importacoes", p.ID, "tars.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer copia.Close()
	var ativa int
	if err = copia.QueryRow(`SELECT ativa FROM projeto_biblioteca WHERE projeto_id=1`).Scan(&ativa); err != nil || ativa != 0 {
		t.Fatal("monitor viajou ativo", ativa, err)
	}
	if err = db.QueryRow(`SELECT ativa FROM projeto_biblioteca WHERE projeto_id=1`).Scan(&ativa); err != nil || ativa != 1 {
		t.Fatal("mudou instalação original", ativa, err)
	}
}
