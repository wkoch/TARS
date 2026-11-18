//go:build !linux && !windows

package arquivolocal

import "os"

func PublicarNovo(temporario, destino string) error {
	return os.Link(temporario, destino)
}
