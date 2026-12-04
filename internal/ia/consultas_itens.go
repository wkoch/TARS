package ia

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"tars/internal/itens"
	"tars/internal/projetos"
)

var campoEstadoItem = campo{tipo: "string", desc: "abertos, todos, novo, triado, no_foco, aguardando, concluido ou descartado. Em buscar_itens o padrão é abertos; em obter_projeto, todos."}

var camposFonteVisiveis = []string{
	"iid", "processo", "categoria", "atividade", "prioridade_icone", "prioridade", "servico",
	"area", "email", "telefone", "sistemas", "detalhe_em", "prazo_origem",
	"cod_pendencia", "local", "finalidade", "situacao", "dias_no_local", "envio",
	"tramite", "identificacao",
}

func filtrosItens(args map[string]any) (string, []any, error) {
	var filtros []string
	var params []any
	adicionar := func(filtro string, valores ...any) {
		filtros = append(filtros, filtro)
		params = append(params, valores...)
	}
	switch estado := texto(args, "estado"); estado {
	case "todos":
	case "", "abertos":
		adicionar(`estado IN ('novo','triado','no_foco','aguardando')`)
	default:
		if !itens.Aberto(estado) && estado != "concluido" && estado != "descartado" {
			return "", nil, errors.New("estado de item inválido")
		}
		adicionar("estado = ?", estado)
	}
	if tipo := texto(args, "tipo"); tipo != "" {
		if !slices.Contains(itens.TiposFiltraveis, tipo) {
			return "", nil, errors.New("tipo de item inválido")
		}
		adicionar("tipo = ?", tipo)
	}
	switch texto(args, "dono") {
	case "", "todos":
	case "meus":
		adicionar("COALESCE(do_setor,0) = 0")
	case "setor":
		adicionar("COALESCE(do_setor,0) = 1")
	default:
		return "", nil, errors.New("use meus, setor ou todos para filtrar por dono")
	}
	if id := inteiro(args, "projeto_id"); id > 0 {
		adicionar("projeto_id = ?", id)
	}
	if sem, _ := args["sem_projeto"].(bool); sem {
		adicionar(`projeto_id IS NULL AND tipo <> 'tarefa'`)
	}
	if naFonte, existe := args["na_fonte"].(bool); existe {
		adicionar(`(COALESCE(saiu_da_fonte,'') = '') = ?`, naFonte)
	}
	if termo := texto(args, "q"); termo != "" {
		padrao := "%" + termo + "%"
		adicionar(`(titulo LIKE ? OR referencia LIKE ? OR solicitante LIKE ? OR resumo LIKE ?)`, padrao, padrao, padrao, padrao)
	}
	campoFonte, valorFonte := texto(args, "campo_fonte"), texto(args, "valor_fonte")
	if campoFonte != "" || valorFonte != "" {
		if !slices.Contains(camposFonteVisiveis, campoFonte) || valorFonte == "" {
			return "", nil, errors.New("informe um campo operacional da fonte e o valor a procurar")
		}
		adicionar(`instr(lower(CASE WHEN json_valid(extra) THEN json_extract(extra, ?) END), lower(?)) > 0`, "$."+campoFonte, valorFonte)
	}
	entradaDe, entradaAte := texto(args, "entrada_de"), texto(args, "entrada_ate")
	inicio, fim, ok := periodoConsulta(entradaDe, entradaAte)
	if !ok {
		return "", nil, errors.New("período de entrada inválido; use AAAA-MM-DD")
	}
	// A extensão grava dias locais; IMAP e itens manuais gravam instantes RFC 3339.
	if inicio != "" {
		adicionar(`CASE WHEN length(entrou_em) = 10 THEN entrou_em >= ? ELSE julianday(entrou_em) >= julianday(?) END`, entradaDe, inicio)
	}
	if fim != "" {
		adicionar(`CASE WHEN length(entrou_em) = 10 THEN entrou_em <= ? ELSE julianday(entrou_em) < julianday(?) END`, entradaAte, fim)
	}
	prazoDe, prazoAte := texto(args, "prazo_de"), texto(args, "prazo_ate")
	if _, _, ok := periodoConsulta(prazoDe, prazoAte); !ok {
		return "", nil, errors.New("período de prazo inválido; use AAAA-MM-DD")
	}
	if prazoDe != "" {
		adicionar("prazo >= ?", prazoDe)
	}
	if prazoAte != "" {
		adicionar("prazo <= ?", prazoAte)
	}
	if len(filtros) == 0 {
		return "", nil, nil
	}
	return " WHERE " + strings.Join(filtros, " AND "), params, nil
}

func consultarItens(db *sql.DB, args map[string]any, ordem string) (map[string]any, error) {
	filtros, params, err := filtrosItens(args)
	if err != nil {
		return nil, err
	}
	falha := errors.New("não foi possível consultar os itens")
	tx, err := db.Begin()
	if err != nil {
		return nil, falha
	}
	defer tx.Rollback()
	var total int64
	if err := tx.QueryRow("SELECT COUNT(*) FROM item"+filtros, params...).Scan(&total); err != nil {
		return nil, falha
	}
	resultado := map[string]any{"total": total}
	if somente, _ := args["somente_total"].(bool); somente {
		return resultado, nil
	}

	pagina := paginaConsulta(args)
	limite := inteiro(args, "limite")
	if limite <= 0 || limite > maxLinhasBusca {
		limite = maxLinhasBusca
	}
	deslocamento := (pagina - 1) * limite
	resultado["pagina"] = pagina
	linhas := make([]map[string]any, 0)
	rows, err := tx.Query(`SELECT id, tipo, titulo, COALESCE(referencia,''), COALESCE(prazo,''), estado, COALESCE(projeto_id,0),
		entrou_em, score, COALESCE(do_setor,0), COALESCE(saiu_da_fonte,''), ordem, pronto_quando FROM item`+
		filtros+" ORDER BY "+ordem+" LIMIT ? OFFSET ?", append(params, limite, deslocamento)...)
	if err != nil {
		return nil, falha
	}
	defer rows.Close()
	for rows.Next() {
		var id, projetoID int64
		var tipo, titulo, ref, prazo, estado, entrada, saiu, pronto string
		var score float64
		var setor bool
		var posicao sql.NullInt64
		if err := rows.Scan(&id, &tipo, &titulo, &ref, &prazo, &estado, &projetoID, &entrada, &score, &setor, &saiu, &posicao, &pronto); err != nil {
			return nil, falha
		}
		linha := map[string]any{"id": id, "tipo": tipo, "titulo": titulo, "ref": ref, "prazo": prazo, "estado": estado,
			"projeto_id": projetoID, "entrou_em": horaConsulta(entrada), "score": score, "do_setor": setor, "saiu_da_fonte": horaConsulta(saiu)}
		if tipo == "tarefa" {
			linha["pronto_quando"] = pronto
		}
		if posicao.Valid {
			linha["ordem"] = posicao.Int64
		}
		linhas = append(linhas, linha)
	}
	if rows.Err() != nil {
		return nil, falha
	}
	resultado["itens"] = linhas
	if deslocamento+int64(len(linhas)) < total {
		resultado["proxima_pagina"] = pagina + 1
	}
	return resultado, nil
}

func leituraBuscar(db *sql.DB, args map[string]any) string {
	ordem := "score DESC, id DESC"
	switch texto(args, "ordenar_por") {
	case "", "prioridade":
	case "prazo":
		ordem = "NULLIF(prazo,'') ASC NULLS LAST, score DESC, id DESC"
	case "entrada_recente":
		ordem = "julianday(entrou_em) DESC NULLS LAST, id DESC"
	default:
		return `{"erro":"ordenação inválida; use prioridade, prazo ou entrada_recente"}`
	}
	r, err := consultarItens(db, args, ordem)
	if err != nil {
		return `{"erro":` + quote(err.Error()) + `}`
	}
	b, _ := json.Marshal(r)
	return string(b)
}

func leituraProjeto(db *sql.DB, args map[string]any) string {
	p, err := projetos.Novo(db).Obter(inteiro(args, "id"))
	if err != nil {
		return `{"erro":"projeto não encontrado"}`
	}
	estado := texto(args, "estado")
	if estado == "" {
		estado = "todos"
	}
	r, err := consultarItens(db, map[string]any{
		"projeto_id": args["id"], "tipo": "tarefa", "estado": estado, "pagina": args["pagina"],
	}, "ordem ASC NULLS LAST, id ASC")
	if err != nil {
		return `{"erro":` + quote(err.Error()) + `}`
	}
	r["projeto"] = map[string]any{"id": p.ID, "nome": p.Nome, "descricao": p.Descricao,
		"estado": p.Estado, "cor": p.Cor, "prazo": p.Prazo, "concluido_em": p.ConcluidoEm}
	r["tarefas"] = r["itens"]
	delete(r, "itens")
	b, _ := json.Marshal(r)
	return string(b)
}

func leituraItem(db *sql.DB, args map[string]any) string {
	it, err := itens.Novo(db).Obter(inteiro(args, "id"))
	if err != nil {
		return `{"erro":"item não encontrado"}`
	}
	trecho := it.Resumo
	if it.Tipo == "email" || it.Tipo == "nota" {
		var corpo string
		if err := db.QueryRow(`SELECT e.corpo_texto FROM email e JOIN item_email ie ON ie.email_id = e.id
			WHERE ie.item_id = ? ORDER BY e.data DESC, e.id DESC LIMIT 1`, it.ID).Scan(&corpo); err == nil && strings.TrimSpace(corpo) != "" {
			trecho = corpo
		}
	}
	var projetoID int64
	if it.ProjetoID != nil {
		projetoID = *it.ProjetoID
	}
	b, _ := json.Marshal(map[string]any{"id": it.ID, "tipo": it.Tipo, "fonte": it.Fonte, "titulo": it.Titulo,
		"ref": it.Referencia, "prazo": it.Prazo, "estado": it.Estado, "solicitante": it.Solicitante,
		"projeto_id": projetoID, "trecho": cortarTexto(Mascarar(trecho), 2000),
		"entrou_em": horaConsulta(it.EntrouEm), "ultimo_movimento": horaConsulta(it.UltimoMovimento),
		"do_setor": it.DoSetor, "saiu_da_fonte": horaConsulta(it.SaiuDaFonte), "ordem": it.Ordem, "score": it.Score,
		"aguardando_ate": it.AguardandoAte, "aguardando_quem": it.AguardandoQuem, "pronto_quando": it.ProntoQuando,
		"dados_da_fonte": camposFonteConsulta(it.Extra)})
	return string(b)
}

func camposFonteConsulta(raw string) map[string]any {
	var campos map[string]any
	_ = json.Unmarshal([]byte(raw), &campos)
	detalhes := make(map[string]any)
	// São os campos operacionais capturados pelas fontes e visíveis no item.
	for _, k := range camposFonteVisiveis {
		switch valor := campos[k].(type) {
		case string:
			detalhes[k] = cortarTexto(Mascarar(valor), 2000)
		case bool, float64:
			detalhes[k] = valor
		case []any:
			var valores []string
			for _, parte := range valor {
				if texto, ok := parte.(string); ok && texto != "" {
					valores = append(valores, texto)
				}
			}
			detalhes[k] = cortarTexto(Mascarar(strings.Join(valores, ", ")), 2000)
		}
	}
	return detalhes
}
