// Package painel serve o painel de desempenho da chefe: uma página só de
// leitura, aberta na rede interna sem senha.
//
// Regras deste pacote (o teste em internal/invariantes_test.go confere):
//   - nunca grava no banco: só SELECT, sobre uma conexão aberta com mode=ro;
//   - só rotas GET;
//   - nunca lê e-mail, solicitante, resumo, extra nem o texto das justificativas.
package painel

import (
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"tars/internal/rotulo"
	"tars/internal/sqliteuri"
	webfs "tars/web"
)

// Estado resume o que o painel está fazendo, para a tela de Configuração.
type Estado struct {
	Ligado     bool   // painel.ativo = true
	Escutando  bool   // o servidor está de pé
	Endereco   string // endereço:porta em que escuta
	Porta      int
	Erro       string // por que não subiu (porta ocupada, por exemplo)
	TextoCurto string
}

// Painel é o servidor do painel da chefe.
type Painel struct {
	db    *sql.DB
	log   *slog.Logger
	tpls  *template.Template
	mu    sync.Mutex
	srv   *http.Server
	est   Estado
	agora func() time.Time
}

// Abrir abre o banco do TARS em modo somente leitura.
func Abrir(caminho string) (*sql.DB, error) {
	uri, err := sqliteuri.Arquivo(caminho)
	if err != nil {
		return nil, err
	}
	dsn := uri + "?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco do painel: %w", err)
	}
	db.SetMaxOpenConns(4)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("abrir banco do painel: %w", err)
	}
	return db, nil
}

// Novo cria o painel sobre uma conexão somente leitura já aberta.
func Novo(db *sql.DB, log *slog.Logger) (*Painel, error) {
	tpls, err := template.New("painel").Funcs(template.FuncMap{
		"cor":    func(c string) string { return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(c)), "#") },
		"rotulo": rotulo.De,
		// dataBR mostra AAAA-MM-DD como DD/MM, o formato do resto do TARS.
		"dataBR": func(s string) string {
			if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
				return s[8:10] + "/" + s[5:7]
			}
			return s
		},
		"pl": rotulo.Plural,
	}).ParseFS(webfs.TemplatesPainel, "templates/painel/*.html")
	if err != nil {
		return nil, err
	}
	return &Painel{db: db, log: log, tpls: tpls, agora: time.Now}, nil
}

// Estado devolve o estado atual do servidor do painel.
func (p *Painel) Estado() Estado {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.est
}

func (p *Painel) config() map[string]string {
	c := map[string]string{}
	rows, err := p.db.Query(`SELECT chave, valor FROM config WHERE chave LIKE 'painel.%' OR chave = 'usuario.nome'`)
	if err != nil {
		return c
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			c[k] = v
		}
	}
	return c
}

// Aplicar lê a configuração e liga, desliga ou reinicia o servidor do painel.
// Porta ocupada não derruba o TARS: o erro fica no Estado.
func (p *Painel) Aplicar() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pararLocal()
	cfg := p.config()
	p.est = Estado{Ligado: cfg["painel.ativo"] == "true"}
	if !p.est.Ligado {
		p.est.TextoCurto = "desligado"
		return
	}
	endereco := strings.TrimSpace(cfg["painel.endereco"])
	if endereco == "" {
		endereco = "0.0.0.0"
	}
	porta, err := strconv.Atoi(strings.TrimSpace(cfg["painel.porta"]))
	if err != nil || porta < 1024 || porta > 65535 {
		porta = 7879
	}
	p.est.Porta = porta
	p.est.Endereco = net.JoinHostPort(endereco, strconv.Itoa(porta))
	ln, err := net.Listen("tcp", p.est.Endereco)
	if err != nil {
		p.est.Erro = "não foi possível abrir " + p.est.Endereco + ": " + err.Error()
		p.est.TextoCurto = "com erro"
		p.log.Error("painel", "erro", p.est.Erro)
		return
	}
	p.srv = &http.Server{
		Handler:           p.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	p.est.Escutando = true
	p.est.TextoCurto = "no ar em " + p.est.Endereco
	srv := p.srv
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			p.log.Error("painel", "erro", err)
		}
	}()
	p.log.Info("painel no ar", "endereco", p.est.Endereco)
}

func (p *Painel) pararLocal() {
	if p.srv == nil {
		return
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelar()
	_ = p.srv.Shutdown(ctx)
	p.srv = nil
}

// Parar encerra o servidor do painel.
func (p *Painel) Parar() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pararLocal()
	p.est.Escutando = false
}

// URL monta o endereço para passar à chefe, usando o nome deste PC.
func (p *Painel) URL() string {
	e := p.Estado()
	if !e.Escutando {
		return ""
	}
	nome, err := os.Hostname()
	if err != nil || nome == "" {
		nome = "este-pc"
	}
	return "http://" + nome + ":" + strconv.Itoa(e.Porta)
}

// Handler é o roteador do painel: só GET, só leitura.
func (p *Painel) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", p.visaoGeral)
	mux.HandleFunc("GET /projetos", p.projetos)
	mux.HandleFunc("GET /projetos/{id}", p.projeto)
	mux.HandleFunc("GET /pendencias", p.pendencias)
	mux.HandleFunc("GET /foco", p.focoPagina)
	mux.HandleFunc("GET /static/{arquivo}", p.estatico)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'none'; frame-ancestors 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-cache")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "o painel é só de leitura", http.StatusMethodNotAllowed)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

var estaticos = map[string]string{
	"tars.css":          "text/css; charset=utf-8",
	"atkinson-next.ttf": "font/ttf",
	"atkinson-mono.ttf": "font/ttf",
}

func (p *Painel) estatico(w http.ResponseWriter, r *http.Request) {
	nome := r.PathValue("arquivo")
	tipo, ok := estaticos[nome]
	if !ok {
		p.naoEncontrado(w)
		return
	}
	b, err := webfs.Static.ReadFile("static/" + nome)
	if err != nil {
		p.naoEncontrado(w)
		return
	}
	w.Header().Set("Content-Type", tipo)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(b)
}

func (p *Painel) naoEncontrado(w http.ResponseWriter) {
	d := p.base("Página não encontrada")
	d["Mensagem"] = "Essa página não existe no painel."
	p.render(w, http.StatusNotFound, "painel-erro.html", d)
}

func (p *Painel) render(w http.ResponseWriter, status int, nome string, d map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := p.tpls.ExecuteTemplate(w, nome, d); err != nil {
		p.log.Error("painel: renderizar", "pagina", nome, "erro", err)
	}
}
