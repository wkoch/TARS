package web

import (
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tars/internal/dados"
)

func novoTeste(t *testing.T) *Servidor {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := dados.Abrir(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := Novo(log, 7878, db)
	if err != nil {
		t.Fatal(err)
	}
	s.exigirLogin = false // estes testes não são sobre o login (ver login_test.go)
	return s
}

func TestHostEstranhoRecusado(t *testing.T) {
	s := novoTeste(t)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "evil.com"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("esperava 403, veio %d", w.Code)
	}
}

func TestHostLocalhostOK(t *testing.T) {
	s := novoTeste(t)
	for _, host := range []string{"127.0.0.1:7878", "localhost:7878"} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("host %s: esperava 200, veio %d", host, w.Code)
		}
	}
}

func TestPostSemCSRFRecusado(t *testing.T) {
	s := novoTeste(t)
	r := httptest.NewRequest(http.MethodPost, "/dia/abrir", nil)
	r.Host = "127.0.0.1:7878"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("esperava 403, veio %d", w.Code)
	}
}

func TestPostComCSRFPassa(t *testing.T) {
	s := novoTeste(t)
	r := httptest.NewRequest(http.MethodPost, "/dia/abrir", nil)
	r.Host = "127.0.0.1:7878"
	r.Header.Set("X-CSRF-Token", s.csrf)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code == http.StatusForbidden {
		t.Fatalf("com CSRF válido não deveria dar 403")
	}
}

func TestCabecalhosSeguranca(t *testing.T) {
	s := novoTeste(t)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "127.0.0.1:7878"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("CSP sem frame-ancestors: %q", csp)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("sem X-Content-Type-Options")
	}
	if w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("sem Referrer-Policy")
	}
}

func TestEscapeNoTitulo(t *testing.T) {
	var b strings.Builder
	titulo := `<script>alert(1)</script>`
	if err := template.Must(template.New("x").Parse(`<b>{{.}}</b>`)).Execute(&b, titulo); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "<script>") {
		t.Fatalf("título não escapado: %s", b.String())
	}
}
