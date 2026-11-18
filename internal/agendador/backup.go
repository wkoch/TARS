package agendador

import (
	"os"
	"path/filepath"
	"sort"
	"time"

	"tars/internal/dados"
)

func lerBackups(dir string) ([]time.Time, error) {
	pasta := filepath.Join(dir, "backups")
	entradas, err := os.ReadDir(pasta)
	if err != nil {
		return nil, err
	}
	var tempos []time.Time
	for _, e := range entradas {
		if _, ok := dados.DataBackupAutomatico(e.Name()); !ok || !e.Type().IsRegular() {
			continue
		}
		if info, err := e.Info(); err == nil {
			tempos = append(tempos, info.ModTime())
		}
	}
	sort.Slice(tempos, func(i, j int) bool { return tempos[i].Before(tempos[j]) })
	return tempos, nil
}
