package web

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCSRFAlternativo(t *testing.T) {
	s := servidorFluxo(t)
	r := httptest.NewRequest("POST", "/nota", strings.NewReader("texto=oi"))
	r.Host = "127.0.0.1:7878"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code == 403 {
		t.Fatal("Sec-Fetch-Site same-origin deveria passar")
	}
	r2 := httptest.NewRequest("POST", "/nota", strings.NewReader("texto=oi"))
	r2.Host = "127.0.0.1:7878"
	r2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r2.Header.Set("Origin", "http://127.0.0.1:7878")
	r2.Header.Set("Sec-Fetch-Site", "same-origin")
	w2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w2, r2)
	if w2.Code == 403 {
		t.Fatal("Origin local + same-origin deveria passar")
	}
	r3 := httptest.NewRequest("POST", "/nota", strings.NewReader("texto=oi"))
	r3.Host = "127.0.0.1:7878"
	r3.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r3.Header.Set("Origin", "http://evil.com")
	w3 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w3, r3)
	if w3.Code != 403 {
		t.Fatalf("Origin externo deveria dar 403, veio %d", w3.Code)
	}
}

func TestFrescorESync(t *testing.T) {
	s := servidorFluxo(t)
	if got := s.frescor(); got != "e-mail nunca sincronizado" {
		t.Fatalf("frescor = %q", got)
	}
	_, _ = s.db.Exec(`UPDATE fonte SET ultima_sync = '2026-11-12T00:00:00Z', ultimo_erro = 'x' WHERE id = 'imap'`)
	if got := s.frescor(); !strings.Contains(got, "e-mail há") {
		t.Fatalf("frescor = %q", got)
	}
	s.Agendar(func() error { return fmt.Errorf("caiu") })
	w := chama(t, s, "POST", "/sync", nil, false)
	if w.Code != 502 {
		t.Fatalf("sync com erro = %d", w.Code)
	}
}

func TestImapTestarSemSenha(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "POST", "/config/imap/testar", nil, false)
	if w.Code != 400 {
		t.Fatalf("sem senha = %d", w.Code)
	}
}

func TestAguardandoViaWeb(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"A"}}, false)
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	sid := fmt.Sprint(id)
	w := chama(t, s, "POST", "/item/"+sid+"/estado", url.Values{"estado": {"aguardando"}}, false)
	if w.Code != 400 {
		t.Fatalf("aguardar sem data = %d", w.Code)
	}
	w = chama(t, s, "POST", "/item/"+sid+"/estado", url.Values{"estado": {"aguardando"}, "aguardando_ate": {"2099-01-01"}, "aguardando_quem": {"Fulano"}}, false)
	if w.Code != 200 {
		t.Fatalf("aguardar = %d (%s)", w.Code, w.Body.String())
	}
	w = chama(t, s, "GET", "/triagem?aba=aguardando", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Fulano") {
		t.Fatalf("aba aguardando = %d", w.Code)
	}
	w = chama(t, s, "GET", "/triagem?aba=encalhados", nil, false)
	if w.Code != 200 {
		t.Fatalf("aba encalhados = %d", w.Code)
	}
	w = chama(t, s, "GET", "/triagem?aba=invalida", nil, false)
	if w.Code != 500 {
		t.Fatalf("aba inválida = %d", w.Code)
	}
}

func TestProjetoConcluirDescartar(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/projetos", url.Values{"nome": {"P"}}, false)
	var pid int64
	_ = s.db.QueryRow(`SELECT id FROM projeto`).Scan(&pid)
	spid := fmt.Sprint(pid)
	chama(t, s, "POST", "/projetos/"+spid+"/tarefas", url.Values{"titulo": {"T1"}}, false)
	w := chama(t, s, "POST", "/projetos/"+spid, url.Values{"estado": {"concluido"}}, false)
	if w.Code != 400 {
		t.Fatalf("concluir com abertas sem descartar = %d", w.Code)
	}
	w = chama(t, s, "POST", "/projetos/"+spid, url.Values{"estado": {"concluido"}, "descartar": {"1"}}, false)
	if w.Code != 200 {
		t.Fatalf("concluir descartando = %d (%s)", w.Code, w.Body.String())
	}
}

func TestFechamentoNaoFeito(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"N"}}, false)
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": {fmt.Sprint(id)}}, false)
	var esc, cat int64
	_ = s.db.QueryRow(`SELECT id FROM escolha LIMIT 1`).Scan(&esc)
	_ = s.db.QueryRow(`SELECT id FROM categoria_justificativa WHERE ativa = 1 LIMIT 1`).Scan(&cat)
	w := chama(t, s, "POST", fmt.Sprintf("/fechamento/%d", esc),
		url.Values{"resultado": {"nao_feito"}, "categoria_id": {fmt.Sprint(cat)}, "justificativa": {"x"}}, false)
	if w.Code != 200 {
		t.Fatalf("nao feito = %d (%s)", w.Code, w.Body.String())
	}
	w = chama(t, s, "POST", "/dia/fechar", nil, false)
	if w.Code != 204 {
		t.Fatalf("fechar = %d (%s)", w.Code, w.Body.String())
	}
	w = chama(t, s, "GET", "/", nil, false)
	if w.Code != 200 {
		t.Fatalf("hoje após fechar = %d", w.Code)
	}
}

func TestDiaAbrirLimites(t *testing.T) {
	s := servidorFluxo(t)
	for i := 0; i < 7; i++ {
		chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {fmt.Sprintf("L%d", i)}}, false)
	}
	rows, _ := s.db.Query(`SELECT id FROM item`)
	var todas []string
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		todas = append(todas, fmt.Sprint(id))
	}
	rows.Close()
	w := chama(t, s, "POST", "/dia/abrir", url.Values{"id": todas}, false)
	if w.Code != 400 {
		t.Fatalf("abrir com 7 = %d", w.Code)
	}
	w = chama(t, s, "POST", "/dia/abrir", url.Values{"id": {todas[0], todas[0]}}, false)
	if w.Code != 400 {
		t.Fatalf("abrir repetido = %d", w.Code)
	}
	r := httptest.NewRequest("POST", "/dia/abrir", strings.NewReader("%zz"))
	r.Host = "127.0.0.1:7878"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-CSRF-Token", s.csrf)
	w2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w2, r)
	if w2.Code != 400 {
		t.Fatalf("form malformado = %d", w2.Code)
	}
}
