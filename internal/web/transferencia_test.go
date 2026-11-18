package web

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tars/internal/acesso"
	"tars/internal/transferencia"
)

func TestDadosExportacaoImportacaoConfirmacaoECancelamento(t *testing.T) {
	s := servidorFluxo(t)
	dir := t.TempDir()
	s.UsarBiblioteca(dir)
	w := chama(t, s, "GET", "/config?aba=dados", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Exportar backup") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = chama(t, s, "POST", "/config/dados/exportar", nil, false)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(w.Code, w.Body.String())
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	f, _ := mw.CreateFormFile("backup", "dados.zip")
	f.Write(w.Body.Bytes())
	mw.WriteField("csrf", s.csrf)
	mw.Close()
	r := httptest.NewRequest("POST", "/config/dados/importar", &body)
	r.Host = "127.0.0.1:7878"
	r.Header.Set("Content-Type", mw.FormDataContentType())
	s.acesso.UsarIteracoes(1000)
	if err := s.acesso.Criar("senha fictícia"); err != nil {
		t.Fatal(err)
	}
	token, err := s.acesso.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	r.AddCookie(&http.Cookie{Name: cookieSessao, Value: token})
	res := httptest.NewRecorder()
	s.Handler().ServeHTTP(res, r)
	if res.Code != 303 {
		t.Fatal(res.Code, res.Body.String())
	}
	u, _ := url.Parse(res.Header().Get("Location"))
	id := u.Query().Get("previa")
	if id == "" {
		t.Fatal("sem prévia")
	}
	if _, err := os.Stat(filepath.Join(dir, ".importacoes", id, "sessao-"+acesso.ReferenciaSessao(token))); err != nil {
		t.Fatal("a prévia deve acompanhar a sessão que fez o upload", err)
	}
	w = chama(t, s, "GET", u.String(), nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Confirmo substituir") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = chama(t, s, "POST", "/config/dados/confirmar", url.Values{"id": {id}}, false)
	if w.Code != 400 {
		t.Fatal("confirmou sem aceite")
	}
	w = chama(t, s, "POST", "/config/dados/confirmar", url.Values{"id": {id}, "substituir": {"true"}}, false)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	p, err := transferencia.Pendente(dir)
	if err != nil || p.ID != id {
		t.Fatal(p, err)
	}
	w = chama(t, s, "POST", "/config/dados/descartar", url.Values{"id": {id}}, false)
	if w.Code != 400 {
		t.Fatal("uma prévia já confirmada em outra aba deve ser protegida")
	}
	if _, err := transferencia.Carregar(dir, id); err != nil {
		t.Fatal("perdeu os arquivos da restauração preparada", err)
	}
	for _, antiga := range []url.Values{nil, {"id": {"outra-previa"}}} {
		w = chama(t, s, "POST", "/config/dados/cancelar", antiga, false)
		pendencia, err := transferencia.Pendente(dir)
		if err != nil || w.Code != 409 || pendencia.ID != id {
			t.Fatal("cancelamento antigo deve preservar a pendência atual", w.Code, err)
		}
	}
	w = chama(t, s, "POST", "/config/dados/cancelar", url.Values{"id": {id}}, false)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	p, err = transferencia.Pendente(dir)
	if err != nil || p.ID != "" {
		t.Fatal(p, err)
	}
	w = chama(t, s, "POST", "/config/dados/exportar", url.Values{"guardar": {"true"}}, false)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	nomes, _ := transferencia.ListarBackups(dir)
	if len(nomes) != 1 {
		t.Fatal(nomes)
	}
	// Mesmo um temporário deixado por uma interrupção não é um download válido.
	tmp := ".tars-exportacao-123456789.tmp"
	if err := os.WriteFile(filepath.Join(dir, "backups", tmp), []byte("parcial"), 0600); err != nil {
		t.Fatal(err)
	}
	w = chama(t, s, "GET", "/config/dados/backup/"+tmp, nil, false)
	if w.Code != 404 {
		t.Fatal("download do temporário", w.Code)
	}
	w = chama(t, s, "GET", "/config?aba=dados", nil, false)
	if w.Code != 200 || strings.Contains(w.Body.String(), tmp) {
		t.Fatal("a tela ofereceu o backup parcial")
	}
	w = chama(t, s, "GET", "/config/dados/backup/"+nomes[0], nil, false)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if _, err = transferencia.Preparar(context.Background(), t.TempDir(), filepath.Join(dir, "backups", nomes[0])); err != nil {
		t.Fatal(err)
	}
}

func TestDescartarPreviaRemoveApenasACopiaExtraida(t *testing.T) {
	s := servidorFluxo(t)
	dir := t.TempDir()
	s.UsarBiblioteca(dir)
	zip := filepath.Join(t.TempDir(), "exemplo.zip")
	if _, err := transferencia.Exportar(context.Background(), s.db, dir, zip); err != nil {
		t.Fatal(err)
	}
	p, err := transferencia.Preparar(context.Background(), dir, zip)
	if err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "GET", "/config?aba=dados&previa="+p.ID, nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `formaction="/config/dados/descartar" formnovalidate`) {
		t.Fatal("falta o descarte sem marcar a confirmação de substituição")
	}
	forma := url.Values{"id": {p.ID}}
	for range 2 {
		w = chama(t, s, "POST", "/config/dados/descartar", forma, false)
		if w.Code != 303 {
			t.Fatal(w.Code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".importacoes", p.ID)); !os.IsNotExist(err) {
		t.Fatal("a cópia extraída ficou no disco")
	}
	if _, err := os.Stat(zip); err != nil {
		t.Fatal("o ZIP original deve continuar disponível", err)
	}
}
func TestImportacaoExigeCSRFELogin(t *testing.T) {
	s := servidorFluxo(t)
	s.UsarBiblioteca(t.TempDir())
	// Sem token e com corpo de formulário normal: jamais prepara uma restauração.
	var corpo bytes.Buffer
	mw := multipart.NewWriter(&corpo)
	mw.WriteField("qualquer", "sem token")
	mw.Close()
	r := httptest.NewRequest("POST", "/config/dados/importar", &corpo)
	r.Host = "127.0.0.1:7878"
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	s.exigirLogin = true
	r = httptest.NewRequest("POST", "/config/dados/importar", io.NopCloser(strings.NewReader("")))
	r.Host = "127.0.0.1:7878"
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("leu upload sem sessão", w.Code)
	}
	if es, _ := os.ReadDir(filepath.Join(s.dirDados, ".importacoes")); len(es) > 0 {
		t.Fatal("preparou sem sessão")
	}
}

func TestBenchmarkFicticioIdentificaSimulacaoESemRecomendacao(t *testing.T) {
	s := servidorFluxo(t)
	_, err := s.db.Exec(`INSERT INTO avaliacao(rodada,tarefa,modelo,n,acerto,lat_p50_ms,custo_mil,detalhe) VALUES ('2026-11-14T10:00:00Z','triagem','~typesafe/jev-latest',20,0.9,400,0.6,'{"demonstracao":true,"urgencia":0.9,"acao":0.9,"prazo":0.9,"projeto":0.9,"descartavel":0.9}')`)
	if err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "GET", "/ia/benchmark", nil, false)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, texto := range []string{"Valores simulados.", "não representam uma medição", "urgência 90%"} {
		if !strings.Contains(w.Body.String(), texto) {
			t.Fatal("não identificou simulação ou campos", texto)
		}
	}
	if strings.Contains(w.Body.String(), "Para a triagem:") {
		t.Fatal("recomendou modelo com resultado inventado")
	}
}
