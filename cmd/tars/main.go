package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"strings"
	"tars/internal/agendador"
	"tars/internal/atualizacao"
	"tars/internal/dados"
	"tars/internal/ia"
	"tars/internal/memoria"
	"tars/internal/painel"
	"tars/internal/segredo"
	"tars/internal/transferencia"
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
	ctx, parar := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer parar()
	return executarContexto(ctx, args)
}
func executarContexto(vida context.Context, args []string) error {
	benchmark := false
	if len(args) > 0 && args[0] == "ia-benchmark" {
		benchmark = true
		args = args[1:]
	}
	fs := flag.NewFlagSet("tars", flag.ContinueOnError)
	dirDados := fs.String("dados", padraoDados(), "pasta de dados")
	porta := fs.Int("porta", 7878, "porta local")
	abrir := fs.Bool("abrir", false, "abrir o navegador após subir")
	avaliar := fs.String("avaliar", "", "avaliar correções com o modelo informado")
	limite := fs.Int("limite", 50, "máximo de casos de avaliação")
	modelos := fs.String("modelos", "", "modelos do benchmark, separados por vírgula")
	versao := fs.Bool("versao", false, "mostrar a versão e sair")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *versao {
		fmt.Println("TARS", atualizacao.Versao)
		return nil
	}
	if err := vida.Err(); err != nil {
		return err
	}
	if *avaliar != "" || benchmark {
		if err := dados.DiretorioPrivado(*dirDados); err != nil {
			return err
		}
		db, err := dados.Abrir(filepath.Join(*dirDados, "tars.db"))
		if err != nil {
			return err
		}
		defer db.Close()
		cli := ia.Novo(db, segredo.LerOpenRouter)
		if *avaliar != "" {
			rs, err := cli.AvaliarCasos(vida, *avaliar, *limite)
			if e := ia.EscreverCasos(os.Stdout, rs); e != nil {
				return e
			}
			return err
		}
		cfg, err := dados.ObterConfig(db)
		if err != nil {
			return err
		}
		ms := ia.Aprovados(cfg)
		if *modelos != "" {
			ms = strings.Split(*modelos, ",")
		}
		return cli.Benchmark(vida, ms, *dirDados)
	}
	endereco := fmt.Sprintf("127.0.0.1:%d", *porta)
	// Reserva a porta antes de abrir o banco ou recuperar ações de uma execução anterior.
	ouvinte, err := net.Listen("tcp", endereco)
	if err != nil {
		if isPortaEmUso(err) {
			return fmt.Errorf("porta %d em uso; outro TARS já está rodando?", *porta)
		}
		return err
	}
	defer ouvinte.Close()
	*porta = ouvinte.Addr().(*net.TCPAddr).Port
	endereco = ouvinte.Addr().String()
	atualizacao.LimparAntigo()

	if err := dados.DiretorioPrivado(*dirDados); err != nil {
		return fmt.Errorf("criar pasta de dados: %w", err)
	}
	if err := dados.DiretorioPrivado(filepath.Join(*dirDados, "backups")); err != nil {
		return fmt.Errorf("criar pasta de backups: %w", err)
	}

	if err := transferencia.AplicarPendente(vida, *dirDados); err != nil {
		return fmt.Errorf("restaurar backup: %w", err)
	}
	arquivoLog, err := os.OpenFile(filepath.Join(*dirDados, "tars.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("abrir log: %w", err)
	}
	defer arquivoLog.Close()
	if err := dados.RestringirArquivo(arquivoLog.Name()); err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(io.MultiWriter(os.Stdout, arquivoLog), &slog.HandlerOptions{}))

	db, err := dados.Abrir(filepath.Join(*dirDados, "tars.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	ag := agendador.Novo(db, log, *dirDados)
	ag.UsarAprendizado(func(agora time.Time) (bool, error) {
		r, err := memoria.Ciclo(db, agora)
		return r.MudouPrioridade, err
	})

	srvWeb, err := web.Novo(log, *porta, db)
	if err != nil {
		return fmt.Errorf("preparar interface: %w", err)
	}
	srvWeb.Agendar(ag.SincronizarAgora)
	srvWeb.UsarBiblioteca(*dirDados)

	// Painel da chefe: servidor próprio, só leitura, com uma conexão de leitura ao banco.
	dbPainel, err := painel.Abrir(filepath.Join(*dirDados, "tars.db"))
	if err != nil {
		return err
	}
	defer dbPainel.Close()
	pn, err := painel.Novo(dbPainel, log)
	if err != nil {
		return fmt.Errorf("preparar painel: %w", err)
	}
	pn.Aplicar()
	defer pn.Parar()
	srvWeb.UsarPainel(pn)

	// Atualização: confere releases novas no GitHub e instala se o dono deixou.
	ctxAtual, cancelarAtual := context.WithCancel(context.Background())
	defer cancelarAtual()
	at := atualizacao.Novo(db, log, atualizacao.Versao, atualizacao.Repositorio)
	fimAtual := at.Iniciar(ctxAtual)
	srvWeb.UsarAtualizador(at)
	esperarIA := srvWeb.IniciarIA(ctxAtual)
	ag.Iniciar()
	defer func() { cancelarAtual(); <-fimAtual; esperarIA(); ag.Parar() }()

	servidor := &http.Server{
		Addr:              endereco,
		Handler:           srvWeb.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	defer servidor.Close()
	parar := make(chan error, 1)
	go func() {
		log.Info("tars no ar", "endereco", "http://"+endereco)
		if err := servidor.Serve(ouvinte); err != nil && err != http.ErrServerClosed {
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

	select {
	case <-vida.Done():
		log.Info("encerrando")
	case err := <-parar:
		return err
	}

	cancelarAtual()
	ag.Parar()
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

// iniciarComando existe para os testes: eles trocam por uma função que só anota o
// comando, em vez de abrir uma janela de verdade no navegador de quem roda `go test`.
var iniciarComando = func(c *exec.Cmd) error { return c.Start() }

func abrirNavegador(url string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	} else {
		cmd = exec.Command("xdg-open", url)
	}
	_ = iniciarComando(cmd)
}
