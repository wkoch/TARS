package eprotocolo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Pendencia é uma linha da aba Minhas Pendências (tela inicial).
type Pendencia struct {
	CodPendencia  string
	NumeroFmt     string
	Numero        string
	Interessado   string
	Assunto       string
	Local         string
	Envio         string // RFC 3339 UTC
	DiasNoLocal   int
	Prazo         string // YYYY-MM-DD; vazio = sem prazo
	Finalidade    string
	FinalidadeObs string
	Detalhamento  string
	Situacao      string
	SituacaoTexto string
}

// MinhasPendencias é o resultado da leitura da tabela_minhas_pendencias_protocolos.
type MinhasPendencias struct {
	Linhas     []Pendencia
	Pagina     int
	Paginas    int
	Total      *int
	Completa   bool
	Divergente bool
}

const tabelaPendencias = "tabela_minhas_pendencias_protocolos"

// LerMinhasPendencias lê o HTML limpo da tela inicial e devolve as pendências.
func LerMinhasPendencias(paginaHTML string) (MinhasPendencias, error) {
	var out MinhasPendencias
	doc, err := carregar(paginaHTML)
	if err != nil {
		return out, err
	}
	tbl := doc.Find("#" + tabelaPendencias).First()
	if tbl.Length() == 0 {
		return out, fmt.Errorf("tabela %s não encontrada", tabelaPendencias)
	}
	obrigatorias := [][2]string{
		{"protocoloFormatadoComPrioridadeRestricao", "Protocolo"},
		{"nomeInteressadoNaoAutoridadeOuAutoridade", "Interessado"},
		{"assuntoPalavraChave", "Palavra-Chave"},
		{"localPara", "Local Atual"},
		{"dataEntregaFormatada", "Data de Envio"},
		{"diasParados", "Dias no Local"},
		{"situacaoFormatado", "Situação"},
	}
	for _, ob := range obrigatorias {
		if tbl.Find("div[id$='_"+ob[0]+"']").Length() == 0 {
			return out, fmt.Errorf("coluna %s não encontrada", ob[1])
		}
	}
	if tbl.Find("div.exibirComplementoPendencia").Length() == 0 {
		return out, fmt.Errorf("coluna Finalidade não encontrada")
	}
	if tbl.Find("div[data-numero-protocolo]").Length() == 0 {
		return out, fmt.Errorf("coluna Detalhamento não encontrada")
	}

	tbl.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		if err != nil {
			return
		}
		ancora := tr.Find("div[id$='_protocoloFormatadoComPrioridadeRestricao']").First()
		if ancora.Length() == 0 {
			return
		}
		id, _ := ancora.Attr("id")
		cod := id
		if i := strings.Index(id, "_"); i >= 0 {
			cod = id[:i]
		}
		var p Pendencia
		p.CodPendencia = cod
		p.NumeroFmt = Texto(ancora)
		p.Numero = SoDigitos(p.NumeroFmt)
		if p.Interessado, err = textoCelula(tr, cod, "nomeInteressadoNaoAutoridadeOuAutoridade", "Interessado"); err != nil {
			return
		}
		if p.Assunto, err = textoCelula(tr, cod, "assuntoPalavraChave", "Palavra-Chave"); err != nil {
			return
		}
		if p.Local, err = textoCelula(tr, cod, "localPara", "Local Atual"); err != nil {
			return
		}
		var envio string
		if envio, err = textoCelula(tr, cod, "dataEntregaFormatada", "Data de Envio"); err != nil {
			return
		}
		if p.Envio, err = ParseDataHora(envio); err != nil {
			err = fmt.Errorf("linha %s: Data de Envio inválida: %w", cod, err)
			return
		}
		var dias string
		if dias, err = textoCelula(tr, cod, "diasParados", "Dias no Local"); err != nil {
			return
		}
		if p.DiasNoLocal, err = strconv.Atoi(strings.TrimSpace(dias)); err != nil {
			err = fmt.Errorf("linha %s: Dias no Local inválido: %w", cod, err)
			return
		}
		p.Prazo, err = prazoPendencia(tr, cod)
		if err != nil {
			return
		}
		fin := tr.Find("div.exibirComplementoPendencia").First()
		if fin.Length() == 0 {
			err = fmt.Errorf("coluna Finalidade não encontrada na linha %s", cod)
			return
		}
		p.Finalidade = Texto(fin)
		p.FinalidadeObs, _ = fin.Attr("title")
		p.FinalidadeObs = strings.Join(strings.Fields(strings.ReplaceAll(p.FinalidadeObs, " ", " ")), " ")
		det := tr.Find("div[data-numero-protocolo]").First()
		if det.Length() == 0 {
			err = fmt.Errorf("coluna Detalhamento não encontrada na linha %s", cod)
			return
		}
		p.Detalhamento = Texto(det)
		img := tr.Find("div[id$='_situacaoFormatado'] img").First()
		if img.Length() == 0 {
			err = fmt.Errorf("coluna Situação não encontrada na linha %s", cod)
			return
		}
		src, _ := img.Attr("src")
		p.Situacao = situacaoPendencia(src)
		label, _ := img.Attr("aria-label")
		p.SituacaoTexto = situacaoTexto(label)
		out.Linhas = append(out.Linhas, p)
	})
	if err != nil {
		return out, err
	}
	info := lerPaginacao(doc, tabelaPendencias)
	out.Pagina, out.Paginas, out.Total = info.Pagina, info.Paginas, info.Total
	out.Completa, out.Divergente = completar(info, len(out.Linhas))
	return out, nil
}

// prazoPendencia lê a 7ª célula (td com width 8%).
func prazoPendencia(tr *goquery.Selection, cod string) (string, error) {
	cel := tr.Find("td[width='8%']").First()
	if cel.Length() == 0 {
		cels := tr.Find("td")
		if cels.Length() < 7 {
			return "", fmt.Errorf("coluna Prazo não encontrada na linha %s", cod)
		}
		cel = cels.Eq(6)
	}
	t := Texto(cel)
	if t == "" {
		return "", nil
	}
	prazo, err := ParseDataHora(t)
	if err != nil {
		return "", fmt.Errorf("linha %s: Prazo inválido: %w", cod, err)
	}
	return prazo, nil
}

var reBR = regexp.MustCompile(`(?i)<br\s*/?>`)

func situacaoTexto(label string) string {
	t := reBR.ReplaceAllString(label, "; ")
	return strings.Join(strings.Fields(strings.ReplaceAll(t, " ", " ")), " ")
}

func situacaoPendencia(src string) string {
	switch {
	case strings.Contains(src, "icon_protocolo_nao_analisado"):
		return "nao_visto"
	case strings.Contains(src, "icon_pendencia_assinatura"):
		return "assinatura_pendente"
	case strings.Contains(src, "icon_confirmar"):
		return "sem_pendencia_assinatura"
	default:
		return "outro"
	}
}
