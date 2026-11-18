package dados

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// BibliotecaMu impede que o backup copie arquivos de uma versão ainda sem commit.
var BibliotecaMu sync.Mutex

func backupBiblioteca(dirDados, dirBackup string) error {
	origem := filepath.Join(dirDados, "biblioteca")
	if _, err := os.Stat(origem); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	staging, err := os.MkdirTemp(dirBackup, ".biblioteca-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := filepath.WalkDir(origem, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("link simbólico na biblioteca")
		}
		rel, err := filepath.Rel(origem, p)
		if err != nil {
			return err
		}
		alvo := filepath.Join(staging, rel)
		if d.IsDir() {
			return DiretorioPrivado(alvo)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("arquivo especial na biblioteca")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(alvo, b, 0600); err != nil {
			return err
		}
		return RestringirArquivo(alvo)
	}); err != nil {
		return err
	}
	nome := "biblioteca-" + strings.ReplaceAll(Hoje(), "-", "")
	destino := filepath.Join(dirBackup, nome)
	antigo := destino + ".anterior"
	if _, err := os.Stat(destino); err == nil {
		if err := os.Rename(destino, antigo); err != nil {
			return err
		}
	}
	if err := os.Rename(staging, destino); err != nil {
		os.Rename(antigo, destino)
		return err
	}
	entradas, err := os.ReadDir(dirBackup)
	if err != nil {
		return err
	}
	for _, e := range entradas {
		data, prefixo := strings.CutPrefix(e.Name(), "biblioteca-")
		_, dataErr := time.Parse("20060102", strings.TrimSuffix(data, ".anterior"))
		if e.IsDir() && prefixo && dataErr == nil && e.Name() != nome {
			if err := os.RemoveAll(filepath.Join(dirBackup, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
