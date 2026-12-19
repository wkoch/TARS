// Package web embute os arquivos montados pelo Vite no executável.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var arquivos embed.FS

func Arquivos() fs.FS {
	f, err := fs.Sub(arquivos, "dist")
	if err != nil {
		panic(err)
	}
	return f
}
