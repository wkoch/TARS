// Package conversor converte arquivos locais em Markdown sem rede nem shell.
package conversor

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"golang.org/x/net/html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxTamanho = 50 << 20

func texto(b []byte) string {
	if utf8.Valid(b) {
		return strings.TrimPrefix(string(b), "\ufeff")
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}
func Converter(ctx context.Context, nome string, b []byte, pdftotext string) (md, aviso string, err error) {
	if len(b) > MaxTamanho {
		return "", "", fmt.Errorf("arquivo maior que 50 MB")
	}
	switch ext := strings.ToLower(filepath.Ext(nome)); ext {
	case ".md", ".markdown", ".txt":
		return texto(b), "", nil
	case ".html", ".htm":
		n, e := html.Parse(strings.NewReader(texto(b)))
		if e != nil {
			return "", "", e
		}
		return strings.TrimSpace(renderHTML(n)), "", nil
	case ".csv":
		m, e := converterCSV(texto(b))
		return m, "", e
	case ".docx":
		m, e := converterDOCX(b)
		return m, "", e
	case ".pdf":
		return converterPDF(ctx, b, pdftotext)
	default:
		return "", "", fmt.Errorf("formato não suportado: %s", ext)
	}
}
func tabela(linhas [][]string) string {
	if len(linhas) == 0 {
		return ""
	}
	cols := 0
	for _, r := range linhas {
		if len(r) > cols {
			cols = len(r)
		}
	}
	var b strings.Builder
	linha := func(r []string) {
		b.WriteString("|")
		for i := 0; i < cols; i++ {
			s := ""
			if i < len(r) {
				s = strings.ReplaceAll(strings.TrimSpace(r[i]), "|", "\\|")
				s = strings.ReplaceAll(s, "\n", "<br>")
			}
			b.WriteString(" " + s + " |")
		}
		b.WriteByte('\n')
	}
	linha(linhas[0])
	seps := make([]string, cols)
	for i := range seps {
		seps[i] = "---"
	}
	linha(seps)
	for _, r := range linhas[1:] {
		linha(r)
	}
	return b.String()
}
func converterCSV(s string) (string, error) {
	primeira := strings.SplitN(s, "\n", 2)[0]
	r := csv.NewReader(strings.NewReader(s))
	if strings.Count(primeira, ";") > strings.Count(primeira, ",") {
		r.Comma = ';'
	}
	r.FieldsPerRecord = -1
	var linhas [][]string
	for len(linhas) < 500 {
		l, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("CSV inválido: %w", err)
		}
		linhas = append(linhas, l)
	}
	return tabela(linhas), nil
}
func filhos(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(renderHTML(c))
	}
	return b.String()
}
func renderHTML(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Type != html.ElementNode {
		return filhos(n)
	}
	switch n.Data {
	case "script", "style", "nav", "header", "footer":
		return ""
	case "h1", "h2", "h3", "h4", "h5", "h6":
		v, _ := strconv.Atoi(n.Data[1:])
		return "\n\n" + strings.Repeat("#", v) + " " + strings.TrimSpace(filhos(n)) + "\n\n"
	case "p", "div", "section", "article":
		return "\n\n" + strings.TrimSpace(filhos(n)) + "\n\n"
	case "ul", "ol":
		return "\n" + filhos(n) + "\n"
	case "li":
		prefix := "- "
		if n.Parent != nil && n.Parent.Data == "ol" {
			prefix = "1. "
		}
		return prefix + strings.TrimSpace(filhos(n)) + "\n"
	case "strong", "b":
		return "**" + filhos(n) + "**"
	case "em", "i":
		return "_" + filhos(n) + "_"
	case "a":
		href := ""
		for _, a := range n.Attr {
			if a.Key == "href" {
				href = a.Val
			}
		}
		return "[" + filhos(n) + "](" + href + ")"
	case "br":
		return "\n"
	case "pre":
		return "\n\n" + cerca(filhos(n)) + "\n\n"
	case "code":
		if n.Parent != nil && n.Parent.Data == "pre" {
			return filhos(n)
		}
		return "`" + filhos(n) + "`"
	case "table":
		var linhas [][]string
		var walk func(*html.Node)
		walk = func(p *html.Node) {
			if p.Type == html.ElementNode && p.Data == "tr" {
				var r []string
				for c := p.FirstChild; c != nil; c = c.NextSibling {
					if c.Data == "td" || c.Data == "th" {
						r = append(r, strings.TrimSpace(filhos(c)))
					}
				}
				linhas = append(linhas, r)
				return
			}
			for c := p.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(n)
		return "\n\n" + tabela(linhas) + "\n\n"
	default:
		return filhos(n)
	}
}
func cerca(s string) string {
	marca := "```"
	for strings.Contains(s, marca) {
		marca += "`"
	}
	return marca + "\n" + s + "\n" + marca
}

type noXML struct {
	Nome   string
	Attrs  []xml.Attr
	Texto  string
	Filhos []*noXML
}

func lerXML(d *xml.Decoder, start xml.StartElement, profundidade int) (*noXML, error) {
	if profundidade > 256 {
		return nil, fmt.Errorf("DOCX com estrutura XML profunda demais")
	}
	n := &noXML{Nome: start.Name.Local, Attrs: start.Attr}
	for {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch v := t.(type) {
		case xml.StartElement:
			c, err := lerXML(d, v, profundidade+1)
			if err != nil {
				return nil, err
			}
			n.Filhos = append(n.Filhos, c)
		case xml.CharData:
			n.Texto += string(v)
		case xml.EndElement:
			return n, nil
		}
	}
}
func attr(n *noXML, k string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == k {
			return a.Value
		}
	}
	return ""
}
func acha(n *noXML, nome string) *noXML {
	if n.Nome == nome {
		return n
	}
	for _, c := range n.Filhos {
		if p := acha(c, nome); p != nil {
			return p
		}
	}
	return nil
}
func juntarXML(n *noXML) string {
	var b strings.Builder
	for _, c := range n.Filhos {
		b.WriteString(renderXML(c))
	}
	return b.String()
}
func renderXML(n *noXML) string {
	switch n.Nome {
	case "t":
		return n.Texto
	case "tab":
		return "\t"
	case "br":
		return "\n"
	case "drawing", "pict":
		return "[imagem]"
	case "r":
		s := juntarXML(n)
		if acha(n, "b") != nil {
			s = "**" + s + "**"
		}
		if acha(n, "i") != nil {
			s = "_" + s + "_"
		}
		return s
	case "p":
		s := strings.TrimSpace(juntarXML(n))
		prefix := ""
		if p := acha(n, "pStyle"); p != nil {
			v := attr(p, "val")
			for _, base := range []string{"Heading", "Titulo", "Título"} {
				if strings.HasPrefix(v, base) {
					i, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(v, base)))
					if i >= 1 && i <= 6 {
						prefix = strings.Repeat("#", i) + " "
					}
				}
			}
		}
		if acha(n, "numPr") != nil {
			prefix = "- "
		}
		return prefix + s + "\n\n"
	case "tbl":
		var linhas [][]string
		for _, r := range n.Filhos {
			if r.Nome != "tr" {
				continue
			}
			var cells []string
			for _, c := range r.Filhos {
				if c.Nome == "tc" {
					cells = append(cells, strings.TrimSpace(juntarXML(c)))
				}
			}
			linhas = append(linhas, cells)
		}
		return tabela(linhas) + "\n"
	case "pPr", "rPr":
		return ""
	default:
		return juntarXML(n)
	}
}
func converterDOCX(b []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", fmt.Errorf("DOCX inválido: %w", err)
	}
	for _, f := range z.File {
		if f.Name != "word/document.xml" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return "", err
		}
		defer r.Close()
		raw, err := io.ReadAll(io.LimitReader(r, MaxTamanho+1))
		if err != nil {
			return "", err
		}
		if len(raw) > MaxTamanho {
			return "", fmt.Errorf("DOCX expandido maior que 50 MB")
		}
		d := xml.NewDecoder(bytes.NewReader(raw))
		for {
			t, err := d.Token()
			if err != nil {
				return "", fmt.Errorf("XML inválido: %w", err)
			}
			if v, ok := t.(xml.StartElement); ok {
				n, err := lerXML(d, v, 0)
				if err != nil {
					return "", err
				}
				return strings.TrimSpace(renderXML(n)), nil
			}
		}
	}
	return "", fmt.Errorf("DOCX sem word/document.xml")
}

// Argumentos fixos, sem shell; só este pacote pode executar pdftotext.
func converterPDF(ctx context.Context, b []byte, programa string) (string, string, error) {
	if programa == "" {
		var err error
		programa, err = exec.LookPath("pdftotext")
		if err != nil {
			return "", "", fmt.Errorf("PDF precisa do pdftotext (veja docs/instalar.md)")
		}
	}
	if _, err := exec.LookPath(programa); err != nil {
		return "", "", fmt.Errorf("PDF precisa do pdftotext (veja docs/instalar.md)")
	}
	f, err := os.CreateTemp("", "tars-pdf-*.pdf")
	if err != nil {
		return "", "", err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		f.Close()
		return "", "", err
	}
	if err := f.Close(); err != nil {
		return "", "", err
	}
	vida, cancelar := context.WithTimeout(ctx, 60*time.Second)
	defer cancelar()
	cmd := exec.CommandContext(vida, programa, "-layout", "-enc", "UTF-8", f.Name(), "-")
	saida := limitado{max: MaxTamanho}
	cmd.Stdout = &saida
	if err := cmd.Run(); err != nil {
		return "", "", fmt.Errorf("converter PDF: %w", err)
	}
	aviso := ""
	md := saida.texto.String()
	if strings.TrimSpace(md) == "" {
		aviso = "sem texto: o PDF parece ser imagem"
	}
	return md, aviso, nil
}

type limitado struct {
	texto bytes.Buffer
	max   int
}

func (b *limitado) Write(p []byte) (int, error) {
	if len(p) > b.max-b.texto.Len() {
		return 0, fmt.Errorf("texto convertido maior que 50 MB")
	}
	return b.texto.Write(p)
}
