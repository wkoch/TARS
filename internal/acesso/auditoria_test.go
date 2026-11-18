package acesso

import (
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

func TestAuditoriaSessaoPersisteRevogacaoSemSegredoNoBanco(t *testing.T) {
	g := guarda(t)
	if err := g.Definir("senha inventada"); err != nil {
		t.Fatal(err)
	}
	a, err := g.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	b, err := g.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("logins distintos receberam o mesmo token")
	}
	cfg := g.cfg()
	if cfg["acesso.segredo"] != "" {
		t.Fatal("segredo de assinatura permaneceu no banco")
	}
	for chave, valor := range cfg {
		if strings.Contains(chave+valor, a) || strings.Contains(chave+valor, b) || strings.Contains(chave+valor, a[3:]) {
			t.Fatal("token em claro no banco")
		}
	}
	if g.SessaoValida("v2." + strings.TrimPrefix(chaveSessao(a), "acesso.sessao.")) {
		t.Fatal("o hash armazenado autenticou como token")
	}
	if err := g.EncerrarSessao(a); err != nil {
		t.Fatal(err)
	}
	reinicio, err := Novo(g.db)
	if err != nil {
		t.Fatal(err)
	}
	if reinicio.SessaoValida(a) || !reinicio.SessaoValida(b) {
		t.Fatal("reiniciar perdeu a revogação ou encerrou a outra sessão")
	}
	if err := reinicio.EncerrarSessao(a); err != nil {
		t.Fatal("logout repetido:", err)
	}
}

func TestAuditoriaSessaoLegadaRecusadaELimpezaDeExpiradas(t *testing.T) {
	g := guarda(t)
	if err := g.Definir("senha inventada"); err != nil {
		t.Fatal(err)
	}
	if err := dados.GravarConfig(g.db, map[string]string{"acesso.segredo": "chave antiga inventada"}); err != nil {
		t.Fatal(err)
	}
	reinicio, err := Novo(g.db)
	if err != nil {
		t.Fatal(err)
	}
	if reinicio.cfg()["acesso.segredo"] != "" || reinicio.SessaoValida("v1.9999999999.assinatura") {
		t.Fatal("sessão legada ainda aceita ou chave antiga mantida")
	}
	if !reinicio.Verificar("senha inventada") {
		t.Fatal("migração alterou a senha")
	}
	agora := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	g.UsarRelogio(func() time.Time { return agora })
	velha, err := g.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	agora = agora.Add(Validade)
	if g.SessaoValida(velha) {
		t.Fatal("sessão válida no instante de expiração")
	}
	if _, err := g.NovaSessao(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := g.db.QueryRow(`SELECT COUNT(*) FROM config WHERE chave GLOB 'acesso.sessao.*'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("sessões expiradas acumuladas: %d", n)
	}
}

func TestAuditoriaTrocaSenhaERevogacaoSaoAtomicas(t *testing.T) {
	g := guarda(t)
	if err := g.Definir("senha anterior"); err != nil {
		t.Fatal(err)
	}
	token, err := g.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.db.Exec(`CREATE TRIGGER falha_senha BEFORE UPDATE ON config WHEN NEW.chave='acesso.hash' BEGIN SELECT RAISE(ABORT,'falha simulada'); END`); err != nil {
		t.Fatal(err)
	}
	if err := g.Definir("senha seguinte"); err == nil {
		t.Fatal("falha na senha ignorada")
	}
	if !g.Verificar("senha anterior") || !g.SessaoValida(token) {
		t.Fatal("falha deixou a alteração pela metade")
	}
}
