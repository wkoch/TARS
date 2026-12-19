package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tars/internal/arquivolocal"
	"tars/web"
)

func TestArgumentosEProtecaoDoModoEquipe(t *testing.T) {
	base := t.TempDir()
	assets := fstest.MapFS{"index.html": {Data: []byte("TARS")}}
	for _, caso := range []struct {
		args []string
		erro string
	}{
		{[]string{"-porta", "0"}, "porta inválida"},
		{[]string{"-origem", "https://tars.example.test"}, "use -equipe"},
		{[]string{"-demo", "-equipe"}, "dados persistentes"},
		{[]string{"-opcao-inexistente"}, "flag provided but not defined"},
		{[]string{"-equipe", "-origem", "http://fora.example.test", "-dados", base}, "origem HTTPS"},
	} {
		if err := executar(context.Background(), caso.args, assets); err == nil || !strings.Contains(err.Error(), caso.erro) {
			t.Errorf("%v: %v", caso.args, err)
		}
	}
	if err := executar(context.Background(), []string{"-h"}, assets); err != nil {
		t.Fatal(err)
	}
	if err := executar(context.Background(), []string{"-demo"}, fstest.MapFS{}); err == nil || !strings.Contains(err.Error(), "frontend ausente") {
		t.Fatalf("frontend: %v", err)
	}
	if _, err := web.Arquivos().Open(".gitkeep"); err != nil {
		t.Fatalf("arquivos embutidos: %v", err)
	}
	if err := os.WriteFile(filepath.Join(base, "equipe.db"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := executar(context.Background(), []string{"-dados", base}, assets); err == nil || !strings.Contains(err.Error(), "já usa contas") {
		t.Fatalf("modo equipe foi contornado: %v", err)
	}
	lock, err := arquivolocal.Travar(base, ".tars.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := executar(context.Background(), []string{"-dados", base}, assets); err != arquivolocal.ErrEmUso {
		t.Fatalf("pasta em uso: %v", err)
	}
}

func TestInicioERestartDoServidor(t *testing.T) {
	assets := fstest.MapFS{"index.html": {Data: []byte("TARS de teste")}}
	for _, modo := range []string{"demo", "local", "equipe"} {
		t.Run(modo, func(t *testing.T) {
			base := t.TempDir()
			p, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := p.Addr().String()
			_, porta, err := net.SplitHostPort(addr)
			if err != nil {
				t.Fatal(err)
			}
			p.Close()
			args := []string{"-porta", porta, "-dados", base}
			switch modo {
			case "demo":
				args = append(args, "-demo")
			case "equipe":
				args = append(args, "-equipe", "-criar-admin", "admin@example.test")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			fim := make(chan error, 1)
			go func() { fim <- executar(ctx, args, assets) }()
			c := &http.Client{Timeout: 200 * time.Millisecond}
			prazo := time.Now().Add(4 * time.Second)
			for {
				select {
				case err := <-fim:
					t.Fatalf("servidor encerrou antes da hora: %v", err)
				default:
				}
				resp, err := c.Get("http://" + addr + "/api/sessao")
				if err == nil {
					resp.Body.Close()
					if resp.StatusCode != 200 {
						t.Fatalf("sessão: %d", resp.StatusCode)
					}
					break
				}
				if time.Now().After(prazo) {
					t.Fatal(err)
				}
				time.Sleep(12 * time.Millisecond)
			}
			if modo != "demo" {
				if _, err := os.Stat(filepath.Join(base, "Extensão", "manifest.json")); err != nil {
					t.Fatal(err)
				}
			}
			cancel()
			select {
			case err := <-fim:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("servidor não encerrou")
			}
		})
	}
	ocupado, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ocupado.Close()
	_, porta, _ := net.SplitHostPort(ocupado.Addr().String())
	if err := executar(context.Background(), []string{"-demo", "-porta", porta}, assets); err == nil {
		t.Fatal("porta ocupada deveria falhar")
	}
}
