package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"tars/internal/arquivolocal"
	"tars/internal/dados"
)

func TestInicializacaoHTTPeEncerramentoSemServicosExternos(t *testing.T) {
	// Nenhuma credencial real é lida; --abrir passa somente pelo iniciador falso.
	keyring.MockInit()
	antigo := iniciarComando
	defer func() { iniciarComando = antigo }()
	abriu := make(chan string, 1)
	iniciarComando = func(c *exec.Cmd) error {
		abriu <- c.Args[len(c.Args)-1]
		return nil
	}
	dir := t.TempDir()
	caminho := filepath.Join(dir, "tars.db")
	db, err := dados.Abrir(caminho)
	if err != nil {
		t.Fatal(err)
	}
	if err := dados.GravarConfig(db, map[string]string{
		"painel.ativo": "false", "ia.ativa": "false",
		"atualizacao.modo": "desligado", "imap.usuario": "",
		"usuario.nome": "Pessoa Teste",
	}); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancelar := context.WithCancel(context.Background())
	fim := make(chan error, 1)
	go func() {
		fim <- executarContexto(ctx, []string{"--dados", dir, "--porta", "0", "--abrir"})
	}()
	terminou := false
	defer func() {
		cancelar()
		if !terminou {
			select {
			case <-fim:
			case <-time.After(5 * time.Second):
				t.Error("processo de teste não encerrou")
			}
		}
	}()
	var endereco string
	select {
	case endereco = <-abriu:
	case err := <-fim:
		terminou = true
		t.Fatalf("encerrou antes de servir HTTP: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("servidor não iniciou")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "Extensão", "manifest.json")); err != nil {
		t.Fatalf("primeira abertura não preparou a extensão ao lado do executável: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Extensão")); !os.IsNotExist(err) {
		t.Fatalf("a opção --dados alterou a pasta da extensão: %v", err)
	}
	cliente := &http.Client{Timeout: 3 * time.Second}
	defer cliente.CloseIdleConnections()
	res, err := cliente.Get(endereco + "/entrar")
	if err != nil {
		t.Fatal(err)
	}
	corpo, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || res.StatusCode != http.StatusOK || !strings.Contains(string(corpo), `name="senha"`) {
		t.Fatalf("login: status=%d erro=%v", res.StatusCode, err)
	}
	// Porta zero reserva outra porta livre enquanto a primeira segue atendendo.
	segundo, pararSegundo := context.WithTimeout(ctx, 3*time.Second)
	defer pararSegundo()
	if err := executarContexto(segundo, []string{"--dados", dir, "--porta", "0"}); !errors.Is(err, arquivolocal.ErrEmUso) {
		t.Fatalf("segunda porta com a mesma pasta: %v", err)
	}
	cancelar()
	select {
	case err := <-fim:
		terminou = true
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("encerramento não concluiu")
	}
	u, err := url.Parse(endereco)
	if err != nil {
		t.Fatal(err)
	}
	if conn, err := net.DialTimeout("tcp", u.Host, time.Second); err == nil {
		conn.Close()
		t.Fatal("a porta continuou aberta")
	}
	db, err = dados.Abrir(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg, err := dados.ObterConfig(db)
	if err != nil || cfg["usuario.nome"] != "Pessoa Teste" {
		t.Fatalf("configuração após reabrir: erro=%v", err)
	}
}
