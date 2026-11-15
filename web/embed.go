// Package web expõe os arquivos da interface (templates e estáticos)
// embutidos no binário.
package web

import "embed"

//go:embed templates/*.html
var Templates embed.FS

// TemplatesPainel são as páginas do painel público da chefe (só leitura).
//
//go:embed templates/painel/*.html
var TemplatesPainel embed.FS

//go:embed static/htmx.min.js static/tars.css static/tars.js static/tema.js static/icones.svg static/atkinson-next.ttf static/atkinson-mono.ttf static/OFL-atkinson-next.txt static/OFL-atkinson-mono.txt
var Static embed.FS
