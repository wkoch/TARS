package web

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"tars/internal/biblioteca"
	"testing"
)

func TestGestorBibliotecaEscopoOverlaysEPastas(t *testing.T) {
	s := servidorFluxo(t)
	s.UsarBiblioteca(t.TempDir())
	s.db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES(1,'Aurora','x','x'),(2,'Horizonte','x','x')`)
	for i, n := range []string{"Principal sintética", "Aurora exclusiva", "Horizonte exclusiva"} {
		if _, e := s.biblioteca.Enviar(context.Background(), 0, biblioteca.Metadados{Titulo: n, ProjetoID: int64(i)}, "guia.md", "", []byte("# "+n)); e != nil {
			t.Fatal(e)
		}
	}
	w := chama(t, s, "GET", "/biblioteca?projeto=1", nil, false)
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "Aurora exclusiva") || strings.Contains(body, "Principal sintética") || strings.Contains(body, "Horizonte exclusiva") || !strings.Contains(body, "biblioteca-overlay") {
		t.Fatal(w.Code, body)
	}
	w = chama(t, s, "GET", "/biblioteca/2?overlay=1", nil, false)
	if w.Code != 200 || strings.Contains(w.Body.String(), "<html") || !strings.Contains(w.Body.String(), "documento-painel") {
		t.Fatal("overlay inválido", w.Code)
	}
	w = chama(t, s, "POST", "/biblioteca/pasta", url.Values{"projeto": {"1"}, "nome": {"Guias"}}, false)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = chama(t, s, "POST", "/biblioteca/2/pasta", url.Values{"projeto": {"1"}, "pasta": {"Guias"}}, false)
	if w.Code != 303 {
		t.Fatal(w.Code)
	}
	w = chama(t, s, "GET", "/biblioteca?projeto=1&pasta=Guias", nil, false)
	if !strings.Contains(w.Body.String(), "Aurora exclusiva") {
		t.Fatal("não moveu pasta")
	}
	w = chama(t, s, "GET", "/biblioteca?projeto=999", nil, false)
	if w.Code != 400 {
		t.Fatal("projeto ausente aceito")
	}
}
func TestEditarConteudoCriaVersaoEExibeTextoEscapado(t *testing.T) {
	s := servidorFluxo(t)
	s.UsarBiblioteca(t.TempDir())
	id, e := s.biblioteca.Enviar(context.Background(), 0, biblioteca.Metadados{}, "manual.md", "", []byte("Primeira versão"))
	if e != nil {
		t.Fatal(e)
	}
	w := chama(t, s, "POST", fmt.Sprintf("/biblioteca/%d/conteudo", id), url.Values{"texto": {"<script>alert(1)</script> Nova versão"}}, false)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	d, _ := s.biblioteca.Obter(id)
	if d.Numero != 2 {
		t.Fatal(d)
	}
	w = chama(t, s, "GET", fmt.Sprintf("/biblioteca/%d?overlay=1", id), nil, false)
	if strings.Contains(w.Body.String(), "<script>alert(1)</script>") || !strings.Contains(w.Body.String(), "&lt;script&gt;") {
		t.Fatal("documento não escapado")
	}
}

func TestOrigemWebConfirmaOperacaoSnapshotECSRF(t *testing.T) {
	s := servidorFluxo(t)
	s.UsarBiblioteca(t.TempDir())
	if _, err := s.db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES(1,'Aurora','x','x')`); err != nil {
		t.Fatal(err)
	}
	raiz := t.TempDir()
	arquivo := filepath.Join(raiz, "guia.md")
	if err := os.WriteFile(arquivo, []byte("Versão sintética original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.biblioteca.ConfigurarOrigem(1, raiz, true); err != nil {
		t.Fatal(err)
	}
	if err := s.biblioteca.AtualizarProjeto(context.Background(), 1, true); err != nil {
		t.Fatal(err)
	}
	ds, err := s.biblioteca.ListarProjeto(1, "", "", false)
	if err != nil || len(ds) != 1 {
		t.Fatal(err, ds)
	}
	id := ds[0].ID
	a, err := s.biblioteca.PrepararArquivoOrigem(id)
	if err != nil {
		t.Fatal(err)
	}
	alvo := fmt.Sprintf("/biblioteca/%d/origem/editar", id)
	f := url.Values{"lote": {s.tokenArquivoOrigem(a, "editar")}, "texto": {"Versão seguinte"}}
	if w := chama(t, s, "POST", alvo, f, false); w.Code != 409 {
		t.Fatal("sem autorização", w.Code)
	}
	f.Set("confirmo", "1")
	if w := chama(t, s, "POST", fmt.Sprintf("/biblioteca/%d/origem/apagar", id), f, false); w.Code != 409 {
		t.Fatal("token autorizou outra operação", w.Code)
	}
	// FormData do painel envia multipart mesmo para um editor de texto.
	var corpo bytes.Buffer
	mw := multipart.NewWriter(&corpo)
	for k, vs := range f {
		mw.WriteField(k, vs[0])
	}
	mw.Close()
	pedido := func(csrf bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", alvo, bytes.NewReader(corpo.Bytes()))
		r.Host = "127.0.0.1:7878"
		r.Header.Set("Content-Type", mw.FormDataContentType())
		if csrf {
			r.Header.Set("X-CSRF-Token", s.csrf)
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	if w := pedido(false); w.Code != 403 {
		t.Fatal("sem CSRF", w.Code)
	}
	if w := pedido(true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	b, _ := os.ReadFile(arquivo)
	if string(b) != "Versão seguinte" {
		t.Fatal("não alterou origem", string(b))
	}
	// O mesmo formulário não pode substituir uma revisão posterior.
	if w := pedido(true); w.Code != 409 {
		t.Fatal("snapshot antigo aceito", w.Code)
	}
	a, _ = s.biblioteca.PrepararArquivoOrigem(id)
	f = url.Values{"lote": {s.tokenArquivoOrigem(a, "apagar")}, "confirmo": {"1"}}
	if w := chama(t, s, "POST", fmt.Sprintf("/biblioteca/%d/origem/apagar", id), f, false); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := os.Stat(arquivo); !os.IsNotExist(err) {
		t.Fatal("arquivo não apagado", err)
	}
	d, _ := s.biblioteca.Obter(id)
	if !d.Ausente || d.Numero != 2 {
		t.Fatal(d)
	}
}
func TestProjetoEditorParcialNoTopo(t *testing.T) {
	s := servidorFluxo(t)
	s.db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES(1,'Aurora','x','x')`)
	w := chama(t, s, "GET", "/projetos/1", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Biblioteca do projeto") || !strings.Contains(w.Body.String(), "/projetos/1/editar") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = chama(t, s, "GET", "/projetos/1/editar?overlay=1", nil, false)
	if w.Code != 200 || strings.Contains(w.Body.String(), "<html") || !strings.Contains(w.Body.String(), "data-projeto-editar") {
		t.Fatal(w.Code, w.Body.String())
	}
}
