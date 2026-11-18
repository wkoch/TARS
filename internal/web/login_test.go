package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

func servidorLogin(t *testing.T) *Servidor {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := dados.Abrir(t.TempDir() + "/login.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := Novo(log, 7878, db)
	if err != nil {
		t.Fatal(err)
	}
	s.acesso.UsarIteracoes(1000)
	return s
}

// pede faz uma requisição já com o cookie de sessão, se houver.
func pede(s *Servidor, metodo, alvo string, forma url.Values, cookie *http.Cookie, hx bool) *httptest.ResponseRecorder {
	var corpo io.Reader
	if forma != nil {
		corpo = strings.NewReader(forma.Encode())
	}
	r := httptest.NewRequest(metodo, alvo, corpo)
	r.Host = "127.0.0.1:7878"
	r.Header.Set("X-CSRF-Token", s.csrf)
	if forma != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if hx {
		r.Header.Set("HX-Request", "true")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func cookieDe(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieSessao && c.Value != "" {
			return c
		}
	}
	return nil
}

func TestLoginIndisponivelNaoOfereceCadastro(t *testing.T) {
	s := servidorLogin(t)
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, metodo := range []string{"GET", "POST"} {
		w := pede(s, metodo, "/entrar", url.Values{"senha": {"senha fictícia"}, "confirmacao": {"senha fictícia"}}, nil, false)
		if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "<form") || cookieDe(w) != nil {
			t.Fatalf("%s apresentou cadastro ou sessão durante a indisponibilidade: HTTP %d", metodo, w.Code)
		}
	}
}

func TestRespostasPublicasUsamSomenteConteudoPublico(t *testing.T) {
	s := servidorLogin(t)
	for _, c := range []struct {
		metodo, caminho string
		status          int
	}{
		{"GET", "/sair", http.StatusMethodNotAllowed},
		{"HEAD", "/entrar", http.StatusOK},
		{"HEAD", "/static/tars.js", http.StatusOK},
		{"HEAD", "/", http.StatusSeeOther},
	} {
		r := httptest.NewRequest(c.metodo, c.caminho, nil)
		r.Host = "127.0.0.1:7878"
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != c.status || strings.Contains(w.Body.String(), `<aside class="lateral"`) {
			t.Errorf("%s %s: HTTP %d, esperava %d e resposta pública", c.metodo, c.caminho, w.Code, c.status)
		}
	}
}

func TestTrocaDeSenhaRespeitaBloqueioEExpiracao(t *testing.T) {
	s := servidorLogin(t)
	agora := time.Now()
	s.acesso.UsarRelogio(func() time.Time { return agora })
	if err := s.acesso.Definir("senha fictícia atual"); err != nil {
		t.Fatal(err)
	}
	c := cookieDe(pede(s, "POST", "/entrar", url.Values{"senha": {"senha fictícia atual"}}, nil, false))
	for range 5 {
		s.acesso.RegistrarFalha()
	}
	forma := url.Values{"atual": {"senha fictícia atual"}, "nova": {"senha fictícia nova"}, "confirmacao": {"senha fictícia nova"}}
	w := pede(s, "POST", "/config/senha", forma, c, true)
	if !strings.Contains(w.Body.String(), "Muitas tentativas") || cookieDe(w) != nil || !s.acesso.Verificar("senha fictícia atual") {
		t.Fatal("o bloqueio não preservou a senha")
	}
	agora = agora.Add(16 * time.Minute)
	w = pede(s, "POST", "/config/senha", forma, c, true)
	if cookieDe(w) == nil || !s.acesso.Verificar("senha fictícia nova") {
		t.Fatal("a troca não voltou a funcionar após o bloqueio")
	}
}

func TestLoginPrimeiroAcessoCriaSenha(t *testing.T) {
	s := servidorLogin(t)
	w := pede(s, "GET", "/", nil, nil, false)
	if w.Code != 303 || w.Header().Get("Location") != "/entrar" {
		t.Fatalf("sem login devia ir para /entrar: %d %q", w.Code, w.Header().Get("Location"))
	}
	w = pede(s, "GET", "/entrar", nil, nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Crie sua senha") {
		t.Fatalf("primeiro acesso devia pedir para criar a senha: %d", w.Code)
	}
	w = pede(s, "POST", "/entrar", url.Values{"senha": {"uma senha boa"}, "confirmacao": {"diferente"}}, nil, false)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "não são iguais") {
		t.Fatalf("confirmação diferente: %d", w.Code)
	}
	w = pede(s, "POST", "/entrar", url.Values{"senha": {"curta"}, "confirmacao": {"curta"}}, nil, false)
	if w.Code != 400 {
		t.Fatalf("senha curta: %d", w.Code)
	}
	w = pede(s, "POST", "/entrar", url.Values{"senha": {"uma senha boa"}, "confirmacao": {"uma senha boa"}}, nil, false)
	c := cookieDe(w)
	if w.Code != 303 || c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("criar senha: %d, cookie %+v", w.Code, c)
	}
	w = pede(s, "GET", "/", nil, c, false)
	if w.Code != 200 {
		t.Fatalf("com sessão a tela Hoje devia abrir: %d", w.Code)
	}
}

func TestLoginProtegeTodasAsTelas(t *testing.T) {
	s := servidorLogin(t)
	_ = s.acesso.Definir("uma senha boa")
	telas := []string{"/", "/triagem", "/faxina", "/projetos", "/config", "/frescor", "/fechamento", "/trabalho", "/item/1", "/busca?q=a", "/nao-existe"}
	for _, alvo := range telas {
		w := pede(s, "GET", alvo, nil, nil, false)
		if w.Code != 303 || w.Header().Get("Location") != "/entrar" {
			t.Errorf("GET %s sem sessão = %d, queria redirecionar para /entrar", alvo, w.Code)
		}
	}
	w := pede(s, "POST", "/dia/abrir", url.Values{}, nil, false)
	if w.Code != 401 {
		t.Errorf("POST sem sessão = %d, queria 401", w.Code)
	}
	w = pede(s, "POST", "/dia/abrir", url.Values{}, nil, true)
	if w.Code != 401 || w.Header().Get("HX-Redirect") != "/entrar" {
		t.Errorf("htmx sem sessão = %d %q", w.Code, w.Header().Get("HX-Redirect"))
	}
	if w := pede(s, "GET", "/static/tars.css", nil, nil, false); w.Code != 200 {
		t.Errorf("o CSS precisa abrir na tela de entrar: %d", w.Code)
	}
}

func TestLoginSenhaErradaEBloqueio(t *testing.T) {
	s := servidorLogin(t)
	_ = s.acesso.Definir("uma senha boa")
	for i := 0; i < 5; i++ {
		w := pede(s, "POST", "/entrar", url.Values{"senha": {"errada errada"}}, nil, false)
		if w.Code != 401 || cookieDe(w) != nil {
			t.Fatalf("tentativa %d: %d", i, w.Code)
		}
	}
	w := pede(s, "POST", "/entrar", url.Values{"senha": {"uma senha boa"}}, nil, false)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("depois de 5 erros até a senha certa fica barrada: %d", w.Code)
	}
}

func TestLoginSairETrocarSenha(t *testing.T) {
	s := servidorLogin(t)
	_ = s.acesso.Definir("uma senha boa")
	w := pede(s, "POST", "/entrar", url.Values{"senha": {"uma senha boa"}}, nil, false)
	c := cookieDe(w)
	if c == nil {
		t.Fatal("login com a senha certa devia dar cookie")
	}
	w = pede(s, "POST", "/config/senha", url.Values{"atual": {"errada"}, "nova": {"nova senha boa"}, "confirmacao": {"nova senha boa"}}, c, true)
	if !strings.Contains(w.Body.String(), "não confere") {
		t.Fatalf("senha atual errada: %s", w.Body.String())
	}
	w = pede(s, "POST", "/config/senha", url.Values{"atual": {"uma senha boa"}, "nova": {"nova senha boa"}, "confirmacao": {"nova senha boa"}}, c, true)
	novo := cookieDe(w)
	if !strings.Contains(w.Body.String(), "Senha trocada") || novo == nil {
		t.Fatalf("trocar senha: %s", w.Body.String())
	}
	if w := pede(s, "GET", "/", nil, c, false); w.Code != 303 {
		t.Fatalf("a sessão antiga devia sair ao trocar a senha: %d", w.Code)
	}
	if w := pede(s, "GET", "/", nil, novo, false); w.Code != 200 {
		t.Fatalf("a sessão nova devia valer: %d", w.Code)
	}
	w = pede(s, "POST", "/sair", nil, novo, false)
	if w.Code != 303 {
		t.Fatalf("sair: %d", w.Code)
	}
}

func TestConfigNaoMostraHashDaSenha(t *testing.T) {
	s := servidorFluxo(t)
	_ = s.acesso.Definir("uma senha boa")
	var hash string
	_ = s.db.QueryRow(`SELECT valor FROM config WHERE chave = 'acesso.hash'`).Scan(&hash)
	for _, aba := range []string{"geral", "acesso", "dia", "email", "score", "fontes", "atualizacao"} {
		w := chama(t, s, "GET", "/config?aba="+aba, nil, false)
		if w.Code != 200 || strings.Contains(w.Body.String(), hash) {
			t.Fatalf("aba %s: %d, vazou o hash? %v", aba, w.Code, strings.Contains(w.Body.String(), hash))
		}
	}
}

// Navegadores sem Sec-Fetch-Site (ou painéis embutidos) ainda precisam conseguir
// enviar os formulários comuns: vale o campo escondido "csrf".
func TestFormularioComumUsaCampoCsrf(t *testing.T) {
	s := servidorFluxo(t)
	enviar := func(csrf string) int {
		forma := url.Values{"nome": {"Projeto via formulário"}, "csrf": {csrf}}
		r := httptest.NewRequest("POST", "/projetos", strings.NewReader(forma.Encode()))
		r.Host = "127.0.0.1:7878"
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w.Code
	}
	if c := enviar(s.csrf); c != 303 {
		t.Fatalf("com o campo csrf certo = %d", c)
	}
	if c := enviar("errado"); c != 403 {
		t.Fatalf("com o campo csrf errado = %d", c)
	}
	// Toda tela com formulário comum precisa carregar o campo, senão ele quebra em silêncio.
	corpo := chama(t, s, "GET", "/projetos", nil, false).Body.String()
	if !strings.Contains(corpo, `name="csrf" value="`+s.csrf+`"`) {
		t.Fatalf("o formulário de projetos não leva o csrf")
	}
	if !strings.Contains(corpo, `action="/sair"`) {
		t.Fatalf("faltou o botão de sair")
	}
}
