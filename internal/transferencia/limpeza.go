package transferencia

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"tars/internal/acesso"
)

var pastaBiblioteca = regexp.MustCompile(`^biblioteca(/[1-9][0-9]*){0,2}$`)

// LimparPrevias preserva pendências e sessões ativas. Somente a abertura, com
// a posse da pasta e antes dos uploads, pode recolher extrações incompletas.
func LimparPrevias(dir string, db *sql.DB, agora time.Time, naAbertura bool) error {
	pendenciaMu.Lock()
	defer pendenciaMu.Unlock()
	pendente, err := Pendente(dir)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(dir, "restauracao.json")); !errors.Is(err, os.ErrNotExist) {
		return err // o próximo ciclo de recuperação precisa dos arquivos do diário
	}
	caminho := filepath.Join(dir, ".importacoes")
	info, err := os.Lstat(caminho)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("pasta de prévias inválida")
	}
	raiz, err := os.OpenRoot(caminho)
	if err != nil {
		return err
	}
	defer raiz.Close()
	entradas, err := fs.ReadDir(raiz.FS(), ".")
	if err != nil || len(entradas) == 0 {
		return err
	}
	ativas, err := acesso.SessoesAtivas(db, agora)
	if err != nil {
		return err
	}
	for _, entrada := range entradas {
		id := entrada.Name()
		if !entrada.IsDir() || !idValido.MatchString(id) || id == pendente.ID {
			continue
		}
		arquivos, err := fs.ReadDir(raiz.FS(), id)
		if err != nil {
			return err
		}
		descartar, err := previaAbandonada(arquivos, ativas, agora, naAbertura)
		if err != nil {
			return err
		}
		if !descartar {
			continue
		}
		conhecida, err := bibliotecaDaPrevia(raiz.FS(), id)
		if err != nil {
			return err
		}
		if conhecida {
			if err := raiz.RemoveAll(id); err != nil {
				return err
			}
		}
	}
	return nil
}

func previaAbandonada(arquivos []fs.DirEntry, ativas map[string]bool, agora time.Time, naAbertura bool) (bool, error) {
	var preparado fs.DirEntry
	var referencia string
	for _, arquivo := range arquivos {
		nome := arquivo.Name()
		switch {
		case nome == "biblioteca" && arquivo.IsDir():
		case !arquivo.Type().IsRegular():
			return false, nil
		case nome == "preparado.json":
			preparado = arquivo
		case nome == "tars.db" || nome == "tars.db-journal" || nome == "tars.db-wal" || nome == "tars.db-shm":
		case strings.HasPrefix(nome, "sessao-") && referenciaValida.MatchString(nome[len("sessao-"):]):
			if referencia != "" {
				return false, nil
			}
			referencia = nome[len("sessao-"):]
		default:
			id, ok := strings.CutPrefix(nome, "preparado.json.")
			id, temporario := strings.CutSuffix(id, ".tmp")
			if !ok || !temporario || !idValido.MatchString(id) {
				return false, nil
			}
		}
	}
	if preparado == nil {
		return naAbertura, nil
	}
	if referencia != "" {
		return !ativas[referencia], nil
	}
	// Prévias de versões anteriores não têm referência de sessão.
	info, err := preparado.Info()
	if err != nil {
		return false, err
	}
	return !agora.Before(info.ModTime().Add(acesso.Validade)), nil
}

// Uma pasta ou documento colocado manualmente no diretório privado não é
// descarte automático. A caminhada só é necessária antes de remover a cópia.
func bibliotecaDaPrevia(raiz fs.FS, id string) (bool, error) {
	pasta := id + "/biblioteca"
	if _, err := fs.Stat(raiz, pasta); errors.Is(err, fs.ErrNotExist) {
		return true, nil
	} else if err != nil {
		return false, err
	}
	conhecida := true
	err := fs.WalkDir(raiz, pasta, func(p string, entrada fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		nome := strings.TrimPrefix(p, id+"/")
		if entrada.IsDir() && pastaBiblioteca.MatchString(nome) || entrada.Type().IsRegular() && caminhoBiblioteca.MatchString(nome) {
			return nil
		}
		conhecida = false
		return fs.SkipAll
	})
	return conhecida, err
}
