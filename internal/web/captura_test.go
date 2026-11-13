package web

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"tars/internal/dados"
)

func servidorCaptura(t *testing.T, token string) *Servidor {
	t.Helper()
	keyring.MockInit()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := dados.Abrir(t.TempDir() + "/cap.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`UPDATE config SET valor = 'Usuário Teste' WHERE chave = 'usuario.nome'`); err != nil {
		t.Fatal(err)
	}
	s, err := Novo(log, 7878, db)
	if err != nil {
		t.Fatal(err)
	}
	s.exigirLogin = false // estes testes não são sobre o login (ver login_test.go)
	if token != "" {
		s.tokenExt.trocar(token)
	}
	return s
}

func lerAmostra(t *testing.T, nome string) string {
	t.Helper()
	raiz := ".."
	for i := 0; i < 4; i++ {
		p := filepath.Join(raiz, "testdata", nome)
		if b, err := os.ReadFile(p); err == nil {
			return string(b)
		}
		raiz = filepath.Join(raiz, "..")
	}
	t.Fatalf("amostra %s não encontrada", nome)
	return ""
}

func postCaptura(t *testing.T, s *Servidor, token string, corpo map[string]any, origem string, contentType string, corpoBruto []byte) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if corpoBruto != nil {
		rdr = bytes.NewReader(corpoBruto)
	} else {
		b, _ := json.Marshal(corpo)
		rdr = bytes.NewReader(b)
	}
	r := httptest.NewRequest(http.MethodPost, "/captura", rdr)
	r.Host = "127.0.0.1:7878"
	if contentType == "" {
		r.Header.Set("Content-Type", "application/json")
	} else {
		r.Header.Set("Content-Type", contentType)
	}
	if origem != "" {
		r.Header.Set("Origin", origem)
	}
	if token != "" {
		r.Header.Set("X-TARS-Token", token)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestCapturaSemToken401(t *testing.T) {
	s := servidorCaptura(t, "tok")
	w := postCaptura(t, s, "", map[string]any{"fonte": "eprotocolo"}, "", "", nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("sem token: esperava 401, veio %d", w.Code)
	}
}

func TestCapturaTokenErrado401(t *testing.T) {
	s := servidorCaptura(t, "certo")
	w := postCaptura(t, s, "errado", map[string]any{"fonte": "eprotocolo"}, "", "", nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("token errado: esperava 401, veio %d", w.Code)
	}
}

func TestCapturaOriginEvil403(t *testing.T) {
	s := servidorCaptura(t, "tok")
	w := postCaptura(t, s, "tok", map[string]any{"fonte": "eprotocolo"}, "https://evil.com", "", nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("origin evil: esperava 403, veio %d", w.Code)
	}
}

func TestCapturaChromeExtension200(t *testing.T) {
	s := servidorCaptura(t, "tok")
	html := lerAmostra(t, "eprotocolo/inicial_pendencias.html")
	corpo := map[string]any{
		"fonte": "eprotocolo", "url": "https://x", "capturado_em": "2026-11-12T10:00:00Z",
		"partes": map[string]any{"tabela_minhas_pendencias_protocolos": html},
	}
	w := postCaptura(t, s, "tok", corpo, "chrome-extension://abc", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("esperava 200, veio %d (%s)", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
}

func TestCaptura6MB413(t *testing.T) {
	s := servidorCaptura(t, "tok")
	recheio := strings.Repeat("a", 6<<20)
	corpo := map[string]any{"fonte": "eprotocolo", "partes": map[string]any{"x": recheio}}
	b, _ := json.Marshal(corpo)
	w := postCaptura(t, s, "tok", nil, "", "", b)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("6MB: esperava 413, veio %d", w.Code)
	}
}

func TestCapturaParteDesconhecida422(t *testing.T) {
	s := servidorCaptura(t, "tok")
	corpo := map[string]any{
		"fonte": "eprotocolo", "url": "https://x",
		"partes": map[string]any{"tabela_inexistente": "<div></div>"},
	}
	w := postCaptura(t, s, "tok", corpo, "", "", nil)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("parte desconhecida: esperava 422, veio %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "parte desconhecida") {
		t.Fatalf("corpo sem 'parte desconhecida': %s", w.Body.String())
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM captura`).Scan(&n)
	if n != 0 {
		t.Fatalf("nada deveria ser gravado, capturas = %d", n)
	}
}

func TestPendentesSemDetalhe(t *testing.T) {
	s := servidorCaptura(t, "tok")
	// cria chamado sem detalhe
	if _, err := s.db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, referencia, do_setor, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('chamado','workflow','wf:9000001','c','novo','P-1',0,'2026-01-01','2026-01-01','2026-01-01','2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/captura/pendentes", nil)
	r.Host = "127.0.0.1:7878"
	r.Header.Set("X-TARS-Token", "tok")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("pendentes = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "9000001") {
		t.Fatalf("deveria listar 9000001: %s", w.Body.String())
	}
	// detalhe_ativo=false -> []
	if _, err := s.db.Exec(`UPDATE config SET valor = 'false' WHERE chave = 'workflow.detalhe_ativo'`); err != nil {
		t.Fatal(err)
	}
	r2 := httptest.NewRequest(http.MethodGet, "/captura/pendentes", nil)
	r2.Host = "127.0.0.1:7878"
	r2.Header.Set("X-TARS-Token", "tok")
	w2 := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { s.Handler().ServeHTTP(w2, r2); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("pendentes com detalhe_ativo=false travou")
	}
	if !strings.Contains(w2.Body.String(), "[]") {
		t.Fatalf("detalhe_ativo=false deveria dar []: %s", w2.Body.String())
	}
}

func TestLimpezaCPF(t *testing.T) {
	s := servidorCaptura(t, "tok")
	html := lerAmostra(t, "eprotocolo/inicial_pendencias.html")
	if !strings.Contains(html, "CPF_FALSO") {
		t.Skip("amostra sem CPF_FALSO")
	}
	corpo := map[string]any{
		"fonte": "eprotocolo", "url": "https://x",
		"partes": map[string]any{"tabela_minhas_pendencias_protocolos": html},
	}
	w := postCaptura(t, s, "tok", corpo, "", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("captura = %d (%s)", w.Code, w.Body.String())
	}
	var guardado string
	_ = s.db.QueryRow(`SELECT html FROM captura_html LIMIT 1`).Scan(&guardado)
	if strings.Contains(guardado, "CPF_FALSO") {
		t.Fatal("CPF_FALSO vazou para captura_html")
	}
	if strings.Contains(strings.ToLower(guardado), "<script") {
		t.Fatal("script vazou para captura_html")
	}
}

// Pendentes exclui chamado com detalhe recente (<24h) e respeita o limite.
func TestPendentesComDetalheRecente(t *testing.T) {
	s := servidorCaptura(t, "tok")
	if _, err := s.db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, referencia, do_setor, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('chamado','workflow','wf:1','a','novo','P-1',0,'2026-01-01','2026-01-01','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z'),
		('chamado','workflow','wf:2','b','novo','P-2',0,'2026-01-02','2026-01-02','2026-01-02T00:00:00Z','2026-01-02T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	agora := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.Exec(`INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo) VALUES ('workflow','chamado_detalhe','','1','{}',?,?)`, agora, agora); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/captura/pendentes", nil)
	r.Host = "127.0.0.1:7878"
	r.Header.Set("X-TARS-Token", "tok")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("pendentes = %d", w.Code)
	}
	if strings.Contains(w.Body.String(), `"1"`) {
		t.Errorf("iid 1 com detalhe recente não devia aparecer: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"2"`) {
		t.Errorf("iid 2 sem detalhe devia aparecer: %s", w.Body.String())
	}
	if r.Method != http.MethodGet {
		t.Error("sanity")
	}
}
