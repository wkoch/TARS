package memoria

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tars/internal/agendador"
	"tars/internal/dados"
	"tars/internal/ia"
)

// EmailsPorDia é o teto de e-mails lidos pela memória por dia (spec 3.5).
const EmailsPorDia = 10

const sistemaEmails = `Você cuida da memória de longo prazo do TARS, o assistente de trabalho do dono.
Recebe alguns e-mails de trabalho, já mascarados e cortados. Extraia só fatos duráveis que valham em outras conversas: uma decisão comunicada, um combinado com uma pessoa, quem é responsável por quê, uma regra do setor.
Nunca resuma o e-mail nem copie o conteúdo; não guarde prazos, números de protocolo nem dados pessoais.
Cada lembrança é uma ideia só, em português, até 200 caracteres, em terceira pessoa.
Responda só com JSON: {"operacoes":[{"op":"criar","email":<número do e-mail>,"texto":"…","tipo":"fato|decisao|pessoa|procedimento|preferencia","escopo":"global|projeto:<id>|pessoa:<nome>"}]} com no máximo 5 operações. Sem nada durável: {"operacoes":[]}.`

type emailMem struct {
	id                 int64
	de, assunto, corpo string
	projeto            int64
}

// LerEmails extrai lembranças dos e-mails de itens concluídos ou de conversas
// com mais de 3 mensagens, até 10 por dia. Cada e-mail é lido uma vez.
func (m *Motor) LerEmails(ctx context.Context) (int, error) {
	if Pausada(m.db) || m.cli == nil || !m.cli.Ativa() || !m.cli.DentroDoTetoMemoria() {
		return 0, nil
	}
	rows, err := m.db.Query(`SELECT e.id, e.de, e.assunto, e.corpo_texto, COALESCE(i.projeto_id, 0) FROM email e
		JOIN item_email ie ON ie.email_id = e.id JOIN item i ON i.id = ie.item_id
		WHERE e.id NOT IN (SELECT email_id FROM email_memoria) AND trim(e.corpo_texto) <> ''
		AND (i.estado = 'concluido' OR (SELECT COUNT(*) FROM item_email x WHERE x.item_id = i.id) > 3)
		ORDER BY e.data DESC LIMIT ?`, EmailsPorDia)
	if err != nil {
		return 0, err
	}
	var es []emailMem
	for rows.Next() {
		var e emailMem
		if rows.Scan(&e.id, &e.de, &e.assunto, &e.corpo, &e.projeto) == nil {
			e.corpo = LimparEmail(e.corpo)
			es = append(es, e)
		}
	}
	rows.Close()
	if len(es) == 0 {
		return 0, nil
	}
	resultado := map[int64]string{}
	for _, e := range es {
		resultado[e.id] = "nada"
	}
	defer m.marcarEmails(resultado)
	texto := func(e emailMem) string {
		s := fmt.Sprintf("E-mail %d, de %s, assunto “%s”", e.id, Endereco(e.de), cortar(e.assunto, 120))
		if e.projeto > 0 {
			s += fmt.Sprintf(" (projeto:%d)", e.projeto)
		}
		return s + ":\n" + e.corpo
	}
	// O Jev marca quais têm fato durável; só esses vão ao modelo de texto.
	escolhidos := es
	if modelo := m.modeloJev(); modelo != "" {
		var estado []string
		perguntas := map[string]ia.Pergunta{}
		for _, e := range es {
			estado = append(estado, texto(e))
			perguntas["e"+strconv.FormatInt(e.id, 10)] = ia.Pergunta{Tipo: "noul",
				Instrucoes: fmt.Sprintf("O e-mail %d traz um fato durável que valha lembrar depois (uma decisão comunicada, um combinado com uma pessoa, quem cuida de quê)? Avisos, cobranças e assuntos do dia não contam.", e.id),
				Criterios:  map[string]string{"true": "tem fato durável", "false": "não tem"}}
		}
		c, cancelar := context.WithTimeout(ctx, 20*time.Second)
		r, err := m.cli.Decidir(c, "memoria", modelo, estado, perguntas, nil)
		cancelar()
		if err == nil && r != nil {
			escolhidos = nil
			for _, e := range es {
				if x, ok := r.Respostas["e"+strconv.FormatInt(e.id, 10)]; ok && x.Noul != nil && *x.Noul >= 0.5 {
					escolhidos = append(escolhidos, e)
				}
			}
		}
	}
	if len(escolhidos) == 0 {
		return 0, nil
	}
	var b strings.Builder
	validos := map[int64]emailMem{}
	for _, e := range escolhidos {
		validos[e.id] = e
		b.WriteString(texto(e) + "\n\n")
	}
	resp, err := m.cli.Chat(ctx, ia.Pedido{Finalidade: "memoria", Modelo: m.cli.ModeloMemoria(ctx), Sistema: sistemaEmails, Usuario: b.String(), MaxTokens: 600, SemRaciocinio: true})
	if err != nil {
		for id := range resultado {
			delete(resultado, id) // falhou: tenta de novo amanhã
		}
		return 0, err
	}
	ops, err := lerOperacoesEmail(resp.Texto)
	if err != nil {
		_, _ = m.db.Exec(`UPDATE chamada_ia SET status = 'json_invalido', erro = ? WHERE id = ?`, "lembranças de e-mail: "+err.Error(), resp.ChamadaID)
		return 0, nil
	}
	n := 0
	for _, op := range ops {
		e, ok := validos[op.Email]
		if op.Op != "criar" || !ok {
			continue
		}
		escopo := op.Escopo
		if (escopo == "" || escopo == "global") && e.projeto > 0 {
			escopo = "projeto:" + strconv.FormatInt(e.projeto, 10)
		}
		if _, novo, err := m.criar(op.Texto, op.Tipo, escopo, "email", e.id); err == nil && novo {
			resultado[e.id] = "lembranca"
			n++
		}
	}
	return n, nil
}

type operacaoEmail struct {
	operacao
	Email int64 `json:"email"`
}

func lerOperacoesEmail(txt string) ([]operacaoEmail, error) {
	i, j := strings.Index(txt, "{"), strings.LastIndex(txt, "}")
	if i < 0 || j < i {
		return nil, fmt.Errorf("sem JSON")
	}
	var r struct {
		Operacoes []operacaoEmail `json:"operacoes"`
	}
	if err := jsonUnmarshal(txt[i:j+1], &r); err != nil {
		return nil, err
	}
	if len(r.Operacoes) > MaxOperacoes {
		r.Operacoes = r.Operacoes[:MaxOperacoes]
	}
	return r.Operacoes, nil
}

func (m *Motor) marcarEmails(res map[int64]string) {
	agora := dados.Agora()
	for id, r := range res {
		_, _ = m.db.Exec(`INSERT OR IGNORE INTO email_memoria(email_id, em, resultado) VALUES (?, ?, ?)`, id, agora, r)
	}
}

// Diario é o ciclo diário: no primeiro momento ocioso fora do silêncio,
// fichas de projeto e depois e-mails (a ordem é a prioridade quando o
// orçamento acaba). Devolve true quando rodou.
func (m *Motor) Diario(ctx context.Context, agora time.Time) bool {
	hoje := agora.In(dados.Local()).Format("2006-01-02")
	var ultimo string
	_ = m.db.QueryRow(`SELECT rodou_em FROM memoria_cursor WHERE job = 'diario'`).Scan(&ultimo)
	if ultimo == hoje || Pausada(m.db) || m.cli == nil || !m.cli.Ativa() {
		return false
	}
	var ini, fim string
	_ = m.db.QueryRow(`SELECT valor FROM config WHERE chave = 'silencio.inicio'`).Scan(&ini)
	_ = m.db.QueryRow(`SELECT valor FROM config WHERE chave = 'silencio.fim'`).Scan(&fim)
	if agendador.EmSilencio(agora.In(dados.Local()), ini, fim) {
		return false
	}
	var recente int
	_ = m.db.QueryRow(`SELECT COUNT(*) FROM conversa_msg WHERE em > ?`, agora.Add(-10*time.Minute).UTC().Format(time.RFC3339)).Scan(&recente)
	if recente > 0 {
		return false // o dono está conversando; espera ficar ocioso
	}
	if _, err := m.AtualizarFichas(ctx, agora); err != nil {
		m.log.Warn("fichas de projeto", "erro", err)
	}
	if _, err := m.LerEmails(ctx); err != nil {
		m.log.Warn("lembranças de e-mail", "erro", err)
	}
	_, _ = m.db.Exec(`INSERT INTO memoria_cursor(job, ultimo_id, rodou_em) VALUES ('diario', 0, ?) ON CONFLICT(job) DO UPDATE SET rodou_em = excluded.rodou_em`, hoje)
	return true
}
