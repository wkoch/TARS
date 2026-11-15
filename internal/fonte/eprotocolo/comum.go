// Package eprotocolo lê as listas do eProtocolo a partir do HTML limpo
// enviado pela extensão. São funções puras: recebem o HTML e devolvem
// structs, sem banco e sem rede.
package eprotocolo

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
// espaços repetidos viram um só.
func Texto(sel *goquery.Selection) string {
	t := strings.ReplaceAll(sel.Text(), " ", " ")
	return strings.Join(strings.Fields(t), " ")
}

// SoDigitos devolve só os dígitos de s ("99.001.234-5" -> "990012345").
func SoDigitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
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

var semAcento = strings.NewReplacer(
	"á", "a", "à", "a", "ã", "a", "â", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "õ", "o", "ô", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n", "ý", "y", "ÿ", "y",
	"Á", "a", "À", "a", "Ã", "a", "Â", "a", "Ä", "a",
	"É", "e", "È", "e", "Ê", "e", "Ë", "e",
	"Í", "i", "Ì", "i", "Î", "i", "Ï", "i",
	"Ó", "o", "Ò", "o", "Õ", "o", "Ô", "o", "Ö", "o",
	"Ú", "u", "Ù", "u", "Û", "u", "Ü", "u",
	"Ç", "c", "Ñ", "n", "Ý", "y",
)

// NormalizarNome compara nome sem acento, sem diferença de maiúsculas
// e sem espaços nas pontas.
func NormalizarNome(s string) string {
	s = semAcento.Replace(strings.ToLower(strings.TrimSpace(s)))
	return strings.Join(strings.Fields(s), " ")
}

// PaginaInfo traz a paginação lida da 1ª #barra_paginacao da parte.
// Sem barra: pagina=1, paginas=1, total=nil.
type PaginaInfo struct {
	Pagina  int
	Paginas int
	Total   *int
}

var rePaginacao = regexp.MustCompile(`P[áa]gina\s+(\d+)\s+de\s+(\d+)\s*:\s*\(Total de\s+(\d+)\s+registros?\)`)

// lerPaginacao lê a 1ª #barra_paginacao do elemento-pai da tabela; se não
// houver, a 1ª do documento; se não houver, os padrões.
func lerPaginacao(doc *goquery.Document, tabelaID string) PaginaInfo {
	info := PaginaInfo{Pagina: 1, Paginas: 1}
	var barra *goquery.Selection
	if tbl := doc.Find("#" + tabelaID).First(); tbl.Length() > 0 {
		if pai := tbl.Parent(); pai.Length() > 0 {
			barra = pai.Find("#barra_paginacao").First()
		}
	}
	if barra == nil || barra.Length() == 0 {
		barra = doc.Find("#barra_paginacao").First()
	}
	if barra.Length() == 0 {
		return info
	}
	m := rePaginacao.FindStringSubmatch(barra.Text())
	if m == nil {
		return info
	}
	pag, _ := strconv.Atoi(m[1])
	pags, _ := strconv.Atoi(m[2])
	tot, _ := strconv.Atoi(m[3])
	info.Pagina = pag
	info.Paginas = pags
	info.Total = &tot
	return info
}

// completar calcula completa=(paginas==1) e divergente, que só compara o
// total quando paginas==1 (página parcial nunca diverge).
func completar(info PaginaInfo, linhas int) (completa, divergente bool) {
	completa = info.Paginas == 1
	divergente = info.Paginas == 1 && info.Total != nil && linhas != *info.Total
	return completa, divergente
}

func carregar(paginaHTML string) (*goquery.Document, error) {
	if strings.TrimSpace(paginaHTML) == "" {
		return nil, fmt.Errorf("HTML vazio")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(paginaHTML))
	if err != nil {
		return nil, fmt.Errorf("ler HTML: %w", err)
	}
	return doc, nil
}

// textoCelula lê o texto da div <cod>_<sufixo> dentro da linha; se não
// existir, devolve erro citando a coluna em português.
func textoCelula(tr *goquery.Selection, cod, sufixo, coluna string) (string, error) {
	sel := tr.Find("#" + cod + "_" + sufixo).First()
	if sel.Length() == 0 {
		return "", fmt.Errorf("coluna %s não encontrada na linha %s", coluna, cod)
	}
	return Texto(sel), nil
}

// dica aceita os atributos usados antes e depois da inicialização do Bootstrap.
func dica(sel *goquery.Selection) string {
	for _, attr := range []string{"aria-label", "data-bs-original-title", "title"} {
		if v, ok := sel.Attr(attr); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
