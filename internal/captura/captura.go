// Package captura lê as listas que a extensão captura no navegador.
package captura

import (
	"fmt"
	"regexp"
)

// ParteLista devolve a lista de uma parte (5.2). Qualquer outra: 422 "parte desconhecida".
func ParteLista(fonte, parte string) (string, error) { return parteParaLista(fonte, parte) }

// Parte mapeia parte -> (fonte, lista). Qualquer outra: "parte desconhecida".
func parteParaLista(fonte, parte string) (lista string, err error) {
	switch fonte + "/" + parte {
	case "eprotocolo/tabela_minhas_pendencias_protocolos":
		return "minhas_pendencias", nil
	case "eprotocolo/tabela_pendencias_documentos_nao_protocolados":
		return "assinaturas", nil
	case "eprotocolo/tabela_protocolos_local":
		return "protocolos_local", nil
	case "workflow/table_elements_inbox":
		return "chamados", nil
	case "workflow/detalhe":
		return "chamado_detalhe", nil
	}
	return "", fmt.Errorf("parte desconhecida: %s", parte)
}

// LimparHTML remove <script>, <style>, <iframe>, <noscript>, comentários e
// todo atributo que comece com "on". Exceção (8.3): o número do trâmite da
// assinatura vive num onclick (recusarTramitePendencia('N')); antes de
// remover os on*, ele é copiado para data-tramite no <img> (só dígitos,
// sem código). Usado antes de ler e de guardar.
func LimparHTML(html string) string {
	s := html
	s = reComentario.ReplaceAllString(s, "")
	s = reScript.ReplaceAllString(s, "")
	s = reStyle.ReplaceAllString(s, "")
	s = reIframe.ReplaceAllString(s, "")
	s = reNoscript.ReplaceAllString(s, "")
	s = reOnAttr.ReplaceAllStringFunc(s, preservarTramite)
	return s
}

// preservarTramite troca um atributo on* por data-tramite="N" quando ele
// contém recusarTramitePendencia('N') (8.3); senão remove o atributo.
// Só dígitos vão para o data-tramite — nenhum código sobrevive.
func preservarTramite(attr string) string {
	if m := reTramiteNum.FindStringSubmatch(attr); m != nil {
		return ` data-tramite="` + m[1] + `"`
	}
	return ""
}

var (
	reComentario = regexp.MustCompile(`(?s)<!--.*?-->`)
	reScript     = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script\s*>`)
	reStyle      = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style\s*>`)
	reIframe     = regexp.MustCompile(`(?is)<iframe\b[^>]*>.*?</iframe\s*>`)
	reNoscript   = regexp.MustCompile(`(?is)<noscript\b[^>]*>.*?</noscript\s*>`)
	// atributo on*: espaço + on<nome> = "valor" | 'valor' | valor
	reOnAttr = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	// trâmite da assinatura (8.3): número dentro de
	// recusarTramitePendencia('N') num atributo on*.
	reTramiteNum = regexp.MustCompile(`recusarTramitePendencia\((?:'|&#39;)(\d+)(?:'|&#39;)\)`)
)

// Linha é uma linha lida de uma lista: chave + JSON dos campos (8.x).
type Linha struct {
	Chave string
	Dados map[string]any
}

// Leitura é o resultado da leitura de uma parte.
type Leitura struct {
	Fonte      string
	Lista      string
	Escopo     string
	Pagina     int
	Paginas    int
	Total      *int
	Linhas     []Linha
	Completa   bool
	Divergente bool
}

// Corpo é o JSON do POST /captura.
type Corpo struct {
	Fonte       string            `json:"fonte"`
	URL         string            `json:"url"`
	CapturadoEm string            `json:"capturado_em"`
	Partes      map[string]string `json:"partes"`
	Formulario  map[string]string `json:"formulario"`
}

// Resultado de uma parte processada.
type Resultado struct {
	Lista       string `json:"lista"`
	Linhas      int    `json:"linhas"`
	Novos       int    `json:"novos"`
	Atualizados int    `json:"atualizados"`
	Sairam      int    `json:"sairam"`
	Completa    bool   `json:"completa"`
	Divergente  bool   `json:"divergente"`
	Ignorada    bool   `json:"ignorada,omitempty"`
	Aviso       string `json:"aviso,omitempty"`
}

// LerParte lê o HTML limpo de uma parte e devolve a leitura.
func LerParte(fonte, parte, lista, htmlLimpo, url string, formulario map[string]string) (Leitura, error) {
	switch fonte + "/" + lista {
	case "eprotocolo/minhas_pendencias":
		return lerPendencias(htmlLimpo)
	case "eprotocolo/assinaturas":
		return lerAssinaturas(htmlLimpo)
	case "eprotocolo/protocolos_local":
		return lerProtocolosLocal(htmlLimpo, formulario)
	case "workflow/chamados":
		return parseChamados(htmlLimpo)
	case "workflow/chamado_detalhe":
		return parseDetalhe(htmlLimpo, url)
	}
	return Leitura{}, fmt.Errorf("parte desconhecida: %s", parte)
}
