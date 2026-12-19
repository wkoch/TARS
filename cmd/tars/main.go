package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"tars/extensao"
	"tars/internal/app"
	"tars/internal/arquivolocal"
	"tars/internal/paineltrabalho"
	"tars/web"
)

func main() {
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()
	if err := executar(ctx, os.Args[1:], web.Arquivos()); err != nil {
		log.Fatal(err)
	}
}

func executar(pai context.Context, args []string, assets fs.FS) error {
	flags := flag.NewFlagSet("tars", flag.ContinueOnError)
	porta := flags.Int("porta", 7878, "porta HTTP local")
	base := flags.String("dados", "", "pasta de dados do TARS v2")
	demo := flags.Bool("demo", false, "abre uma sessão de demonstração em memória")
	equipe := flags.Bool("equipe", false, "exige conta e habilita o modo equipe")
	origem := flags.String("origem", "", "origem pública HTTPS encaminhada por um proxy local")
	admin := flags.String("criar-admin", "", "e-mail para criar o primeiro convite de administrador")
	adminUsuario := flags.String("admin-usuario", "william", "usuário do primeiro administrador")
	adminNome := flags.String("admin-nome", "William", "nome do primeiro administrador")
	pasta := flags.String("pasta-extensao", "", "pasta que receberá a subpasta Extensão")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if (*origem != "" || *admin != "") && !*equipe {
		return fmt.Errorf("use -equipe com as opções de publicação ou administrador")
	}
	if *demo && *equipe {
		return fmt.Errorf("equipe requer dados persistentes")
	}
	if *porta < 1 || *porta > 65535 {
		return fmt.Errorf("porta inválida")
	}
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		return fmt.Errorf("frontend ausente. Execute make build")
	}
	banco := ":memory:"
	if !*demo {
		if *base == "" {
			config, err := os.UserConfigDir()
			if err != nil {
				return err
			}
			*base = filepath.Join(config, "TARS v2")
		}
		trava, err := arquivolocal.Travar(*base, ".tars.lock")
		if err != nil {
			return err
		}
		defer trava.Close()
		if _, err := os.Stat(filepath.Join(*base, "equipe.db")); err == nil && !*equipe {
			return fmt.Errorf("esta pasta já usa contas. Inicie com -equipe")
		}
		banco = filepath.Join(*base, "trabalho.db")
		if *pasta == "" {
			*pasta = *base
		}
		if _, err := extensao.InstalarNaBase(*pasta); err != nil {
			log.Printf("atualizar pasta da extensão: %v", err)
		}
	}
	ctx, parar := context.WithCancel(pai)
	defer parar()
	var handler http.Handler
	terminou := make(chan struct{})
	portaLocal := strconv.Itoa(*porta)
	if *equipe {
		e, err := app.AbrirEquipe(ctx, *base, portaLocal, *origem, *pasta, assets)
		if err != nil {
			return err
		}
		defer e.Close()
		if *admin != "" {
			link, err := e.CriarAdmin(ctx, *adminUsuario, *adminNome, *admin)
			if err != nil {
				return err
			}
			fmt.Println("Convite administrativo (uso único):", link)
		}
		handler = e.Handler()
		go func() { defer close(terminou); e.CarregarContas(ctx) }()
	} else {
		d, err := paineltrabalho.Abrir(banco)
		if err != nil {
			return err
		}
		defer d.Close()
		if *demo {
			if err = d.Demonstrar(ctx, time.Now()); err != nil {
				return err
			}
		}
		a := app.App{Dados: d, Demo: *demo, Base: *base, Porta: portaLocal, Assets: assets, PastaExtensao: *pasta}
		handler = a.Handler()
		go func() { defer close(terminou); a.AtualizarPeriodicamente(ctx) }()
	}
	host := net.JoinHostPort("127.0.0.1", portaLocal)
	listener, err := net.Listen("tcp", host)
	if err != nil {
		parar()
		<-terminou
		return err
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 80 * time.Second, IdleTimeout: 60 * time.Second}

	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(c)
	}()
	fmt.Printf("TARS em http://%s\n", host)
	err = server.Serve(listener)
	parar()
	<-terminou
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
