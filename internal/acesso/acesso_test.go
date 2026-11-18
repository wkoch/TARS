package acesso

import (
	"testing"
	"time"

	"tars/internal/dados"
)

func guarda(t *testing.T) *Guarda {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	g, err := Novo(db)
	if err != nil {
		t.Fatal(err)
	}
	g.UsarIteracoes(1000)
	return g
}

func TestSenhaDefinirEVerificar(t *testing.T) {
	g := guarda(t)
	if existe, err := g.TemSenha(); err != nil || existe {
		t.Fatal("banco novo não devia ter senha")
	}
	if g.Verificar("qualquer coisa") {
		t.Fatal("sem senha nada deve passar")
	}
	if err := g.Definir("curta"); err != ErrSenhaCurta {
		t.Fatalf("senha curta: %v", err)
	}
	if err := g.Definir("uma senha boa"); err != nil {
		t.Fatal(err)
	}
	if existe, err := g.TemSenha(); err != nil || !existe || !g.Verificar("uma senha boa") || g.Verificar("outra senha boa") {
		t.Fatal("verificação errada")
	}
	cfg := g.cfg()
	if cfg["acesso.hash"] == "" || cfg["acesso.hash"] == "uma senha boa" {
		t.Fatal("o banco não pode guardar a senha em claro")
	}
}

func TestSessaoValidaExpiraEResisteAAdulteracao(t *testing.T) {
	g := guarda(t)
	agora := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	g.UsarRelogio(func() time.Time { return agora })
	if _, err := g.NovaSessao(); err == nil {
		t.Fatal("sem senha não há sessão")
	}
	_ = g.Definir("uma senha boa")
	tok, err := g.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	if !g.SessaoValida(tok) {
		t.Fatal("sessão recém-criada devia valer")
	}
	if g.SessaoValida(tok+"0") || g.SessaoValida("v1.9999999999.abc") || g.SessaoValida("") || g.SessaoValida("lixo") {
		t.Fatal("sessão adulterada passou")
	}
	g.UsarRelogio(func() time.Time { return agora.Add(Validade + time.Hour) })
	if g.SessaoValida(tok) {
		t.Fatal("sessão vencida passou")
	}
	g.UsarRelogio(func() time.Time { return agora })
	_ = g.Definir("outra senha boa")
	if g.SessaoValida(tok) {
		t.Fatal("trocar a senha devia encerrar as sessões antigas")
	}
}

func TestPrimeiroCadastroPreservaSenhaESessaoExistentes(t *testing.T) {
	g := guarda(t)
	if err := g.Criar("primeira senha fictícia"); err != nil {
		t.Fatal(err)
	}
	sessao, err := g.NovaSessao()
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Criar("segunda senha fictícia"); err == nil {
		t.Fatal("o cadastro inicial substituiu a senha")
	}
	if !g.Verificar("primeira senha fictícia") || !g.SessaoValida(sessao) {
		t.Fatal("o segundo cadastro modificou o acesso existente")
	}
}

func TestBloqueioAposCincoFalhas(t *testing.T) {
	g := guarda(t)
	agora := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	g.UsarRelogio(func() time.Time { return agora })
	for i := 0; i < 4; i++ {
		g.RegistrarFalha()
	}
	if g.Bloqueio() != 0 {
		t.Fatal("4 falhas ainda não bloqueiam")
	}
	g.RegistrarFalha()
	if g.Bloqueio() <= 0 {
		t.Fatal("5 falhas bloqueiam")
	}
	g.UsarRelogio(func() time.Time { return agora.Add(16 * time.Minute) })
	if g.Bloqueio() != 0 {
		t.Fatal("o bloqueio devia acabar em 15 min")
	}
	if Minutos(14*time.Minute+time.Second) != "15 min" {
		t.Fatal("minutos arredondam para cima")
	}
}
