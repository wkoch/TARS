package invariantes_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func listarGo(t *testing.T) []string {
	t.Helper()
	var arquivos []string
	raiz := ".."
	err := filepath.Walk(raiz, func(caminho string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == ".trail" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(caminho, ".go") && !strings.HasSuffix(caminho, "_test.go") {
			arquivos = append(arquivos, caminho)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return arquivos
}

func conteudo(t *testing.T, caminho string) string {
	t.Helper()
	b, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSemEnvioParaFora(t *testing.T) {
	for _, arq := range listarGo(t) {
		c := conteudo(t, arq)
		if strings.Contains(c, "net/smtp") {
			t.Errorf("%s: proibido net/smtp (regra 1)", arq)
		}
	}
}

func TestImapSomenteLeitura(t *testing.T) {
	proibidos := []string{".Store(", ".Copy(", ".Move(", ".Expunge(", ".Append(", ".Create(", ".Delete(", ".Rename(", ".Subscribe("}
	for _, arq := range listarGo(t) {
		if !strings.Contains(arq, "fonte/imap") {
			continue
		}
		if strings.HasSuffix(arq, "_test.go") {
			continue
		}
		c := conteudo(t, arq)
		usaCliente := strings.Contains(c, "imapclient.")
		for _, p := range proibidos {
			for _, linha := range strings.Split(c, "\n") {
				l := strings.TrimSpace(linha)
				if strings.HasPrefix(l, "//") {
					continue
				}
				if !strings.Contains(l, p) {
					continue
				}
				if usaCliente && (strings.Contains(l, "cl.c.") || strings.Contains(l, ".c.")) {
					t.Errorf("%s: proibido %s (regra 2), linha: %s", arq, p, l)
				} else if strings.Contains(l, "client.") || strings.Contains(l, "Client.") {
					t.Errorf("%s: proibido %s (regra 2), linha: %s", arq, p, l)
				}
			}
		}
		if strings.Contains(c, "Select(") && !strings.Contains(c, "ReadOnly: true") {
			t.Errorf("%s: Select sem ReadOnly: true (regra 2)", arq)
		}
	}
}

func TestSomenteLocalhost(t *testing.T) {
	for _, arq := range listarGo(t) {
		c := conteudo(t, arq)
		for _, linha := range strings.Split(c, "\n") {
			l := strings.TrimSpace(linha)
			if strings.HasPrefix(l, "//") {
				continue
			}
			temEscuta := strings.Contains(l, "net.Listen(") || strings.Contains(l, "ListenAndServe(")
			if !temEscuta {
				continue
			}
			if strings.Contains(l, `"127.0.0.1`) || strings.Contains(l, `"localhost`) {
				continue
			}
			if strings.Contains(l, `"0.0.0.0`) || strings.Contains(l, `":"`) || strings.Contains(l, `":787`) {
				t.Errorf("%s: escuta fora de 127.0.0.1 (regra 3), linha: %s", arq, l)
			}
		}
	}
}
