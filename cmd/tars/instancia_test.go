package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tars/internal/arquivolocal"
)

func TestInstalacaoExclusivaEntreProcessos(t *testing.T) {
	const variavel = "TARS_TESTE_INSTANCIA_DIR"
	if dir := os.Getenv(variavel); dir != "" {
		_, fechar, err := abrirInstalacao(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		defer fechar()
		fmt.Fprintln(os.Stdout, "pronto")
		io.Copy(io.Discard, os.Stdin)
		return
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancelar := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancelar()
	filho := exec.CommandContext(ctx, exe, "-test.run=^TestInstalacaoExclusivaEntreProcessos$")
	filho.Env = append(os.Environ(), variavel+"="+dir)
	filho.Stderr = os.Stderr
	entrada, err := filho.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer entrada.Close()
	saida, err := filho.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := filho.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if filho.ProcessState == nil {
			filho.Process.Kill()
			filho.Wait()
		}
	}()
	if linha, err := bufio.NewReader(saida).ReadString('\n'); err != nil || linha != "pronto\n" {
		t.Fatalf("a primeira instância não abriu a pasta: %q, %v", linha, err)
	}
	diario := filepath.Join(dir, "restauracao.json")
	if err := os.WriteFile(diario, []byte("sentinela"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, fechar, err := abrirInstalacao(t.Context(), dir); !errors.Is(err, arquivolocal.ErrEmUso) {
		if fechar != nil {
			fechar()
		}
		t.Fatalf("a segunda instância deveria recusar antes de ler o diário: %v", err)
	}
	if b, err := os.ReadFile(diario); err != nil || string(b) != "sentinela" {
		t.Fatalf("o diário da primeira instância mudou: %q, %v", b, err)
	}
	if err := os.Remove(diario); err != nil {
		t.Fatal(err)
	}
	_, fecharOutra, err := abrirInstalacao(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal("pastas distintas devem abrir ao mesmo tempo", err)
	}
	defer fecharOutra()
	if err := executarContexto(t.Context(), []string{"--dados", dir, "--avaliar", "~typesafe/jev-latest"}); err != nil {
		t.Fatal("CLI disponível com o primeiro servidor em uso", err)
	}
	if err := filho.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := filho.Wait(); err == nil {
		t.Fatal("era esperado término abrupto")
	}
	limite := time.Now().Add(3 * time.Second)
	for {
		_, fechar, err := abrirInstalacao(t.Context(), dir)
		if err == nil {
			fechar()
			break
		}
		if !errors.Is(err, arquivolocal.ErrEmUso) || time.Now().After(limite) {
			t.Fatal("reinício após terminar o dono da pasta", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCLIProtegeDadosDuranteAbertura(t *testing.T) {
	dir := t.TempDir()
	trava, err := arquivolocal.Travar(dir, travaOperacao)
	if err != nil {
		t.Fatal(err)
	}
	defer trava.Close()
	if _, fechar, err := abrirInstalacao(t.Context(), dir); !errors.Is(err, arquivolocal.ErrEmUso) {
		if fechar != nil {
			fechar()
		}
		t.Fatal(err)
	}
	if err := executarContexto(t.Context(), []string{"--dados", dir, "--avaliar", "teste"}); !errors.Is(err, arquivolocal.ErrEmUso) {
		t.Fatal(err)
	}
	if err := executarContexto(t.Context(), []string{"ia-benchmark", "--dados", dir}); !errors.Is(err, arquivolocal.ErrEmUso) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tars.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a abertura bloqueada não deve criar banco: %v", err)
	}
}
