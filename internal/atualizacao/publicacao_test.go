package atualizacao

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInterrupcaoEntreReservaEPublicacao(t *testing.T) {
	const variavel = "TARS_TESTE_ATUALIZACAO_CAMINHO"
	novo := []byte(strings.Repeat("versão nova ", 100))
	if exe := os.Getenv(variavel); exe != "" {
		info, err := os.Stat(exe)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := temporarioExecutavel(filepath.Dir(exe), bytes.NewReader(novo), info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("TARS_TESTE_ATUALIZACAO_ETAPA") == "reserva" {
			if err := guardarReserva(exe, info); err != nil {
				t.Fatal(err)
			}
		}
		// Sem defers nem recuperação em memória.
		os.Exit(21)
	}
	filho, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, etapa := range []string{"temporario", "reserva"} {
		t.Run(etapa, func(t *testing.T) {
			exe := filepath.Join(t.TempDir(), "tars")
			if err := os.WriteFile(exe, []byte("original"), 0700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), filho, "-test.run=^TestInterrupcaoEntreReservaEPublicacao$")
			cmd.Env = append(os.Environ(), variavel+"="+exe, "TARS_TESTE_ATUALIZACAO_ETAPA="+etapa)
			if b, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 21 {
				t.Fatalf("filho: %v, %s", err, b)
			}
			if lerExe(t, exe) != "original" {
				t.Fatal("faltou o executável no caminho original após a interrupção")
			}
			if etapa == "reserva" && lerExe(t, exe+".antigo") != "original" {
				t.Fatal("reserva incompleta")
			}
			if err := Trocar(exe, novo); err != nil {
				t.Fatal("repetir a instalação", err)
			}
			if lerExe(t, exe) != string(novo) || lerExe(t, exe+".antigo") != "original" {
				t.Fatal("publicação após reinício alterou a reserva")
			}
		})
	}
}

func TestTrocaComExecutavelEmUso(t *testing.T) {
	const variavel = "TARS_TESTE_BINARIO_EM_USO"
	if os.Getenv(variavel) == "1" {
		fmt.Fprintln(os.Stdout, "pronto")
		io.Copy(io.Discard, os.Stdin)
		return
	}
	proprio, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(proprio)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "tars.exe")
	if err := os.WriteFile(exe, original, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancelar := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancelar()
	filho := exec.CommandContext(ctx, exe, "-test.run=^TestTrocaComExecutavelEmUso$")
	filho.Env = append(os.Environ(), variavel+"=1")
	filho.Stderr = os.Stderr
	entrada, err := filho.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	saida, err := filho.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := filho.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		entrada.Close()
		if err := filho.Wait(); err != nil {
			t.Error(err)
		}
	}()
	if pronto, err := bufio.NewReader(saida).ReadString('\n'); err != nil || pronto != "pronto\n" {
		t.Fatalf("binário de teste: %q, %v", pronto, err)
	}
	novo := append(bytes.Clone(original), []byte("TARS-TESTE")...)
	if err := Trocar(exe, novo); err != nil {
		t.Fatal(err)
	}
	for nome, esperado := range map[string][]byte{exe: novo, exe + ".antigo": original} {
		b, err := os.ReadFile(nome)
		if err != nil || !bytes.Equal(b, esperado) {
			t.Fatalf("conteúdo publicado em %s: %v", nome, err)
		}
	}
	if b, err := exec.CommandContext(ctx, exe, "-test.run=^$").CombinedOutput(); err != nil {
		t.Fatalf("reabrir pelo mesmo caminho: %v, %s", err, b)
	}
}

func TestReservaDiferentePreservaOsDoisArquivos(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "tars")
	for nome, conteudo := range map[string]string{exe: "atual", exe + ".antigo": "outra"} {
		if err := os.WriteFile(nome, []byte(conteudo), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := Trocar(exe, bytes.Repeat([]byte("n"), 1024)); err == nil {
		t.Fatal("reserva diferente deve impedir a troca")
	}
	if lerExe(t, exe) != "atual" || lerExe(t, exe+".antigo") != "outra" {
		t.Fatal("a falha alterou o executável ou a reserva")
	}
}

func TestOutroPublicadorProtegeReservaCompartilhada(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "tars")
	if err := os.WriteFile(exe, []byte("original"), 0700); err != nil {
		t.Fatal(err)
	}
	trava, err := travarExecutavel(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer trava.Close()
	info, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := guardarReserva(exe, info); err != nil {
		t.Fatal(err)
	}
	limparReserva(exe)
	if err := Trocar(exe, bytes.Repeat([]byte("n"), 1024)); err == nil {
		t.Fatal("segundo publicador aceito")
	}
	if lerExe(t, exe) != "original" || lerExe(t, exe+".antigo") != "original" {
		t.Fatal("outro processo alterou a publicação em curso")
	}
}
