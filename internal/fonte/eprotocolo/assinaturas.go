package eprotocolo

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Assinatura é uma linha da tabela_pendencias_documentos_nao_protocolados.
type Assinatura struct {
	Identificacao string
	Documento     string
	Detalhamento  string
	Solicitante   string
	Arquivo       string
	Criada        string // RFC 3339 UTC
	Prazo         string // YYYY-MM-DD; vazio = sem prazo
	Tramite       string
}

// Assinaturas é o resultado da leitura da tabela de assinaturas.
type Assinaturas struct {
	Linhas     []Assinatura
	Pagina     int
	Paginas    int
	Total      *int
	Completa   bool
	Divergente bool
}

const tabelaAssinaturas = "tabela_pendencias_documentos_nao_protocolados"

var reTramite = regexp.MustCompile(`recusarTramitePendencia\((?:'|&#39;)(\d+)(?:'|&#39;)\)`)
var reTramiteData = regexp.MustCompile(`data-tramite="(\d+)"`)

// LerAssinaturas lê o HTML limpo e devolve os documentos aguardando assinatura.
func LerAssinaturas(paginaHTML string) (Assinaturas, error) {
	var out Assinaturas
	doc, err := carregar(paginaHTML)
	if err != nil {
		return out, err
	}
	tbl := doc.Find("#" + tabelaAssinaturas).First()
	if tbl.Length() == 0 {
		return out, fmt.Errorf("tabela %s não encontrada", tabelaAssinaturas)
	}
	obrigatorias := [][2]string{
		{"identificacaoDocumento", "Identificação Documento"},
		{"descricaoDocumento", "Documento"},
		{"detalhamentoDocumento", "Detalhamento"},
		{"complementoPendencia", "Solicitação"},
		{"dataCriacaoFormatado", "Solicitação (data)"},
		{"dataPrazoFormatada", "Prazo"},
	}
	for _, ob := range obrigatorias {
		if tbl.Find("div[id$='_"+ob[0]+"']").Length() == 0 {
			return out, fmt.Errorf("coluna %s não encontrada", ob[1])
		}
	}
	if tbl.Find("div[title='Funcionário que criou a Pendência']").Length() == 0 {
		return out, fmt.Errorf("coluna Solicitante não encontrada")
	}

	tbl.Find("div[id$='_identificacaoDocumento']").Each(func(_ int, ancora *goquery.Selection) {
		if err != nil {
			return
		}
		id, _ := ancora.Attr("id")
		cod := id
		if i := strings.Index(id, "_"); i >= 0 {
			cod = id[:i]
		}
		bloco := ancora
		if tr := ancora.Closest("tr"); tr.Length() > 0 {
			bloco = tr
		}
		var a Assinatura
		a.Identificacao = Texto(ancora)
		var det string
		if det, err = textoCelula(bloco, cod, "descricaoDocumento", "Documento"); err != nil {
			return
		}
		a.Documento = det
		if det, err = textoCelula(bloco, cod, "detalhamentoDocumento", "Detalhamento"); err != nil {
			return
		}
		a.Detalhamento = det
		sol := bloco.Find("div[title='Funcionário que criou a Pendência']").First()
		if sol.Length() == 0 {
			err = fmt.Errorf("coluna Solicitante não encontrada na linha %s", cod)
			return
		}
		a.Solicitante = Texto(sol)
		if det, err = textoCelula(bloco, cod, "complementoPendencia", "Solicitação"); err != nil {
			return
		}
		a.Arquivo = det
		var criada string
		if criada, err = textoCelula(bloco, cod, "dataCriacaoFormatado", "Solicitação (data)"); err != nil {
			return
		}
		if a.Criada, err = ParseDataHora(criada); err != nil {
			err = fmt.Errorf("linha %s: data de criação inválida: %w", cod, err)
			return
		}
		var prazo string
		if prazo, err = textoCelula(bloco, cod, "dataPrazoFormatada", "Prazo"); err != nil {
			return
		}
		a.Prazo = ""
		if strings.TrimSpace(prazo) != "" {
			if a.Prazo, err = ParseDataHora(prazo); err != nil {
				err = fmt.Errorf("linha %s: Prazo inválido: %w", cod, err)
				return
			}
		}
		html, _ := bloco.Html()
		m := reTramiteData.FindStringSubmatch(html)
		if m == nil {
			m = reTramite.FindStringSubmatch(html)
		}
		if m == nil {
			err = fmt.Errorf("coluna Trâmite não encontrada na linha %s", cod)
			return
		}
		a.Tramite = m[1]
		out.Linhas = append(out.Linhas, a)
	})
	if err != nil {
		return out, err
	}
	info := lerPaginacao(doc, tabelaAssinaturas)
	out.Pagina, out.Paginas, out.Total = info.Pagina, info.Paginas, info.Total
	out.Completa, out.Divergente = completar(info, len(out.Linhas))
	return out, nil
}
