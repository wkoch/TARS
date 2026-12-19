// Stubs do Workflow (seção 8.4/8.5 da spec). parseChamados/parseDetalhe
// usam o leitor real (internal/fonte/workflow, já existente); o parser
// local abaixo fica como reserva e espelha os mesmos campos.
package captura

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tars/internal/fonte/workflow"
)

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

var _ = strconv.Itoa

// Chamado espelha 8.4: uma linha da tabela #table_elements_inbox.
type Chamado struct {
	IID             string
	Data            string // RFC 3339 UTC
	Processo        string
	Numero          string // ex. "P-90002-15"
	Categoria       string
	PrioridadeIcone string
	Atividade       string
	AtribuidoA      string // vazio quando "*"
	FilaDoSetor     bool
}

// Chamados espelha 8.4: resultado da leitura da inbox.
type Chamados struct {
	Linhas     []Chamado
	Completa   bool
	Divergente bool
}

// ChamadoDetalhe espelha 8.5: resultado da leitura do detalhe.
type ChamadoDetalhe struct {
	IID         string
	Data        string // RFC 3339 UTC (abertura)
	Organizacao string
	Area        string
	Autor       string
	Solicitante string
	Email       string
	Telefone    string
	Numero      string // Protocolo, ex. "P-90002-15"
	AtribuidoA  string
	Categoria   string
	Servico     string
	Descricao   string
	Sistemas    []string
	Prioridade  string // urgencia|alta|media|baixa|emergencia|""
}

var (
	reToggleIID = regexp.MustCompile(`toggleHiddenView\('inbox',\s*(\d+),`)
	reViewIID   = regexp.MustCompile(`workflowInboxActionView\((\d+),`)
	rePr        = regexp.MustCompile(`pr(\d)`)
	reIIDURL    = regexp.MustCompile(`[?&]iid=(\d+)`)
)

func soDigitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func textoSimples(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.Join(strings.Fields(s), " ")
}

// parseChamados lê a #table_elements_inbox (colunas por posição, 8.4)
// via o leitor real; reserva local abaixo se ele falhar.
func parseChamados(html string) (Leitura, error) {
	// O leitor real espera o onclick (removido pela limpeza 5.3); tenta
	// primeiro, e cai na reserva local se falhar ou vier vazio.
	if r, err := workflow.LerChamados(html); err == nil && len(r.Linhas) > 0 {
		out := Leitura{Fonte: "workflow", Lista: "chamados", Pagina: 1, Paginas: 1, Completa: r.Completa, Divergente: r.Divergente}
		for _, c := range r.Linhas {
			m := map[string]any{
				"IID": itoa(c.IID), "Data": c.Data, "Processo": c.Processo,
				"Numero": c.Numero, "Categoria": c.Categoria,
				"PrioridadeIcone": c.PrioridadeIcone, "Atividade": c.Atividade,
				"AtribuidoA": c.AtribuidoA, "FilaDoSetor": c.FilaDoSetor,
			}
			out.Linhas = append(out.Linhas, Linha{Chave: itoa(c.IID), Dados: m})
		}
		return out, nil
	}
	return parseChamadosLocal(html)
}

func parseChamadosLocal(html string) (Leitura, error) {
	if strings.TrimSpace(html) == "" {
		return Leitura{}, fmt.Errorf("HTML vazio")
	}
	lower := strings.ToLower(html)
	if !strings.Contains(lower, "table_elements_inbox") {
		return Leitura{}, fmt.Errorf("tabela table_elements_inbox não encontrada")
	}
	out := Leitura{Fonte: "workflow", Lista: "chamados", Pagina: 1, Paginas: 1, Completa: true}
	reTR := regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	reTD := regexp.MustCompile(`(?is)<td\b[^>]*>(.*?)</td>`)
	strip := regexp.MustCompile(`(?s)<[^>]*>`)
	for _, m := range reTR.FindAllStringSubmatch(html, -1) {
		inner := m[1]
		if strings.Contains(strings.ToLower(inner), "table_elements_tr_line") {
			continue
		}
		tds := reTD.FindAllStringSubmatch(inner, -1)
		if len(tds) < 6 {
			continue
		}
		iidM := reToggleIID.FindStringSubmatch(tds[1][0] + " " + tds[1][1])
		if iidM == nil {
			iidM = reToggleIID.FindStringSubmatch(inner)
		}
		if iidM == nil {
			// o HTML limpo não tem onclick (removido em 5.3); o iid
			// também aparece em workflowInboxActionView(<iid>, ...).
			iidM = reViewIID.FindStringSubmatch(inner)
		}
		if iidM == nil {
			continue
		}
		cels := make([]string, len(tds))
		raws := make([]string, len(tds))
		for i, td := range tds {
			raws[i] = td[0]
			cels[i] = textoSimples(strip.ReplaceAllString(td[1], " "))
		}
		var c Chamado
		c.IID = iidM[1]
		if d, err := parseDataHora(cels[0]); err == nil {
			c.Data = d
		} else {
			c.Data = cels[0]
		}
		c.Processo = cels[1]
		if idx := strings.Index(cels[2], " - "); idx >= 0 {
			c.Numero = strings.TrimSpace(cels[2][:idx])
			c.Categoria = strings.TrimSpace(cels[2][idx+3:])
		} else {
			c.Numero = cels[2]
		}
		if pm := rePr.FindStringSubmatch(raws[3]); pm != nil {
			c.PrioridadeIcone = "pr" + pm[1]
		}
		c.Atividade = cels[4]
		if strings.TrimSpace(cels[5]) == "*" || strings.TrimSpace(cels[5]) == "" {
			c.FilaDoSetor = true
		} else {
			c.AtribuidoA = cels[5]
		}
		out.Linhas = append(out.Linhas, Linha{Chave: c.IID, Dados: structParaMapa(c)})
	}
	return out, nil
}

var reRotulo = map[string]string{
	"Data": "Data", "Organização de Origem": "Organizacao", "Área": "Area",
	"Autor": "Autor", "Solicitante": "Solicitante", "E-mail": "Email",
	"Telefone": "Telefone", "Protocolo": "Numero", "Atribuído para": "AtribuidoA",
	"Categoria": "Categoria", "Serviço": "Servico", "Descrição da Solicitação": "Descricao",
}

// parseDetalhe lê o detalhe do chamado por rótulo (8.5)
// via o leitor real; reserva local abaixo se ele falhar.
func parseDetalhe(html, url string) (Leitura, error) {
	if r, err := workflow.LerDetalhe(html, url); err == nil && r.IID != 0 {
		m := map[string]any{
			"IID": itoa(r.IID), "Data": r.Data, "Organizacao": r.OrganizacaoOrigem,
			"Area": r.Area, "Autor": r.Autor, "Solicitante": r.Solicitante,
			"Email": r.Email, "Telefone": r.Telefone, "Numero": r.Protocolo,
			"AtribuidoA": r.AtribuidoPara, "Categoria": r.Categoria,
			"Servico": r.Servico, "Descricao": r.DescricaoSolicitacao,
			"Sistemas": r.Sistemas, "Prioridade": r.Prioridade,
		}
		out := Leitura{Fonte: "workflow", Lista: "chamado_detalhe", Pagina: 1, Paginas: 1, Completa: true}
		out.Linhas = []Linha{{Chave: itoa(r.IID), Dados: m}}
		return out, nil
	}
	return parseDetalheLocal(html, url)
}

func parseDetalheLocal(html, url string) (Leitura, error) {
	if strings.TrimSpace(html) == "" {
		return Leitura{}, fmt.Errorf("HTML vazio")
	}
	if !strings.Contains(html, "Dados da Ocorr") {
		return Leitura{}, fmt.Errorf("detalhe sem Dados da Ocorrência (sessão expirada?)")
	}
	iid := ""
	if m := reIIDURL.FindStringSubmatch(url); m != nil {
		iid = m[1]
	}
	var d ChamadoDetalhe
	d.IID = iid
	vals := rotulos(html)
	for rot, campo := range reRotulo {
		v := vals[rot]
		switch campo {
		case "Data":
			if p, err := parseDataHora(v); err == nil {
				d.Data = p
			} else {
				d.Data = v
			}
		case "Organizacao":
			d.Organizacao = v
		case "Area":
			d.Area = v
		case "Autor":
			d.Autor = v
		case "Solicitante":
			d.Solicitante = v
		case "Email":
			d.Email = v
		case "Telefone":
			d.Telefone = v
		case "Numero":
			d.Numero = v
		case "AtribuidoA":
			d.AtribuidoA = v
		case "Categoria":
			d.Categoria = v
		case "Servico":
			d.Servico = v
		case "Descricao":
			d.Descricao = v
		}
	}
	d.Sistemas = sistemasMarcados(html)
	d.Prioridade = prioridadeMarcada(html)
	out := Leitura{Fonte: "workflow", Lista: "chamado_detalhe", Pagina: 1, Paginas: 1, Completa: true}
	out.Linhas = []Linha{{Chave: iid, Dados: structParaMapa(d)}}
	return out, nil
}

var rePar = regexp.MustCompile(`(?is)<t[dh]\b[^>]*>(.*?)</t[dh]>`)

func rotulos(html string) map[string]string {
	strip := regexp.MustCompile(`(?s)<[^>]*>`)
	cels := rePar.FindAllStringSubmatch(html, -1)
	textos := make([]string, 0, len(cels))
	for _, c := range cels {
		textos = append(textos, textoSimples(strip.ReplaceAllString(c[1], " ")))
	}
	out := map[string]string{}
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for i := 0; i+1 < len(textos); i++ {
		if _, ok := reRotulo[norm(textos[i])]; ok && norm(textos[i+1]) != "" {
			if _, ja := out[norm(textos[i])]; !ja {
				out[norm(textos[i])] = textos[i+1]
			}
		}
	}
	return out
}

func sistemasMarcados(html string) []string {
	var out []string
	re := regexp.MustCompile(`(?is)<img\b[^>]*src="[^"]*(icon_checked(?:_none)?\.png)"[^>]*>\s*</td>\s*<td[^>]*>(.*?)</td>`)
	strip := regexp.MustCompile(`(?s)<[^>]*>`)
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		if strings.Contains(m[1], "none") {
			continue
		}
		nome := textoSimples(strip.ReplaceAllString(m[2], " "))
		if nome != "" {
			out = append(out, nome)
		}
	}
	return out
}

func prioridadeMarcada(html string) string {
	re := regexp.MustCompile(`(?is)<img\b[^>]*src="[^"]*(icon_checked(?:_none)?\.png)"[^>]*>\s*</td>\s*<td[^>]*>(.*?)</td>`)
	strip := regexp.MustCompile(`(?s)<[^>]*>`)
	lower := func(s string) string { return strings.ToLower(textoSimples(strip.ReplaceAllString(s, " "))) }
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		if strings.Contains(m[1], "none") {
			continue
		}
		t := lower(m[2])
		switch {
		case strings.HasPrefix(t, "emerg"):
			return "emergencia"
		case strings.HasPrefix(t, "urg"):
			return "urgencia"
		case strings.HasPrefix(t, "alta"):
			return "alta"
		case strings.HasPrefix(t, "média") || strings.HasPrefix(t, "media"):
			return "media"
		case strings.HasPrefix(t, "baixa"):
			return "baixa"
		}
	}
	return ""
}

var reDH = regexp.MustCompile(`^(\d{2})/(\d{2})/(\d{4})(?:\s+(\d{2}):(\d{2})(?::(\d{2}))?)?$`)

func parseDataHora(s string) (string, error) {
	m := reDH.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", fmt.Errorf("data inválida: %q", s)
	}
	dia, _ := strconv.Atoi(m[1])
	mes, _ := strconv.Atoi(m[2])
	ano, _ := strconv.Atoi(m[3])
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("America/Sao_Paulo", -3*3600)
	}
	if m[4] == "" {
		t := time.Date(ano, time.Month(mes), dia, 0, 0, 0, 0, loc)
		return t.Format("2006-01-02"), nil
	}
	h, _ := strconv.Atoi(m[4])
	min, _ := strconv.Atoi(m[5])
	seg := 0
	if m[6] != "" {
		seg, _ = strconv.Atoi(m[6])
	}
	t := time.Date(ano, time.Month(mes), dia, h, min, seg, 0, loc)
	return t.UTC().Format(time.RFC3339), nil
}
