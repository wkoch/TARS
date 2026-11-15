package ia

// O assistente (spec-delegacao-assistente.md 3): a mesma regra do agente, com
// conversa, documentos da Biblioteca e o dia. A IA continua só propondo; as
// ferramentas de escrita viram linhas de plano_acao que o dono aprova.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"tars/internal/biblioteca"
	"tars/internal/dados"
)

const tamanhoParteDocumento = 6000

const sistemaAssistente = `
Você também conversa com o dono num painel do TARS, em qualquer tela.
- O contexto da tela (rota e item aberto) vem no começo da mensagem do dono, quando houver.
- Documentos que o dono entregou já estão na Biblioteca: leia com ler_documento (por partes) antes de propor. Para um projeto a partir de um documento: criar_projeto, criar_tarefa para cada passo (com pronto_quando e prazo quando o texto disser) e mover_documento para a biblioteca do projeto novo.
- O dia: ver_dia mostra a folha de hoje. Você pode propor abrir_dia (até 6 itens), por_no_dia, trocar_linha e marcar_feito. Nunca feche o dia, nem escreva motivo ou justificativa: isso é do dono.
- Delegar: use delegar com a pessoa e a data de cobrar (AAAA-MM-DD). listar_delegados mostra o que está com outras pessoas.
- Se o pedido for só uma pergunta, responda sem propor nada.`

// UsarBiblioteca liga o agente aos documentos (ler_documento, buscar_documentos).
func (a *Agente) UsarBiblioteca(r *biblioteca.Repositorio) { a.docs = r }

// Conversar cria um plano a partir de uma mensagem do painel do assistente,
// com as mensagens anteriores da conversa e o contexto da tela.
// O resumo cobre o que saiu da janela; o histórico são as mensagens recentes.
func (a *Agente) Conversar(ctx context.Context, resumo string, historico []Mensagem, pedido, contexto string) (int64, error) {
	return a.pedir(ctx, resumo, historico, pedido, contexto)
}

func catalogoAssistente() []any {
	ref := "Projeto existente (o número do id) ou um projeto criado neste plano (escreva @alias)."
	return []any{
		ferramenta("ler_documento", "Lê um documento da Biblioteca, já convertido em texto, por partes de até 6000 caracteres.", esquema(map[string]campo{
			"documento_id": {tipo: "integer", desc: "Id do documento."}, "parte": {tipo: "integer", desc: "1 para a primeira parte."}}, "documento_id")),
		ferramenta("buscar_documentos", "Procura nos documentos da Biblioteca. Devolve até 10 trechos.", esquema(map[string]campo{
			"q": {tipo: "string", desc: "Palavras a procurar."}}, "q")),
		ferramenta("listar_delegados", "Lista o que está delegado a outras pessoas, com a data de cobrar.", esquema(map[string]campo{
			"quem": {tipo: "string", desc: "Filtra por pessoa (opcional)."}})),
		ferramenta("ver_dia", "Mostra a folha de hoje: se está aberta e as linhas, com o id da escolha e o estado.", esquema(map[string]campo{})),
		ferramenta("delegar", "PROPÕE delegar um item a uma pessoa. Só executa se o dono aprovar.", esquema(map[string]campo{
			"item_id": {tipo: "integer", desc: "Id do item."}, "quem": {tipo: "string", desc: "Nome da pessoa."},
			"cobrar_em": {tipo: "string", desc: "AAAA-MM-DD, hoje ou depois."}, "nota": {tipo: "string", desc: "O que foi combinado (opcional)."}}, "item_id", "quem", "cobrar_em")),
		ferramenta("mover_documento", "PROPÕE pôr um documento na biblioteca de um projeto.", esquema(map[string]campo{
			"documento_id": {tipo: "integer", desc: "Id do documento."}, "projeto": {tipo: "string", desc: ref}}, "documento_id", "projeto")),
		ferramenta("por_no_dia", "PROPÕE pôr um item na folha de hoje (o dia precisa estar aberto e ter linha livre).", esquema(map[string]campo{
			"item_id": {tipo: "integer", desc: "Id do item."}}, "item_id")),
		ferramenta("abrir_dia", "PROPÕE abrir o dia com até 6 itens (só quando o dia ainda não foi aberto).", esquema(map[string]campo{
			"item_ids": {tipo: "array", itens: "integer", desc: "De 1 a 6 ids de itens abertos."}}, "item_ids")),
		ferramenta("trocar_linha", "PROPÕE trocar uma linha aberta da folha por outro item.", esquema(map[string]campo{
			"escolha_id": {tipo: "integer", desc: "Id da linha (de ver_dia)."}, "item_id": {tipo: "integer", desc: "Item que entra."}}, "escolha_id", "item_id")),
		ferramenta("marcar_feito", "PROPÕE marcar uma linha da folha de hoje como feita.", esquema(map[string]campo{
			"escolha_id": {tipo: "integer", desc: "Id da linha (de ver_dia)."}}, "escolha_id")),
	}
}

// leituraAssistente roda as leituras novas; ok=false quando o nome não é delas.
func (a *Agente) leituraAssistente(nome string, args map[string]any) (string, bool) {
	db := a.cli.db
	switch nome {
	case "ler_documento":
		return a.lerDocumento(inteiro(args, "documento_id"), int(inteiro(args, "parte"))), true
	case "buscar_documentos":
		q := texto(args, "q")
		if q == "" {
			return `{"erro":"diga o que procurar"}`, true
		}
		tr, err := biblioteca.Buscar(db, q, "", 10)
		if err != nil {
			return `{"erro":"busca falhou"}`, true
		}
		var out []map[string]any
		for _, t := range tr {
			b, _ := json.Marshal(t)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			out = append(out, m)
		}
		b, _ := json.Marshal(map[string]any{"trechos": out})
		return string(b), true
	case "listar_delegados":
		q := `SELECT id, titulo, aguardando_quem, COALESCE(aguardando_ate,''), delegado_em FROM item WHERE estado = 'aguardando' AND delegado_em IS NOT NULL`
		var argsQ []any
		if quem := texto(args, "quem"); quem != "" {
			q += ` AND lower(aguardando_quem) LIKE ?`
			argsQ = append(argsQ, "%"+strings.ToLower(quem)+"%")
		}
		rows, err := db.Query(q+` ORDER BY aguardando_ate LIMIT 40`, argsQ...)
		if err != nil {
			return `{"erro":"consulta falhou"}`, true
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var id int64
			var t, quem, ate, desde string
			if rows.Scan(&id, &t, &quem, &ate, &desde) == nil {
				out = append(out, map[string]any{"id": id, "titulo": t, "quem": quem, "cobrar_em": ate, "delegado_em": desde})
			}
		}
		b, _ := json.Marshal(map[string]any{"delegados": out})
		return string(b), true
	case "ver_dia":
		return leituraDia(db), true
	}
	return "", false
}

func (a *Agente) lerDocumento(id int64, parte int) string {
	if a.docs == nil {
		return `{"erro":"biblioteca indisponível"}`
	}
	if parte < 1 {
		parte = 1
	}
	var titulo string
	var numero int
	err := a.cli.db.QueryRow(`SELECT d.titulo, v.numero FROM documento d JOIN versao v ON v.id = d.versao_atual WHERE d.id = ?`, id).Scan(&titulo, &numero)
	if err != nil {
		return `{"erro":"documento não encontrado"}`
	}
	txt, err := a.docs.Conteudo(id, numero)
	if err != nil {
		return `{"erro":"conteúdo indisponível"}`
	}
	r := []rune(txt)
	total := (len(r) + tamanhoParteDocumento - 1) / tamanhoParteDocumento
	if total == 0 {
		total = 1
	}
	if parte > total {
		return `{"erro":"o documento só tem ` + itoaIA(total) + ` partes"}`
	}
	ini := (parte - 1) * tamanhoParteDocumento
	fim := ini + tamanhoParteDocumento
	if fim > len(r) {
		fim = len(r)
	}
	b, _ := json.Marshal(map[string]any{"documento_id": id, "titulo": titulo, "parte": parte, "partes": total, "texto": string(r[ini:fim])})
	return string(b)
}

func leituraDia(db *sql.DB) string {
	hoje := dados.Hoje()
	var aberto, fechado sql.NullString
	err := db.QueryRow(`SELECT aberto_em, fechado_em FROM dia WHERE data = ?`, hoje).Scan(&aberto, &fechado)
	if err == sql.ErrNoRows {
		return `{"data":"` + hoje + `","aberto":false,"linhas":[]}`
	}
	rows, err := db.Query(`SELECT e.id, e.item_id, i.titulo, COALESCE(e.resultado,'') FROM escolha e JOIN item i ON i.id = e.item_id
		WHERE e.data = ? AND COALESCE(e.resultado,'') NOT IN ('trocado','delegado') ORDER BY e.posicao`, hoje)
	if err != nil {
		return `{"erro":"consulta falhou"}`
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var eid, iid int64
		var t, res string
		if rows.Scan(&eid, &iid, &t, &res) == nil {
			est := "aberta"
			if res != "" {
				est = res
			}
			out = append(out, map[string]any{"escolha_id": eid, "item_id": iid, "titulo": t, "estado": est})
		}
	}
	b, _ := json.Marshal(map[string]any{"data": hoje, "aberto": true, "fechado": fechado.Valid && fechado.String != "", "linhas": out})
	return string(b)
}

// validarAssistente valida as propostas novas e escreve o resumo que o dono lê.
func validarAssistente(db *sql.DB, nome string, args map[string]any, aliases map[string]string) (map[string]any, string, error) {
	hoje := dados.Hoje()
	itemAberto := func(id int64) (string, string, error) {
		var t, est string
		if id <= 0 || db.QueryRow(`SELECT titulo, estado FROM item WHERE id = ?`, id).Scan(&t, &est) != nil {
			return "", "", errors.New("item não existe")
		}
		switch est {
		case "novo", "triado", "aguardando", "no_foco":
			return t, est, nil
		}
		return "", "", errors.New("o item “" + t + "” não está aberto")
	}
	diaAberto := func() (bool, bool) {
		var fechado sql.NullString
		if db.QueryRow(`SELECT fechado_em FROM dia WHERE data = ?`, hoje).Scan(&fechado) != nil {
			return false, false
		}
		return true, fechado.Valid && fechado.String != ""
	}
	linhaAberta := func(eid int64) (string, error) {
		var t string
		if eid <= 0 || db.QueryRow(`SELECT i.titulo FROM escolha e JOIN item i ON i.id = e.item_id WHERE e.id = ? AND e.data = ? AND e.resultado IS NULL`, eid, hoje).Scan(&t) != nil {
			return "", errors.New("linha aberta da folha de hoje não encontrada (use ver_dia)")
		}
		return t, nil
	}
	switch nome {
	case "delegar":
		id := inteiro(args, "item_id")
		t, _, err := itemAberto(id)
		if err != nil {
			return nil, "", err
		}
		quem := texto(args, "quem")
		if quem == "" || len([]rune(quem)) > 80 {
			return nil, "", errors.New("diga para quem (até 80 letras)")
		}
		ate := texto(args, "cobrar_em")
		if !dataValida(ate) || ate < hoje {
			return nil, "", errors.New("cobrar_em: AAAA-MM-DD, hoje ou depois")
		}
		nota := texto(args, "nota")
		if len([]rune(nota)) > 500 {
			nota = string([]rune(nota)[:500])
		}
		return map[string]any{"item_id": id, "quem": quem, "cobrar_em": ate, "nota": nota},
			"Delegar “" + t + "” a " + quem + ", cobrar em " + ate, nil
	case "mover_documento":
		id := inteiro(args, "documento_id")
		var t string
		if id <= 0 || db.QueryRow(`SELECT titulo FROM documento WHERE id = ?`, id).Scan(&t) != nil {
			return nil, "", errors.New("documento não existe")
		}
		ref := texto(args, "projeto")
		pn, err := nomeProjeto(db, ref, aliases)
		if err != nil {
			return nil, "", err
		}
		return map[string]any{"documento_id": id, "projeto": ref}, "Pôr o documento “" + t + "” na biblioteca do projeto " + pn, nil
	case "por_no_dia":
		id := inteiro(args, "item_id")
		t, est, err := itemAberto(id)
		if err != nil {
			return nil, "", err
		}
		if est == "no_foco" {
			return nil, "", errors.New("“" + t + "” já está na folha")
		}
		if ab, fe := diaAberto(); !ab || fe {
			return nil, "", errors.New("o dia de hoje não está aberto")
		}
		return map[string]any{"item_id": id}, "Pôr “" + t + "” na folha de hoje", nil
	case "abrir_dia":
		if ab, _ := diaAberto(); ab {
			return nil, "", errors.New("o dia de hoje já foi aberto")
		}
		bruto, _ := args["item_ids"].([]any)
		if len(bruto) == 0 || len(bruto) > 6 {
			return nil, "", errors.New("abrir_dia: de 1 a 6 itens")
		}
		var ids []int64
		var nomes []string
		vistos := map[int64]bool{}
		for _, v := range bruto {
			f, _ := v.(float64)
			id := int64(f)
			if vistos[id] {
				continue
			}
			t, _, err := itemAberto(id)
			if err != nil {
				return nil, "", err
			}
			vistos[id] = true
			ids = append(ids, id)
			nomes = append(nomes, "“"+t+"”")
		}
		return map[string]any{"item_ids": ids}, "Abrir o dia com " + strings.Join(nomes, ", "), nil
	case "trocar_linha":
		eid := inteiro(args, "escolha_id")
		ta, err := linhaAberta(eid)
		if err != nil {
			return nil, "", err
		}
		id := inteiro(args, "item_id")
		tb, est, err := itemAberto(id)
		if err != nil {
			return nil, "", err
		}
		if est == "no_foco" {
			return nil, "", errors.New("“" + tb + "” já está na folha")
		}
		return map[string]any{"escolha_id": eid, "item_id": id}, "Trocar a linha “" + ta + "” por “" + tb + "”", nil
	case "marcar_feito":
		eid := inteiro(args, "escolha_id")
		t, err := linhaAberta(eid)
		if err != nil {
			return nil, "", err
		}
		return map[string]any{"escolha_id": eid}, "Marcar “" + t + "” como feito na folha", nil
	}
	return nil, "", errors.New("ferramenta desconhecida")
}

func itoaIA(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
