package dados

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tars/internal/sqliteuri"
)

func Backup(db *sql.DB, dirDados string, manter int) error {
	BibliotecaMu.Lock()
	defer BibliotecaMu.Unlock()
	dir := filepath.Join(dirDados, "backups")
	if err := DiretorioPrivado(dir); err != nil {
		return fmt.Errorf("criar pasta de backups: %w", err)
	}
	staging, err := os.MkdirTemp(dir, ".tars-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := DiretorioPrivado(staging); err != nil {
		return err
	}
	temporario := filepath.Join(staging, "tars.db")
	if _, err := db.Exec(`VACUUM INTO ?`, temporario); err != nil {
		return fmt.Errorf("gerar backup: %w", err)
	}
	if err := RestringirArquivo(temporario); err != nil {
		return err
	}
	// Restaurar um snapshot automático preserva a senha, mas exige nova sessão.
	uri, err := sqliteuri.Arquivo(temporario)
	if err != nil {
		return err
	}
	copia, err := sql.Open("sqlite", uri)
	if err != nil {
		return err
	}
	_, err = copia.Exec(`PRAGMA secure_delete=ON;
		DELETE FROM config WHERE chave GLOB 'acesso.sessao.*' OR chave = 'acesso.segredo'`)
	if err := errors.Join(err, copia.Close()); err != nil {
		return fmt.Errorf("remover sessões do backup: %w", err)
	}
	if err := backupBiblioteca(dirDados, dir); err != nil {
		return err
	}
	destino := filepath.Join(dir, "tars-"+time.Now().UTC().Format("20060102T150405.000000000")+".db")
	if _, err := os.Lstat(destino); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("já existe um backup com esse nome")
	}
	if err := os.Rename(temporario, destino); err != nil {
		return fmt.Errorf("publicar backup: %w", err)
	}
	return podar(dir, manter)
}

func podar(dir string, manter int) error {
	if manter < 1 {
		manter = 1
	}
	entradas, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("listar backups: %w", err)
	}
	type copia struct {
		caminho string
		data    time.Time
	}
	var baks []copia
	for _, e := range entradas {
		if data, ok := DataBackupAutomatico(e.Name()); ok && e.Type().IsRegular() {
			baks = append(baks, copia{filepath.Join(dir, e.Name()), data})
		}
	}
	sort.SliceStable(baks, func(i, j int) bool { return baks[i].data.Before(baks[j].data) })
	for len(baks) > manter {
		velho := baks[0]
		baks = baks[1:]
		if err := os.Remove(velho.caminho); err != nil {
			return fmt.Errorf("apagar backup antigo: %w", err)
		}
	}
	return nil
}

// DataBackupAutomatico reconhece os nomes do snapshot atual e das versões anteriores.
func DataBackupAutomatico(nome string) (time.Time, bool) {
	stamp, ok := strings.CutPrefix(nome, "tars-")
	if !ok {
		return time.Time{}, false
	}
	stamp, ok = strings.CutSuffix(stamp, ".db")
	if ok {
		for _, formato := range []string{"20060102T150405.000000000", "20060102T150405", "20060102T1504", "20060102-1504"} {
			if data, err := time.Parse(formato, stamp); err == nil && data.Format(formato) == stamp {
				return data, true
			}
		}
	}
	return time.Time{}, false
}
