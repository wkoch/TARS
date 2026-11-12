package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"tars/internal/agendador"
	"tars/internal/dados"
	"tars/internal/web"

	_ "time/tzdata"
)

func main() {
	if err := executar(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tars:", err)
		os.Exit(1)
	}
}

func executar(args []string) error {
	fs := flag.NewFlagSet("tars", flag.ContinueOnError)
	dirDados := fs.String("dados", padraoDados(), "pasta de dados")
	porta := fs.Int("porta", 7878, "porta local")
	abrir := fs.Bool("abrir", false, "abrir o navegador após subir")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := os.MkdirAll(*dirDados, 0o755); err != nil {
		return fmt.Errorf("criar pasta de dados: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(*dirDados, "backups"), 0o755); err != nil {
		return fmt.Errorf("criar pasta de backups: %w", err)
	}

	arquivoLog, err := os.OpenFile(filepath.Join(*dirDados, "tars.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("abrir log: %w", err)
	}
	defer arquivoLog.Close()
	log := slog.New(slog.NewTextHandler(io.MultiWriter(os.Stdout, arquivoLog), &slog.HandlerOptions{}))

	db, err := dados.Abrir(filepath.Join(*dirDados, "tars.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	ag := agendador.Novo(db, log, *dirDados)
	ag.Iniciar()

	srvWeb, err := web.Novo(log, *porta, db)
	if err != nil {
		return fmt.Errorf("preparar interface: %w", err)
	}
	srvWeb.Agendar(ag.SincronizarAgora)

	endereco := fmt.Sprintf("127.0.0.1:%d", *porta)
	servidor := &http.Server{
		Addr:              endereco,
		Handler:           srvWeb.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	parar := make(chan error, 1)
	go func() {
		log.Info("tars no ar", "endereco", "http://"+endereco)
		if err := servidor.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			if isPortaEmUso(err) {
				parar <- fmt.Errorf("porta %d em uso; outro TARS já está rodando?", *porta)
				return
			}
			parar <- err
		}
	}()

	if *abrir {
		abrirNavegador("http://" + endereco)
	}

	sinais := make(chan os.Signal, 1)
	signal.Notify(sinais, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-sinais:
		log.Info("encerrando", "sinal", sig.String())
	case err := <-parar:
		return err
	}

	parado := make(chan struct{})
	go func() {
		ag.Parar()
		close(parado)
	}()
	select {
	case <-parado:
	case <-time.After(10 * time.Second):
		log.Warn("sync em andamento excedeu 10s; seguindo mesmo assim")
	}

	ctx, cancelar := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelar()
	if err := servidor.Shutdown(ctx); err != nil {
		return fmt.Errorf("encerrar servidor: %w", err)
	}
	return nil
}

func padraoDados() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return "TARS"
	}
	return filepath.Join(base, "TARS")
}

func isPortaEmUso(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, s := range []string{"address already in use", "Only one usage of each socket", "existe", "em uso"} {
		if containsFold(msg, s) {
			return true
		}
	}
	return false
}

func containsFold(h, n string) bool {
	if len(n) > len(h) {
		return false
	}
	for i := 0; i+len(n) <= len(h); i++ {
		if equalFold(h[i:i+len(n)], n) {
			return true
		}
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func abrirNavegador(url string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	} else {
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
