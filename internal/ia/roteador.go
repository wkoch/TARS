package ia

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Rota é o que o roteador do assistente decidiu antes do modelo forte
// (spec-memoria-aprendizado.md 16). Tipo vazio: segue para o agente.
type Rota struct {
	Tipo          string // "consulta" ou "memorizar"; "" = agente
	Consulta      string // vence, falta ou quem
	Nota          string // o que memorizar, sem o "lembre que"
	TipoLembranca string
}

// Limiares do roteador, medidos com o Jev real em 15/11/2026 (16 frases,
// metade consultas e metade pedidos que só parecem consulta). A rota sai com
// 0,9 a 1,0 e não separa nada sozinha; quem separa é o Noul "direta": 0,70 a
// 0,97 nas consultas e no máximo 0,55 no resto ("quanto falta para terminar
// o projeto?"). Errar para o lado do agente custa só o modelo forte.
const (
	rotaMin     = 0.8
	diretaMin   = 0.65
	consultaMin = 0.55 // tipo errado só mostra a lista errada; o Diário conta como refeita
	pedidoMax   = 300  // caracteres: pedido longo é conversa
)

// prefixosNota são os começos que tornam um pedido uma nota para a memória.
// "Lembre-me de…" fica de fora: é pedido de lembrete, não informação.
var prefixosNota = []string{"lembre-se de que ", "lembre-se que ", "lembre que ", "lembrar que ", "anote que ", "guarde que ", "memorize que ", "saiba que "}

// NotaDoPedido tira o "lembre que" do começo e devolve a nota; vazio quando o
// pedido não começa assim ou a nota não cabe em 200 caracteres.
func NotaDoPedido(pedido string) string {
	p := strings.TrimSpace(pedido)
	baixo := strings.ToLower(p)
	for _, pre := range prefixosNota {
		if strings.HasPrefix(baixo, pre) {
			nota := strings.TrimSpace(p[len(pre):])
			if nota == "" || utf8.RuneCountInString(nota) > 200 {
				return ""
			}
			r, n := utf8.DecodeRuneInString(nota)
			return string(unicode.ToUpper(r)) + nota[n:]
		}
	}
	return ""
}

var perguntasRota = map[string]Pergunta{
	"rota": {Tipo: "choice", Instrucoes: "O que o dono está pedindo ao assistente nesta mensagem?", Criterios: map[string]string{
		"consulta": "Ver dados do trabalho que se respondem com uma lista: o que vence, o que falta hoje, quem está com o quê",
		"acao":     "Mudar alguma coisa: abrir o dia, pôr ou trocar item, marcar feito, delegar, criar",
		"conversa": "Conversar, explicar, opinar, escrever um texto, consultar histórico de atividades ou responder algo que pede raciocínio",
		"lembrar":  "Guardar uma informação, preferência ou decisão para o assistente saber depois",
	}},
	// Redação medida em 15/11: a anterior ("uma lista pronta basta?") dava 0,2 a 0,6 às consultas.
	"direta": {Tipo: "noul", Instrucoes: "A mensagem só pede uma destas listas prontas, sem filtros adicionais: prazos próximos, o que falta na folha de hoje ou o que está com outras pessoas?",
		Criterios: map[string]string{"true": "Só pede uma das três listas prontas", "false": "Pede filtros específicos, contagem, detalhes, histórico, priorização de mensagens, opinião, explicação ou mudança"}},
	"consulta": {Tipo: "choice", Instrucoes: "Se a mensagem for uma consulta aos dados, qual destas ela pede?", Criterios: map[string]string{
		"vence": "O que vence ou tem prazo nos próximos dias",
		"falta": "O que ainda falta fazer hoje, na folha do dia",
		"quem":  "Quem está com o quê: itens delegados ou aguardando outras pessoas",
	}},
	"tipo": {Tipo: "choice", Instrucoes: "Se a mensagem pedir para guardar algo, que tipo de informação é?", Criterios: map[string]string{
		"preferencia": "Preferência ou jeito de trabalhar do dono", "fato": "Fato sobre o trabalho",
		"decisao": "Decisão tomada", "pessoa": "Algo sobre uma pessoa", "procedimento": "Como se faz alguma coisa",
	}},
}

// Rotear pergunta ao Jev, numa chamada só, se o pedido é uma consulta direta
// ou uma nota para a memória. Sem o Jev, com falha ou com dúvida, devolve a
// rota vazia e o pedido segue para o agente como antes. anterior é a última
// resposta do assistente: uma continuação ("e o segundo?") é conversa.
func (c *Cliente) Rotear(ctx context.Context, pedido, anterior string) Rota {
	cfg := c.cfg()
	modelo := cfg["ia.modelo_triagem"]
	pedido = strings.TrimSpace(pedido)
	if cfg["ia.ativa"] != "true" || !ehModeloDecisoes(modelo) || pedido == "" || utf8.RuneCountInString(pedido) > pedidoMax {
		return Rota{}
	}
	estado := []string{"Mensagem do dono ao assistente: " + pedido}
	if a := strings.TrimSpace(anterior); a != "" {
		estado = append([]string{"Resposta anterior do assistente: " + cortarTexto(a, 600)}, estado...)
	}
	cx, cancelar := context.WithTimeout(ctx, 8*time.Second)
	defer cancelar()
	r, err := c.Decidir(cx, "agente", modelo, estado, perguntasRota, nil)
	if err != nil || r == nil {
		return Rota{}
	}
	rota := r.Respostas["rota"]
	if probEscolhida(rota) < rotaMin {
		return Rota{}
	}
	switch rota.Choice {
	case "consulta":
		d, q := r.Respostas["direta"], r.Respostas["consulta"]
		if d.Noul != nil && *d.Noul >= diretaMin && probEscolhida(q) >= consultaMin {
			switch q.Choice {
			case "vence", "falta", "quem":
				return Rota{Tipo: "consulta", Consulta: q.Choice}
			}
		}
	case "lembrar":
		if nota := NotaDoPedido(pedido); nota != "" {
			tipo := r.Respostas["tipo"].Choice
			if tipo == "" {
				tipo = "fato"
			}
			return Rota{Tipo: "memorizar", Nota: nota, TipoLembranca: tipo}
		}
	}
	return Rota{}
}
