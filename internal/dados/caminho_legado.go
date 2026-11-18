package dados

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"

	"tars/internal/sqliteuri"
)

var escapeURI = regexp.MustCompile(`%[0-9a-fA-F]{2}`)

// Versões anteriores concatenavam o caminho à URI. Um TARS nesse outro
// arquivo pode conter o histórico ativo, mesmo quando o caminho literal existe.
func conferirCaminhoLegado(caminho string) error {
	antigo, _, _ := strings.Cut(caminho, "?")
	antigo, _, _ = strings.Cut(antigo, "#")
	antigo = escapeURI.ReplaceAllStringFunc(antigo, func(s string) string {
		c, _ := url.PathUnescape(s)
		return c
	})
	antigo, _, _ = strings.Cut(antigo, "\x00")
	if antigo == caminho || antigo == "" {
		return nil
	}
	info, err := os.Stat(antigo)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < 16 {
		return nil
	}
	if literal, err := os.Stat(caminho); err == nil && os.SameFile(literal, info) {
		return nil
	}
	f, err := os.Open(antigo)
	if err != nil {
		return err
	}
	var cabecalho [16]byte
	_, err = io.ReadFull(f, cabecalho[:])
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if string(cabecalho[:]) != "SQLite format 3\x00" {
		return nil
	}
	uri, err := sqliteuri.Arquivo(antigo)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", uri+"?mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)")
	if err != nil {
		return err
	}
	defer db.Close()
	var tabelas int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name IN ('schema_migracao','item','evento')`).Scan(&tabelas); err != nil {
		return err
	}
	if tabelas == 3 {
		return fmt.Errorf("há dados do TARS em %q, caminho usado pela versão anterior. Preserve essa instalação e restaure seu backup em uma pasta nova antes de continuar", antigo)
	}
	return nil
}
