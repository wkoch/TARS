// Package workflow lê as listas do Workflow do Expresso a partir do HTML
// limpo enviado pela extensão. São funções puras: recebem o HTML e devolvem
// structs, sem banco e sem rede.
package workflow

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	_ "time/tzdata"
)

var fusoSP *time.Location

func init() {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("America/Sao_Paulo", -3*3600)
	}
	fusoSP = loc
}

// Texto normaliza o texto de um elemento: TrimSpace, &nbsp; vira vazio,
// espaços repetidos viram um.
func Texto(sel *goquery.Selection) string {
	t := strings.ReplaceAll(sel.Text(), " ", " ")
	return strings.Join(strings.Fields(t), " ")
}

var reDataHora = regexp.MustCompile(`^(\d{2})/(\d{2})/(\d{4})(?:\s+(\d{2}):(\d{2})(?::(\d{2}))?)?$`)

// ParseDataHora lê "dd/mm/aaaa [hh:mm[:ss]]" no fuso America/Sao_Paulo e
// devolve RFC 3339 em UTC. Só data ("dd/mm/aaaa") vira "YYYY-MM-DD".
func ParseDataHora(s string) (string, error) {
	m := reDataHora.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", fmt.Errorf("data inválida: %q", s)
	}
	dia, _ := strconv.Atoi(m[1])
	mes, _ := strconv.Atoi(m[2])
	ano, _ := strconv.Atoi(m[3])
	if m[4] == "" {
		t := time.Date(ano, time.Month(mes), dia, 0, 0, 0, 0, fusoSP)
		if t.Day() != dia || t.Month() != time.Month(mes) || t.Year() != ano {
			return "", fmt.Errorf("data inválida: %q", s)
		}
		return t.Format("2006-01-02"), nil
	}
	hora, _ := strconv.Atoi(m[4])
	min, _ := strconv.Atoi(m[5])
	seg := 0
	if m[6] != "" {
		seg, _ = strconv.Atoi(m[6])
	}
	t := time.Date(ano, time.Month(mes), dia, hora, min, seg, 0, fusoSP)
	if t.Day() != dia || t.Month() != time.Month(mes) || t.Year() != ano ||
		t.Hour() != hora || t.Minute() != min || t.Second() != seg {
		return "", fmt.Errorf("data inválida: %q", s)
	}
	return t.UTC().Format(time.RFC3339), nil
}

// decodificar converte o HTML para UTF-8. As páginas do Expresso vêm em
// ISO-8859-1; bytes inválidos em UTF-8 são lidos como latin-1.
func decodificar(html string) string {
	if isUTF8(html) {
		return html
	}
	var b strings.Builder
	for i := 0; i < len(html); i++ {
		b.WriteRune(rune(html[i]))
	}
	return b.String()
}

func isUTF8(s string) bool {
	for i := 0; i < len(s); {
		c := s[i]
		if c < 0x80 {
			i++
			continue
		}
		var n int
		switch {
		case c&0xE0 == 0xC0:
			n = 1
		case c&0xF0 == 0xE0:
			n = 2
		case c&0xF8 == 0xF0:
			n = 3
		default:
			return false
		}
		if i+n >= len(s) {
			return false
		}
		for j := 1; j <= n; j++ {
			if s[i+j]&0xC0 != 0x80 {
				return false
			}
		}
		i += n + 1
	}
	return true
}

func carregar(paginaHTML string) (*goquery.Document, error) {
	if strings.TrimSpace(paginaHTML) == "" {
		return nil, fmt.Errorf("HTML vazio")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(decodificar(paginaHTML)))
	if err != nil {
		return nil, fmt.Errorf("ler HTML: %w", err)
	}
	return doc, nil
}
