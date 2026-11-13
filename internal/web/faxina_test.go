package web

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func postForm(t *testing.T, s *Servidor, caminho, corpo string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("POST", caminho, strings.NewReader(corpo))
	r.Host = "127.0.0.1:7878"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-CSRF-Token", s.csrf)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

// POST /faxina/foco sem lote: 400; lote inexistente: 400, sem tarefa nova.
func TestFaxinaFocoErros(t *testing.T) {
	s := servidorCaptura(t, "tok")
	if w := postForm(t, s, "/faxina/foco", "lote="); w.Code != 400 {
		t.Errorf("sem lote = %d, queria 400", w.Code)
	}
	if w := postForm(t, s, "/faxina/foco", "lote=arquivar:LUGAR_NENHUM"); w.Code != 400 {
		t.Errorf("lote inexistente = %d, queria 400", w.Code)
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE tipo = 'tarefa'`).Scan(&n)
	if n != 0 {
		t.Errorf("lote inexistente criou %d tarefa(s)", n)
	}
}

// POST /faxina/descartar: descarta os antigos e responde a contagem.
func TestFaxinaDescartar(t *testing.T) {
	s := servidorCaptura(t, "tok")
	if _, err := s.db.Exec(`UPDATE config SET valor = '0' WHERE chave = 'faxina.email_dias'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em) VALUES
		('email','imap','email:velho','Velho','novo','2026-01-01','2026-01-01','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	w := postForm(t, s, "/faxina/descartar", "")
	if w.Code != 200 {
		t.Fatalf("descartar = %d (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "1 e-mails descartados") {
		t.Errorf("resposta = %q", w.Body.String())
	}
	var estado string
	_ = s.db.QueryRow(`SELECT estado FROM item WHERE chave_fonte = 'email:velho'`).Scan(&estado)
	if estado != "descartado" {
		t.Errorf("estado = %q", estado)
	}
}

// GET /faxina vazio: sem lotes, sem erro.
func TestFaxinaVazia(t *testing.T) {
	s := servidorCaptura(t, "tok")
	r := httptest.NewRequest("GET", "/faxina", nil)
	r.Host = "127.0.0.1:7878"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("faxina vazia = %d", w.Code)
	}
}

// POST /config/extensao salva nome + chaves; token gera e guarda no cofre.
func TestConfigExtensaoEToken(t *testing.T) {
	s := servidorCaptura(t, "tok")
	w := postForm(t, s, "/config/extensao", "nome=Usu%C3%A1rio+Teste&frescor_verde_h=4&frescor_ambar_h=24&workflow_detalhe_ativo=true&faxina_chamado_dias=30&faxina_email_dias=30&sla_urgencia=2&sla_alta=5&sla_media=15&sla_baixa=30&sla_emergencia=0")
	if w.Code != 200 {
		t.Fatalf("extensão = %d (%s)", w.Code, w.Body.String())
	}
	var nome string
	_ = s.db.QueryRow(`SELECT valor FROM config WHERE chave = 'usuario.nome'`).Scan(&nome)
	if nome != "Usuário Teste" {
		t.Errorf("nome = %q", nome)
	}
	wt := postForm(t, s, "/config/extensao/token", "")
	if wt.Code != 200 {
		t.Fatalf("token = %d (%s)", wt.Code, wt.Body.String())
	}
	if !strings.Contains(wt.Body.String(), "token-novo") {
		t.Errorf("token não foi exibido: %q", wt.Body.String())
	}
	if got := s.tokenEstado(); got != "guardado no cofre" {
		t.Errorf("estado = %q", got)
	}
	if got := s.ultimasCapturas(); len(got) != 0 {
		t.Errorf("capturas = %d, queria 0", len(got))
	}
}

// Frescor: sem captura mostra "sem captura"; idadeTexto cobre as faixas.
func TestIdadeTextoEFrescorVazio(t *testing.T) {
	s := servidorCaptura(t, "tok")
	if f := s.frescor(); !strings.Contains(f, "sem captura") {
		t.Errorf("frescor vazio = %q", f)
	}
	if tem, _ := temCaptura(s.db); tem {
		t.Error("banco novo devia não ter captura")
	}
	s2 := servidorCaptura(t, "tok")
	if _, err := s2.db.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, linhas, completa, divergente, recebida_em) VALUES ('imap','x','',1,1,0,1,0,'2026-11-12T10:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if tem, _ := temCaptura(s2.db); !tem {
		t.Error("devia ter captura")
	}
	for in, want := range map[string]string{
		"menos": "menos de 1 min", "min": "min", "h": " h", "dias": "dias",
	} {
		_ = in
		_ = want
	}
	casos := []struct {
		horas float64
		cont  string
	}{
		{0.0001, "menos de 1 min"},
		{0.5, "30 min"},
		{5, "5 h"},
		{72, "3 dias"},
	}
	for _, c := range casos {
		if got := idadeTexto(c.horas); !strings.Contains(got, c.cont) {
			t.Errorf("idadeTexto(%v) = %q, queria conter %q", c.horas, got, c.cont)
		}
	}
}

// GET /frescor mostra a página de frescor com cada captura.
// ultimasCapturas reflete divergência e erro.
func TestFrescorDetalheEUltimas(t *testing.T) {
	s := servidorCaptura(t, "tok")
	r := httptest.NewRequest("GET", "/frescor", nil)
	r.Host = "127.0.0.1:7878"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("frescor vazio = %d", w.Code)
	}
	if corpo := w.Body.String(); !strings.Contains(corpo, "Frescor") {
		t.Errorf("página de frescor sem título: %q", corpo)
	}
	if _, err := s.db.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, total, linhas, completa, divergente, erro, recebida_em) VALUES ('eprotocolo','minhas_pendencias','',1,1,4,2,1,1,'sessão expirou','2026-11-12T10:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	w2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w2, r)
	if w2.Code != 200 || !strings.Contains(w2.Body.String(), "divergente") {
		t.Errorf("detalhe = %d %q", w2.Code, w2.Body.String())
	}
	caps := s.ultimasCapturas()
	if len(caps) != 1 || !caps[0].Divergente || caps[0].Erro == "" || caps[0].Quando == "" {
		t.Errorf("ultimas = %+v", caps)
	}
	if f := s.frescor(); !strings.Contains(f, "vermelho") {
		t.Errorf("frescor com erro devia ser vermelho: %q", f)
	}
}
