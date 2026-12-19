package app

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"tars/internal/paineltrabalho"
)

type providenciaPlano struct {
	ID          int64  `json:"id"`
	Delegacao   int64  `json:"delegacao,omitempty"`
	Titulo      string `json:"titulo"`
	Fonte       string `json:"fonte"`
	Acao        string `json:"acao"`
	Motivo      string `json:"motivo"`
	Prazo       string `json:"prazo,omitempty"`
	Responsavel string `json:"responsavel,omitempty"`
	Retorno     string `json:"retorno,omitempty"`
	Mensagem    int64  `json:"mensagem,omitempty"`
	Assunto     string `json:"assunto,omitempty"`
	Rascunho    string `json:"rascunho,omitempty"`
	Resultado   string `json:"resultado,omitempty"`
	Preferencia int64  `json:"preferencia,omitempty"`
}

type candidatoPlano struct {
	providenciaPlano
	Contexto   string `json:"contexto,omitempty"`
	Trecho     string `json:"previaOuNota,omitempty"`
	Projeto    string `json:"projeto,omitempty"`
	Evidencia  string `json:"trechoMensagem,omitempty"`
	Referencia string `json:"referencia,omitempty"`
	Prioridade int    `json:"prioridade,omitempty"`
	Protegido  bool   `json:"prioridadeExplicita,omitempty"`
	grupo      int
	ocorrido   int64
	limite     string
}

type chavePlano struct{ item, delegacao int64 }

const (
	planoExplicito = iota
	planoCorrigido
	planoPrazo
	planoRetorno
	planoRotina
)

func candidatoDoItem(i paineltrabalho.Item, projeto, hoje string) candidatoPlano {
	titulo := curto(i.Titulo, 250)
	c := candidatoPlano{providenciaPlano: providenciaPlano{
		ID: i.ID, Titulo: titulo, Fonte: i.Fonte, Acao: titulo,
		Motivo: "Atividade em aberto.", Prazo: i.Prazo,
	}, Contexto: curto(i.Detalhe, 400), Projeto: curto(projeto, 120), Prioridade: i.Prioridade,
		grupo: planoRotina, ocorrido: i.Ocorrido, limite: i.Prazo}
	if i.Fonte == "eprotocolo" || i.Fonte == "workflow" {
		c.Referencia = curto(i.Referencia, 90)
	}
	switch {
	case i.Foco == "agora":
		c.grupo, c.Protegido = planoExplicito, true
		c.Motivo = cmp.Or(i.Pedido, "Prioridade imediata marcada no TARS.")
	case i.Prazo != "" && i.Prazo < hoje:
		c.grupo = planoPrazo
		c.Motivo = "Prazo vencido."
	case i.Prazo == hoje:
		c.grupo = planoPrazo
		c.Motivo = "Prazo vence hoje."
	case i.Foco == "normal":
		c.Motivo = "Atividade fixada no foco."
	case i.Prazo != "":
		c.Motivo = "Atividade em aberto com prazo registrado."
	}
	return c
}

func chaveReferenciaPlano(i paineltrabalho.Item) *regexp.Regexp {
	ref := strings.TrimSpace(i.Referencia)
	if ref == "" || len(ref) > 90 {
		return nil
	}
	switch i.Fonte {
	case "workflow":
		if strings.IndexFunc(ref, func(r rune) bool { return r < '0' || r > '9' }) == -1 {
			return regexp.MustCompile(`(?i)\b(?:chamado|workflow)\s*(?:n[º°.]?\s*)?[#:]?\s*` + ref + `\b`)
		}
	case "eprotocolo":
		if len(ref) >= 8 && !strings.Contains(ref, "/") {
			return regexp.MustCompile(`\b` + regexp.QuoteMeta(ref) + `\b`)
		}
	}
	return nil
}

func candidatoRetorno(d paineltrabalho.Delegacao, projeto, hoje string, mensagens []paineltrabalho.MensagemPlano, priorizado bool) (candidatoPlano, int64, bool) {
	c := candidatoDoItem(d.Item, projeto, hoje)
	c.Delegacao, c.Retorno, c.Responsavel = d.ID, d.Previsto, d.Pessoa
	c.Contexto = curto(d.Motivo+" "+c.Contexto, 500)
	c.Acao = "Cobrar retorno"
	c.Motivo = "Retorno combinado para hoje."
	c.Rascunho = fmt.Sprintf("Olá, %s. Você consegue me informar o andamento de “%s”? O retorno estava combinado para %s.",
		d.Pessoa, c.Titulo, diaPlano(d.Previsto))
	c.limite = d.Previsto
	c.grupo, c.Protegido = planoRetorno, false
	var chegou int64
	if ref := chaveReferenciaPlano(d.Item); ref != nil {
		for _, m := range mensagens {
			if m.Ocorrido > d.Criado && ref.MatchString(m.Titulo+" "+m.Texto) {
				c.Mensagem, c.Assunto, c.Evidencia = m.ID, curto(m.Titulo, 180), curto(strings.TrimSpace(m.Texto), 500)
				chegou = m.Ocorrido
				break
			}
		}
	}
	switch {
	case c.Mensagem != 0:
		c.Acao, c.Motivo, c.Rascunho = "Conferir possível retorno", "Uma mensagem recebida após a delegação cita a referência desta atividade.", ""
		c.grupo = planoPrazo
	case c.Prazo != "" && d.Previsto >= c.Prazo:
		c.Motivo = "O retorno está combinado para o dia do prazo ou depois."
		c.grupo, c.limite = planoPrazo, c.Prazo
	case d.Previsto < hoje:
		c.Motivo = "O retorno combinado está em atraso."
	case d.Previsto > hoje:
		c.Motivo = "Você trouxe este retorno para o plano de hoje."
		return c, chegou, priorizado
	}
	return c, chegou, true
}

func diaPlano(dia string) string {
	t, err := time.Parse(time.DateOnly, dia)
	if err != nil {
		return dia
	}
	return t.Format("02/01/2006")
}

func candidatosDoPlano(p paineltrabalho.Painel, estado paineltrabalho.EstadoPlano, mensagens []paineltrabalho.MensagemPlano) []candidatoPlano {
	projetos := make(map[string]paineltrabalho.Projeto, len(p.Projetos))
	for _, projeto := range p.Projetos {
		projetos[projeto.ID] = projeto
	}
	correcoes := make(map[chavePlano]paineltrabalho.CorrecaoPlano, len(estado.Correcoes))
	for _, c := range estado.Correcoes {
		correcoes[chavePlano{c.Item, c.Delegacao}] = c
	}
	retornos := map[int64]paineltrabalho.Delegacao{}
	for _, d := range p.Delegacoes {
		if d.Retornou > retornos[d.Item.ID].Retornou {
			retornos[d.Item.ID] = d
		}
	}
	var candidatos []candidatoPlano
	incluir := func(c candidatoPlano, quandoMudou int64) {
		if ajuste, ok := correcoes[chavePlano{c.ID, c.Delegacao}]; ok {
			if (ajuste.Acao == "adiar" || ajuste.Acao == "cobrada") && quandoMudou <= ajuste.Criada {
				return
			}
			if ajuste.Acao == "priorizar" {
				if !c.Protegido {
					c.grupo, c.Protegido = planoCorrigido, true
				}
				c.Motivo = cmp.Or(ajuste.Texto, "Você priorizou esta providência para hoje.")
			}
		}
		candidatos = append(candidatos, c)
	}
	for _, fila := range [][]paineltrabalho.Item{p.Agora, p.Foco, p.Fila} {
		for _, item := range fila {
			if !p.Correio[item.ID].Oculto() || item.Foco != "" {
				c := candidatoDoItem(item, projetos[item.Projeto].Nome, p.Hoje)
				if retorno := retornos[item.ID]; retorno.Retornou > 0 && retorno.Retornou == item.Ocorrido {
					c.Acao = "Dar seguimento ao retorno"
					c.Motivo = "O retorno foi confirmado e a atividade está com você."
					c.Resultado = curto(retorno.Resultado, 400)
					c.grupo = min(c.grupo, planoRetorno)
				}
				incluir(c, item.Ocorrido)
			}
		}
	}
	for _, d := range p.Delegacoes {
		projeto := projetos[d.Item.Projeto]
		if d.Retornou != 0 || d.Item.Concluido != 0 || d.Item.Removido || projeto.Arquivado {
			continue
		}
		c, chegou, ok := candidatoRetorno(d, projeto.Nome, p.Hoje, mensagens,
			correcoes[chavePlano{d.Item.ID, d.ID}].Acao == "priorizar")
		if ok {
			mudou := max(chegou, d.Item.Ocorrido, d.Criado)
			for _, m := range d.Mudancas {
				mudou = max(mudou, m.Em)
			}
			incluir(c, mudou)
		}
	}
	slices.SortStableFunc(candidatos, func(a, b candidatoPlano) int {
		if n := cmp.Compare(a.grupo, b.grupo); n != 0 {
			return n
		}
		if a.grupo == planoExplicito {
			return 0
		}
		if n := cmp.Compare(cmp.Or(a.limite, "9999"), cmp.Or(b.limite, "9999")); n != 0 {
			return n
		}
		if a.grupo == planoPrazo && (a.Delegacao != 0) != (b.Delegacao != 0) {
			if a.Delegacao != 0 {
				return -1
			}
			return 1
		}
		if n := cmp.Compare(b.Prioridade, a.Prioridade); n != 0 {
			return n
		}
		return cmp.Compare(b.ocorrido, a.ocorrido)
	})
	// Uma cópia já citada como evidência aparece junto da providência.
	vinculadas := map[int64]bool{}
	for _, c := range candidatos {
		if c.Mensagem != 0 {
			vinculadas[c.Mensagem] = true
		}
	}
	return slices.DeleteFunc(candidatos, func(c candidatoPlano) bool {
		email := p.Correio[c.ID]
		return c.Fonte == "conecta" && !c.Protegido && c.Prazo == "" && vinculadas[c.ID] &&
			email.Copia && !email.Direto && !email.Mencao && email.Manual != "importante"
	})
}
