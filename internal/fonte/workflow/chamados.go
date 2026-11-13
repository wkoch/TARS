package workflow

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Chamado é uma linha da caixa do Workflow (table_elements_inbox).
type Chamado struct {
	IID             int
	Data            string // RFC 3339 UTC
	Processo        string
	Numero          string
	Categoria       string
	PrioridadeIcone string
	Atividade       string
	AtribuidoA      string
	FilaDoSetor     bool
}

// Chamados é o resultado da leitura da caixa; completa=true sempre.
type Chamados struct {
	Linhas     []Chamado
	Completa   bool
	Divergente bool
}

const tabelaInbox = "table_elements_inbox"

var reToggle = regexp.MustCompile(`toggleHiddenView\('inbox'\s*,\s*(\d+)`)

// LerChamados lê o HTML limpo da caixa do Workflow.
func LerChamados(paginaHTML string) (Chamados, error) {
	out := Chamados{Completa: true}
	doc, err := carregar(paginaHTML)
	if err != nil {
		return out, err
	}
	tbl := doc.Find("#" + tabelaInbox).First()
	if tbl.Length() == 0 {
		return out, fmt.Errorf("tabela %s não encontrada", tabelaInbox)
	}
	ths := tbl.Find("tr").First().Find("th")
	if ths.Length() < 6 {
		return out, fmt.Errorf("colunas da tabela %s não encontradas", tabelaInbox)
	}
	tbl.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		if err != nil {
			return
		}
		if tr.Find("th").Length() > 0 {
			return
		}
		if tr.HasClass("table_elements_tr_line") {
			return
		}
		tds := tr.Find("td")
		if tds.Length() < 6 {
			return
		}
		onclick, _ := tds.Eq(1).Attr("onclick")
		m := reToggle.FindStringSubmatch(onclick)
		if m == nil {
			return
		}
		var c Chamado
		fmt.Sscanf(m[1], "%d", &c.IID)
		data := Texto(tds.Eq(0))
		if c.Data, err = ParseDataHora(data); err != nil {
			err = fmt.Errorf("chamado %s: Data inválida: %w", m[1], err)
			return
		}
		c.Processo = Texto(tds.Eq(1))
		ident := Texto(tds.Eq(2))
		c.Numero, c.Categoria = dividirIdentificador(ident)
		if src, ok := tds.Eq(3).Find("img").First().Attr("src"); ok {
			c.PrioridadeIcone = strings.TrimSuffix(path.Base(src), path.Ext(src))
		}
		c.Atividade = Texto(tds.Eq(4))
		atrib := Texto(tds.Eq(5))
		if atrib == "*" {
			c.FilaDoSetor = true
		} else {
			c.AtribuidoA = atrib
		}
		out.Linhas = append(out.Linhas, c)
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

// dividirIdentificador divide "P-90001-15 - Rede e Internet" no primeiro " - ".
func dividirIdentificador(s string) (numero, categoria string) {
	if i := strings.Index(s, " - "); i >= 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+3:])
	}
	return strings.TrimSpace(s), ""
}
