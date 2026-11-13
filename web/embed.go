// Package web expõe os arquivos da interface (templates e estáticos)
// embutidos no binário.
package web

import "embed"

//go:embed templates/*.html
var Templates embed.FS

//go:embed static/htmx.min.js static/tars.css static/tars.js
var Static embed.FS
