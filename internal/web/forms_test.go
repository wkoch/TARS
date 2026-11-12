package web

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestFormMalformado(t *testing.T) {
	s := servidorFluxo(t)
	alvos := []string{
		"/item/1/estado", "/itens/estado", "/item/1/prazo", "/item/1/projeto",
		"/item/1/pronto", "/item/novo", "/nota", "/projetos", "/projetos/1",
		"/projetos/1/tarefas", "/dia/abrir", "/escolha/1/trocar", "/dia/adicionar",
		"/fechamento/1", "/config/imap", "/config/notas", "/config/pesos",
		"/config/foco", "/config/silencio", "/config/solicitantes", "/config/ignorar",
		"/config/categorias",
	}
	for _, alvo := range alvos {
		r := httptest.NewRequest("POST", alvo, strings.NewReader("%zz"))
		r.Host = "127.0.0.1:7878"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-CSRF-Token", s.csrf)
		if strings.Contains(alvo, "/item/") || strings.Contains(alvo, "/projetos/") ||
			strings.Contains(alvo, "/escolha/") || strings.Contains(alvo, "/fechamento/") {
			partes := strings.Split(strings.Trim(alvo, "/"), "/")
			if len(partes) >= 2 {
				r.SetPathValue("id", partes[1])
			}
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 400 {
			t.Errorf("%s = %d, queria 400", alvo, w.Code)
		}
	}
}

func TestConfigImapSenhaSemUsuario(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "POST", "/config/imap", url.Values{
		"host": {"h"}, "porta": {"993"}, "tls": {"implicito"}, "usuario": {""},
		"senha": {"segredo"}, "pastas": {"INBOX"}, "dias": {"30"}, "intervalo": {"5"},
	}, false)
	if w.Code != 400 {
		t.Fatalf("senha sem usuário = %d", w.Code)
	}
}

func TestRenderPaginaInexistente(t *testing.T) {
	s := servidorFluxo(t)
	r := httptest.NewRequest("GET", "/x", nil)
	r.Host = "127.0.0.1:7878"
	w := httptest.NewRecorder()
	s.render(w, "nao-existe.html", base{Titulo: "x"}, nil)
	if w.Code != 500 {
		t.Fatalf("render inexistente = %d", w.Code)
	}
}
