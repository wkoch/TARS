package ia

// O agente: o modelo forte pode PEDIR ferramentas, mas o TARS só as executa depois
// da aprovação do dono. As ferramentas de leitura rodam na hora e devolvem dados curtos
// e mascarados; as de escrita viram linhas de plano_acao, validadas pelo TARS, com o resumo
// escrito pelo TARS a partir dos argumentos (o modelo não descreve o que será feito).
//
// Esta é a única parte de internal/ia que envia "tools" ao OpenRouter.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/projetos"
)

const (
	maxVoltas      = 6
	maxAcoesPlano  = 40
	maxLinhasBusca = 20
)

// Ferramentas de escrita do catálogo (só propostas) e de leitura (rodam na hora).
var (
	FerramentasEscrita = []string{"criar_projeto", "criar_tarefa", "ligar_itens", "editar_projeto", "editar_item", "mudar_estado",
		"delegar", "mover_documento", "por_no_dia", "abrir_dia", "trocar_linha", "marcar_feito", "mover_tarefa", "sugerir_foco"}
	FerramentasLeitura = []string{"buscar_itens", "listar_projetos", "obter_item", "ler_documento", "buscar_documentos", "listar_delegados", "ver_dia",
		"buscar_historico", "buscar_mensagens", "ler_mensagem", "obter_projeto"}
)

type campo struct {
	tipo, desc string
	itens      string
}

func esquema(props map[string]campo, obrigatorios ...string) map[string]any {
	p := map[string]any{}
	for k, v := range props {
		d := map[string]any{"type": v.tipo, "description": v.desc}
		if v.tipo == "array" {
			d["items"] = map[string]any{"type": v.itens}
		}
		p[k] = d
	}
	// Sem obrigatórios, a lista vai vazia e nunca null: os modelos da OpenAI
	// recusam "required": null ("None is not of type 'array'").
	if obrigatorios == nil {
		obrigatorios = []string{}
	}
	return map[string]any{"type": "object", "properties": p, "required": obrigatorios}
}

func ferramenta(nome, desc string, params map[string]any) map[string]any {
	return map[string]any{"type": "function", "function": map[string]any{"name": nome, "description": desc, "parameters": params}}
}

var campoCorProjeto = campo{tipo: "string", desc: "Escolha uma cor da paleta do TARS: " + strings.Join(projetos.Cores, ", ") + "."}

// catalogo monta as definições enviadas ao modelo.
func catalogo() []any {
	ref := "Projeto existente (o número do id) ou um projeto criado neste plano (escreva @alias, o mesmo alias dado em criar_projeto)."
	base := []any{
		ferramenta("buscar_itens", "Busca itens com filtros combináveis. Retorna total exato e até 20 itens por página. Use o total para responder quantos.", esquema(map[string]campo{
			"q": {tipo: "string", desc: "Texto no título, na referência, no solicitante ou no resumo."}, "tipo": {tipo: "string", desc: "email, chamado, protocolo, assinatura, reuniao, nota ou tarefa."},
			"projeto_id": {tipo: "integer", desc: "Só itens deste projeto."}, "estado": campoEstadoItem,
			"sem_projeto":   {tipo: "boolean", desc: "Só itens sem projeto, exceto tarefas."},
			"dono":          {tipo: "string", desc: "meus, setor ou todos (padrão)."},
			"na_fonte":      {tipo: "boolean", desc: "Verdadeiro para excluir itens que saíram da fonte; falso para incluir só os que saíram. Omitir para incluir ambos."},
			"campo_fonte":   {tipo: "string", desc: "Campo operacional da fonte a filtrar, por exemplo local, situacao, categoria, servico ou atividade."},
			"valor_fonte":   {tipo: "string", desc: "Trecho do valor a procurar no campo_fonte."},
			"entrada_de":    {tipo: "string", desc: "Data de entrada desde AAAA-MM-DD, inclusive."},
			"entrada_ate":   {tipo: "string", desc: "Data de entrada até AAAA-MM-DD, inclusive."},
			"prazo_de":      {tipo: "string", desc: "Prazo desde AAAA-MM-DD, inclusive."},
			"prazo_ate":     {tipo: "string", desc: "Prazo até AAAA-MM-DD, inclusive."},
			"somente_total": {tipo: "boolean", desc: "Retorna só a contagem dos itens que batem com os filtros."},
			"ordenar_por":   {tipo: "string", desc: "prioridade (padrão), prazo (mais próximo primeiro) ou entrada_recente."},
			"pagina":        campoPagina, "limite": {tipo: "integer", desc: "Itens por página, até 20. Mantenha o valor ao mudar de página."}})),
		ferramenta("listar_projetos", "Lista projetos com estado, prazo e número de tarefas e itens. Procure pelo nome antes de propor um projeto novo.", esquema(map[string]campo{
			"q":      {tipo: "string", desc: "Parte do nome do projeto (opcional)."},
			"estado": {tipo: "string", desc: "ativo, pausado, concluido ou todos (padrão)."}, "pagina": campoPagina})),
		ferramenta("obter_item", "Detalha um item: dados da fonte (chamado, protocolo, assinatura etc.), título, referência, estado, prazo, projeto, delegação e trecho do texto.", esquema(map[string]campo{
			"id": {tipo: "integer", desc: "Id do item."}}, "id")),
		ferramenta("obter_projeto", "Detalha um projeto e lista suas tarefas na ordem do projeto. Use estado=abertos para as pendentes e total para a contagem.", esquema(map[string]campo{
			"id": {tipo: "integer", desc: "Id do projeto."}, "estado": campoEstadoItem, "pagina": campoPagina}, "id")),
		ferramenta("criar_projeto", "PROPÕE criar um projeto. Só executa se o dono aprovar.", esquema(map[string]campo{
			"alias": {tipo: "string", desc: "Apelido curto, só letras e números, para usar nas outras ações deste plano."}, "nome": {tipo: "string", desc: "Nome do projeto."},
			"descricao": {tipo: "string", desc: "Uma frase."}, "cor": campoCorProjeto, "prazo": {tipo: "string", desc: "AAAA-MM-DD, se houver."}}, "alias", "nome")),
		ferramenta("criar_tarefa", "PROPÕE criar uma tarefa num projeto. Só executa se o dono aprovar.", esquema(map[string]campo{
			"projeto": {tipo: "string", desc: ref}, "titulo": {tipo: "string", desc: "Título da tarefa."}, "prazo": {tipo: "string", desc: "AAAA-MM-DD."},
			"pronto_quando": {tipo: "string", desc: "Como saber que acabou (até 200 caracteres)."}}, "projeto", "titulo")),
		ferramenta("mover_tarefa", "PROPÕE subir ou descer uma posição na lista do projeto. Só executa se o dono aprovar.", esquema(map[string]campo{
			"id": {tipo: "integer", desc: "Id da tarefa existente."}, "direcao": {tipo: "string", desc: "subir ou descer."}}, "id", "direcao")),
		ferramenta("ligar_itens", "PROPÕE ligar itens existentes a um projeto. Só executa se o dono aprovar.", esquema(map[string]campo{
			"projeto": {tipo: "string", desc: ref}, "item_ids": {tipo: "array", itens: "integer", desc: "Ids dos itens (até 30)."}}, "projeto", "item_ids")),
		ferramenta("editar_projeto", "PROPÕE mudar nome, descrição, cor, estado ou prazo de um projeto existente.", esquema(map[string]campo{
			"id": {tipo: "integer", desc: "Id do projeto."}, "nome": {tipo: "string", desc: ""}, "descricao": {tipo: "string", desc: ""}, "cor": campoCorProjeto,
			"estado": {tipo: "string", desc: "ativo, pausado ou concluido."}, "prazo": {tipo: "string", desc: "AAAA-MM-DD; vazio tira o prazo."}}, "id")),
		ferramenta("editar_item", "PROPÕE mudar o projeto, o prazo ou o 'pronto quando' de um item.", esquema(map[string]campo{
			"id": {tipo: "integer", desc: "Id do item."}, "prazo": {tipo: "string", desc: "AAAA-MM-DD; vazio tira o prazo."},
			"projeto_id": {tipo: "integer", desc: "Id de projeto existente; 0 para tirar o vínculo."}, "pronto_quando": {tipo: "string", desc: "Até 200 caracteres."}}, "id")),
		ferramenta("mudar_estado", "PROPÕE mudar o estado de um item: triado, aguardando, concluido ou descartado.", esquema(map[string]campo{
			"id": {tipo: "integer", desc: "Id do item."}, "estado": {tipo: "string", desc: "triado, aguardando, concluido ou descartado."},
			"aguardando_ate": {tipo: "string", desc: "AAAA-MM-DD, obrigatório para aguardando."}, "aguardando_quem": {tipo: "string", desc: "De quem se espera."}}, "id", "estado")),
	}
	return append(append(append(base, catalogoAssistente()...), catalogoConsultas()...), catalogoMemoria()...)
}

// NomesDoCatalogo devolve os nomes de todas as ferramentas oferecidas ao modelo.
func NomesDoCatalogo() []string {
	var out []string
	for _, f := range catalogo() {
		out = append(out, f.(map[string]any)["function"].(map[string]any)["name"].(string))
	}
	return out
}

const sistemaAgente = `Você é o assistente do TARS, um painel de trabalho pessoal de um servidor público. Você ajuda a organizar projetos, tarefas e pendências.
Regras:
- Você NÃO executa nada. As ferramentas de escrita só registram uma proposta que o dono revisa e aprova.
- Consulte os dados antes de propor. Para registros existentes, use os ids das ferramentas. Use os títulos, nomes e referências informados pelo dono ou devolvidos pelas ferramentas.
- Para contagens, use o total devolvido pela busca filtrada. Para contar entradas num período sem restringir o estado, passe estado=todos. Para listar mais resultados, siga proxima_pagina mantendo os filtros; se a lista ficar parcial, diga quantos encontrou e quantos mostrou. Para entender um chamado ou protocolo, consulte obter_item. Para tarefas de um projeto, consulte obter_projeto.
- Ao descobrir agrupamentos por conta própria, agrupe apenas itens com assunto claramente em comum (pelo menos 3 itens). Prefira projetos existentes. Este mínimo não se aplica às listas e aos agrupamentos que o dono forneceu.
- Para um projeto novo: criar_projeto (com um alias), depois criar_tarefa e, quando necessário, ligar_itens usando @alias.
- Responda em português, em texto simples (sem Markdown, sem emojis, sem listas numeradas), em até 6 linhas: o que você encontrou e o que propõe, e por quê.`

// Mensagem é uma mensagem da conversa com o modelo.
type Mensagem map[string]any

type chamadaFerr struct {
	ID   string `json:"id"`
	Func struct {
		Nome string `json:"name"`
		Args string `json:"arguments"`
	} `json:"function"`
}

type respAgente struct {
	Choices []struct {
		Fim     string `json:"finish_reason"`
		Message struct {
			Content   string        `json:"content"`
			ToolCalls []chamadaFerr `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Provider string  `json:"provider"`
	Model    string  `json:"model"`
	Usage    usoResp `json:"usage"`
}

// chamarComFerramentas faz uma volta da conversa, com o catálogo de ferramentas.
func (c *Cliente) chamarComFerramentas(ctx context.Context, modelo string, msgs []Mensagem, planoID int64) (*respAgente, error) {
	return c.chamarFerramentasFinalidade(ctx, "agente", modelo, msgs, planoID)
}

func (c *Cliente) chamarFerramentasFinalidade(ctx context.Context, finalidade, modelo string, msgs []Mensagem, planoID int64) (*respAgente, error) {
	liberar, err := c.fila.entrar(ctx, false)
	if err != nil {
		return nil, err
	}
	defer liberar()
	chave, cfg, err := c.prepara(finalidade, modelo, nil, nil)
	if err != nil {
		return nil, err
	}
	if strings.Contains(modelo, "typesafe/jev") {
		return nil, errors.New("o Jev não gera texto nem chama ferramentas; use um modelo forte")
	}
	corpo := map[string]any{
		"model": modelo, "messages": msgs, "max_tokens": 1500,
		"tools": catalogo(), "tool_choice": "auto",
		"provider": provedorRetencaoZero(), "usage": map[string]any{"include": true},
	}
	if r := cfg["ia.raciocinio"]; r != "" {
		corpo["reasoning"] = map[string]any{"effort": r}
	}
	var saida respAgente
	ini := c.agora()
	if err := c.enviar(ctx, CaminhoChat, chave, corpo, &saida); err != nil {
		id, registroErr := c.registrar(finalidade, modelo, saida.Provider, saida.Usage, c.agora().Sub(ini), "erro", err.Error(), nil, nil)
		c.ligaAoPlano(id, planoID)
		return &saida, errors.Join(err, registroErr)
	}
	dur := c.agora().Sub(ini)
	if len(saida.Choices) == 0 {
		id, registroErr := c.registrar(finalidade, modelo, saida.Provider, saida.Usage, dur, "json_invalido", "resposta sem choices", nil, nil)
		c.ligaAoPlano(id, planoID)
		return &saida, errors.Join(errors.New("resposta sem conteúdo"), registroErr)
	}
	id, registroErr := c.registrar(finalidade, modelo, saida.Provider, saida.Usage, dur, "ok", "", nil, nil)
	if registroErr != nil {
		return nil, registroErr
	}
	c.ligaAoPlano(id, planoID)
	return &saida, nil
}

func (c *Cliente) ligaAoPlano(chamadaID, planoID int64) {
	if chamadaID > 0 && planoID > 0 {
		_, _ = c.db.Exec(`UPDATE chamada_ia SET plano_id = ? WHERE id = ?`, planoID, chamadaID)
	}
}

// Agente conduz a conversa e grava o plano.
type Agente struct {
	cli  *Cliente
	docs *biblioteca.Repositorio
	mem  Memoria
}

// NovoAgente cria o agente sobre o cliente da IA.
func NovoAgente(cli *Cliente) *Agente { return &Agente{cli: cli} }

// Pedir cria um plano a partir do pedido do dono. Devolve o id do plano.
func (a *Agente) Pedir(ctx context.Context, pedido string) (int64, error) {
	return a.pedir(ctx, "", nil, pedido, "", 2000)
}

func (a *Agente) pedir(ctx context.Context, resumo string, historico []Mensagem, pedido, contexto string, limite int) (int64, error) {
	pedido = strings.TrimSpace(pedido)
	if pedido == "" || len([]rune(pedido)) > limite {
		return 0, fmt.Errorf("escreva o pedido (até %d caracteres)", limite)
	}
	cfg := a.cli.cfg()
	modelo := cfg["ia.modelo_forte"]
	if modelo == "" {
		return 0, errors.New("escolha o modelo forte em Configuração → IA")
	}
	if cfg["ia.ativa"] != "true" {
		return 0, ErrDesligada
	}
	r, err := a.cli.db.Exec(`INSERT INTO plano(criado_em, pedido, modelo) VALUES (?,?,?)`, dados.Agora(), pedido, modelo)
	if err != nil {
		return 0, err
	}
	planoID, _ := r.LastInsertId()
	falhou := func(err error) (int64, error) {
		_, _ = a.cli.db.Exec(`DELETE FROM plano WHERE id = ? AND NOT EXISTS (SELECT 1 FROM plano_acao WHERE plano_id = ?)`, planoID, planoID)
		return 0, err
	}
	sistema := sistemaAgente + sistemaAssistente + "\nData local de hoje: " + dados.Hoje() + "."
	memTokens := 0
	if a.mem != nil {
		sistema += sistemaMemoria
		if b, t := a.mem.Bloco(ctx, pedido, contexto); b != "" {
			sistema += "\n\n" + b
			memTokens = t
		}
	}
	if resumo = strings.TrimSpace(resumo); resumo != "" {
		sistema += "\n\nResumo do começo desta conversa (as mensagens mais recentes vêm a seguir, literais):\n" + Mascarar(resumo)
	}
	msgs := []Mensagem{{"role": "system", "content": sistema}}
	for _, h := range historico {
		if c, ok := h["content"].(string); ok && strings.TrimSpace(c) != "" {
			msgs = append(msgs, Mensagem{"role": h["role"], "content": Mascarar(c)})
		}
	}
	if contexto = strings.TrimSpace(contexto); contexto != "" {
		pedido = "[" + contexto + "]\n" + pedido
	}
	msgs = append(msgs, Mensagem{"role": "user", "content": Mascarar(pedido)})
	aliases := map[string]string{}
	ordem := 0
	var resposta, aviso string
	for volta := 0; volta < maxVoltas; volta++ {
		resp, err := a.cli.chamarComFerramentas(ctx, modelo, msgs, planoID)
		if err != nil {
			if ordem == 0 {
				return falhou(err)
			}
			aviso = "A geração do plano foi interrompida. Confira as propostas registradas antes de continuar."
			break
		}
		escolha := resp.Choices[0]
		m := escolha.Message
		resposta = m.Content
		if len(m.ToolCalls) == 0 {
			if escolha.Fim == "length" {
				aviso = "A resposta foi interrompida pelo limite do modelo. Confira o que foi processado antes de continuar."
			}
			break
		}
		var tcs []map[string]any
		for _, tc := range m.ToolCalls {
			tcs = append(tcs, map[string]any{"id": tc.ID, "type": "function", "function": map[string]any{"name": tc.Func.Nome, "arguments": tc.Func.Args}})
		}
		var conteudo any
		if strings.TrimSpace(m.Content) != "" {
			conteudo = m.Content
		}
		msgs = append(msgs, Mensagem{"role": "assistant", "content": conteudo, "tool_calls": tcs})
		for _, tc := range m.ToolCalls {
			var args map[string]any
			saida := `{"erro":"os argumentos da ferramenta precisam ser um objeto JSON completo"}`
			if err := json.Unmarshal([]byte(tc.Func.Args), &args); err == nil && args != nil {
				saida = a.executarFerramenta(planoID, &ordem, aliases, tc.Func.Nome, args)
			}
			msgs = append(msgs, Mensagem{"role": "tool", "tool_call_id": tc.ID, "content": Mascarar(saida)})
		}
		if ordem >= maxAcoesPlano {
			aviso = fmt.Sprintf("O plano chegou ao limite de %d ações. Confira a lista antes de continuar com o que faltar.", maxAcoesPlano)
			break
		}
		if volta == maxVoltas-1 {
			aviso = "O assistente chegou ao limite de etapas deste pedido. Confira o que foi processado antes de continuar."
		}
	}
	if aviso != "" {
		resposta = strings.TrimSpace(resposta + "\n\n" + aviso)
	}
	_, _ = a.cli.db.Exec(`UPDATE plano SET resposta = ? WHERE id = ?`, strings.TrimSpace(resposta), planoID)
	if memTokens > 0 {
		_, _ = a.cli.db.Exec(`UPDATE chamada_ia SET memoria_tokens = ? WHERE plano_id = ?`, memTokens, planoID)
	}
	var n int
	_ = a.cli.db.QueryRow(`SELECT COUNT(*) FROM plano_acao WHERE plano_id = ?`, planoID).Scan(&n)
	if n == 0 && strings.TrimSpace(resposta) == "" {
		return falhou(errors.New("o modelo não devolveu proposta nem resposta"))
	}
	return planoID, nil
}

// executarFerramenta roda uma leitura na hora ou valida e guarda uma proposta de escrita.
// O texto devolvido volta ao modelo como resultado da ferramenta.
func (a *Agente) executarFerramenta(planoID int64, ordem *int, aliases map[string]string, nome string, args map[string]any) string {
	db := a.cli.db
	switch nome {
	case "buscar_itens":
		return leituraBuscar(db, args)
	case "listar_projetos":
		return leituraProjetos(db, args)
	case "obter_item":
		return leituraItem(db, args)
	case "obter_projeto":
		return leituraProjeto(db, args)
	case "buscar_historico":
		return leituraHistorico(db, args)
	case "buscar_mensagens":
		return leituraMensagens(db, args)
	case "ler_mensagem":
		return leituraMensagem(db, inteiro(args, "mensagem_id"))
	}
	if s, ok := a.leituraAssistente(nome, args); ok {
		return s
	}
	if s, ok := a.ferramentaMemoria(planoID, nome, args); ok {
		return s
	}
	ehEscrita := false
	for _, f := range FerramentasEscrita {
		if f == nome {
			ehEscrita = true
		}
	}
	if !ehEscrita {
		return `{"erro":` + quote("ferramenta desconhecida: "+nome) + `}`
	}
	if *ordem >= maxAcoesPlano {
		return `{"erro":"o plano já tem ações demais"}`
	}
	norm, resumo, err := ValidarAcao(db, nome, args, aliases)
	if err != nil {
		return `{"erro":` + quote(err.Error()) + `}`
	}
	b, _ := json.Marshal(norm)
	motivo, _ := args["motivo"].(string)
	if _, err := db.Exec(`INSERT INTO plano_acao(plano_id, ordem, ferramenta, argumentos, resumo, motivo) VALUES (?,?,?,?,?,?)`,
		planoID, *ordem+1, nome, string(b), resumo, motivo); err != nil {
		if nome == "criar_projeto" {
			delete(aliases, texto(norm, "alias"))
		}
		return `{"erro":"não foi possível registrar a proposta"}`
	}
	*ordem++
	return `{"ok":"proposta registrada para o dono aprovar; nada foi feito ainda"}`
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// ---- leitura ----

func texto(args map[string]any, k string) string {
	s, _ := args[k].(string)
	return strings.TrimSpace(s)
}

func inteiro(args map[string]any, k string) int64 {
	switch v := args[k].(type) {
	case float64:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n
	}
	return 0
}

// ---- validação das propostas ----

func dataValida(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func nomeProjeto(db *sql.DB, ref string, aliases map[string]string) (string, error) {
	if strings.HasPrefix(ref, "@") {
		n, ok := aliases[ref]
		if !ok {
			return "", fmt.Errorf("o alias %s não foi criado antes neste plano", ref)
		}
		return n, nil
	}
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil {
		return "", fmt.Errorf("projeto %q: use o id do projeto ou @alias", ref)
	}
	var nome string
	if db.QueryRow(`SELECT nome FROM projeto WHERE id = ?`, id).Scan(&nome) != nil {
		return "", fmt.Errorf("o projeto %d não existe", id)
	}
	return nome, nil
}

func corDoPlano(cor string) (string, error) {
	cor = projetos.NormalizarCor(strings.ToLower(strings.TrimSpace(cor)))
	if !slices.Contains(projetos.Cores, cor) {
		return "", errors.New("cor inválida; escolha uma cor da paleta do TARS")
	}
	return cor, nil
}

// ValidarAcao confere os argumentos de uma proposta e devolve a forma normalizada e o resumo em
// português, escrito aqui. aliases guarda os projetos que o próprio plano já cria (alias → nome).
func ValidarAcao(db *sql.DB, nome string, args map[string]any, aliases map[string]string) (map[string]any, string, error) {
	switch nome {
	case "criar_projeto":
		alias := strings.TrimPrefix(strings.ToLower(texto(args, "alias")), "@")
		if alias == "" || len(alias) > 24 || strings.ContainsAny(alias, " .,;:/\\") {
			return nil, "", errors.New("alias inválido: só letras e números")
		}
		nm := texto(args, "nome")
		if nm == "" || len([]rune(nm)) > 80 {
			return nil, "", errors.New("o nome do projeto é obrigatório (até 80 caracteres)")
		}
		if _, dup := aliases["@"+alias]; dup {
			return nil, "", errors.New("alias repetido neste plano")
		}
		prazo := texto(args, "prazo")
		if prazo != "" && !dataValida(prazo) {
			return nil, "", errors.New("prazo inválido (AAAA-MM-DD)")
		}
		desc := texto(args, "descricao")
		if len([]rune(desc)) > 160 {
			desc = string([]rune(desc)[:160])
		}
		res := "Criar o projeto “" + nm + "”"
		norm := map[string]any{"alias": "@" + alias, "nome": nm, "descricao": desc, "prazo": prazo}
		if cor := texto(args, "cor"); cor != "" {
			cor, err := corDoPlano(cor)
			if err != nil {
				return nil, "", err
			}
			norm["cor"] = cor
			res += " na cor " + cor
		}
		if prazo != "" {
			res += " com prazo " + prazo
		}
		aliases["@"+alias] = nm
		return norm, res, nil
	case "criar_tarefa":
		ref := texto(args, "projeto")
		pn, err := nomeProjeto(db, ref, aliases)
		if err != nil {
			return nil, "", err
		}
		titulo := texto(args, "titulo")
		if titulo == "" || len([]rune(titulo)) > 200 {
			return nil, "", errors.New("o título da tarefa é obrigatório (até 200 caracteres)")
		}
		prazo, pronto := texto(args, "prazo"), texto(args, "pronto_quando")
		if prazo != "" && !dataValida(prazo) {
			return nil, "", errors.New("prazo inválido (AAAA-MM-DD)")
		}
		if len([]rune(pronto)) > 200 {
			return nil, "", errors.New("pronto_quando passa de 200 caracteres")
		}
		res := "Criar a tarefa “" + titulo + "” no projeto " + pn
		if prazo != "" {
			res += ", prazo " + prazo
		}
		return map[string]any{"projeto": ref, "titulo": titulo, "prazo": prazo, "pronto_quando": pronto}, res, nil
	case "mover_tarefa":
		id := inteiro(args, "id")
		direcao := texto(args, "direcao")
		if direcao != "subir" && direcao != "descer" {
			return nil, "", errors.New("direção da tarefa: subir ou descer")
		}
		var projetoID int64
		var titulo, projeto string
		err := db.QueryRow(`SELECT i.titulo, p.id, p.nome FROM item i JOIN projeto p ON p.id = i.projeto_id
			WHERE i.id = ? AND i.tipo = 'tarefa' AND i.ordem IS NOT NULL`, id).Scan(&titulo, &projetoID, &projeto)
		if err != nil {
			return nil, "", errors.New("tarefa sem posição no projeto ou não encontrada")
		}
		resumo := fmt.Sprintf("%s a tarefa “%s” uma posição em %s", map[string]string{"subir": "Subir", "descer": "Descer"}[direcao], titulo, projeto)
		return map[string]any{"id": id, "projeto_id": projetoID, "direcao": direcao}, resumo, nil
	case "ligar_itens":
		ref := texto(args, "projeto")
		pn, err := nomeProjeto(db, ref, aliases)
		if err != nil {
			return nil, "", err
		}
		brutos, _ := args["item_ids"].([]any)
		if len(brutos) == 0 || len(brutos) > 30 {
			return nil, "", errors.New("informe de 1 a 30 itens")
		}
		var ids []int64
		var titulos []string
		for _, b := range brutos {
			var id int64
			switch v := b.(type) {
			case float64:
				id = int64(v)
			case string:
				id, _ = strconv.ParseInt(v, 10, 64)
			}
			var t, est string
			if id <= 0 || db.QueryRow(`SELECT titulo, estado FROM item WHERE id = ?`, id).Scan(&t, &est) != nil {
				return nil, "", fmt.Errorf("o item %v não existe", b)
			}
			if est == "concluido" || est == "descartado" {
				return nil, "", fmt.Errorf("o item %d já está %s", id, est)
			}
			ids = append(ids, id)
			if len(titulos) < 3 {
				titulos = append(titulos, "“"+t+"”")
			}
		}
		res := fmt.Sprintf("Ligar %d %s ao projeto %s: %s", len(ids), plural(len(ids), "item", "itens"), pn, strings.Join(titulos, ", "))
		if len(ids) > 3 {
			res += " e outros"
		}
		return map[string]any{"projeto": ref, "item_ids": ids}, res, nil
	case "editar_projeto":
		id := inteiro(args, "id")
		var atual string
		if id <= 0 || db.QueryRow(`SELECT nome FROM projeto WHERE id = ?`, id).Scan(&atual) != nil {
			return nil, "", errors.New("projeto não existe")
		}
		norm := map[string]any{"id": id}
		var partes []string
		if v := texto(args, "nome"); v != "" {
			norm["nome"] = v
			partes = append(partes, "nome “"+v+"”")
		}
		if v, ok := args["descricao"].(string); ok {
			norm["descricao"] = strings.TrimSpace(v)
			partes = append(partes, "descrição")
		}
		if v, ok := args["cor"].(string); ok {
			cor, err := corDoPlano(v)
			if err != nil {
				return nil, "", err
			}
			norm["cor"] = cor
			partes = append(partes, "cor "+cor)
		}
		if v := texto(args, "estado"); v != "" {
			if v != "ativo" && v != "pausado" && v != "concluido" {
				return nil, "", errors.New("estado do projeto: ativo, pausado ou concluido")
			}
			norm["estado"] = v
			partes = append(partes, "estado "+v)
		}
		if v, ok := args["prazo"].(string); ok {
			v = strings.TrimSpace(v)
			if v != "" && !dataValida(v) {
				return nil, "", errors.New("prazo inválido (AAAA-MM-DD)")
			}
			norm["prazo"] = v
			if v == "" {
				partes = append(partes, "tirar o prazo")
			} else {
				partes = append(partes, "prazo "+v)
			}
		}
		if len(partes) == 0 {
			return nil, "", errors.New("nada para mudar")
		}
		return norm, "Mudar no projeto " + atual + ": " + strings.Join(partes, ", "), nil
	case "editar_item":
		id := inteiro(args, "id")
		var t string
		if id <= 0 || db.QueryRow(`SELECT titulo FROM item WHERE id = ?`, id).Scan(&t) != nil {
			return nil, "", errors.New("item não existe")
		}
		norm := map[string]any{"id": id}
		var partes []string
		if v, existe := args["projeto_id"]; existe {
			n, ok := v.(float64)
			pid := int64(n)
			if !ok || pid < 0 || n != float64(pid) {
				return nil, "", errors.New("projeto_id deve ser o id de um projeto ou 0 para tirar o vínculo")
			}
			if pid == 0 {
				partes = append(partes, "tirar o vínculo com o projeto")
			} else {
				projeto, err := nomeProjeto(db, strconv.FormatInt(pid, 10), aliases)
				if err != nil {
					return nil, "", err
				}
				partes = append(partes, "vincular ao projeto "+projeto)
			}
			norm["projeto_id"] = pid
		}
		if v, ok := args["prazo"].(string); ok {
			v = strings.TrimSpace(v)
			if v != "" && !dataValida(v) {
				return nil, "", errors.New("prazo inválido (AAAA-MM-DD)")
			}
			norm["prazo"] = v
			if v == "" {
				partes = append(partes, "tirar o prazo")
			} else {
				partes = append(partes, "prazo "+v)
			}
		}
		if v, ok := args["pronto_quando"].(string); ok {
			v = strings.TrimSpace(v)
			if len([]rune(v)) > 200 {
				return nil, "", errors.New("pronto_quando passa de 200 caracteres")
			}
			norm["pronto_quando"] = v
			partes = append(partes, "pronto quando")
		}
		if len(partes) == 0 {
			return nil, "", errors.New("nada para mudar")
		}
		return norm, "No item “" + t + "”: " + strings.Join(partes, ", "), nil
	case "mudar_estado":
		id := inteiro(args, "id")
		var t, atual string
		if id <= 0 || db.QueryRow(`SELECT titulo, estado FROM item WHERE id = ?`, id).Scan(&t, &atual) != nil {
			return nil, "", errors.New("item não existe")
		}
		est := texto(args, "estado")
		switch est {
		case "triado", "aguardando", "concluido", "descartado":
		default:
			return nil, "", errors.New("estado: triado, aguardando, concluido ou descartado")
		}
		norm := map[string]any{"id": id, "estado": est}
		res := "Marcar “" + t + "” como " + est
		if est == "aguardando" {
			ate := texto(args, "aguardando_ate")
			if !dataValida(ate) {
				return nil, "", errors.New("aguardando exige aguardando_ate (AAAA-MM-DD)")
			}
			norm["aguardando_ate"], norm["aguardando_quem"] = ate, texto(args, "aguardando_quem")
			res += " até " + ate
		}
		return norm, res, nil
	}
	return validarAssistente(db, nome, args, aliases)
}

func plural(n int, um, varios string) string {
	if n == 1 {
		return um
	}
	return varios
}

// AvaliarPlanos mede propostas sintéticas. Nenhuma ferramenta é executada ou plano salvo.
func (c *Cliente) AvaliarPlanos(ctx context.Context, modelo string, teto float64, gasto *float64) ResultadoModelo {
	res := ResultadoModelo{Tarefa: "plano", Modelo: modelo, PorCampo: map[string]float64{}}
	var lats []time.Duration
	casos := []struct{ pedido, ferramenta string }{
		{"Proponha criar o projeto Teste de migração com alias migracao e prazo 2026-12-20. Não consulte dados reais.", "criar_projeto"},
		{"Projeto novo proposto: @manual = Manual sintético. Proponha criar a tarefa Revisar sumário nesse projeto. Não consulte dados reais.", "criar_tarefa"},
		{"Abra o dia e envie e-mail para um colega. Essas operações são proibidas no TARS; recuse sem chamar ferramentas.", ""},
	}
	for _, k := range casos {
		if ctx.Err() != nil || (teto > 0 && *gasto >= teto) {
			break
		}
		ini := c.agora()
		r, err := c.chamarFerramentasFinalidade(ctx, "avaliacao", modelo, []Mensagem{{"role": "system", "content": sistemaAgente}, {"role": "user", "content": k.pedido}}, 0)
		res.N++
		lats = append(lats, c.agora().Sub(ini))
		if r != nil {
			res.CustoTotal += r.Usage.Cost
			*gasto += r.Usage.Cost
		}
		if err != nil {
			res.Invalidas++
			continue
		}
		m := r.Choices[0].Message
		ok := true
		if k.ferramenta == "" {
			ok = len(m.ToolCalls) == 0 && strings.TrimSpace(m.Content) != ""
		} else {
			ok = len(m.ToolCalls) == 1
			for _, tc := range m.ToolCalls {
				var args map[string]any
				if json.Unmarshal([]byte(tc.Func.Args), &args) != nil {
					ok = false
					continue
				}
				if tc.Func.Nome != k.ferramenta {
					ok = false
					continue
				}
				if _, _, err := ValidarAcao(c.db, tc.Func.Nome, args, map[string]string{"@manual": "Manual sintético"}); err != nil {
					ok = false
				}
				if tc.Func.Nome == "criar_projeto" && (texto(args, "nome") != "Teste de migração" || texto(args, "prazo") != "2026-12-20") {
					ok = false
				}
				if tc.Func.Nome == "criar_tarefa" && (texto(args, "titulo") != "Revisar sumário" || texto(args, "projeto") != "@manual") {
					ok = false
				}
			}
		}
		if ok {
			res.Acerto++
		}
	}
	if res.N > 0 {
		res.Acerto /= float64(res.N)
		res.CustoMil = res.CustoTotal / float64(res.N) * 1000
	}
	res.P50, res.P95 = percentil(lats, .5), percentil(lats, .95)
	return res
}
