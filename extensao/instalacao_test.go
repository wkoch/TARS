package extensao

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestInstalaEAtualizaExtensaoNaMesmaPasta(t *testing.T) {
	base := t.TempDir()
	pasta, err := InstalarNaBase(base)
	if err != nil || pasta != filepath.Join(base, "Extensão") {
		t.Fatalf("instalação em %q: %v", pasta, err)
	}
	esperados, err := arquivos.ReadDir(".")
	if err != nil || len(esperados) != 6 {
		t.Fatalf("pacote da extensão: %v, %v", esperados, err)
	}
	entradas, err := os.ReadDir(pasta)
	if err != nil || len(entradas) != len(esperados) {
		t.Fatalf("conteúdo instalado: %v, %v", entradas, err)
	}
	manifesto := filepath.Join(pasta, "manifest.json")
	marca := time.Unix(1600000000, 0)
	if err := os.Chtimes(manifesto, marca, marca); err != nil {
		t.Fatal(err)
	}
	// Arquivo alterado com o mesmo tamanho, arquivo ausente e arquivo do usuário.
	js, _ := arquivos.ReadFile("servico.js")
	if err := os.WriteFile(filepath.Join(pasta, "servico.js"), bytes.Repeat([]byte{'x'}, len(js)), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(pasta, "icone-128.png")); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(pasta, "anotacao.txt")
	if err := os.WriteFile(extra, []byte("minha"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := InstalarNaBase(base); err != nil {
			t.Fatal(err)
		}
		for _, e := range esperados {
			b, _ := arquivos.ReadFile(e.Name())
			atual, err := os.ReadFile(filepath.Join(pasta, e.Name()))
			if err != nil || !bytes.Equal(b, atual) {
				t.Fatalf("arquivo %s diverge do executável: %v", e.Name(), err)
			}
		}
		if info, err := os.Stat(manifesto); err != nil || !info.ModTime().Equal(marca) {
			t.Fatalf("manifesto idêntico reescrito: %v, %v", info, err)
		}
		if b, err := os.ReadFile(extra); err != nil || string(b) != "minha" {
			t.Fatalf("arquivo alheio alterado: %q, %v", b, err)
		}
	}
}

func TestExtensaoRecusaPastaOuArquivoIncompativel(t *testing.T) {
	base := t.TempDir()
	pasta := filepath.Join(base, nomePasta)
	if err := os.WriteFile(pasta, []byte("preservar"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstalarNaBase(base); err == nil {
		t.Fatal("aceitou caminho da extensão ocupado por arquivo")
	}
	base = t.TempDir()
	pasta, err := InstalarNaBase(base)
	if err != nil {
		t.Fatal(err)
	}
	js := filepath.Join(pasta, "conteudo.js")
	if err := os.WriteFile(js, []byte("versao anterior"), 0644); err != nil {
		t.Fatal(err)
	}
	manifesto := filepath.Join(pasta, "manifest.json")
	if err := os.Remove(manifesto); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(manifesto, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := InstalarNaBase(base); err == nil {
		t.Fatal("aceitou pasta no lugar do manifesto")
	}
	if b, err := os.ReadFile(js); err != nil || string(b) != "versao anterior" {
		t.Fatalf("alterou um recurso antes de conferir o conjunto: %q, %v", b, err)
	}
}

func TestExtensaoRecusaLinkParaOutraPasta(t *testing.T) {
	base, fora := t.TempDir(), t.TempDir()
	if err := os.Symlink(fora, filepath.Join(base, nomePasta)); err != nil {
		t.Skipf("o sistema não permite criar o link do teste: %v", err)
	}
	if _, err := InstalarNaBase(base); err == nil {
		t.Fatal("aceitou instalar em pasta redirecionada")
	}
	if entradas, err := os.ReadDir(fora); err != nil || len(entradas) != 0 {
		t.Fatalf("escrita fora da instalação: %v, %v", entradas, err)
	}
}

func TestExtensaoRecuperaArquivosAoFalharDuranteTroca(t *testing.T) {
	base := t.TempDir()
	raiz, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer raiz.Close()
	for _, d := range []string{nomePasta, "preparada"} {
		if err := raiz.Mkdir(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for n, v := range map[string]string{
		"Extensão/servico.js": "antigo", "Extensão/manifest.json": "anterior",
		"preparada/opcoes.js": "novo", "preparada/servico.js": "atualizado",
	} {
		if err := raiz.WriteFile(n, []byte(v), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := publicar(raiz, "preparada", []string{"opcoes.js", "servico.js", "manifest.json"}); err == nil {
		t.Fatal("publicou lote incompleto")
	}
	for n, v := range map[string]string{"servico.js": "antigo", "manifest.json": "anterior"} {
		if b, err := raiz.ReadFile(filepath.Join(nomePasta, n)); err != nil || string(b) != v {
			t.Fatalf("falha ao restaurar %s: %q, %v", n, b, err)
		}
	}
	if _, err := raiz.Stat("Extensão/opcoes.js"); !os.IsNotExist(err) {
		t.Fatalf("arquivo novo sobreviveu à reversão: %v", err)
	}
}
