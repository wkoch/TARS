// Package acesso guarda a senha do dono do TARS e valida a sessão do navegador.
//
// A senha nunca é gravada: o banco guarda só o hash PBKDF2-SHA256 com sal
// (isso não é a senha). A sessão é um cookie assinado com HMAC; o segredo
// de assinatura fica na configuração e muda quando a senha muda, o que
// encerra todas as sessões antigas.
package acesso

import (
	"crypto/hmac"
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
func Novo(db *sql.DB) *Guarda {
	return &Guarda{db: db, iteracoes: IteracoesPadrao, agora: time.Now}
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

// TemSenha diz se o dono já definiu uma senha.
func (g *Guarda) TemSenha() bool { return g.cfg()["acesso.hash"] != "" }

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

// Definir grava a senha nova e troca o segredo das sessões.
func (g *Guarda) Definir(senha string) error {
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
	segredo, err := aleatorio(32)
	if err != nil {
		return err
	}
	return dados.GravarConfig(g.db, map[string]string{
		"acesso.hash":      hash,
		"acesso.sal":       salHex,
		"acesso.iteracoes": strconv.Itoa(g.iteracoes),
		"acesso.segredo":   segredo,
	})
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

func assinar(segredo, carga string) string {
	m := hmac.New(sha256.New, []byte(segredo))
	m.Write([]byte(carga))
	return hex.EncodeToString(m.Sum(nil))
}

// NovaSessao devolve o valor do cookie de sessão.
func (g *Guarda) NovaSessao() (string, error) {
	segredo := g.cfg()["acesso.segredo"]
	if segredo == "" {
		return "", errors.New("sem senha definida")
	}
	exp := strconv.FormatInt(g.agora().Add(Validade).Unix(), 10)
	carga := "v1." + exp
	return carga + "." + assinar(segredo, carga), nil
}

// SessaoValida confere assinatura e validade do cookie.
func (g *Guarda) SessaoValida(token string) bool {
	segredo := g.cfg()["acesso.segredo"]
	if segredo == "" {
		return false
	}
	p := strings.Split(token, ".")
	if len(p) != 3 || p[0] != "v1" {
		return false
	}
	esperado := assinar(segredo, p[0]+"."+p[1])
	if subtle.ConstantTimeCompare([]byte(esperado), []byte(p[2])) != 1 {
		return false
	}
	exp, err := strconv.ParseInt(p[1], 10, 64)
	if err != nil {
		return false
	}
	return g.agora().Unix() < exp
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
