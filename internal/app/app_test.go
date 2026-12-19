package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zalando/go-keyring"

	"tars/internal/paineltrabalho"
)

func TestPareamentoECaptura(t *testing.T) {
	keyring.MockInit()
	base := t.TempDir()
	d, err := paineltrabalho.Abrir(filepath.Join(base, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	a := &App{Dados: d, Base: base, Porta: "7878", Assets: fstest.MapFS{"index.html": {Data: []byte("TARS")}}}
	h := a.Handler()
	chamar := func(metodo, host, rota, origem, token, corpo string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(metodo, "http://"+host+rota, strings.NewReader(corpo))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origem)
		r.Header.Set("X-TARS-Token", token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	host := "127.0.0.1:7878"
	w := chamar(http.MethodPost, host, "/api/integracoes/extensao", "https://exemplo.invalid", "", "{}")
	if w.Code != 403 {
		t.Fatalf("origem externa: %d", w.Code)
	}
	w = chamar(http.MethodPost, host, "/api/integracoes/extensao", "http://"+host, "", "{}")
	if w.Code != 200 {
		t.Fatalf("pareamento: %d %s", w.Code, w.Body.String())
	}
	var par map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &par); err != nil || par["token"] == "" || par["pasta"] == "" {
		t.Fatalf("pareamento inválido: %v", err)
	}
	origem := "chrome-extension://abcdefghijklmnop"
	if w = chamar(http.MethodGet, host, "/captura/pendentes", origem, "", ""); w.Code != 401 {
		t.Fatalf("sem autenticação: %d", w.Code)
	}
	if w = chamar(http.MethodGet, host, "/captura/pendentes", origem, par["token"], ""); w.Code != 200 {
		t.Fatalf("pendentes: %d", w.Code)
	}
	if w = chamar(http.MethodGet, "exemplo.invalid:7878", "/api/painel", "", "", ""); w.Code != 403 {
		t.Fatalf("host externo: %d", w.Code)
	}
}
