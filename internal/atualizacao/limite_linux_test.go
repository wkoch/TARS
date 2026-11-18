package atualizacao

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestFalhaDeEscritaPreservaExecutavel(t *testing.T) {
	const variavel = "TARS_TESTE_LIMITE_ARQUIVO"
	if exe := os.Getenv(variavel); exe != "" {
		var anterior unix.Rlimit
		if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &anterior); err != nil {
			t.Fatal(err)
		}
		signal.Ignore(unix.SIGXFSZ)
		limite := anterior
		limite.Cur = 512
		if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &limite); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &anterior); err != nil {
				t.Error(err)
			}
			signal.Reset(unix.SIGXFSZ)
		}()
		if err := Trocar(exe, bytes.Repeat([]byte("n"), 2048)); !errors.Is(err, unix.EFBIG) {
			t.Fatalf("a escrita parcial deveria exceder o limite do processo: %v", err)
		}
		return
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "tars")
	if err := os.WriteFile(exe, []byte("original"), 0700); err != nil {
		t.Fatal(err)
	}
	proprio, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), proprio, "-test.run=^TestFalhaDeEscritaPreservaExecutavel$")
	cmd.Env = append(os.Environ(), variavel+"="+exe)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("escrita com limite local: %v, %s", err, b)
	}
	if temps, err := filepath.Glob(filepath.Join(dir, ".tars-atualizacao-*")); err != nil || len(temps) != 0 || lerExe(t, exe) != "original" {
		t.Fatal("a falha deixou temporário, alterou ou removeu o executável", temps, err)
	}
}
