// Package arquivolocal reúne operações do sistema de arquivos que precisam
// arbitrar acessos de processos diferentes no Windows e no Linux.
package arquivolocal

import (
	"errors"
	"os"
	"path/filepath"
)

var ErrEmUso = errors.New("a pasta de dados está em uso por outro processo do TARS")

// Travar mantém a reserva até fechar o arquivo ou o processo terminar.
// O arquivo vazio permanece no disco para que todos disputem o mesmo objeto.
func Travar(dir, nome string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return abrirTrava(filepath.Join(dir, nome), os.O_CREATE|os.O_RDWR)
}

// TravarExistente permite recolher um temporário abandonado sem recriar
// arquivos que outro processo já terminou de remover.
func TravarExistente(caminho string) (*os.File, error) {
	return abrirTrava(caminho, os.O_RDWR)
}

func abrirTrava(caminho string, flags int) (*os.File, error) {
	f, err := os.OpenFile(caminho, flags, 0600)
	if err != nil {
		return nil, err
	}
	if err := travar(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
