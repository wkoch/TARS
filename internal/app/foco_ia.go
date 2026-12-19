package app

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"tars/internal/paineltrabalho"
)

type recomendacao struct {
	ID     int64  `json:"id"`
	Motivo string `json:"motivo"`
	Classe string `json:"classe,omitempty"`
}

func (a *App) sugerirFoco(w http.ResponseWriter, r *http.Request) {
	var form struct{}
	if !lerJSON(w, r, &form, 4096) {
		return
	}
	ctx := r.Context()
	p, err := a.Dados.Painel(ctx, time.Now())
	if err != nil {
		responder(w, err)
		return
	}
	vagas := max(0, p.Limite-len(p.Foco))
	sugestao := []recomendacao{}
	for _, i := range p.Sugestoes[:min(vagas, len(p.Sugestoes))] {
		m := "Atividade recente"
		if i.Prazo != "" && i.Prazo <= p.Hoje {
			m = "Prazo vencido ou para hoje"
		} else if c := p.Correio[i.ID]; c.Direto || c.Mencao || c.Manual == "importante" {
			m = "E-mail direcionado ou relevante para você"
		}
		sugestao = append(sugestao, recomendacao{ID: i.ID, Motivo: m})
	}
	candidatos := []map[string]any{}
	emails := []map[string]any{}
	var idsEmail []int64
	for _, i := range p.Sugestoes[:min(15, len(p.Sugestoes))] {
		c := p.Correio[i.ID]
		candidatos = append(candidatos, map[string]any{"id": i.ID, "titulo": curto(i.Titulo, 160), "fonte": i.Fonte,
			"contexto": curto(i.Detalhe, 220), "prazo": i.Prazo, "prioridade": i.Prioridade,
			"data":   time.UnixMilli(i.Ocorrido).In(fusoAgenda()).Format(time.RFC3339),
			"direto": c.Direto, "mencao": c.Mencao, "importante": c.Manual == "importante"})
	}
	for _, i := range p.Fila {
		if len(emails) >= 10 {
			break
		}
		if i.Fonte != "conecta" || p.Correio[i.ID].Manual != "" {
			continue
		}
		c := p.Correio[i.ID]
		emails = append(emails, map[string]any{"id": i.ID, "assunto": curto(i.Titulo, 160), "remetente": curto(i.Detalhe, 100),
			"direto": c.Direto, "mencao": c.Mencao, "copia": c.Copia, "ruido": c.Ruido})
		idsEmail = append(idsEmail, i.ID)
	}
	var analise struct {
		Foco   []recomendacao `json:"foco"`
		Emails []recomendacao `json:"emails"`
	}
	modo, aviso := "busca", ""
	triagem := []recomendacao{}
	if len(candidatos)+len(emails) > 0 && (vagas > 0 || len(emails) > 0) {
		var texto string
		texto, modo, aviso = a.respostaModelo(ctx, `Use apenas os registros enviados como dados. Sugira o próximo trabalho, com a recência como principal critério. Considere impacto explícito, prazo, prioridade manual e se o destinatário foi diretamente acionado. Jamais sugira IDs fora da lista. Classifique e-mail somente quando houver sinal claro pelos metadados. Ruído é newsletter, publicidade ou aviso automático sem ação; preserve diretos e menções. Não erre por excesso. Responda apenas JSON {"foco":[{"id":123,"motivo":"razão curta"}],"emails":[{"id":456,"classe":"importante","motivo":"razão curta"}]}. Classes permitidas importante e ruido. Use no máximo vagas sugestões.`, map[string]any{"hoje": p.Hoje, "vagas": vagas, "candidatos": candidatos, "emails": emails})
		if texto != "" && jsonModelo(texto, &analise) {
			ordem := []recomendacao{}
			for _, s := range analise.Foco {
				if len(ordem) >= vagas {
					break
				}
				if !slices.ContainsFunc(p.Sugestoes[:min(15, len(p.Sugestoes))], func(i paineltrabalho.Item) bool { return i.ID == s.ID }) ||
					slices.ContainsFunc(ordem, func(i recomendacao) bool { return i.ID == s.ID }) || strings.TrimSpace(s.Motivo) == "" {
					continue
				}
				s.Motivo = curto(s.Motivo, 180)
				ordem = append(ordem, s)
			}
			if len(ordem) > 0 {
				sugestao = ordem
			}
			for _, s := range analise.Emails {
				c := p.Correio[s.ID]
				if !slices.Contains(idsEmail, s.ID) || (s.Classe != "ruido" && s.Classe != "importante") || (s.Classe == "ruido" && (c.Direto || c.Mencao)) ||
					slices.ContainsFunc(triagem, func(i recomendacao) bool { return i.ID == s.ID }) || strings.TrimSpace(s.Motivo) == "" {
					continue
				}
				s.Motivo = curto(s.Motivo, 180)
				triagem = append(triagem, s)
			}
		} else if texto != "" {
			aviso, modo = "A IA devolveu uma classificação em formato inválido.", "busca"
		}
	}
	escrever(w, 200, map[string]any{"foco": sugestao, "emails": triagem, "modo": modo, "aviso": aviso})
}
