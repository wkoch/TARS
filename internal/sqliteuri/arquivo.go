// Package sqliteuri representa caminhos locais como nomes de arquivo do SQLite.
package sqliteuri

import (
	"net/url"
	"path/filepath"
)

func Arquivo(caminho string) (string, error) {
	if caminho == ":memory:" {
		return "file::memory:", nil
	}
	absoluto, err := filepath.Abs(caminho)
	if err != nil {
		return "", err
	}
	p := filepath.ToSlash(absoluto)
	if len(p) > 1 && p[1] == ':' {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	return u.String(), nil
}
