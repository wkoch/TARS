package web

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"tars/internal/itens"
	"testing"
	"time"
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
	if got := s.frescor(); !strings.Contains(got, "e-mail") || !strings.Contains(got, "sem captura") {
		t.Fatalf("frescor vazio = %q", got)
	}
	_, _ = s.db.Exec(`UPDATE fonte SET ultima_sync = ? WHERE id = 'imap'`, time.Now().UTC().Format(time.RFC3339))
	if got := s.frescor(); !strings.Contains(got, "e-mail há") {
		t.Fatalf("frescor = %q", got)
	}
	_, _ = s.db.Exec(`INSERT INTO captura(fonte, lista, escopo, linhas, completa, recebida_em) VALUES ('eprotocolo','minhas_pendencias','x',4,1,?)`, time.Now().UTC().Format(time.RFC3339))
	if got := s.frescor(); !strings.Contains(got, "eProtocolo há") {
		t.Fatalf("frescor com captura = %q", got)
	}
	if det := s.detalheFrescor(); !strings.Contains(det, "minhas_pendencias") {
		t.Fatalf("detalhe = %q", det)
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
	if w.Code != 303 {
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
	if w.Code != 400 {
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
	if w.Code != 303 {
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
	if w.Code != 303 {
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

func TestConfigGeralEFeriados(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "POST", "/config/geral", url.Values{"nome": {"Usuario Teste"}}, false)
	if w.Code != 200 {
		t.Fatalf("geral = %d", w.Code)
	}
	var nome string
	if err := s.db.QueryRow(`SELECT valor FROM config WHERE chave = 'usuario.nome'`).Scan(&nome); err != nil || nome != "Usuario Teste" {
		t.Fatalf("usuario.nome = %q", nome)
	}
	w = chama(t, s, "POST", "/config/feriados", url.Values{"acao": {"adicionar"}, "data": {"2026-05-02"}, "nome": {"Teste"}}, false)
	if w.Code != 200 {
		t.Fatalf("feriado add = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/feriados", url.Values{"acao": {"adicionar"}, "data": {"x"}, "nome": {""}}, false)
	if w.Code != 400 {
		t.Fatalf("feriado invalido = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/feriados", url.Values{"acao": {"remover"}, "data": {"2026-05-02"}}, false)
	if w.Code != 200 {
		t.Fatalf("feriado del = %d", w.Code)
	}
	w = chama(t, s, "GET", "/config?aba=dia", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Feriados") || !strings.Contains(w.Body.String(), "Geral") {
		t.Fatalf("config sem abas/feriados: %d", w.Code)
	}
}

func TestRotulosExtraTextoLinkSaiu(t *testing.T) {
	if got := textoExtra("x"); got != "x" {
		t.Errorf("string = %q", got)
	}
	if got := textoExtra([]any{"a", "", "b", 1}); got != "a, b" {
		t.Errorf("lista = %q", got)
	}
	if got := textoExtra(float64(7)); got != "7" {
		t.Errorf("numero = %q", got)
	}
	if textoExtra(true) != "sim" || textoExtra(false) != "não" {
		t.Error("bool")
	}
	if textoExtra(nil) != "" || textoExtra(map[string]any{}) != "" {
		t.Error("tipos estranhos deviam dar vazio")
	}
	rels := rotulosExtra(`{"iid":"984","prioridade":"alta","sistemas":["APPAWeb","X"],"prazo_manual":true,"campo_novo":"v"}`)
	tem := map[string]bool{}
	for _, r := range rels {
		tem[r.Rotulo] = true
	}
	for _, want := range []string{"iid", "prioridade", "sistemas", "campo_novo"} {
		if !tem[want] {
			t.Errorf("rótulo %q ausente em %v", want, rels)
		}
	}
	if len(rotulosExtra("")) != 0 || len(rotulosExtra("não é json")) != 0 {
		t.Error("extra vazio/inválido devia dar nil")
	}
	proto := linkSistema(&itens.Item{Tipo: "protocolo", Referencia: "99.001.234-5"})
	if !strings.Contains(proto, "numeroProtocolo=990012345") {
		t.Errorf("link protocolo = %q", proto)
	}
	if linkSistema(&itens.Item{Tipo: "protocolo"}) != "" {
		t.Error("protocolo sem número devia dar vazio")
	}
	ch := linkSistema(&itens.Item{Tipo: "chamado", Extra: `{"iid":"984"}`})
	if !strings.Contains(ch, "iid=984") || !strings.Contains(ch, "activity_id=984") {
		t.Errorf("link chamado = %q", ch)
	}
	if linkSistema(&itens.Item{Tipo: "chamado", Extra: `{}`}) != "" {
		t.Error("chamado sem iid devia dar vazio")
	}
	if linkSistema(&itens.Item{Tipo: "nota"}) != "" {
		t.Error("nota não tem link")
	}
	if saiuEm("") != "" {
		t.Error("vazio devia dar vazio")
	}
	if got := saiuEm("2026-11-12T10:00:00Z"); got != "12/11" {
		t.Errorf("saiuEm = %q", got)
	}
}
