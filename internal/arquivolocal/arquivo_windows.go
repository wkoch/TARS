package arquivolocal

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func travar(f *os.File) error {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrEmUso
	}
	return err
}

// PublicarNovo move no mesmo volume. Sem MOVEFILE_REPLACE_EXISTING, o Windows
// recusa um nome ocupado, inclusive em volumes que não suportam hard links.
func PublicarNovo(temporario, destino string) error {
	de, err := caminhoWin32(temporario)
	if err != nil {
		return err
	}
	para, err := caminhoWin32(destino)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(de, para, windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &os.LinkError{Op: "publicar", Old: temporario, New: destino, Err: err}
	}
	return nil
}

func caminhoWin32(nome string) (*uint16, error) {
	p, err := filepath.Abs(nome)
	if err != nil {
		return nil, err
	}
	// A API Win32 recebe o caminho estendido, inclusive para destinos UNC.
	if !strings.HasPrefix(p, "\\\\?\\") && !strings.HasPrefix(p, "\\\\.\\") {
		if strings.HasPrefix(p, "\\\\") {
			p = "\\\\?\\UNC\\" + p[2:]
		} else {
			p = "\\\\?\\" + p
		}
	}
	return windows.UTF16PtrFromString(p)
}
