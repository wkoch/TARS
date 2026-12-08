package app

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"tars/extensao"
	"tars/internal/openrouter"
	"tars/internal/paineltrabalho"
	"tars/internal/sqliteuri"
)

const sessaoCookie = "tars_equipe"

const esquemaEquipe = `
CREATE TABLE contas (
	id TEXT PRIMARY KEY,
	usuario TEXT UNIQUE NOT NULL,
	nome TEXT NOT NULL,
	email TEXT UNIQUE NOT NULL,
	perfil TEXT NOT NULL CHECK(perfil IN ('admin','chefia','usuario')),
	sal BLOB,
	senha BLOB,
	convite BLOB UNIQUE,
	expira INTEGER,
	extensao BLOB UNIQUE,
	removida INTEGER
);
CREATE UNIQUE INDEX conta_chefia_unica ON contas(perfil) WHERE perfil='chefia' AND removida IS NULL;
CREATE TABLE sessoes (
	token BLOB PRIMARY KEY,
	conta TEXT NOT NULL REFERENCES contas(id),
	expira INTEGER NOT NULL
);
CREATE INDEX sessoes_conta ON sessoes(conta);
`

type Conta struct {
	ID       string `json:"-"`
	Usuario  string `json:"usuario"`
	Nome     string `json:"nome"`
	Email    string `json:"email,omitempty"`
	Perfil   string `json:"perfil"`
	Pendente bool   `json:"pendente,omitempty"`
}

type painelConta struct {
	app       *App
	handler   http.Handler
	cancelar  context.CancelFunc
	concluido chan struct{}
}

type provedorIA interface {
	Validar(context.Context, string) error
	Responder(context.Context, string, []openrouter.Mensagem) (openrouter.Resultado, error)
	CustoGeracao(context.Context, string, string) (*int64, error)
}

type Equipe struct {
	db                                  *sql.DB
	base, porta, pastaExtensao, cofreIA string
	openrouter                          provedorIA
	origem                              *url.URL
	assets                              fs.FS
	ctx                                 context.Context
	mu                                  sync.Mutex
	paineis                             map[string]painelConta
	encerrada                           bool
	drafts                              map[string]rascunhoEquipe
	autenticar                          chan struct{}
	janela                              time.Time
	tentativas                          int
}

func AbrirEquipe(ctx context.Context, base, porta, origem, pastaExtensao string, assets fs.FS) (*Equipe, error) {
	if origem == "" {
		origem = "http://127.0.0.1:" + porta
	}
	endereco, err := url.Parse(origem)
	if err != nil || endereco.Hostname() == "" || endereco.User != nil || endereco.Path != "" || endereco.RawQuery != "" || endereco.Fragment != "" ||
		(endereco.Scheme != "https" && (endereco.Scheme != "http" || endereco.Host != "127.0.0.1:"+porta)) {
		return nil, errors.New("informe a origem HTTPS da equipe, sem caminho ou barra final")
	}
	if err := os.MkdirAll(filepath.Join(base, "contas"), 0700); err != nil {
		return nil, err
	}
	uri, err := sqliteuri.Arquivo(filepath.Join(base, "equipe.db"))
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", uri+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrarEquipe(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Equipe{db: db, base: base, porta: porta, origem: endereco, assets: assets, ctx: ctx,
		openrouter: openrouter.Novo(), cofreIA: fmt.Sprintf("openrouter/%x", digest(uri)), pastaExtensao: pastaExtensao, paineis: make(map[string]painelConta), drafts: make(map[string]rascunhoEquipe), autenticar: make(chan struct{}, 2)}, nil
}

func migrarEquipe(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var v int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v < 0 || v > 2 {
		return fmt.Errorf("schema da equipe incompatível: %d", v)
	}
	if v == 0 {
		if _, err = tx.Exec(esquemaEquipe); err != nil {
			return err
		}
	}
	if v <= 1 {
		if _, err = tx.Exec(migracaoIA + "PRAGMA user_version=2;"); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (e *Equipe) Close() error {
	e.mu.Lock()
	e.encerrada = true
	paineis := e.paineis
	e.paineis = nil
	e.mu.Unlock()
	for _, p := range paineis {
		p.cancelar()
	}
	for _, p := range paineis {
		<-p.concluido
		_ = p.app.Dados.Close()
	}
	return e.db.Close()
}

func (e *Equipe) painel(c Conta) (painelConta, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.encerrada {
		return painelConta{}, errors.New("TARS encerrando")
	}
	var ativa int
	if err := e.db.QueryRowContext(e.ctx, "SELECT 1 FROM contas WHERE id=? AND removida IS NULL AND senha IS NOT NULL", c.ID).Scan(&ativa); err != nil {
		return painelConta{}, err
	}
	if p, ok := e.paineis[c.ID]; ok {
		return p, nil
	}
	base, cofreConta := filepath.Join(e.base, "contas", c.ID), c.ID
	if c.ID == "local" {
		base, cofreConta = e.base, ""
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return painelConta{}, err
	}
	d, err := paineltrabalho.Abrir(filepath.Join(base, "trabalho.db"))
	if err != nil {
		return painelConta{}, err
	}
	a := &App{Dados: d, Base: base, Assets: e.assets, Porta: e.porta, Origem: e.origem.String(), Conta: cofreConta,
		Nome: c.Nome, Email: c.Email,
		resolverDelegado: func(ctx context.Context, u string) (paineltrabalho.Destinatario, error) {
			return e.resolverDelegacao(ctx, c, u)
		},
		listarDelegados: func(ctx context.Context) ([]participante, error) { return e.destinatarios(ctx, c) },
		organizacaoAtiva: func(ctx context.Context) bool {
			var ativa bool
			return e.db.QueryRowContext(ctx, "SELECT zdr_confirmado FROM ia_config WHERE id=1").Scan(&ativa) == nil && ativa
		},
		inferir: func(ctx context.Context, msg []openrouter.Mensagem) (string, string, string) {
			return e.inferirIA(ctx, c, msg)
		},
		PastaExtensao: e.pastaExtensao, RegistrarExtensao: func(ctx context.Context, tok string) error {
			sum := digest(tok)
			_, err := e.db.ExecContext(ctx, "UPDATE contas SET extensao=? WHERE id=? AND removida IS NULL", sum, c.ID)
			return err
		}}
	ctx, cancel := context.WithCancel(e.ctx)
	p := painelConta{app: a, handler: a.Handler(), cancelar: cancel, concluido: make(chan struct{})}
	e.paineis[c.ID] = p
	go func() { defer close(p.concluido); a.AtualizarPeriodicamente(ctx) }()
	return p, nil
}

func digest(valor string) []byte { hash := sha256.Sum256([]byte(valor)); return hash[:] }

func senhaComSal(senha string, sal []byte) []byte {
	k, _ := pbkdf2.Key(sha256.New, senha, sal, 600_000, 32)
	return k
}

var usuarioValido = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)

func emailNormal(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	email, err := mail.ParseAddress(s)
	return s, err == nil && s == email.Address && len(s) <= 254 && !strings.ContainsAny(s, "\r\n")
}

func (e *Equipe) convite(ctx context.Context, c Conta) (string, error) {
	c.Usuario = strings.ToLower(strings.TrimSpace(c.Usuario))
	c.Nome = strings.TrimSpace(c.Nome)
	var valido bool
	c.Email, valido = emailNormal(c.Email)
	if !valido || !usuarioValido.MatchString(c.Usuario) || c.Nome == "" || len([]rune(c.Nome)) > 100 {
		return "", paineltrabalho.Regra("Informe nome, e-mail e um @usuário com 2 a 32 letras minúsculas, números, hífens ou sublinhados.")
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if c.ID == "local" {
		var n int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM contas WHERE id<>'local'
			OR senha IS NOT NULL OR usuario<>? OR email<>? OR perfil<>'admin'`, c.Usuario, c.Email).Scan(&n); err != nil {
			return "", err
		}
		if n != 0 {
			return "", paineltrabalho.Regra("O administrador da equipe já foi registrado.")
		}
	}

	tok := rand.Text() + rand.Text()
	expira := time.Now().Add(72 * time.Hour).Unix()
	// Um convite pendente pode ser reemitido. O token anterior perde a validade.
	if _, err = tx.ExecContext(ctx, `INSERT INTO contas(id,usuario,nome,email,perfil,convite,expira) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(usuario) DO UPDATE SET nome=excluded.nome,perfil=excluded.perfil,convite=excluded.convite,expira=excluded.expira
		WHERE contas.senha IS NULL AND contas.removida IS NULL AND contas.email=excluded.email AND (contas.perfil<>'admin' OR (contas.id='local' AND excluded.id='local'))`,
		c.ID, c.Usuario, c.Nome, c.Email, c.Perfil, digest(tok), expira); err != nil {
		return "", paineltrabalho.Regra("Usuário ou e-mail já reservado, ou a conta da chefia já está cadastrada.")
	}
	var id string
	if err = tx.QueryRowContext(ctx, "SELECT id FROM contas WHERE convite=?", digest(tok)).Scan(&id); err != nil {
		return "", paineltrabalho.Regra("Esse usuário já tem uma conta ou possui outro e-mail cadastrado.")
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return e.origem.String() + "/#convite/" + tok, nil
}

func (e *Equipe) CriarAdmin(ctx context.Context, usuario, nome, email string) (string, error) {
	return e.convite(ctx, Conta{ID: "local", Usuario: usuario, Nome: nome, Email: email, Perfil: "admin"})
}

func (e *Equipe) contas(ctx context.Context, pendentes bool) ([]Conta, error) {
	rows, err := e.db.QueryContext(ctx, `SELECT id,usuario,nome,email,perfil,senha IS NULL FROM contas
		WHERE removida IS NULL AND (? OR senha IS NOT NULL) ORDER BY nome COLLATE NOCASE`, pendentes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Conta{}
	for rows.Next() {
		var c Conta
		if err = rows.Scan(&c.ID, &c.Usuario, &c.Nome, &c.Email, &c.Perfil, &c.Pendente); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func lerConta(r *sql.Row) (Conta, error) {
	var c Conta
	err := r.Scan(&c.ID, &c.Usuario, &c.Nome, &c.Email, &c.Perfil)
	return c, err
}
func (e *Equipe) conta(ctx context.Context, usuario string) (Conta, error) {
	return lerConta(e.db.QueryRowContext(ctx, `SELECT id,usuario,nome,email,perfil FROM contas
		WHERE usuario=? AND removida IS NULL AND senha IS NOT NULL`, usuario))
}
func (e *Equipe) sessao(r *http.Request) (Conta, error) {
	cookie, err := r.Cookie(sessaoCookie)
	if err != nil || len(cookie.Value) != 52 {
		return Conta{}, sql.ErrNoRows
	}
	return lerConta(e.db.QueryRowContext(r.Context(), `SELECT c.id,c.usuario,c.nome,c.email,c.perfil FROM contas c
		JOIN sessoes s ON s.conta=c.id WHERE s.token=? AND s.expira>? AND c.removida IS NULL`, digest(cookie.Value), time.Now().Unix()))
}

func (e *Equipe) cookie(token string, idade int) *http.Cookie {
	return &http.Cookie{Name: sessaoCookie, Value: token, Path: "/", MaxAge: idade, HttpOnly: true, Secure: e.origem.Scheme == "https", SameSite: http.SameSiteStrictMode}
}
func (e *Equipe) novaSessao(w http.ResponseWriter, r *http.Request, c Conta) {
	tok := rand.Text() + rand.Text()
	agora := time.Now()
	_, _ = e.db.ExecContext(r.Context(), "DELETE FROM sessoes WHERE expira<=?", agora.Unix())
	const idade = 12 * 60 * 60
	q, err := e.db.ExecContext(r.Context(), `INSERT INTO sessoes(token,conta,expira) SELECT ?,id,? FROM contas WHERE id=? AND removida IS NULL`, digest(tok), agora.Unix()+idade, c.ID)
	if err == nil {
		n, _ := q.RowsAffected()
		if n == 0 {
			err = sql.ErrNoRows
		}
	}
	if err != nil {
		responder(w, err)
		return
	}
	http.SetCookie(w, e.cookie(tok, idade))
	escrever(w, 200, c)
}

func (e *Equipe) limitarLogin() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	if now.Sub(e.janela) > time.Minute {
		e.tentativas = 0
		e.janela = now
	}
	if e.tentativas >= 40 {
		return false
	}
	e.tentativas++
	return true
}

func (e *Equipe) entrar(w http.ResponseWriter, r *http.Request, ativar bool) {
	var f struct{ Usuario, Senha, Token string }
	if !lerJSON(w, r, &f, 8192) {
		return
	}
	if len(f.Senha) > 1024 || len(f.Senha) < 12 {
		falha(w, 422, "Use uma senha de pelo menos 12 caracteres.")
		return
	}
	if !e.limitarLogin() {
		falha(w, 429, "Aguarde um minuto antes de tentar novamente.")
		return
	}
	select {
	case e.autenticar <- struct{}{}:
		defer func() { <-e.autenticar }()
	default:
		falha(w, 429, "Aguarde alguns segundos e tente novamente.")
		return
	}
	ctx := r.Context()
	if ativar {
		if len(f.Token) != 52 {
			falha(w, 422, "Convite inválido ou expirado.")
			return
		}
		c, err := lerConta(e.db.QueryRowContext(ctx, `SELECT id,usuario,nome,email,perfil FROM contas
			WHERE convite=? AND expira>? AND senha IS NULL AND removida IS NULL`, digest(f.Token), time.Now().Unix()))
		if err != nil {
			falha(w, 422, "Convite inválido ou expirado.")
			return
		}
		sal := make([]byte, 32)
		rand.Read(sal)
		q, err := e.db.ExecContext(ctx, `UPDATE contas SET sal=?,senha=?,convite=NULL,expira=NULL
			WHERE id=? AND convite=? AND expira>? AND senha IS NULL AND removida IS NULL`, sal, senhaComSal(f.Senha, sal), c.ID, digest(f.Token), time.Now().Unix())
		if err != nil {
			responder(w, err)
			return
		}
		n, _ := q.RowsAffected()
		if n != 1 {
			falha(w, 422, "Convite inválido ou já utilizado.")
			return
		}
		e.novaSessao(w, r, c)
		return
	}
	c, err := e.conta(ctx, strings.ToLower(strings.TrimSpace(f.Usuario)))
	sal, hash := make([]byte, 32), make([]byte, 32)
	if err == nil {
		err = e.db.QueryRowContext(ctx, "SELECT sal,senha FROM contas WHERE id=?", c.ID).Scan(&sal, &hash)
	}
	if subtle.ConstantTimeCompare(senhaComSal(f.Senha, sal), hash) != 1 || err != nil {
		falha(w, 401, "Usuário ou senha incorretos.")
		return
	}
	e.novaSessao(w, r, c)
}

func (e *Equipe) remover(w http.ResponseWriter, r *http.Request) {
	var f struct{ Usuario string }
	if !lerJSON(w, r, &f, 4096) {
		return
	}
	e.mu.Lock()
	tx, err := e.db.BeginTx(r.Context(), nil)
	if err != nil {
		e.mu.Unlock()
		responder(w, err)
		return
	}
	defer tx.Rollback()
	var id string
	if err = tx.QueryRowContext(r.Context(), "SELECT id FROM contas WHERE usuario=? AND removida IS NULL AND perfil<>'admin'", f.Usuario).Scan(&id); err != nil {
		e.mu.Unlock()
		responder(w, err)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE contas SET removida=?,sal=NULL,senha=NULL,convite=NULL,extensao=NULL,usuario=id,email=id WHERE id=?`, time.Now().Unix(), id); err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM sessoes WHERE conta=?", id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if p, ok := e.paineis[id]; ok && err == nil {
		p.cancelar()
	}
	e.mu.Unlock()
	responder(w, err)
}

func (e *Equipe) Handler() http.Handler {
	estatico := http.FileServerFS(e.assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cabecalhos(w, r)
		if r.Host != e.origem.Host {
			falha(w, 403, "Abra o endereço configurado para o TARS.")
			return
		}
		if r.Method == http.MethodGet && (r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, "/assets/") || r.URL.Path == "/favicon.svg") {
			if r.URL.Path == "/" {
				http.ServeFileFS(w, r, e.assets, "index.html")
			} else {
				estatico.ServeHTTP(w, r)
			}
			return
		}
		if r.URL.Path == "/captura" || r.URL.Path == "/captura/pendentes" {
			token := r.Header.Get("X-TARS-Token")
			if len(token) < 20 || len(token) > 128 {
				falha(w, 401, "Confira o pareamento no navegador.")
				return
			}
			c, err := lerConta(e.db.QueryRowContext(r.Context(), `SELECT id,usuario,nome,email,perfil FROM contas
				WHERE extensao=? AND removida IS NULL AND senha IS NOT NULL`, digest(token)))
			if err != nil {
				falha(w, 401, "Confira o pareamento no navegador.")
				return
			}
			p, err := e.painel(c)
			if err != nil {
				responder(w, err)
				return
			}
			p.handler.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			falha(w, http.StatusMethodNotAllowed, "Método indisponível.")
			return
		}
		if r.Method == http.MethodPost && !permitirJSON(w, r, e.origem.String()) {
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /api/auth/entrar":
			e.entrar(w, r, false)
			return
		case "POST /api/auth/ativar":
			e.entrar(w, r, true)
			return
		}
		c, err := e.sessao(r)
		if r.Method == "GET" && r.URL.Path == "/api/sessao" {
			var conta *Conta
			if err == nil {
				conta = &c
			}
			escrever(w, 200, map[string]any{"equipe": true, "conta": conta})
			return
		}
		if err != nil {
			falha(w, 401, "Entre na sua conta do TARS.")
			return
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/auth/sair":
			cookie, _ := r.Cookie(sessaoCookie)
			_, err := e.db.ExecContext(r.Context(), "DELETE FROM sessoes WHERE token=?", digest(cookie.Value))
			if err == nil {
				http.SetCookie(w, e.cookie("", -1))
			}
			responder(w, err)
		case r.Method == "GET" && r.URL.Path == "/api/delegacoes/destinatarios":
			pessoas, err := e.destinatarios(r.Context(), c)
			if err != nil {
				responder(w, err)
				return
			}
			escrever(w, 200, pessoas)
		case r.Method == "GET" && r.URL.Path == "/api/delegacoes/recebidas":
			e.recebidas(w, r, c)
		case r.Method == "POST" && r.URL.Path == "/api/delegacoes/recebidas/acao":
			e.agirRecebida(w, r, c)
		case r.Method == "GET" && r.URL.Path == "/api/extensao.zip":
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", `attachment; filename="tars-extensao.zip"`)
			_ = extensao.Compactar(w)
		case strings.HasPrefix(r.URL.Path, "/api/admin/"):
			if c.Perfil != "admin" {
				falha(w, 403, "Área administrativa.")
				return
			}
			e.administrar(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/chefia/"):
			if c.Perfil != "chefia" {
				falha(w, 403, "Área exclusiva da chefia.")
				return
			}
			e.chefia(w, r, c)
		default:
			p, err := e.painel(c)
			if err != nil {
				responder(w, err)
				return
			}
			p.handler.ServeHTTP(w, r)
		}
	})
}

func (e *Equipe) administrar(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "GET /api/admin/ia":
		e.painelIA(w, r)
	case "POST /api/admin/ia/config":
		e.configIA(w, r)
	case "POST /api/admin/ia/limites":
		e.limitesAdmin(w, r)
	case "POST /api/admin/ia/reconciliar":
		e.reconciliarIA(w, r)
	case "GET /api/admin/contas":
		contas, err := e.contas(r.Context(), true)
		if err != nil {
			responder(w, err)
			return
		}
		escrever(w, 200, contas)
	case "POST /api/admin/remover":
		e.remover(w, r)
	case "POST /api/admin/convite":
		var f Conta
		if !lerJSON(w, r, &f, 8192) {
			return
		}
		if f.Perfil != "usuario" && f.Perfil != "chefia" {
			falha(w, 422, "Escolha Usuário ou Chefia.")
			return
		}
		f.ID = rand.Text()
		link, err := e.convite(r.Context(), f)
		if err != nil {
			responder(w, err)
			return
		}
		escrever(w, 200, map[string]string{"link": link, "email": strings.TrimSpace(f.Email)})
	default:
		falha(w, 404, "Operação desconhecida.")
	}
}

// CarregarContas retoma o sincronismo das contas ativas ao reiniciar o servidor.
func (e *Equipe) CarregarContas(ctx context.Context) {
	contas, err := e.contas(ctx, false)
	if err != nil {
		return
	}
	for _, c := range contas {
		if ctx.Err() != nil {
			return
		}
		_, _ = e.painel(c)
	}
}
