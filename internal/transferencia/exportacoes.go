package transferencia

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"tars/internal/arquivolocal"
)

const prefixoExportacao = ".tars-exportacao-"

// LimparExportacoesInterrompidas também pode rodar enquanto outra pasta de
// dados ou o gerador de demonstração exporta para o mesmo destino.
func LimparExportacoesInterrompidas(dir string) error {
	entradas, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entrada := range entradas {
		id, ok := strings.CutPrefix(entrada.Name(), prefixoExportacao)
		if !ok || !entrada.IsDir() || !idValido.MatchString(id) {
			continue
		}
		pasta := filepath.Join(dir, entrada.Name())
		// O publicador só cria pacote.tmp depois de obter a trava.
		arquivos, err := os.ReadDir(pasta)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		// ReadDir ordena por nome. Conteúdo alheio protege a pasta inteira.
		if len(arquivos) != 2 || arquivos[0].Name() != "pacote.tmp" || arquivos[1].Name() != "uso.lock" ||
			!arquivos[0].Type().IsRegular() || !arquivos[1].Type().IsRegular() {
			continue
		}
		caminhoTrava := filepath.Join(pasta, "uso.lock")
		info, err := arquivos[1].Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Size() != 0 {
			continue
		}
		trava, err := arquivolocal.TravarExistente(caminhoTrava)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, arquivolocal.ErrEmUso) {
			continue
		}
		if err != nil {
			return err
		}
		if err := encerrarExportacao(pasta, trava); err != nil {
			return err
		}
	}
	return nil
}

func encerrarExportacao(pasta string, trava *os.File) error {
	remover := func(caminho string) error {
		err := os.Remove(caminho)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := errors.Join(remover(filepath.Join(pasta, "pacote.tmp")), trava.Close()); err != nil {
		return err
	}
	// Remove apenas os dois nomes do protocolo e o diretório se estiver vazio.
	return errors.Join(remover(trava.Name()), remover(pasta))
}
