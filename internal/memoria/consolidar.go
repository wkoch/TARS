package memoria

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
)

const (
	ConversaParada = 30 * time.Minute // depois disto a conversa é lida
	MaxOperacoes   = 5
	Parecidas      = 20
	MaxMsgsExtrair = 40
)

const sistemaExtracao = `Você cuida da memória de longo prazo do TARS, o assistente de trabalho do dono.
Lê um trecho de conversa entre o dono e o TARS e as lembranças parecidas que já existem.
Guarde só o que é durável e vale depois: preferências do dono, decisões, fatos sobre pessoas ou projetos, e jeitos de fazer algo ("como o dono faz X").
Não guarde pedidos pontuais, prazos, estados de itens nem o que está na folha do dia: isso o banco já sabe.
Cada lembrança é uma ideia só, em português, com até 200 caracteres, escrita em terceira pessoa ("O dono prefere…").
Responda só com JSON: {"operacoes":[...]} com no máximo 5 operações, cada uma de um destes tipos:
{"op":"criar","texto":"…","tipo":"preferencia|fato|decisao|pessoa|procedimento","escopo":"global|projeto:<id>|pessoa:<nome>"}
{"op":"reforcar","id":<id de lembrança existente que a conversa confirma>}
{"op":"corrigir","id":<id>,"texto":"…"} (o mesmo fato, dito melhor ou atualizado)
{"op":"substituir","id":<id>,"texto":"…","tipo":"…"} (a conversa contradiz a lembrança antiga)
Sem nada durável, responda {"operacoes":[]}.`

type operacao struct {
	Op     string `json:"op"`
	ID     int64  `json:"id"`
	Texto  string `json:"texto"`
	Tipo   string `json:"tipo"`
	Escopo string `json:"escopo"`
}

// Iniciar roda o coração da memória de longo prazo: a cada minuto lê uma
// conversa parada (ou encerrada) e, uma vez por dia, refaz o calor.
func (m *Motor) Iniciar(ctx context.Context) <-chan struct{} {
	fim := make(chan struct{})
	go func() {
		defer close(fim)
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		dia := ""
		for {
			agora := time.Now()
			if hoje := agora.In(dados.Local()).Format("2006-01-02"); hoje != dia {
				if err := m.RecalcularCalor(agora); err != nil {
					m.log.Error("calor das lembranças", "erro", err)
				} else {
					dia = hoje
				}
			}
			if _, err := m.Consolidar(ctx, agora); err != nil {
				m.log.Warn("extrair lembranças", "erro", err)
			}
			m.Diario(ctx, agora)
			m.Semanal(ctx, agora)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return fim
}

// Consolidar lê a próxima conversa parada há 30 minutos (ou arquivada) com
// mensagens ainda não extraídas. Devolve quantas operações aplicou.
func (m *Motor) Consolidar(ctx context.Context, agora time.Time) (int, error) {
	if Pausada(m.db) || m.cli == nil || !m.cli.Ativa() {
		return 0, nil
	}
	rows, err := m.db.Query(`SELECT c.id, c.extraida_ate, c.arquivada, MAX(m.id), MAX(m.em) FROM conversa c JOIN conversa_msg m ON m.conversa_id = c.id
		WHERE trim(m.texto) <> '' GROUP BY c.id HAVING MAX(m.id) > c.extraida_ate ORDER BY c.id LIMIT 20`)
	if err != nil {
		return 0, err
	}
	type pendente struct {
		id, ate, ultimo int64
		arquivada       int
		em              string
	}
	var alvo *pendente
	for rows.Next() {
		var p pendente
		if err := rows.Scan(&p.id, &p.ate, &p.arquivada, &p.ultimo, &p.em); err != nil {
			rows.Close()
			return 0, err
		}
		t, err := time.Parse(time.RFC3339, p.em)
		if alvo == nil && (p.arquivada == 1 || (err == nil && agora.Sub(t) >= ConversaParada)) {
			alvo = &p
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if alvo == nil {
		return 0, nil
	}
	return m.extrair(ctx, alvo.id, alvo.ate, alvo.ultimo)
}

// Grava o avanço e as operações juntos. Uma extração concorrente do mesmo
// trecho não grava novamente depois que o marcador mudou.
func (m *Motor) gravarExtracao(ctx context.Context, conv, desde, ate int64, aplicar func(*sql.Tx) (int, error)) (int, error) {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE conversa SET extraida_ate = ? WHERE id = ? AND extraida_ate = ?
		AND NOT EXISTS(SELECT 1 FROM config WHERE chave = 'memoria.pausada' AND valor = '1')`, ate, conv, desde)
	if err != nil {
		return 0, fmt.Errorf("marcar conversa extraída: %w", err)
	}
	mudou, err := res.RowsAffected()
	if err != nil || mudou == 0 {
		return 0, err
	}
	n := 0
	if aplicar != nil {
		n, err = aplicar(tx)
		if err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

func (m *Motor) extrair(ctx context.Context, conv, desde, ate int64) (int, error) {
	if !m.cli.DentroDoTetoMemoria() {
		return 0, nil // fica para amanhã
	}
	rows, err := m.db.Query(`SELECT autor, texto FROM conversa_msg WHERE conversa_id = ? AND id > ? AND id <= ? AND trim(texto) <> '' ORDER BY id DESC LIMIT ?`, conv, desde, ate, MaxMsgsExtrair)
	if err != nil {
		return 0, err
	}
	var linhas []string
	for rows.Next() {
		var autor, texto string
		if err := rows.Scan(&autor, &texto); err != nil {
			rows.Close()
			return 0, err
		}
		quem := "Dono"
		if autor == "tars" {
			quem = "TARS"
		}
		linhas = append([]string{quem + ": " + cortar(texto, 1500)}, linhas...)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(linhas) == 0 {
		return m.gravarExtracao(ctx, conv, desde, ate, nil)
	}
	conversa := strings.Join(linhas, "\n")
	// O Jev decide se há algo durável; só com sim o modelo de texto escreve.
	if modelo := m.modeloJev(); modelo != "" {
		c, cancelar := context.WithTimeout(ctx, 15*time.Second)
		r, err := m.cli.Decidir(c, "memoria", modelo, linhas, map[string]ia.Pergunta{
			"duravel": {Tipo: "noul", Instrucoes: "Há nesta conversa algo durável sobre o dono que valha lembrar em outras conversas: uma preferência, uma decisão, um fato sobre uma pessoa ou um projeto, ou um jeito de fazer algo? Pedidos pontuais, consultas e ações do dia não contam.",
				Criterios: map[string]string{"true": "há algo durável", "false": "só pedidos pontuais ou consultas"}},
		}, nil)
		cancelar()
		if err == nil && r != nil {
			if x, ok := r.Respostas["duravel"]; ok && x.Noul != nil && *x.Noul < 0.5 {
				return m.gravarExtracao(ctx, conv, desde, ate, nil)
			}
		}
	}
	parecidas, err := m.buscarLembrancas(conversa, []string{"quente", "morna"}, "", Parecidas)
	if err != nil {
		return 0, err
	}
	validos := map[int64]bool{}
	var b strings.Builder
	b.WriteString("Lembranças parecidas que já existem:\n")
	if len(parecidas) == 0 {
		b.WriteString("(nenhuma)\n")
	}
	for _, l := range parecidas {
		validos[l.ID] = true
		fmt.Fprintf(&b, "[%d] (%s, %s) %s\n", l.ID, l.Tipo, l.Escopo, l.Texto)
	}
	b.WriteString("\nConversa:\n" + conversa)
	resp, err := m.cli.Chat(ctx, ia.Pedido{Finalidade: "memoria", Modelo: m.cli.ModeloMemoria(ctx), Sistema: sistemaExtracao, Usuario: b.String(), MaxTokens: 700, SemRaciocinio: true})
	if err != nil {
		return 0, err
	}
	ops, err := lerOperacoes(resp.Texto)
	if err != nil {
		msg := "extração de lembranças: " + err.Error()
		return m.gravarExtracao(ctx, conv, desde, ate, func(tx *sql.Tx) (int, error) {
			_, err := tx.Exec(`UPDATE chamada_ia SET status = 'json_invalido', erro = ? WHERE id = ?`, msg, resp.ChamadaID)
			return 0, err
		})
	}
	return m.gravarExtracao(ctx, conv, desde, ate, func(tx *sql.Tx) (int, error) {
		n := 0
		for _, op := range ops {
			mudou, err := aplicarExtracaoTx(tx, op, validos, conv)
			if err != nil {
				return 0, fmt.Errorf("gravar lembrança (%s): %w", op.Op, err)
			}
			if mudou {
				n++
			}
		}
		return n, nil
	})
}

func lerOperacoes(txt string) ([]operacao, error) {
	i, j := strings.Index(txt, "{"), strings.LastIndex(txt, "}")
	if i < 0 || j < i {
		return nil, fmt.Errorf("sem JSON")
	}
	var r struct {
		Operacoes []operacao `json:"operacoes"`
	}
	if err := json.Unmarshal([]byte(txt[i:j+1]), &r); err != nil {
		return nil, err
	}
	if len(r.Operacoes) > MaxOperacoes {
		r.Operacoes = r.Operacoes[:MaxOperacoes]
	}
	return r.Operacoes, nil
}

// Ids só valem se estavam entre as
// parecidas mostradas ao modelo.
func aplicarExtracaoTx(tx *sql.Tx, op operacao, validos map[int64]bool, conv int64) (bool, error) {
	if op.Op != "criar" && !validos[op.ID] {
		return false, nil
	}
	texto := limparTexto(op.Texto)
	if op.Op != "reforcar" && texto == "" {
		return false, nil
	}
	switch op.Op {
	case "criar":
		_, novo, err := criarLembrancaTx(tx, texto, op.Tipo, op.Escopo, "conversa", conv)
		return novo, err
	case "reforcar":
		return usarLembrancaTx(tx, op.ID, UsoLembrar, dados.Agora())
	case "corrigir":
		res, err := tx.Exec(`UPDATE lembranca SET texto = ?, atualizada_em = ? WHERE id = ? AND estado <> 'substituida'`, texto, dados.Agora(), op.ID)
		if err != nil {
			return false, err
		}
		n, err := res.RowsAffected()
		if err != nil || n == 0 {
			return false, err
		}
		err = registrarMemoria(tx, "memoria_corrigida", op.ID, "", "", map[string]any{"conversa": conv})
		return err == nil, err
	case "substituir":
		var tipo, escopo string
		err := tx.QueryRow(`SELECT tipo, escopo FROM lembranca WHERE id = ? AND estado <> 'substituida'`, op.ID).Scan(&tipo, &escopo)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if tiposLembranca[op.Tipo] {
			tipo = op.Tipo
		}
		novo, criada, err := criarLembrancaTx(tx, texto, tipo, escopo, "conversa", conv)
		if err != nil || !criada {
			return false, err
		}
		if _, err := tx.Exec(`UPDATE lembranca SET estado = 'substituida', substituida_por = ?, atualizada_em = ? WHERE id = ?`, novo, dados.Agora(), op.ID); err != nil {
			return false, err
		}
		err = registrarMemoria(tx, "memoria_substituida", op.ID, "", "substituida", map[string]any{"por": novo})
		return err == nil, err
	}
	return false, nil
}
