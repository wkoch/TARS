// Package acesso guarda a senha do dono do TARS e valida a sessão do navegador.
//
// A senha nunca é gravada: o banco guarda só o hash PBKDF2-SHA256 com sal
// (isso não é a senha). Cada sessão usa um token aleatório de 256 bits;
// somente seu SHA-256 e sua validade ficam no banco. Sair revoga aquela sessão;
// trocar a senha revoga todas. Nenhum segredo de assinatura é necessário.
package acesso

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"tars/internal/dados"
)

const (
	// IteracoesPadrao é o custo do PBKDF2 em produção.
	IteracoesPadrao = 600000
	// SenhaMinima é o tamanho mínimo aceito para a senha.
	SenhaMinima = 8
	// Validade da sessão do navegador.
	Validade = 30 * 24 * time.Hour

	maxFalhas = 5
	janela    = 15 * time.Minute
)

// ErrSenhaCurta é devolvida quando a senha tem menos de SenhaMinima caracteres.
var ErrSenhaCurta = errors.New("a senha precisa ter pelo menos 8 caracteres")

// Guarda confere senha e sessão.
type Guarda struct {
	db         *sql.DB
	iteracoes  int
	agora      func() time.Time
	mu         sync.Mutex
	falhas     []time.Time
	bloqueioAt time.Time
}

// Novo cria a guarda sobre o banco do TARS.
func Novo(db *sql.DB) (*Guarda, error) {
	// Cookies v1 são recusados: a chave antiga podia estar em backups do banco.
	// A remoção não altera o hash da senha nem as sessões v2 existentes.
	if _, err := db.Exec(`DELETE FROM config WHERE chave = 'acesso.segredo'`); err != nil {
		return nil, fmt.Errorf("preparar sessões: %w", err)
	}
	return &Guarda{db: db, iteracoes: IteracoesPadrao, agora: time.Now}, nil
}

// UsarIteracoes troca o custo do PBKDF2 (só para testes).
func (g *Guarda) UsarIteracoes(n int) { g.iteracoes = n }

// UsarRelogio troca o relógio (só para testes).
func (g *Guarda) UsarRelogio(f func() time.Time) { g.agora = f }

func (g *Guarda) cfg() map[string]string {
	c, err := dados.ObterConfig(g.db)
	if err != nil {
		return map[string]string{}
	}
	return c
}

const existeCredencial = `EXISTS (SELECT 1 FROM config WHERE chave IN ('acesso.hash','acesso.sal','acesso.iteracoes'))`

// TemSenha só indica primeiro acesso após confirmar a ausência das credenciais.
func (g *Guarda) TemSenha() (bool, error) {
	var existe bool
	err := g.db.QueryRow(`SELECT ` + existeCredencial).Scan(&existe)
	return existe, err
}

func aleatorio(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func derivar(senha string, sal []byte, iter int) (string, error) {
	k, err := pbkdf2.Key(sha256.New, senha, sal, iter, 32)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(k), nil
}

// Definir grava a senha nova e revoga todas as sessões na mesma transação.
func (g *Guarda) Definir(senha string) error {
	return g.gravarSenha(senha, false)
}

// Criar grava a primeira senha somente se a instalação ainda estiver sem dono.
func (g *Guarda) Criar(senha string) error {
	return g.gravarSenha(senha, true)
}

func (g *Guarda) gravarSenha(senha string, primeira bool) error {
	if len([]rune(senha)) < SenhaMinima {
		return ErrSenhaCurta
	}
	salHex, err := aleatorio(16)
	if err != nil {
		return err
	}
	sal, _ := hex.DecodeString(salHex)
	hash, err := derivar(senha, sal, g.iteracoes)
	if err != nil {
		return err
	}
	tx, err := g.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if primeira {
		var existe bool
		if err := tx.QueryRow(`SELECT ` + existeCredencial).Scan(&existe); err != nil {
			return err
		}
		if existe {
			return errors.New("já existe uma senha de acesso")
		}
	}
	if _, err := tx.Exec(`DELETE FROM config WHERE chave GLOB 'acesso.sessao.*' OR chave = 'acesso.segredo'`); err != nil {
		return err
	}
	for chave, valor := range map[string]string{
		"acesso.hash":      hash,
		"acesso.sal":       salHex,
		"acesso.iteracoes": strconv.Itoa(g.iteracoes),
	} {
		if _, err := tx.Exec(`INSERT INTO config(chave,valor) VALUES(?,?) ON CONFLICT(chave) DO UPDATE SET valor=excluded.valor`, chave, valor); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Verificar confere a senha em tempo constante.
func (g *Guarda) Verificar(senha string) bool {
	c := g.cfg()
	if c["acesso.hash"] == "" {
		return false
	}
	sal, err := hex.DecodeString(c["acesso.sal"])
	if err != nil {
		return false
	}
	iter, err := strconv.Atoi(c["acesso.iteracoes"])
	if err != nil || iter <= 0 {
		return false
	}
	h, err := derivar(senha, sal, iter)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(h), []byte(c["acesso.hash"])) == 1
}

func chaveSessao(token string) string {
	soma := sha256.Sum256([]byte(token))
	return "acesso.sessao." + hex.EncodeToString(soma[:])
}

func formatoSessao(token string) bool {
	if len(token) != 67 || !strings.HasPrefix(token, "v2.") {
		return false
	}
	_, err := hex.DecodeString(token[3:])
	return err == nil
}

// ReferenciaSessao identifica os temporários da sessão sem guardar o cookie.
func ReferenciaSessao(token string) string {
	if !formatoSessao(token) {
		return ""
	}
	return strings.TrimPrefix(chaveSessao(token), "acesso.sessao.")
}

// SessoesAtivas devolve apenas referências que não servem para autenticar.
func SessoesAtivas(db *sql.DB, agora time.Time) (map[string]bool, error) {
	rows, err := db.Query(`SELECT chave FROM config WHERE chave GLOB 'acesso.sessao.*' AND CAST(valor AS INTEGER)>?`, agora.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ativas := make(map[string]bool)
	for rows.Next() {
		var chave string
		if err := rows.Scan(&chave); err != nil {
			return nil, err
		}
		ativas[strings.TrimPrefix(chave, "acesso.sessao.")] = true
	}
	return ativas, rows.Err()
}

// NovaSessao devolve o valor do cookie de sessão.
func (g *Guarda) NovaSessao() (string, error) {
	tx, err := g.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var hash string
	if err := tx.QueryRow(`SELECT valor FROM config WHERE chave='acesso.hash'`).Scan(&hash); err != nil || hash == "" {
		return "", errors.New("sem senha definida")
	}
	segredo, err := aleatorio(32)
	if err != nil {
		return "", err
	}
	token := "v2." + segredo
	agora := g.agora()
	if _, err := tx.Exec(`DELETE FROM config WHERE chave GLOB 'acesso.sessao.*' AND CAST(valor AS INTEGER) <= ?`, agora.Unix()); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`INSERT INTO config(chave,valor) VALUES(?,?)`, chaveSessao(token), strconv.FormatInt(agora.Add(Validade).Unix(), 10)); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return token, nil
}

// SessaoValida exige o token inteiro; conhecer seu hash no banco não autentica.
func (g *Guarda) SessaoValida(token string) bool {
	if !formatoSessao(token) {
		return false
	}
	var validade string
	if err := g.db.QueryRow(`SELECT valor FROM config WHERE chave=?`, chaveSessao(token)).Scan(&validade); err != nil {
		return false
	}
	exp, err := strconv.ParseInt(validade, 10, 64)
	if err != nil {
		return false
	}
	return g.agora().Unix() < exp
}

// EncerrarSessao persiste a revogação, inclusive após reiniciar o programa.
func (g *Guarda) EncerrarSessao(token string) error {
	if !formatoSessao(token) {
		return nil
	}
	_, err := g.db.Exec(`DELETE FROM config WHERE chave=?`, chaveSessao(token))
	return err
}

// Bloqueio diz por quanto tempo novas tentativas estão barradas (0 = livre).
func (g *Guarda) Bloqueio() time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	agora := g.agora()
	if d := g.bloqueioAt.Sub(agora); d > 0 {
		return d
	}
	return 0
}

// RegistrarFalha conta uma senha errada; 5 em 15 min barram por 15 min.
func (g *Guarda) RegistrarFalha() {
	g.mu.Lock()
	defer g.mu.Unlock()
	agora := g.agora()
	var recentes []time.Time
	for _, t := range g.falhas {
		if agora.Sub(t) < janela {
			recentes = append(recentes, t)
		}
	}
	recentes = append(recentes, agora)
	g.falhas = recentes
	if len(recentes) >= maxFalhas {
		g.bloqueioAt = agora.Add(janela)
		g.falhas = nil
	}
}

// LimparFalhas zera a contagem depois de um acerto.
func (g *Guarda) LimparFalhas() {
	g.mu.Lock()
	g.falhas = nil
	g.mu.Unlock()
}

// Minutos formata a espera para a tela de login.
func Minutos(d time.Duration) string {
	m := int((d + time.Minute - 1) / time.Minute)
	if m < 1 {
		m = 1
	}
	return fmt.Sprintf("%d min", m)
}
