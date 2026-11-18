//go:build !windows

package arquivolocal

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func travar(f *os.File) error {
	for {
		err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if errors.Is(err, unix.EWOULDBLOCK) {
			return ErrEmUso
		}
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}
