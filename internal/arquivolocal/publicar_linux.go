package arquivolocal

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// PublicarNovo torna um temporário completo visível sob destino sem sobrescrever
// um nome existente. O chamador limpa o temporário, inclusive em caso de falha.
func PublicarNovo(temporario, destino string) error {
	err := unix.Renameat2(unix.AT_FDCWD, temporario, unix.AT_FDCWD, destino, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.EOPNOTSUPP) {
		return os.Link(temporario, destino)
	}
	if err != nil {
		return &os.LinkError{Op: "publicar", Old: temporario, New: destino, Err: err}
	}
	return nil
}
