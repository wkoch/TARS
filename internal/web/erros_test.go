package web

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestErros400(t *testing.T) {
	s := servidorFluxo(t)
	casos := []struct {
		nome         string
		metodo, alvo string
		forma        url.Values
		codigo       int
	}{
		{"item id texto", "POST", "/item/abc/estado", url.Values{"estado": {"triado"}}, 400},
		{"estado vazio", "POST", "/item/1/estado", url.Values{}, 400},
		{"prazo id texto", "POST", "/item/x/prazo", url.Values{"prazo": {""}}, 400},
		{"projeto id texto", "POST", "/item/x/projeto", url.Values{}, 400},
		{"projeto pid texto", "POST", "/item/1/projeto", url.Values{"projeto_id": {"z"}}, 400},
		{"pronto id texto", "POST", "/item/x/pronto", url.Values{}, 400},
		{"detalhe id texto", "GET", "/item/x", nil, 400},
		{"detalhe some", "GET", "/item/9999", nil, 404},
		{"item novo vazio", "POST", "/item/novo", url.Values{"tipo": {"reuniao"}}, 400},
		{"nota vazia", "POST", "/nota", url.Values{"texto": {""}}, 400},
		{"projeto detalhe texto", "GET", "/projetos/x", nil, 400},
		{"projeto detalhe some", "GET", "/projetos/9999", nil, 404},
		{"projeto criar vazio", "POST", "/projetos", url.Values{"nome": {""}}, 400},
		{"tarefa criar pid texto", "POST", "/projetos/x/tarefas", url.Values{"titulo": {"t"}}, 400},
		{"tarefa criar sem titulo", "POST", "/projetos/1/tarefas", url.Values{}, 400},
		{"tarefa mover id texto", "POST", "/tarefas/x/subir", nil, 400},
		{"dia abrir vazio", "POST", "/dia/abrir", url.Values{}, 400},
		{"dia abrir demais", "POST", "/dia/abrir", url.Values{"id": {"1", "2", "3", "4", "5", "6", "7"}}, 400},
		{"escolha feito texto", "POST", "/escolha/x/feito", nil, 400},
		{"escolha feito some", "POST", "/escolha/9999/feito", nil, 400},
		{"escolha trocar texto", "POST", "/escolha/x/trocar", url.Values{"item_id": {"1"}}, 400},
		{"escolha trocar sem item", "POST", "/escolha/1/trocar", url.Values{}, 400},
		{"dia adicionar sem item", "POST", "/dia/adicionar", url.Values{}, 400},
		{"fech resolver texto", "POST", "/fechamento/x", url.Values{"resultado": {"feito"}}, 400},
		{"fechar sem dia", "POST", "/dia/fechar", nil, 204},
		{"imap tls invalido", "POST", "/config/imap", url.Values{"host": {"h"}, "porta": {"993"}, "tls": {"nada"}, "usuario": {"u"}}, 400},
		{"imap porta invalida", "POST", "/config/imap", url.Values{"host": {"h"}, "porta": {"x"}, "tls": {"implicito"}}, 400},
		{"solicitante peso ruim", "POST", "/config/solicitantes", url.Values{"acao": {"adicionar"}, "padrao": {"p"}, "peso": {"2"}}, 400},
		{"solicitante sem padrao", "POST", "/config/solicitantes", url.Values{"acao": {"adicionar"}, "peso": {"0.5"}}, 400},
		{"ignorar campo ruim", "POST", "/config/ignorar", url.Values{"acao": {"adicionar"}, "campo": {"x"}, "padrao": {"p"}}, 400},
		{"ignorar sem padrao", "POST", "/config/ignorar", url.Values{"acao": {"adicionar"}, "campo": {"de"}}, 400},
		{"categoria vazia", "POST", "/config/categorias", url.Values{"acao": {"adicionar"}, "nome": {""}}, 400},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			w := chama(t, s, c.metodo, c.alvo, c.forma, false)
			if w.Code != c.codigo {
				t.Errorf("%s %s = %d, queria %d (%s)", c.metodo, c.alvo, w.Code, c.codigo, w.Body.String())
			}
		})
	}
}

func TestEstaticoE404(t *testing.T) {
	s := servidorFluxo(t)
	r := httptest.NewRequest("GET", "/static/tars.css", nil)
	r.Host = "127.0.0.1:7878"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("css = %d", w.Code)
	}
	r2 := httptest.NewRequest("GET", "/static/inexistente.js", nil)
	r2.Host = "127.0.0.1:7878"
	w2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w2, r2)
	if w2.Code != 404 {
		t.Fatalf("estático some deveria dar 404, veio %d", w2.Code)
	}
	r3 := httptest.NewRequest("GET", "/nao-existe", nil)
	r3.Host = "127.0.0.1:7878"
	w3 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w3, r3)
	if w3.Code != 404 {
		t.Fatalf("rota some deveria dar 404, veio %d", w3.Code)
	}
}

func TestTrocarEAdicionar(t *testing.T) {
	s := servidorFluxo(t)
	for i := 0; i < 2; i++ {
		chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {fmt.Sprintf("N%d", i)}}, false)
	}
	var ids []int64
	rows, _ := s.db.Query(`SELECT id FROM item`)
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	forma := url.Values{}
	for _, id := range ids {
		forma.Add("id", fmt.Sprint(id))
	}
	if w := chama(t, s, "POST", "/dia/abrir", forma, false); w.Code != 204 {
		t.Fatal("abrir dia")
	}
	var esc int64
	_ = s.db.QueryRow(`SELECT id FROM escolha LIMIT 1`).Scan(&esc)
	novo := ids[0]
	var extra int64
	_ = s.db.QueryRow(`SELECT id FROM item WHERE id NOT IN (SELECT item_id FROM escolha) LIMIT 1`).Scan(&extra)
	_ = novo
	if extra == 0 {
		chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"Extra"}}, false)
		_ = s.db.QueryRow(`SELECT id FROM item WHERE id NOT IN (SELECT item_id FROM escolha) LIMIT 1`).Scan(&extra)
	}
	w := chama(t, s, "POST", fmt.Sprintf("/escolha/%d/trocar", esc), url.Values{"item_id": {fmt.Sprint(extra)}}, false)
	if w.Code != 200 {
		t.Fatalf("trocar = %d (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "escolha-") {
		t.Fatalf("fragmento inesperado: %s", w.Body.String())
	}
	w = chama(t, s, "POST", "/dia/adicionar", url.Values{"item_id": {fmt.Sprint(extra)}}, false)
	_ = w.Code
	w = chama(t, s, "POST", fmt.Sprintf("/fechamento/%d", esc), url.Values{"resultado": {"nao_feito"}}, false)
	if w.Code != 400 {
		t.Fatalf("nao feito sem categoria deveria dar 400, veio %d", w.Code)
	}
}
