package eprotocolo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// ProtocoloLocal é uma linha da aba Protocolos no Local.
type ProtocoloLocal struct {
	Numero         string // só dígitos (prefixo do id)
	NumeroFmt      string // como aparece
	Interessado    string
	Assunto        string
	Envio          string // RFC 3339 UTC
	Detalhamento   string
	AtribuidoPara  string
	PrazoPendencia string // YYYY-MM-DD; vazio = sem prazo
	AlteradoPor    string
	Motivo         string
	Situacao       string
	PendenciaCom   string
	Passagens      int
	AssinadoPor    string
	PodeCapturar   bool
}

// Escopo carrega o formulário enviado pela extensão.
type Escopo struct {
	Local string
	Sit   string // T Normal/Pendente, S Sobrestado, O Arquivo Corrente
	Tipo  string
	Ano   string
}

// Chave monta a chave estável do escopo: local=<v>;sit=<v>;tipo=<v>;ano=<v>.
func (e Escopo) Chave() string {
	return "local=" + e.Local + ";sit=" + e.Sit + ";tipo=" + e.Tipo + ";ano=" + e.Ano
}

// ProtocolosLocal é o resultado da leitura da tabela_protocolos_local.
type ProtocolosLocal struct {
	Linhas     []ProtocoloLocal
	Escopo     Escopo
	Pagina     int
	Paginas    int
	Total      *int
	Completa   bool
	Divergente bool
}

const tabelaProtocolosLocal = "tabela_protocolos_local"

var (
	rePassagens = regexp.MustCompile(`j[áa] passou\s+(\d+)\s+vez\(es\)`)
)

// LerProtocolosLocal lê o HTML limpo da aba Protocolos no Local.
// formulario traz os campos codLocal, indProcessoLocal, tipoProcessoLocal e anoFiltro.
func LerProtocolosLocal(paginaHTML string, formulario map[string]string) (ProtocolosLocal, error) {
	var out ProtocolosLocal
	out.Escopo = Escopo{
		Local: formulario["codLocal"],
		Sit:   formulario["indProcessoLocal"],
		Tipo:  formulario["tipoProcessoLocal"],
		Ano:   formulario["anoFiltro"],
	}
	doc, err := carregar(paginaHTML)
	if err != nil {
		return out, err
	}
	tbl := doc.Find("#" + tabelaProtocolosLocal).First()
	if tbl.Length() == 0 {
		return out, fmt.Errorf("tabela %s não encontrada", tabelaProtocolosLocal)
	}
	obrigatorias := [][2]string{
		{"nomeInteressadoNaoAutoridadeOuAutoridade", "Interessado"},
		{"nomeAssunto", "Palavra-Chave"},
		{"dataHoraEnvio", "Enviado em"},
		{"atribuidoPara", "Atribuído Para"},
		{"prazoPendencia", "Prazo da Pendência"},
	}
	for _, ob := range obrigatorias {
		if tbl.Find("div[id$='_"+ob[0]+"']").Length() == 0 {
			return out, fmt.Errorf("coluna %s não encontrada", ob[1])
		}
	}
	if tbl.Find("div[data-numero-protocolo]").Length() == 0 {
		return out, fmt.Errorf("coluna Detalhamento não encontrada")
	}

	tbl.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		if err != nil {
			return
		}
		ancora := tr.Find("div[id$='_nomeInteressadoNaoAutoridadeOuAutoridade']").First()
		if ancora.Length() == 0 {
			return
		}
		id, _ := ancora.Attr("id")
		cod := id
		if i := strings.Index(id, "_"); i >= 0 {
			cod = id[:i]
		}
		var p ProtocoloLocal
		p.Numero = cod
		num := tr.Find("a[id^='mais_anexos_']").First()
		if num.Length() == 0 {
			err = fmt.Errorf("coluna Protocolo não encontrada na linha %s", cod)
			return
		}
		p.NumeroFmt = Texto(num)
		if p.Interessado, err = textoCelula(tr, cod, "nomeInteressadoNaoAutoridadeOuAutoridade", "Interessado"); err != nil {
			return
		}
		if p.Assunto, err = textoCelula(tr, cod, "nomeAssunto", "Palavra-Chave"); err != nil {
			return
		}
		var envio string
		if envio, err = textoCelula(tr, cod, "dataHoraEnvio", "Enviado em"); err != nil {
			return
		}
		if p.Envio, err = ParseDataHora(envio); err != nil {
			err = fmt.Errorf("linha %s: Enviado em inválido: %w", cod, err)
			return
		}
		det := tr.Find("div[data-numero-protocolo]").First()
		if det.Length() == 0 {
			err = fmt.Errorf("coluna Detalhamento não encontrada na linha %s", cod)
			return
		}
		p.Detalhamento = Texto(det)
		if p.AtribuidoPara, err = textoCelula(tr, cod, "atribuidoPara", "Atribuído Para"); err != nil {
			return
		}
		var prazo string
		if prazo, err = textoCelula(tr, cod, "prazoPendencia", "Prazo da Pendência"); err != nil {
			return
		}
		p.PrazoPendencia = ""
		if strings.TrimSpace(prazo) != "" {
			if p.PrazoPendencia, err = ParseDataHora(prazo); err != nil {
				err = fmt.Errorf("linha %s: Prazo da Pendência inválido: %w", cod, err)
				return
			}
		}
		// AlteradoPor e Motivo só existem no Arquivo Corrente (sit=O).
		if alt := tr.Find("#" + cod + "_alteradoPor").First(); alt.Length() > 0 {
			p.AlteradoPor = Texto(alt)
		}
		if mot := tr.Find("#" + cod + "_motivo").First(); mot.Length() > 0 {
			p.Motivo = Texto(mot)
		}
		img := tr.Find("img[title^='Protocolo '], img[data-bs-original-title^='Protocolo '], img[aria-label^='Protocolo ']").First()
		if img.Length() == 0 {
			err = fmt.Errorf("coluna Situação não encontrada na linha %s", cod)
			return
		}
		src, _ := img.Attr("src")
		p.Situacao = situacaoLocal(src)
		titulo := dica(img)
		p.PendenciaCom, p.Passagens, p.AssinadoPor = lerTituloSituacao(titulo)
		p.PodeCapturar = tr.Find("a[href^='javascript:capturarProtocolo']").Length() > 0
		out.Linhas = append(out.Linhas, p)
	})
	if err != nil {
		return out, err
	}
	info := lerPaginacao(doc, tabelaProtocolosLocal)
	out.Pagina, out.Paginas, out.Total = info.Pagina, info.Paginas, info.Total
	out.Completa, out.Divergente = completar(info, len(out.Linhas))
	return out, nil
}

func situacaoLocal(src string) string {
	switch {
	case strings.Contains(src, "icon_pendencia_analisar"):
		return "pendencia"
	case strings.Contains(src, "icon_confirmar"):
		return "analisado_sem_pendencia"
	case strings.Contains(src, "icon_protocolo_nao_analisado"):
		return "nao_analisado"
	default:
		return "outro"
	}
}

// lerTituloSituacao extrai do title do ícone de situação:
// "Pendência: Analisar com X" até o fim da linha, "já passou N vez(es)"
// e "Assinado por: Y".
func lerTituloSituacao(titulo string) (com string, passagens int, assinado string) {
	for _, linha := range strings.Split(titulo, "\n") {
		linha = strings.TrimSpace(linha)
		if i := strings.Index(linha, "Pendência: Analisar com "); i >= 0 {
			com = strings.TrimSpace(linha[i+len("Pendência: Analisar com "):])
		}
		if m := rePassagens.FindStringSubmatch(linha); m != nil {
			passagens, _ = strconv.Atoi(m[1])
		}
		if i := strings.Index(linha, "Assinado por: "); i >= 0 {
			assinado = strings.TrimSpace(linha[i+len("Assinado por: "):])
		}
	}
	return com, passagens, assinado
}
