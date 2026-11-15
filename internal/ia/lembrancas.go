package ia

import (
	"context"
)

// Memoria é o que a IA usa da memória do TARS (internal/memoria). A memória
// fica do outro lado desta interface para que só ela escreva nas lembranças.
type Memoria interface {
	// Bloco é o bloco "MEMÓRIA" com teto de tokens para um pedido.
	Bloco(ctx context.Context, pedido, contexto string) (texto string, tokens int)
	// Lembrar, Memorizar e Esquecer são as ferramentas do agente. Devolvem JSON.
	Lembrar(q, escopo string, incluirArquivo bool) string
	Memorizar(texto, tipo, escopo string, planoID int64) string
	Esquecer(id int64) string
	FichaProjeto(id int64) string
	Mapa() string
	FichaPessoa(nome string) string
	// Perfil são os hábitos ativos ligados ao item e as lembranças quentes
	// globais, em linhas, para o estado da triagem do Jev.
	Perfil(alvo string) string
}

// FerramentasMemoria rodam na hora, sem aprovação: são escrita interna da
// memória (spec-memoria-aprendizado.md 5), nunca ação nas coisas do dono.
var FerramentasMemoria = []string{"lembrar", "memorizar", "esquecer", "ficha_projeto", "mapa_projetos", "ficha_pessoa"}

const sistemaMemoria = `
- Memória: o bloco MEMÓRIA, quando vier, traz o que o TARS lembra do dono; os dados do banco (prazos, estados, folha) valem mais que ele. Use lembrar antes de dizer que não sabe, e não repita o que já está no bloco.
- Quando o dono disser "lembre que…" ou contar uma preferência, decisão ou jeito de fazer que valha depois, use memorizar (uma ideia por nota, até 200 caracteres). Quando pedir para esquecer, use esquecer. Isso não precisa de aprovação.`

// UsarMemoria liga o agente e o cliente à memória.
func (a *Agente) UsarMemoria(m Memoria) { a.mem = m; a.cli.mem = m }

func catalogoMemoria() []any {
	return []any{
		ferramenta("lembrar", "Procura no que o TARS lembra do dono (lembranças e, se nada responder, conversas, itens e e-mails recentes).", esquema(map[string]campo{
			"q": {tipo: "string", desc: "O que procurar."}, "escopo": {tipo: "string", desc: "global, projeto:<id> ou pessoa:<nome> (opcional)."},
			"incluir_arquivo": {tipo: "boolean", desc: "Também as lembranças arquivadas."}}, "q")),
		ferramenta("memorizar", "Guarda uma lembrança curta sobre o dono. Vale na hora, sem aprovação.", esquema(map[string]campo{
			"texto": {tipo: "string", desc: "Uma ideia, até 200 caracteres."}, "tipo": {tipo: "string", desc: "preferencia, fato, decisao, pessoa ou procedimento."},
			"escopo": {tipo: "string", desc: "global, projeto:<id> ou pessoa:<nome>."}}, "texto", "tipo")),
		ferramenta("esquecer", "Arquiva uma lembrança (não apaga). Use o id que lembrar devolveu.", esquema(map[string]campo{
			"id": {tipo: "integer", desc: "Id da lembrança."}}, "id")),
		ferramenta("ficha_projeto", "A ficha de um projeto: resumo, decisões, riscos, pessoas e vocabulário (sem tarefas nem prazos).", esquema(map[string]campo{
			"id": {tipo: "integer", desc: "Id do projeto."}}, "id")),
		ferramenta("mapa_projetos", "O mapa dos projetos abertos: para cada um, as 3 ligações mais fortes com outros e o motivo.", esquema(map[string]campo{})),
		ferramenta("ficha_pessoa", "O que o TARS sabe de uma pessoa: pedidos e tipos, delegações e quanto tempo levam para voltar, projetos e a anotação.", esquema(map[string]campo{
			"nome": {tipo: "string", desc: "Nome da pessoa."}}, "nome")),
	}
}

// ferramentaMemoria roda lembrar, memorizar e esquecer; ok=false quando o nome não é delas.
func (a *Agente) ferramentaMemoria(planoID int64, nome string, args map[string]any) (string, bool) {
	switch nome {
	case "lembrar", "memorizar", "esquecer", "ficha_projeto", "mapa_projetos", "ficha_pessoa":
	default:
		return "", false
	}
	if a.mem == nil {
		return `{"erro":"a memória está desligada"}`, true
	}
	switch nome {
	case "lembrar":
		arq, _ := args["incluir_arquivo"].(bool)
		return a.mem.Lembrar(texto(args, "q"), texto(args, "escopo"), arq), true
	case "memorizar":
		return a.mem.Memorizar(texto(args, "texto"), texto(args, "tipo"), texto(args, "escopo"), planoID), true
	case "ficha_projeto":
		return a.mem.FichaProjeto(inteiro(args, "id")), true
	case "mapa_projetos":
		return a.mem.Mapa(), true
	case "ficha_pessoa":
		return a.mem.FichaPessoa(texto(args, "nome")), true
	default:
		return a.mem.Esquecer(inteiro(args, "id")), true
	}
}

// blocoMemoria pede o bloco antes de entrar na fila da IA (o bloco pode
// consultar o Jev) e devolve o sistema acrescido dele.
func (c *Cliente) blocoMemoria(ctx context.Context, sistema, pedido string) (string, int) {
	if c.mem == nil {
		return sistema, 0
	}
	b, t := c.mem.Bloco(ctx, pedido, "")
	if b == "" {
		return sistema, 0
	}
	return sistema + "\n\n" + b, t
}

func (c *Cliente) marcarTokensMemoria(chamadaID int64, tokens int) {
	if tokens > 0 && chamadaID > 0 {
		_, _ = c.db.Exec(`UPDATE chamada_ia SET memoria_tokens = ? WHERE id = ?`, tokens, chamadaID)
	}
}
