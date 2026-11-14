package dados

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func Backup(db *sql.DB, dirDados string, manter int) error {
	BibliotecaMu.Lock()
	defer BibliotecaMu.Unlock()
	dir := filepath.Join(dirDados, "backups")
	if err := DiretorioPrivado(dir); err != nil {
		return fmt.Errorf("criar pasta de backups: %w", err)
	}
	nome := strings.NewReplacer("-", "", ":", "").Replace(Agora()[:16])
	arquivo := "tars-" + nome + ".db"
	destino := filepath.Join(dir, arquivo)
	if _, err := os.Stat(destino); err == nil {
		destino = filepath.Join(dir, "tars-"+strings.NewReplacer("-", "", ":", "").Replace(Agora()[:19])+".db")
	}
	if _, err := db.Exec(`VACUUM INTO ?`, destino); err != nil {
		return fmt.Errorf("gerar backup: %w", err)
	}
	if err := RestringirArquivo(destino); err != nil {
		return err
	}
	if err := backupBiblioteca(dirDados, dir); err != nil {
		return err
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
	var baks []string
	for _, e := range entradas {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, "tars-") && strings.HasSuffix(n, ".db") {
			baks = append(baks, filepath.Join(dir, n))
		}
	}
	sort.Strings(baks)
	for len(baks) > manter {
		velho := baks[0]
		baks = baks[1:]
		if err := os.Remove(velho); err != nil {
			return fmt.Errorf("apagar backup antigo: %w", err)
		}
	}
	return nil
}
