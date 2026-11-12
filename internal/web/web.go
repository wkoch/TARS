package web

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	webfs "tars/web"
)

type Servidor struct {
	Mux   *http.ServeMux
	log   *slog.Logger
	csrf  string
	Porta int
	db    *sql.DB
	tpls  *template.Template
	sync  func() error
}

func (s *Servidor) Agendar(fn func() error) {
	s.sync = fn
}

func (s *Servidor) syncAgora(w http.ResponseWriter, r *http.Request) {
	if s.sync == nil {
		http.Error(w, "agendador desligado", http.StatusServiceUnavailable)
		return
	}
	if err := s.sync(); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>" + templateEscape(s.frescor()) + "</span>"))
}

func Novo(log *slog.Logger, porta int, db *sql.DB) (*Servidor, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	tpls, err := template.ParseFS(webfs.Templates, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s := &Servidor{
		Mux:   http.NewServeMux(),
		log:   log,
		csrf:  hex.EncodeToString(b[:]),
		Porta: porta,
		db:    db,
		tpls:  tpls,
	}
	s.rotas()
	return s, nil
}

func (s *Servidor) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.cabecalhos(w.Header())
		if !s.checarHost(r) {
			http.Error(w, "origem recusada", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet {
			if !s.checarCSRF(r) {
				http.Error(w, "falha de verificação", http.StatusForbidden)
				return
			}
		}
		s.Mux.ServeHTTP(w, r)
	})
}

func (s *Servidor) cabecalhos(h http.Header) {
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
}

func (s *Servidor) checarHost(r *http.Request) bool {
	h := r.Host
	porta := itoa(s.Porta)
	return h == "127.0.0.1:"+porta || h == "localhost:"+porta
}

func (s *Servidor) checarCSRF(r *http.Request) bool {
	if r.Header.Get("X-CSRF-Token") == s.csrf && s.csrf != "" {
		return true
	}
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" && origemLocal(r, s.Porta) {
		return true
	}
	return false
}

func origemLocal(r *http.Request, porta int) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	p := itoa(porta)
	return o == "http://127.0.0.1:"+p || o == "http://localhost:"+p
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func (s *Servidor) servirEstatico(w http.ResponseWriter, r *http.Request) {
	nome := strings.TrimPrefix(r.URL.Path, "/static/")
	if nome == "" || strings.Contains(nome, "..") || strings.ContainsRune(nome, '/') {
		http.NotFound(w, r)
		return
	}
	b, err := webfs.Static.ReadFile("static/" + nome)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch {
	case strings.HasSuffix(nome, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(nome, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	}
	w.Write(b)
}

type base struct {
	CSRF         string
	Titulo       string
	FrescorTexto string
}

func (s *Servidor) render(w http.ResponseWriter, pagina string, base base, extra map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	d := map[string]any{
		"CSRF":         s.csrf,
		"Titulo":       base.Titulo,
		"FrescorTexto": s.frescor(),
	}
	for k, v := range extra {
		d[k] = v
	}
	if err := s.tpls.ExecuteTemplate(w, pagina, d); err != nil {
		s.log.Error("renderizar", "pagina", pagina, "erro", err)
		http.Error(w, "erro interno", http.StatusInternalServerError)
	}
}

func (s *Servidor) erro(w http.ResponseWriter, err error) {
	s.log.Error("handler", "erro", err)
	http.Error(w, "erro interno", http.StatusInternalServerError)
}

func (s *Servidor) frescor() string {
	var ultima, erroEm sql.NullString
	_ = s.db.QueryRow(`SELECT ultima_sync, ultimo_erro FROM fonte WHERE id = 'imap'`).Scan(&ultima, &erroEm)
	if !ultima.Valid || ultima.String == "" {
		return "e-mail nunca sincronizado"
	}
	t, err := time.Parse(time.RFC3339, ultima.String)
	if err != nil {
		return "e-mail nunca sincronizado"
	}
	min := int(time.Since(t).Minutes())
	if min < 1 {
		return "e-mail há menos de 1 min"
	}
	return "e-mail há " + itoa(min) + " min"
}
