package workflow

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Detalhe é o conteúdo da visualização do chamado (activity_id=984).
type Detalhe struct {
	IID                  int
	Data                 string // RFC 3339 UTC
	OrganizacaoOrigem    string
	Area                 string
	Autor                string
	Solicitante          string
	Email                string
	Telefone             string
	Protocolo            string
	AtribuidoPara        string
	Categoria            string
	Servico              string
	DescricaoSolicitacao string
	Sistemas             []string
	Prioridade           string // urgencia|alta|media|baixa|emergencia; vazio = sem marca
}

var reIID = regexp.MustCompile(`[?&]iid=(\d+)`)

var rotuloParaCampo = []string{
	"Data",
	"Organização de Origem",
	"Área",
	"Autor",
	"Solicitante",
	"E-mail",
	"Telefone",
	"Protocolo",
	"Atribuído para",
	"Categoria",
	"Serviço",
	"Descrição da Solicitação",
}

// LerDetalhe lê o HTML limpo do detalhe do chamado; url é a URL da captura (de onde sai o IID).
func LerDetalhe(paginaHTML, url string) (Detalhe, error) {
	var out Detalhe
	m := reIID.FindStringSubmatch(url)
	if m == nil {
		return out, fmt.Errorf("IID não encontrado na url")
	}
	fmt.Sscanf(m[1], "%d", &out.IID)
	doc, err := carregar(paginaHTML)
	if err != nil {
		return out, err
	}
	rotulos := map[string]*goquery.Selection{}
	doc.Find("*").Each(func(_ int, s *goquery.Selection) {
		if len(s.Nodes) == 0 || len(s.Children().Nodes) > 0 {
			return
		}
		if _, ok := rotulos[Texto(s)]; ok {
			return
		}
		for _, r := range rotuloParaCampo {
			if Texto(s) == r {
				if _, ok := rotulos[r]; !ok {
					rotulos[r] = s
				}
				break
			}
		}
		if Texto(s) == "Indique o Sistema" {
			if _, ok := rotulos["Indique o Sistema"]; !ok {
				rotulos["Indique o Sistema"] = s
			}
		}
		if Texto(s) == "Prioridade" {
			if _, ok := rotulos["Prioridade"]; !ok {
				rotulos["Prioridade"] = s
			}
		}
	})
	for _, r := range rotuloParaCampo {
		sel, ok := rotulos[r]
		if !ok {
			return out, fmt.Errorf("rótulo %s não encontrado", r)
		}
		valor := proximoTexto(sel)
		if r == "Data" {
			if valor, err = ParseDataHora(valor); err != nil {
				return out, fmt.Errorf("rótulo Data inválido: %w", err)
			}
			out.Data = valor
			continue
		}
		setCampo(&out, r, valor)
	}
	out.Sistemas, err = lerSistemas(doc, rotulos["Indique o Sistema"])
	if err != nil {
		return out, err
	}
	out.Prioridade, err = lerPrioridade(doc, rotulos["Prioridade"])
	if err != nil {
		return out, err
	}
	return out, nil
}

func setCampo(d *Detalhe, rotulo, valor string) {
	switch rotulo {
	case "Organização de Origem":
		d.OrganizacaoOrigem = valor
	case "Área":
		d.Area = valor
	case "Autor":
		d.Autor = valor
	case "Solicitante":
		d.Solicitante = valor
	case "E-mail":
		d.Email = valor
	case "Telefone":
		d.Telefone = valor
	case "Protocolo":
		d.Protocolo = valor
	case "Atribuído para":
		d.AtribuidoPara = valor
	case "Categoria":
		d.Categoria = valor
	case "Serviço":
		d.Servico = valor
	case "Descrição da Solicitação":
		d.DescricaoSolicitacao = valor
	}
}

// proximoTexto devolve o texto do próximo irmão (ou do pai seguinte) com texto não vazio.
func proximoTexto(sel *goquery.Selection) string {
	for n := sel.Next(); n.Length() > 0; n = n.Next() {
		if t := Texto(n); t != "" {
			return t
		}
		if t := Texto(n.Find("*").First()); t != "" {
			return t
		}
	}
	if p := sel.Parent(); p.Length() > 0 {
		for n := p.Next(); n.Length() > 0; n = n.Next() {
			if t := Texto(n); t != "" {
				return t
			}
		}
	}
	return ""
}

// ordemDocumento devolve os elementos folha (incluindo img) em ordem de documento.
func ordemFolhas(doc *goquery.Document) []*goquery.Selection {
	var folhas []*goquery.Selection
	doc.Find("*").Each(func(_ int, s *goquery.Selection) {
		if len(s.Children().Nodes) > 0 {
			return
		}
		if len(s.Nodes) == 0 {
			return
		}
		if s.Nodes[0].Data == "img" || Texto(s) != "" {
			folhas = append(folhas, s)
		}
	})
	return folhas
}

func indiceDe(folhas []*goquery.Selection, alvo *goquery.Selection) int {
	for i, f := range folhas {
		if f.Nodes[0] == alvo.Nodes[0] {
			return i
		}
	}
	return -1
}

// lerSistemas lê o bloco depois de "Indique o Sistema": cada img com
// icon_checked.png (não icon_checked_none.png) marca o nome seguinte.
func lerSistemas(doc *goquery.Document, rotulo *goquery.Selection) ([]string, error) {
	if rotulo == nil {
		return nil, fmt.Errorf("rótulo Indique o Sistema não encontrado")
	}
	var out []string
	folhas := ordemFolhas(doc)
	ini := indiceDe(folhas, rotulo)
	if ini < 0 {
		return nil, fmt.Errorf("rótulo Indique o Sistema não encontrado")
	}
	fim := len(folhas)
	for i := ini + 1; i < len(folhas); i++ {
		if Texto(folhas[i]) == "Prioridade" {
			fim = i
			break
		}
	}
	for i := ini + 1; i < fim; i++ {
		f := folhas[i]
		if len(f.Nodes) == 0 || f.Nodes[0].Data != "img" {
			continue
		}
		src, _ := f.Attr("src")
		base := src
		if j := strings.LastIndex(src, "/"); j >= 0 {
			base = src[j+1:]
		}
		if base != "icon_checked.png" {
			continue
		}
		nome := ""
		for j := i + 1; j < fim; j++ {
			g := folhas[j]
			if len(g.Nodes) == 0 || g.Nodes[0].Data == "img" {
				continue
			}
			nome = Texto(g)
			i = j
			break
		}
		if nome != "" {
			out = append(out, nome)
		}
	}
	return out, nil
}

// lerPrioridade lê o bloco depois de "Prioridade": a marcada vira o código.
func lerPrioridade(doc *goquery.Document, rotulo *goquery.Selection) (string, error) {
	if rotulo == nil {
		return "", fmt.Errorf("rótulo Prioridade não encontrado")
	}
	folhas := ordemFolhas(doc)
	ini := indiceDe(folhas, rotulo)
	if ini < 0 {
		return "", fmt.Errorf("rótulo Prioridade não encontrado")
	}
	for i := ini + 1; i < len(folhas); i++ {
		f := folhas[i]
		if len(f.Nodes) == 0 || f.Nodes[0].Data != "img" {
			continue
		}
		src, _ := f.Attr("src")
		base := src
		if j := strings.LastIndex(src, "/"); j >= 0 {
			base = src[j+1:]
		}
		if base != "icon_checked.png" {
			continue
		}
		nome := ""
		for j := i + 1; j < len(folhas); j++ {
			g := folhas[j]
			if len(g.Nodes) == 0 || g.Nodes[0].Data == "img" {
				continue
			}
			nome = Texto(g)
			break
		}
		return codigoPrioridade(nome), nil
	}
	return "", nil
}

func codigoPrioridade(nome string) string {
	n := strings.ToLower(nome)
	switch {
	case strings.HasPrefix(n, "urgência"), strings.HasPrefix(n, "urgencia"):
		return "urgencia"
	case strings.HasPrefix(n, "alta"):
		return "alta"
	case strings.HasPrefix(n, "média"), strings.HasPrefix(n, "media"):
		return "media"
	case strings.HasPrefix(n, "baixa"):
		return "baixa"
	case strings.HasPrefix(n, "emergência"), strings.HasPrefix(n, "emergencia"):
		return "emergencia"
	default:
		return ""
	}
}
