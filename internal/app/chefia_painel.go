package app

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"tars/internal/paineltrabalho"
)

type indicadoresChefia struct {
	Abertas    int `json:"abertas"`
	EmFoco     int `json:"emFoco"`
	Urgentes   int `json:"urgentes"`
	Delegadas  int `json:"delegadas"`
	Recebidas  int `json:"recebidas"`
	Prazos     int `json:"prazos"`
	Retornos   int `json:"retornos"`
	Concluidas int `json:"concluidas"`
}

type pessoaChefia struct {
	participante
	Indicadores indicadoresChefia `json:"indicadores"`
}

type alertaChefia struct {
	registroEquipe
	Tipo string `json:"tipo"`
	Data string `json:"data,omitempty"`
}

type sinaisChefia struct {
	prazo, retorno, urgente bool
}

func (s sinaisChefia) principal(v registroEquipe) (string, string) {
	switch {
	case s.retorno && (!s.prazo || v.Retorno <= v.Prazo):
		return "retorno", v.Retorno
	case s.prazo:
		return "prazo", v.Prazo
	case s.urgente:
		return "urgente", ""
	default:
		return "", ""
	}
}

func medirChefia(i *indicadoresChefia, v registroEquipe, hoje string, inicio int64) sinaisChefia {
	switch v.Estado {
	case "fora", "arquivada":
		return sinaisChefia{}
	case "concluida":
		if v.Conclusao >= inicio {
			i.Concluidas++
		}
		return sinaisChefia{}
	case "foco":
		i.EmFoco++
	case "urgente":
		i.Urgentes++
	case "delegada":
		i.Delegadas++
	}
	i.Abertas++
	s := sinaisChefia{prazo: v.Prazo != "" && v.Prazo <= hoje,
		retorno: v.Estado == "delegada" && v.Retorno != "" && v.Retorno <= hoje,
		urgente: v.Estado == "urgente"}
	if s.prazo {
		i.Prazos++
	}
	if s.retorno {
		i.Retornos++
	}
	return s
}

func ordenarRelatorio(sinal string, datas map[string]string, lista []registroEquipe) {
	if sinal == "" {
		return
	}
	slices.SortStableFunc(lista, func(a, b registroEquipe) int {
		switch sinal {
		case "concluida":
			return cmp.Compare(b.Conclusao, a.Conclusao)
		case "urgente":
			return cmp.Compare(b.Marcado, a.Marcado)
		case "prazo":
			return strings.Compare(a.Prazo, b.Prazo)
		case "retorno":
			return strings.Compare(a.Retorno, b.Retorno)
		default:
			return compararDatasAlerta(datas[a.Usuario+"/"+strconv.FormatInt(a.ID, 10)], datas[b.Usuario+"/"+strconv.FormatInt(b.ID, 10)])
		}
	})
}

func inicioChefia(hoje string) int64 {
	data, _ := time.ParseInLocation(time.DateOnly, hoje, fusoAgenda())
	return data.AddDate(0, 0, -6).UnixMilli()
}

func (e *Equipe) prepararPrioridade(w http.ResponseWriter, r *http.Request, c Conta) {
	var f struct {
		Usuario string
		Item    int64
	}
	if !lerJSON(w, r, &f, 4096) {
		return
	}
	ctx := r.Context()
	alvo, err := e.conta(ctx, f.Usuario)
	if err != nil {
		responder(w, err)
		return
	}
	regs, err := e.registros(ctx, []Conta{alvo})
	if err != nil {
		responder(w, err)
		return
	}
	pos := slices.IndexFunc(regs, func(v registroEquipe) bool {
		return v.ID == f.Item && (v.Estado == "fila" || v.Estado == "foco" || v.Estado == "urgente")
	})
	if pos < 0 {
		responder(w, paineltrabalho.Regra("Esta atividade já saiu da fila ou está com outra pessoa."))
		return
	}
	v := regs[pos]
	v.Detalhe = ""
	d := e.salvarRascunho(c, rascunhoEquipe{Tipo: "prioridade", Usuario: alvo.Usuario, contaAlvo: alvo.ID, Itens: []registroEquipe{v}})
	escrever(w, 200, d)
}

func ordenarAlertas(a, b alertaChefia) int { return compararDatasAlerta(a.Data, b.Data) }

func compararDatasAlerta(a, b string) int {
	if a == "" && b != "" {
		return 1
	}
	if a != "" && b == "" {
		return -1
	}
	return strings.Compare(a, b)
}
