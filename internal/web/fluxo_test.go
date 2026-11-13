package web

import (
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"tars/internal/dados"
)

func servidorFluxo(t *testing.T) *Servidor {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := dados.Abrir(t.TempDir() + "/fluxo.db")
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

func chama(t *testing.T, s *Servidor, metodo, alvo string, forma url.Values, hx bool) *httptest.ResponseRecorder {
	t.Helper()
	var corpo io.Reader
	if forma != nil {
		corpo = strings.NewReader(forma.Encode())
	}
	r := httptest.NewRequest(metodo, alvo, corpo)
	r.Host = "127.0.0.1:7878"
	if forma != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Header.Set("X-CSRF-Token", s.csrf)
	if hx {
		r.Header.Set("HX-Request", "true")
	}
	if strings.HasPrefix(alvo, "/item/") || strings.HasPrefix(alvo, "/projetos/") ||
		strings.HasPrefix(alvo, "/tarefas/") || strings.HasPrefix(alvo, "/escolha/") ||
		strings.HasPrefix(alvo, "/fechamento/") {
		partes := strings.Split(strings.Trim(alvo, "/"), "/")
		if len(partes) >= 2 {
			r.SetPathValue("id", partes[1])
		}
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestFluxoProjetosTarefas(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "GET", "/projetos", nil, false)
	if w.Code != 200 {
		t.Fatalf("GET /projetos = %d", w.Code)
	}
	// Formulário comum do navegador: vai para a página do projeto novo.
	w = chama(t, s, "POST", "/projetos", url.Values{"nome": {"Web"}, "descricao": {"d"}}, false)
	if w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), "/projetos/") {
		t.Fatalf("criar projeto = %d, Location %q", w.Code, w.Header().Get("Location"))
	}
	// Pelo htmx: sem conteúdo, com HX-Redirect.
	w = chama(t, s, "POST", "/projetos", url.Values{"nome": {"Web2"}}, true)
	if w.Code != 204 || w.Header().Get("HX-Redirect") == "" {
		t.Fatalf("criar projeto (htmx) = %d", w.Code)
	}
	_, _ = s.db.Exec(`DELETE FROM projeto WHERE nome = 'Web2'`)
	var pid int64
	_ = s.db.QueryRow(`SELECT id FROM projeto`).Scan(&pid)
	alvo := fmt.Sprintf("/projetos/%d", pid)
	r := httptest.NewRequest("GET", alvo, nil)
	r.Host = "127.0.0.1:7878"
	r.SetPathValue("id", fmt.Sprint(pid))
	w2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w2, r)
	if w2.Code != 200 {
		t.Fatalf("detalhe projeto = %d", w2.Code)
	}
	w = chama(t, s, "POST", alvo+"/tarefas", url.Values{"titulo": {"T1"}}, false)
	if w.Code != 303 {
		t.Fatalf("criar tarefa = %d (%s)", w.Code, w.Body.String())
	}
	var tid int64
	_ = s.db.QueryRow(`SELECT id FROM item WHERE tipo='tarefa'`).Scan(&tid)
	w = chama(t, s, "POST", fmt.Sprintf("/tarefas/%d/subir", tid), nil, false)
	_ = w
	w = chama(t, s, "POST", fmt.Sprintf("/tarefas/%d/descer", tid), nil, false)
	if w.Code != 400 && w.Code != 200 {
		t.Fatalf("descer tarefa = %d", w.Code)
	}
	w = chama(t, s, "POST", alvo, url.Values{"nome": {"Web2"}, "estado": {"ativo"}}, false)
	if w.Code != 303 {
		t.Fatalf("editar projeto = %d (%s)", w.Code, w.Body.String())
	}
}

func TestFluxoItensTriagem(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"Reunião X"}}, false)
	if w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), "/item/") {
		t.Fatalf("item novo = %d (%s)", w.Code, w.Body.String())
	}
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	sid := fmt.Sprint(id)
	w = chama(t, s, "GET", "/triagem?aba=fila", nil, false)
	if w.Code != 200 {
		t.Fatalf("triagem = %d", w.Code)
	}
	w = chama(t, s, "GET", "/triagem?aba=novos", nil, true)
	if w.Code != 200 {
		t.Fatalf("triagem hx = %d", w.Code)
	}
	w = chama(t, s, "POST", "/item/"+sid+"/estado", url.Values{"estado": {"invalido"}}, false)
	if w.Code != 400 {
		t.Fatalf("estado inválido deveria dar 400, veio %d", w.Code)
	}
	w = chama(t, s, "POST", "/item/"+sid+"/estado", url.Values{"estado": {"triado"}}, false)
	if w.Code != 303 {
		t.Fatalf("triar = %d (%s)", w.Code, w.Body.String())
	}
	w = chama(t, s, "POST", "/item/"+sid+"/prazo", url.Values{"prazo": {"2026-12-01"}}, false)
	if w.Code != 303 {
		t.Fatalf("prazo = %d", w.Code)
	}
	w = chama(t, s, "POST", "/item/"+sid+"/projeto", url.Values{}, false)
	if w.Code != 303 {
		t.Fatalf("projeto = %d", w.Code)
	}
	w = chama(t, s, "POST", "/item/"+sid+"/pronto", url.Values{"pronto_quando": {"ok"}}, false)
	if w.Code != 200 {
		t.Fatalf("pronto = %d", w.Code)
	}
	w = chama(t, s, "GET", "/item/"+sid, nil, false)
	if w.Code != 200 {
		t.Fatalf("detalhe item = %d", w.Code)
	}
	w = chama(t, s, "POST", "/nota", url.Values{"texto": {"Linha um\nresto"}}, false)
	if w.Code != 303 {
		t.Fatalf("nota = %d (%s)", w.Code, w.Body.String())
	}
	w = chama(t, s, "GET", "/busca?q=Reuni%C3%A3o", nil, false)
	if w.Code != 200 {
		t.Fatalf("busca = %d", w.Code)
	}
	w = chama(t, s, "POST", "/itens/estado", url.Values{"id": {sid}, "estado": {"descartado"}}, false)
	if w.Code != 303 {
		t.Fatalf("lote = %d", w.Code)
	}
}

func TestFluxoFoco(t *testing.T) {
	s := servidorFluxo(t)
	for i := 0; i < 3; i++ {
		chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"email"}, "titulo": {fmt.Sprintf("E%d", i)}}, false)
	}
	w := chama(t, s, "GET", "/", nil, false)
	if w.Code != 200 {
		t.Fatalf("abrir tela = %d", w.Code)
	}
	var ids []string
	rows, _ := s.db.Query(`SELECT id FROM item`)
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, fmt.Sprint(id))
	}
	rows.Close()
	forma := url.Values{}
	for _, id := range ids {
		forma.Add("id", id)
	}
	w = chama(t, s, "POST", "/dia/abrir", forma, false)
	if w.Code != 303 {
		t.Fatalf("abrir dia = %d (%s)", w.Code, w.Body.String())
	}
	w = chama(t, s, "GET", "/", nil, false)
	if w.Code != 200 {
		t.Fatalf("hoje = %d", w.Code)
	}
	var esc int64
	_ = s.db.QueryRow(`SELECT id FROM escolha LIMIT 1`).Scan(&esc)
	sesc := fmt.Sprint(esc)
	w = chama(t, s, "POST", "/escolha/"+sesc+"/feito", nil, false)
	if w.Code != 200 {
		t.Fatalf("feito = %d (%s)", w.Code, w.Body.String())
	}
	w = chama(t, s, "GET", "/fechamento", nil, false)
	if w.Code != 200 {
		t.Fatalf("fechamento = %d", w.Code)
	}
	rows2, _ := s.db.Query(`SELECT id FROM escolha WHERE resultado IS NULL`)
	var pendentes []int64
	for rows2.Next() {
		var e int64
		rows2.Scan(&e)
		pendentes = append(pendentes, e)
	}
	rows2.Close()
	for _, e := range pendentes {
		w = chama(t, s, "POST", fmt.Sprintf("/fechamento/%d", e), url.Values{"resultado": {"feito"}}, false)
		if w.Code != 200 {
			t.Fatalf("resolver = %d", w.Code)
		}
	}
	w = chama(t, s, "POST", "/dia/fechar", nil, false)
	if w.Code != 303 {
		t.Fatalf("fechar = %d (%s)", w.Code, w.Body.String())
	}
}

func TestFluxoConfig(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "GET", "/config", nil, false)
	if w.Code != 200 {
		t.Fatalf("config = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/notas", url.Values{"remetente": {"eu@x"}, "marcador": {"[TARS]"}}, false)
	if w.Code != 200 {
		t.Fatalf("notas = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/pesos", url.Values{"peso_prazo": {"30"}}, false)
	if w.Code != 200 {
		t.Fatalf("pesos = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/foco", url.Values{"abrir": {"09:30"}, "fechar": {"17:00"}}, false)
	if w.Code != 200 {
		t.Fatalf("foco cfg = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/silencio", url.Values{"inicio": {"22:00"}, "fim": {"07:00"}, "manter": {"14"}}, false)
	if w.Code != 200 {
		t.Fatalf("silencio = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/solicitantes", url.Values{"acao": {"adicionar"}, "padrao": {"chefe"}, "peso": {"1"}}, false)
	if w.Code != 200 {
		t.Fatalf("solicitante add = %d", w.Code)
	}
	var sid int64
	_ = s.db.QueryRow(`SELECT id FROM solicitante_peso`).Scan(&sid)
	w = chama(t, s, "POST", "/config/solicitantes", url.Values{"acao": {"remover"}, "id": {fmt.Sprint(sid)}}, false)
	if w.Code != 200 {
		t.Fatalf("solicitante del = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/ignorar", url.Values{"acao": {"adicionar"}, "campo": {"de"}, "padrao": {"noreply"}}, false)
	if w.Code != 200 {
		t.Fatalf("ignorar add = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/categorias", url.Values{"acao": {"adicionar"}, "nome": {"Teste"}}, false)
	if w.Code != 200 {
		t.Fatalf("categoria = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/imap", url.Values{
		"usuario": {"u"},
		"pastas":  {"INBOX"}, "dias": {"30"}, "intervalo": {"5"},
	}, false)
	if w.Code != 200 {
		t.Fatalf("imap cfg = %d (%s)", w.Code, w.Body.String())
	}
	w = chama(t, s, "POST", "/sync", nil, false)
	if w.Code != 503 && w.Code != 200 {
		t.Fatalf("sync sem agenda = %d", w.Code)
	}
	s.Agendar(func() error { return nil })
	w = chama(t, s, "POST", "/sync", nil, false)
	if w.Code != 200 {
		t.Fatalf("sync = %d", w.Code)
	}
}
