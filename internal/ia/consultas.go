package ia

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"tars/internal/dados"
)

var campoPagina = campo{tipo: "integer", desc: "Página da busca, começando em 1. Use proxima_pagina para continuar."}

func catalogoConsultas() []any {
	inicio := campo{tipo: "string", desc: "Primeiro dia, inclusive, no formato AAAA-MM-DD."}
	fim := campo{tipo: "string", desc: "Último dia, inclusive, no formato AAAA-MM-DD."}
	return []any{
		ferramenta("buscar_historico", "Consulta o histórico de atividades, inclusive itens concluídos ou reabertos. Os horários são locais.", esquema(map[string]campo{
			"q": {tipo: "string", desc: "Parte do título, referência do item ou nome do projeto."}, "item_id": {tipo: "integer", desc: "Id do item."},
			"de": inicio, "ate": fim, "pagina": campoPagina,
			"conclusoes": {tipo: "boolean", desc: "Verdadeiro para buscar só registros em que o item foi concluído."}})),
		ferramenta("buscar_mensagens", "Lista e-mails já sincronizados, com data, prazo, prioridade e o id do item para usar na folha. Sem datas, usa hoje. Devolve até 20 por página.", esquema(map[string]campo{
			"de": inicio, "ate": fim, "pagina": campoPagina,
			"q": {tipo: "string", desc: "Parte do assunto, do título ou do remetente (opcional)."}})),
		ferramenta("ler_mensagem", "Lê um trecho do corpo de um e-mail devolvido por buscar_mensagens, pelo id da mensagem.", esquema(map[string]campo{
			"mensagem_id": {tipo: "integer", desc: "O mensagem_id retornado pela busca."}}, "mensagem_id")),
	}
}

func paginaConsulta(args map[string]any) int64 {
	pagina := inteiro(args, "pagina")
	if pagina < 1 || pagina > (1<<63-1)/maxLinhasBusca {
		return 1
	}
	return pagina
}

func limiteConsulta(pagina int64) []any {
	return []any{maxLinhasBusca + 1, (pagina - 1) * maxLinhasBusca}
}

func resultadoConsulta(chave string, linhas []map[string]any, pagina int64) string {
	resultado := map[string]any{chave: linhas}
	if len(linhas) > maxLinhasBusca {
		resultado[chave] = linhas[:maxLinhasBusca]
		resultado["proxima_pagina"] = pagina + 1
	}
	b, _ := json.Marshal(resultado)
	return string(b)
}

// periodoConsulta traduz os dias locais em um intervalo de instantes UTC.
func periodoConsulta(de, ate string) (inicio, fim string, ok bool) {
	if de != "" {
		t, err := time.ParseInLocation(time.DateOnly, de, dados.Local())
		if err != nil {
			return "", "", false
		}
		inicio = t.UTC().Format(time.RFC3339)
	}
	if ate != "" {
		t, err := time.ParseInLocation(time.DateOnly, ate, dados.Local())
		if err != nil {
			return "", "", false
		}
		fim = t.AddDate(0, 0, 1).UTC().Format(time.RFC3339)
	}
	return inicio, fim, de == "" || ate == "" || de <= ate
}

func horaConsulta(em string) string {
	if t, err := time.Parse(time.RFC3339, em); err == nil {
		return t.In(dados.Local()).Format(time.RFC3339)
	}
	return em
}

func leituraHistorico(db *sql.DB, args map[string]any) string {
	inicio, fim, ok := periodoConsulta(texto(args, "de"), texto(args, "ate"))
	if !ok {
		return `{"erro":"período inválido; use AAAA-MM-DD"}`
	}
	q := `SELECT e.em, e.tipo, e.origem, COALESCE(i.id,0), COALESCE(i.titulo,''),
		COALESCE(p.id,0), COALESCE(p.nome,''),
		CASE WHEN e.tipo = 'estado' THEN COALESCE(e.de,'') ELSE '' END,
		CASE WHEN e.tipo = 'estado' THEN COALESCE(e.para,'') ELSE '' END
		FROM evento e LEFT JOIN item i ON i.id = e.item_id
		LEFT JOIN projeto p ON p.id = COALESCE(e.projeto_id, i.projeto_id)
		WHERE (i.id IS NOT NULL OR p.id IS NOT NULL)`
	var params []any
	if id := inteiro(args, "item_id"); id > 0 {
		q += ` AND e.item_id = ?`
		params = append(params, id)
	}
	if termo := texto(args, "q"); termo != "" {
		q += ` AND (instr(lower(i.titulo), lower(?)) > 0 OR instr(lower(i.referencia), lower(?)) > 0
			OR instr(lower(p.nome), lower(?)) > 0)`
		params = append(params, termo, termo, termo)
	}
	if conclusoes, _ := args["conclusoes"].(bool); conclusoes {
		q += ` AND e.tipo = 'estado' AND e.para = 'concluido'`
	}
	if inicio != "" {
		q += ` AND e.em >= ?`
		params = append(params, inicio)
	}
	if fim != "" {
		q += ` AND e.em < ?`
		params = append(params, fim)
	}
	pagina := paginaConsulta(args)
	rows, err := db.Query(q+` ORDER BY e.em DESC, e.id DESC LIMIT ? OFFSET ?`, append(params, limiteConsulta(pagina)...)...)
	if err != nil {
		return `{"erro":"não foi possível consultar o histórico"}`
	}
	defer rows.Close()
	linhas := make([]map[string]any, 0)
	for rows.Next() {
		var itemID, projetoID int64
		var em, tipo, origem, titulo, projeto, de, para string
		if err := rows.Scan(&em, &tipo, &origem, &itemID, &titulo, &projetoID, &projeto, &de, &para); err != nil {
			return `{"erro":"não foi possível consultar o histórico"}`
		}
		linha := map[string]any{"em": horaConsulta(em), "evento": tipo, "origem": origem,
			"item_id": itemID, "titulo": titulo, "projeto_id": projetoID, "projeto": projeto}
		if tipo == "estado" {
			linha["de"], linha["para"] = de, para
		}
		linhas = append(linhas, linha)
	}
	if rows.Err() != nil {
		return `{"erro":"não foi possível consultar o histórico"}`
	}
	return resultadoConsulta("historico", linhas, pagina)
}

func leituraMensagens(db *sql.DB, args map[string]any) string {
	de, ate := texto(args, "de"), texto(args, "ate")
	if de == "" && ate == "" {
		de = dados.Hoje()
		ate = de
	} else if de == "" {
		de = ate
	} else if ate == "" {
		ate = de
	}
	inicio, fim, ok := periodoConsulta(de, ate)
	if !ok {
		return `{"erro":"período inválido; use AAAA-MM-DD"}`
	}
	q := `SELECT m.id, m.data, m.assunto, m.de, i.id, i.titulo, i.estado, i.prazo,
		i.score, i.direto_dia, COALESCE(i.projeto_id,0)
		FROM email m JOIN item_email ie ON ie.email_id = m.id JOIN item i ON i.id = ie.item_id
		WHERE m.data >= ? AND m.data < ? AND m.removido = 0 AND m.ignorado = 0 AND i.tipo = 'email'`
	params := []any{inicio, fim}
	if termo := texto(args, "q"); termo != "" {
		q += ` AND (instr(lower(m.assunto), lower(?)) > 0 OR instr(lower(i.titulo), lower(?)) > 0
			OR instr(lower(m.de), lower(?)) > 0)`
		params = append(params, termo, termo, termo)
	}
	pagina := paginaConsulta(args)
	q += ` ORDER BY CASE WHEN i.direto_dia BETWEEN ? AND ? THEN i.direto_dia END DESC,
		i.score DESC, m.data DESC, m.id DESC LIMIT ? OFFSET ?`
	params = append(params, de, ate)
	rows, err := db.Query(q, append(params, limiteConsulta(pagina)...)...)
	if err != nil {
		return `{"erro":"não foi possível consultar as mensagens"}`
	}
	defer rows.Close()
	linhas := make([]map[string]any, 0)
	for rows.Next() {
		var mensagemID, itemID, projetoID int64
		var em, assunto, remetente, titulo, estado string
		var prazo, direto sql.NullString
		var score float64
		if err := rows.Scan(&mensagemID, &em, &assunto, &remetente, &itemID, &titulo, &estado, &prazo, &score, &direto, &projetoID); err != nil {
			return `{"erro":"não foi possível consultar as mensagens"}`
		}
		linhas = append(linhas, map[string]any{"mensagem_id": mensagemID, "data": horaConsulta(em), "assunto": assunto,
			"remetente": remetente, "item_id": itemID, "titulo": titulo, "estado": estado, "prazo": prazo.String,
			"score": score, "direto_dia": direto.String, "projeto_id": projetoID})
	}
	if rows.Err() != nil {
		return `{"erro":"não foi possível consultar as mensagens"}`
	}
	return resultadoConsulta("mensagens", linhas, pagina)
}

func leituraMensagem(db *sql.DB, id int64) string {
	var itemID int64
	var em, assunto, remetente, corpo string
	err := db.QueryRow(`SELECT ie.item_id, m.data, m.assunto, m.de, m.corpo_texto
		FROM email m JOIN item_email ie ON ie.email_id = m.id JOIN item i ON i.id = ie.item_id
		WHERE m.id = ? AND m.removido = 0 AND m.ignorado = 0 AND i.tipo = 'email'`, id).
		Scan(&itemID, &em, &assunto, &remetente, &corpo)
	if err != nil {
		return `{"erro":"mensagem não encontrada"}`
	}
	b, _ := json.Marshal(map[string]any{"mensagem_id": id, "item_id": itemID, "data": horaConsulta(em),
		"assunto": assunto, "remetente": remetente, "trecho": cortarTexto(Mascarar(corpo), 2000)})
	return string(b)
}

func leituraProjetos(db *sql.DB, args map[string]any) string {
	estadoFiltro := texto(args, "estado")
	if estadoFiltro == "todos" {
		estadoFiltro = ""
	}
	switch estadoFiltro {
	case "", "ativo", "pausado", "concluido":
	default:
		return `{"erro":"use ativo, pausado, concluido ou todos para filtrar os projetos"}`
	}
	rows, err := db.Query(`SELECT p.id, p.nome, p.descricao, p.estado, COALESCE(p.prazo,''),
		(SELECT COUNT(*) FROM item i WHERE i.projeto_id = p.id AND i.tipo = 'tarefa'),
		(SELECT COUNT(*) FROM item i WHERE i.projeto_id = p.id AND i.tipo <> 'tarefa')
		FROM projeto p WHERE (? = '' OR p.estado = ?) ORDER BY p.nome, p.id`, estadoFiltro, estadoFiltro)
	if err != nil {
		return `{"erro":"não foi possível consultar os projetos"}`
	}
	defer rows.Close()
	pagina := paginaConsulta(args)
	deslocamento := (pagina - 1) * maxLinhasBusca
	termo := strings.ToLower(texto(args, "q"))
	linhas := make([]map[string]any, 0)
	var total int64
	for rows.Next() {
		var id int64
		var nome, desc, estado, prazo string
		var tarefas, ligados int
		if err := rows.Scan(&id, &nome, &desc, &estado, &prazo, &tarefas, &ligados); err != nil {
			return `{"erro":"não foi possível consultar os projetos"}`
		}
		if !strings.Contains(strings.ToLower(nome), termo) {
			continue
		}
		total++
		if total <= deslocamento || len(linhas) == maxLinhasBusca {
			continue
		}
		linhas = append(linhas, map[string]any{"id": id, "nome": nome, "descricao": desc, "estado": estado,
			"prazo": prazo, "tarefas": tarefas, "itens_ligados": ligados})
	}
	if rows.Err() != nil {
		return `{"erro":"não foi possível consultar os projetos"}`
	}
	resultado := map[string]any{"projetos": linhas, "total": total, "pagina": pagina}
	if deslocamento+int64(len(linhas)) < total {
		resultado["proxima_pagina"] = pagina + 1
	}
	b, _ := json.Marshal(resultado)
	return string(b)
}
