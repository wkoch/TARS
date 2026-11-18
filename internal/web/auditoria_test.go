package web

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"tars/internal/itens"
)

type corpoContado struct{ leituras int }

func (c *corpoContado) Read(p []byte) (int, error) {
	c.leituras++
	return 0, io.EOF
}

func TestAuditoriaLoginAntesDeLerUpload(t *testing.T) {
	s := servidorLogin(t)
	for _, caminho := range []string{"/biblioteca", "/assistente/arquivo", "/config/dados/importar"} {
		t.Run(caminho, func(t *testing.T) {
			corpo := &corpoContado{}
			r := httptest.NewRequest(http.MethodPost, caminho, corpo)
			r.Host = "127.0.0.1:7878"
			r.Header.Set("Content-Type", "multipart/form-data; boundary=auditoria")
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized || corpo.leituras != 0 {
				t.Fatalf("sem sessão: status=%d leituras do corpo=%d", w.Code, corpo.leituras)
			}
		})
	}
}

func TestAuditoriaLimiteAssistenteAntesDoCSRF(t *testing.T) {
	s := servidorFluxo(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	for _, cabecalho := range []bool{false, true} {
		var corpo bytes.Buffer
		mw := multipart.NewWriter(&corpo)
		if err := mw.WriteField("csrf", s.csrf); err != nil {
			t.Fatal(err)
		}
		f, err := mw.CreateFormFile("arquivo", "grande.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(f, io.LimitReader(leitorA{}, 31<<20)); err != nil {
			t.Fatal(err)
		}
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/assistente/arquivo", &corpo)
		r.Host = "127.0.0.1:7878"
		r.Header.Set("Content-Type", mw.FormDataContentType())
		if cabecalho {
			r.Header.Set("X-CSRF-Token", s.csrf)
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if r.MultipartForm != nil {
			t.Cleanup(func() { r.MultipartForm.RemoveAll() })
		}
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("header=%v: arquivo acima de 30 MiB chegou ao handler: %d", cabecalho, w.Code)
		}
		arquivos, err := os.ReadDir(tmp)
		if err != nil || len(arquivos) != 0 {
			t.Errorf("temporários não removidos: %v, erro=%v", arquivos, err)
		}
	}
}

type leitorA struct{}

func (leitorA) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	return len(p), nil
}

func TestAuditoriaUploadComCSRFNoFormulario(t *testing.T) {
	s := servidorLogin(t)
	s.UsarBiblioteca(t.TempDir())
	if err := s.acesso.Definir("senha inventada"); err != nil {
		t.Fatal(err)
	}
	token, err := s.acesso.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	for _, valido := range []bool{false, true} {
		var corpo bytes.Buffer
		mw := multipart.NewWriter(&corpo)
		csrf := "incorreto"
		if valido {
			csrf = s.csrf
		}
		if err := mw.WriteField("csrf", csrf); err != nil {
			t.Fatal(err)
		}
		f, err := mw.CreateFormFile("arquivo", "nota-inventada.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, "Documento inventado para o teste."); err != nil {
			t.Fatal(err)
		}
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/assistente/arquivo", &corpo)
		r.Host = "127.0.0.1:7878"
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.AddCookie(&http.Cookie{Name: cookieSessao, Value: token})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		esperado := http.StatusForbidden
		if valido {
			esperado = http.StatusOK
		}
		if w.Code != esperado {
			t.Fatalf("csrf válido=%v: status=%d corpo=%s", valido, w.Code, w.Body.String())
		}
		var documentos int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM documento`).Scan(&documentos); err != nil {
			t.Fatal(err)
		}
		if (!valido && documentos != 0) || (valido && documentos != 1) {
			t.Fatalf("csrf válido=%v: %d documentos gravados", valido, documentos)
		}
	}
}

func TestAuditoriaPaginasPrivadasSemCache(t *testing.T) {
	s := servidorLogin(t)
	if err := s.acesso.Definir("senha inventada"); err != nil {
		t.Fatal(err)
	}
	token, err := s.acesso.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: cookieSessao, Value: token}
	for _, caminho := range []string{"/", "/triagem", "/config", "/assistente"} {
		w := pede(s, http.MethodGet, caminho, nil, cookie, false)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status inesperado %d", caminho, w.Code)
		}
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Errorf("%s permite persistência no cache: %q", caminho, w.Header().Get("Cache-Control"))
		}
	}
	w := pede(s, http.MethodGet, "/", nil, cookie, false)
	if !strings.Contains(w.Body.String(), `"historyCacheSize":0`) {
		t.Error("histórico HTMX pode persistir dados privados no localStorage")
	}
	if !strings.Contains(w.Body.String(), `<button type="button" id="assist-escolher-arquivo"`) {
		t.Error("seletor de arquivo do assistente precisa de um botão operável por teclado")
	}
}

type respostaComPrazos struct {
	*httptest.ResponseRecorder
	leituras []time.Time
	escrita  time.Time
}

func (r *respostaComPrazos) SetReadDeadline(p time.Time) error {
	r.leituras = append(r.leituras, p)
	return nil
}

func (r *respostaComPrazos) SetWriteDeadline(p time.Time) error {
	r.escrita = p
	return nil
}

type cargaExpirada struct{}

func (cargaExpirada) Read([]byte) (int, error) { return 0, os.ErrDeadlineExceeded }

func TestAuditoriaUploadComPrazoELimpeza(t *testing.T) {
	s := servidorLogin(t)
	if err := s.acesso.Definir("senha inventada"); err != nil {
		t.Fatal(err)
	}
	token, err := s.acesso.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	var corpo bytes.Buffer
	m := multipart.NewWriter(&corpo)
	arquivo, err := m.CreateFormFile("backup", "backup-ficticio.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(arquivo, io.LimitReader(leitorA{}, 2<<20)); err != nil {
		t.Fatal(err)
	}
	// A leitura expira depois de receber dados suficientes para gravar um temporário.
	r := httptest.NewRequest(http.MethodPost, "/config/dados/importar", io.MultiReader(&corpo, cargaExpirada{}))
	r.Host = "127.0.0.1:7878"
	r.Header.Set("X-CSRF-Token", s.csrf)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: cookieSessao, Value: token})
	w := &respostaComPrazos{ResponseRecorder: httptest.NewRecorder()}
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusRequestTimeout || len(w.leituras) < 2 || time.Until(w.escrita) <= prazoBackup {
		t.Fatalf("status=%d deadlines de leitura=%d escrita=%v", w.Code, len(w.leituras), w.escrita)
	}
	if entradas, err := os.ReadDir(tmp); err != nil || len(entradas) != 0 {
		t.Fatalf("upload expirado deixou temporários: %v, erro=%v", entradas, err)
	}
	if w := pede(s, http.MethodGet, "/", nil, &http.Cookie{Name: cookieSessao, Value: token}, false); w.Code != http.StatusOK {
		t.Fatalf("requisição seguinte: %d", w.Code)
	}
}

func TestAuditoriaCapturaDistingueFalhaNoBanco(t *testing.T) {
	const token = "token de teste"
	s := servidorCaptura(t, token)
	if _, err := s.db.Exec(`CREATE TRIGGER recusar_captura BEFORE INSERT ON captura BEGIN SELECT RAISE(ABORT, 'falha temporária de teste'); END`); err != nil {
		t.Fatal(err)
	}
	corpo := map[string]any{"fonte": "workflow", "partes": map[string]string{"table_elements_inbox": `<table id="table_elements_inbox"></table>`}}
	w := postCaptura(t, s, token, corpo, "", "", nil)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("falha de banco foi classificada como erro de conteúdo: %d %s", w.Code, w.Body)
	}
	if _, err := s.db.Exec(`DROP TRIGGER recusar_captura`); err != nil {
		t.Fatal(err)
	}
	corpo["capturado_em"] = time.Now().Add(time.Hour).Format(time.RFC3339)
	w = postCaptura(t, s, token, corpo, "", "", nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ignorada":true`) || !strings.Contains(w.Body.String(), `"aviso":`) {
		t.Fatalf("compatibilidade do aviso de relógio: %d %s", w.Code, w.Body)
	}
}

func TestAuditoriaPlanoRemovePrazoDoProjeto(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "POST", "/projetos", url.Values{"nome": {"Projeto exemplo"}, "prazo": {"2026-12-20"}}, false)
	if w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM projeto WHERE nome=?`, "Projeto exemplo").Scan(&id); err != nil {
		t.Fatal(err)
	}
	forma := planoComAcoes(t, s, acaoDeTeste{"editar_projeto", map[string]any{"id": id, "prazo": ""}})
	if w := chama(t, s, http.MethodPost, "/ia/plano/1/aprovar", forma, false); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	var prazo string
	if err := s.db.QueryRow(`SELECT COALESCE(prazo,'') FROM projeto WHERE id=?`, id).Scan(&prazo); err != nil || prazo != "" {
		t.Fatalf("a ação aprovada não limpou o prazo: %q, erro=%v", prazo, err)
	}
}

func TestAuditoriaEdicaoDoPlanoRevertePrazoSeProntoQuandoFalhar(t *testing.T) {
	s := servidorFluxo(t)
	id, err := itens.Novo(s.db).CriarManual("nota", "Item inventado", nil)
	if err != nil {
		t.Fatal(err)
	}
	forma := planoComAcoes(t, s, acaoDeTeste{"editar_item", map[string]any{
		"id": id, "prazo": "2026-12-20", "pronto_quando": "Revisado",
	}})
	if _, err := s.db.Exec(`CREATE TRIGGER falha_pronto BEFORE UPDATE OF pronto_quando ON item BEGIN SELECT RAISE(ABORT,'falha simulada'); END`); err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "POST", "/ia/plano/1/aprovar", forma, false)
	if w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	var prazo, estado string
	if err := s.db.QueryRow(`SELECT COALESCE(prazo,'') FROM item WHERE id=?`, id).Scan(&prazo); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT estado FROM plano_acao WHERE plano_id=1`).Scan(&estado); err != nil {
		t.Fatal(err)
	}
	if prazo != "" || estado != "falhou" {
		t.Errorf("ação parcialmente aplicada: prazo=%q estado=%q", prazo, estado)
	}
	var eventos int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM evento WHERE item_id=? AND tipo='prazo'`, id).Scan(&eventos); err != nil {
		t.Fatal(err)
	}
	if eventos != 0 {
		t.Error("histórico de prazo foi gravado mesmo sem concluir a edição")
	}
}

func TestAuditoriaProntoQuandoContaCaracteres(t *testing.T) {
	s := servidorFluxo(t)
	rep := itens.Novo(s.db)
	id, err := rep.CriarManual("nota", "Acentuação inventada", nil)
	if err != nil {
		t.Fatal(err)
	}
	texto := strings.Repeat("é", 200)
	if err := rep.EditarProntoQuando(id, texto); err != nil {
		t.Fatalf("200 caracteres válidos recusados: %v", err)
	}
	if err := rep.EditarProntoQuando(id, texto+"é"); err == nil {
		t.Fatal("201 caracteres aceitos")
	}
	i, err := rep.Obter(id)
	if err != nil || i.ProntoQuando != texto {
		t.Fatalf("conteúdo válido não preservado: %+v, %v", i, err)
	}
}

func TestAuditoriaLogoutInvalidaCookie(t *testing.T) {
	s := servidorLogin(t)
	if err := s.acesso.Definir("senha inventada"); err != nil {
		t.Fatal(err)
	}
	w := pede(s, "POST", "/entrar", url.Values{"senha": {"senha inventada"}}, nil, false)
	cookie := cookieDe(w)
	if cookie == nil {
		t.Fatal("login não criou cookie")
	}
	if w := pede(s, "POST", "/sair", nil, cookie, false); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	if w := pede(s, "GET", "/", nil, cookie, false); w.Code != http.StatusSeeOther {
		t.Fatalf("cookie encerrado continua autorizado: HTTP %d", w.Code)
	}
}

func TestAuditoriaLogoutInformaFalhaDeRevogacao(t *testing.T) {
	s := servidorLogin(t)
	if err := s.acesso.Definir("senha inventada"); err != nil {
		t.Fatal(err)
	}
	w := pede(s, "POST", "/entrar", url.Values{"senha": {"senha inventada"}}, nil, false)
	cookie := cookieDe(w)
	if cookie == nil {
		t.Fatal("login não criou cookie")
	}
	if _, err := s.db.Exec(`CREATE TRIGGER falha_revogar BEFORE DELETE ON config WHEN OLD.chave GLOB 'acesso.sessao.*' BEGIN SELECT RAISE(ABORT,'falha simulada'); END`); err != nil {
		t.Fatal(err)
	}
	w = pede(s, "POST", "/sair", nil, cookie, false)
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "sessão ainda não foi encerrada") {
		t.Fatalf("falha de revogação escondida: %d %s", w.Code, w.Body.String())
	}
	if !s.acesso.SessaoValida(cookie.Value) {
		t.Fatal("teste não preservou a sessão cuja revogação falhou")
	}
}
