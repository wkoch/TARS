package transferencia

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestZIPDisponivelSomenteDepoisDeConcluido(t *testing.T) {
	segmento := strings.Repeat("cópias-", 12)
	dir := filepath.Join(t.TempDir(), segmento, segmento, segmento)
	backups := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backups, 0700); err != nil {
		t.Fatal(err)
	}
	destino := filepath.Join(backups, "saida.zip")
	var modelo bytes.Buffer
	z := zip.NewWriter(&modelo)
	w, err := z.Create("documento.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "conteúdo fictício"); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	inicio := modelo.Len() / 2
	escrever := func(w io.Writer) error {
		if _, err := w.Write(modelo.Bytes()[:inicio]); err != nil {
			return err
		}
		if err := LimparExportacoesInterrompidas(backups); err != nil {
			return err
		}
		if nomes, err := ListarBackups(dir); err != nil || len(nomes) != 0 {
			t.Errorf("listagem durante a escrita: %v, %v", nomes, err)
		}
		if _, err := os.Stat(destino); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("destino visível durante a escrita: %v", err)
		}
		_, err := w.Write(modelo.Bytes()[inicio:])
		return err
	}
	if err := publicarZIP(destino, escrever); err != nil {
		t.Fatal(err)
	}
	nomes, err := ListarBackups(dir)
	if err != nil || len(nomes) != 1 || nomes[0] != "saida.zip" {
		t.Fatal(nomes, err)
	}
	leitor, err := zip.OpenReader(destino)
	if err != nil {
		t.Fatal(err)
	}
	defer leitor.Close()
	if len(leitor.File) != 1 || leitor.File[0].Name != "documento.txt" {
		t.Fatal("pacote publicado incompleto")
	}
}

func TestLimparZIPInterrompidoAposQuedaDoProcesso(t *testing.T) {
	const variavel = "TARS_TESTE_EXPORTACAO_INCOMPLETA"
	if destino := os.Getenv(variavel); destino != "" {
		err := publicarZIP(destino, func(w io.Writer) error {
			if _, err := io.WriteString(w, "incompleto"); err != nil {
				return err
			}
			os.Exit(21)
			return nil
		})
		t.Fatal("a interrupção deveria preceder o retorno", err)
	}
	dir := t.TempDir()
	parent := filepath.Join(dir, "backups")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestLimparZIPInterrompidoAposQuedaDoProcesso$")
	cmd.Env = append(os.Environ(), variavel+"="+filepath.Join(parent, "saida.zip"))
	if b, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 21 {
		t.Fatalf("interrupção do escritor: %v, %s", err, b)
	}
	if nomes, err := ListarBackups(dir); err != nil || len(nomes) != 0 {
		t.Fatal("após a queda, a listagem deve ficar vazia", nomes, err)
	}
	entradas, err := os.ReadDir(parent)
	if err != nil || len(entradas) != 1 {
		t.Fatal("esperava o rascunho interrompido", entradas, err)
	}
	if err := LimparExportacoesInterrompidas(parent); err != nil {
		t.Fatal(err)
	}
	if entradas, err := os.ReadDir(parent); err != nil || len(entradas) != 0 {
		t.Fatal("rascunho não recolhido", entradas, err)
	}
}

func TestZIPFalhaOuDisputaPreservaCopiaDoDono(t *testing.T) {
	dir := t.TempDir()
	destino := filepath.Join(dir, "manual.zip")
	falha := errors.New("falha de gravação simulada")
	err := publicarZIP(destino, func(w io.Writer) error {
		_, _ = io.WriteString(w, "parcial")
		return falha
	})
	if !errors.Is(err, falha) {
		t.Fatal(err)
	}
	if es, err := os.ReadDir(dir); err != nil || len(es) != 0 {
		t.Fatal("falha publicou ou conservou temporário", es, err)
	}
	// Outro escritor ocupa o destino depois da conferência inicial.
	err = publicarZIP(destino, func(w io.Writer) error {
		if _, err := io.WriteString(w, "cópia concorrente"); err != nil {
			return err
		}
		return os.WriteFile(destino, []byte("cópia existente"), 0600)
	})
	if !errors.Is(err, os.ErrExist) {
		t.Fatal("a disputa precisa recusar a publicação", err)
	}
	if err := publicarZIP(destino, func(io.Writer) error {
		t.Error("não deve gravar se o destino já existe")
		return nil
	}); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(destino); err != nil || string(b) != "cópia existente" {
		t.Fatalf("a cópia existente mudou: %q, %v", b, err)
	}
}
