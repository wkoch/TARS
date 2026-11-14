package dados

import (
	"os"
	"runtime"
)

func DiretorioPrivado(caminho string) error {
	if err := os.MkdirAll(caminho, 0o700); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Chmod(caminho, 0o700)
	}
	return nil
}
func RestringirArquivo(caminho string) error {
	if runtime.GOOS != "windows" {
		return os.Chmod(caminho, 0o600)
	}
	return nil
}
