package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	webfs "tars/web"
)

// Todo formulário comum (sem htmx) que faz POST precisa do campo csrf: a
// página manda Referrer-Policy no-referrer, então o navegador envia
// Origin: null e a conferência pela origem não salva o envio.
func TestFormulariosPostTemCSRF(t *testing.T) {
	abre := regexp.MustCompile(`<form\b[^>]*>`)
	for _, raiz := range []fs.FS{webfs.Templates, webfs.TemplatesPainel} {
		err := fs.WalkDir(raiz, ".", func(caminho string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(caminho, ".html") {
				return err
			}
			b, err := fs.ReadFile(raiz, caminho)
			if err != nil {
				return err
			}
			s := string(b)
			for _, m := range abre.FindAllStringIndex(s, -1) {
				tag := s[m[0]:m[1]]
				if !strings.Contains(tag, `method="post"`) || strings.Contains(tag, "hx-") {
					continue
				}
				fim := strings.Index(s[m[1]:], "</form>")
				if fim < 0 {
					fim = len(s) - m[1]
				}
				if !strings.Contains(s[m[1]:m[1]+fim], `name="csrf"`) {
					linha := strings.Count(s[:m[0]], "\n") + 1
					t.Errorf("%s:%d: formulário POST sem campo csrf: %s", caminho, linha, tag)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
