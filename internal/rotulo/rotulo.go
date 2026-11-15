// Package rotulo traduz valores guardados no banco (estados, finalidades)
// para o texto da tela. Não importa nada do TARS, para o painel da chefe
// poder usá-lo sem tocar no resto.
package rotulo

import "fmt"

var nomes = map[string]string{
	// item
	"novo": "novo", "triado": "na fila", "no_foco": "na folha", "aguardando": "aguardando",
	"concluido": "concluído", "descartado": "descartado",
	// projeto e tarefa
	"ativo": "ativo", "pausado": "pausado", "concluida": "concluída", "aberta": "aberta",
	// plano da IA e suas ações
	"pendente": "pendente", "aplicado": "aplicado", "expirado": "expirado",
	"aprovada": "aprovada", "rejeitada": "rejeitada", "feita": "feita", "falhou": "falhou",
	// finalidade da chamada à IA
	"triagem": "triagem", "prompt": "prompt agendado", "biblioteca": "biblioteca",
	"agente": "pedido ao TARS", "memoria": "memória",
	// tipo de lembrança
	"preferencia": "preferência", "fato": "fato", "decisao": "decisão", "pessoa": "pessoa", "procedimento": "jeito de fazer", "avaliacao": "avaliação de modelos", "prazo": "prazo sugerido",
}

// De devolve o texto da tela para um valor interno; o que não conhece volta igual.
func De(v string) string {
	if n, ok := nomes[v]; ok {
		return n
	}
	return v
}

// Plural escreve "1 tarefa" ou "3 tarefas" a partir de qualquer número.
func Plural(n any, um, varios string) string {
	s := fmt.Sprint(n)
	if s == "1" {
		return "1 " + um
	}
	return s + " " + varios
}
