package main

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func TestIsPortaEmUso(t *testing.T) {
	if isPortaEmUso(nil) {
		t.Error("nil devia dar false")
	}
	para := []string{
		"listen tcp 127.0.0.1:7878: bind: address already in use",
		"Only one usage of each socket address is normally permitted",
		"porta em uso",
	}
	for _, m := range para {
		if !isPortaEmUso(errors.New(m)) {
			t.Errorf("%q devia dar true", m)
		}
	}
	if isPortaEmUso(errors.New("connection refused")) {
		t.Error("erro genérico devia dar false")
	}
}

func TestContainsFold(t *testing.T) {
	if !containsFold("Address Already In Use", "already in use") {
		t.Error("devia achar ignorando maiúsculas")
	}
	if containsFold("abc", "abcd") {
		t.Error("agulha maior que palheiro devia dar false")
	}
	if containsFold("abc", "d") {
		t.Error("ausente devia dar false")
	}
	if !containsFold("abc", "") {
		t.Error("agulha vazia devia dar true")
	}
}

func TestEqualFold(t *testing.T) {
	if !equalFold("ABC", "abc") || !equalFold("abc", "ABC") {
		t.Error("devia igualar ASCII ignorando caso")
	}
	if equalFold("ab", "abc") || equalFold("abc", "abd") {
		t.Error("tamanhos ou letras diferentes deviam dar false")
	}
	if !equalFold("", "") {
		t.Error("vazias deviam igualar")
	}
}

func TestPadraoDados(t *testing.T) {
	if got := padraoDados(); got == "" {
		t.Error("padrão de dados vazio")
	}
}

func TestExecutarFlagInvalida(t *testing.T) {
	if err := executar([]string{"--porta", "nan"}); err == nil {
		t.Error("flag inválida devia falhar")
	}
}

// O teste nunca pode abrir um navegador de verdade: troca o iniciador e confere o comando.
func TestAbrirNavegadorMontaOComando(t *testing.T) {
	antigo := iniciarComando
	defer func() { iniciarComando = antigo }()
	var args []string
	iniciarComando = func(c *exec.Cmd) error {
		args = c.Args
		return nil
	}
	abrirNavegador("http://127.0.0.1:7878/")
	if len(args) == 0 || args[len(args)-1] != "http://127.0.0.1:7878/" {
		t.Fatalf("comando inesperado: %v", args)
	}
}

func TestPortaOcupadaNaoAbreBancoNemRecuperaPlanos(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	dir := filepath.Join(t.TempDir(), "dados")
	porta := ln.Addr().(*net.TCPAddr).Port
	err = executarContexto(context.Background(), []string{"--dados", dir, "--porta", strconv.Itoa(porta)})
	if err == nil || !isPortaEmUso(err) {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("inicializou dados com outro servidor ativo: %v", err)
	}
}
func TestInicioCanceladoNaoCriaDados(t *testing.T) {
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()
	dir := filepath.Join(t.TempDir(), "dados")
	if err := executarContexto(ctx, []string{"--dados", dir, "--porta", "0"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("criou dados após cancelamento")
	}
}
