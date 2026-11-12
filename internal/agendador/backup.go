package agendador

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func lerBackups(dir string) ([]time.Time, error) {
	pasta := filepath.Join(dir, "backups")
	entradas, err := os.ReadDir(pasta)
	if err != nil {
		return nil, err
	}
	var tempos []time.Time
	for _, e := range entradas {
		n := e.Name()
		if e.IsDir() || !strings.HasPrefix(n, "tars-") || !strings.HasSuffix(n, ".db") {
			continue
		}
		if info, err := e.Info(); err == nil {
			tempos = append(tempos, info.ModTime())
		}
	}
	sort.Slice(tempos, func(i, j int) bool { return tempos[i].Before(tempos[j]) })
	return tempos, nil
}
