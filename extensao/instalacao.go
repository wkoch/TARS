// Package extensao distribui o leitor do navegador junto ao executável do TARS.
package extensao

import (
	"bytes"
	"crypto/rand"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"tars/internal/arquivolocal"
)

//go:embed conteudo.js servico.js opcoes.html opcoes.js icone-128.png manifest.json
var arquivos embed.FS

const nomePasta = "Extensão"

// Instalar prepara a pasta que o usuário carrega no navegador. O caminho continua
// disponível na Configuração mesmo se a pasta da instalação estiver sem escrita.
func Instalar() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return instalarNaBase(filepath.Dir(exe))
}

func instalarNaBase(base string) (string, error) {
	pasta := filepath.Join(base, nomePasta)
	raiz, err := os.OpenRoot(base)
	if err != nil {
		return pasta, err
	}
	defer raiz.Close()
	info, err := raiz.Lstat(nomePasta)
	if errors.Is(err, fs.ErrNotExist) {
		if err := raiz.Mkdir(nomePasta, 0755); err != nil && !errors.Is(err, fs.ErrExist) {
			return pasta, err
		}
		info, err = raiz.Lstat(nomePasta)
	}
	if err != nil {
		return pasta, err
	}
	if !info.IsDir() {
		return pasta, fmt.Errorf("%s precisa ser uma pasta da instalação", pasta)
	}
	destino, err := raiz.OpenRoot(nomePasta)
	if err != nil {
		return pasta, err
	}
	defer destino.Close()
	mudancas, err := arquivosDiferentes(destino)
	if err != nil || len(mudancas) == 0 {
		return pasta, err
	}
	trava, err := arquivolocal.Travar(base, ".tars-extensao.lock")
	if err != nil {
		return pasta, err
	}
	defer trava.Close()
	mudancas, err = arquivosDiferentes(destino)
	if err != nil || len(mudancas) == 0 {
		return pasta, err
	}
	// Prepara todos os arquivos antes de trocar o primeiro. Publicar o manifesto
	// por último permite carregar uma instalação nova assim que ela está completa.
	tmp := ".tars-" + rand.Text()
	if err := raiz.Mkdir(tmp, 0700); err != nil {
		return pasta, err
	}
	defer raiz.RemoveAll(tmp)
	for _, nome := range mudancas {
		b, err := arquivos.ReadFile(nome)
		if err != nil {
			return pasta, err
		}
		if err := raiz.WriteFile(filepath.Join(tmp, nome), b, 0644); err != nil {
			return pasta, err
		}
	}
	return pasta, publicar(raiz, tmp, mudancas)
}

func publicar(raiz *os.Root, tmp string, mudancas []string) error {
	// Um navegador ou antivírus pode manter um arquivo aberto no Windows.
	// Se uma troca falhar, recompõe inclusive os arquivos já publicados.
	var trocados []string
	anteriores := make(map[string]bool)
	var err error
	for _, nome := range mudancas {
		alvo := filepath.Join(nomePasta, nome)
		err = raiz.Rename(alvo, filepath.Join(tmp, nome+".anterior"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			break
		}
		anteriores[nome] = err == nil
		if err = raiz.Rename(filepath.Join(tmp, nome), alvo); err != nil {
			if anteriores[nome] {
				err = errors.Join(err, raiz.Rename(filepath.Join(tmp, nome+".anterior"), alvo))
			}
			break
		}
		trocados = append(trocados, nome)
	}
	if err != nil {
		for i := len(trocados) - 1; i >= 0; i-- {
			nome := trocados[i]
			alvo := filepath.Join(nomePasta, nome)
			if anteriores[nome] {
				err = errors.Join(err, raiz.Rename(filepath.Join(tmp, nome+".anterior"), alvo))
			} else {
				err = errors.Join(err, raiz.Remove(alvo))
			}
		}
	}
	return err
}

func arquivosDiferentes(destino *os.Root) ([]string, error) {
	var mudancas []string
	for _, nome := range []string{"conteudo.js", "servico.js", "opcoes.html", "opcoes.js", "icone-128.png", "manifest.json"} {
		b, err := arquivos.ReadFile(nome)
		if err != nil {
			return nil, err
		}
		info, err := destino.Lstat(nome)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, err
		case !info.Mode().IsRegular():
			return nil, fmt.Errorf("%s precisa ser um arquivo comum", filepath.Join(destino.Name(), nome))
		case info.Size() == int64(len(b)):
			f, err := destino.Open(nome)
			if err != nil {
				return nil, err
			}
			atual, err := io.ReadAll(io.LimitReader(f, int64(len(b))+1))
			f.Close()
			if err != nil {
				return nil, err
			}
			if bytes.Equal(atual, b) {
				continue
			}
		}
		mudancas = append(mudancas, nome)
	}
	return mudancas, nil
}
