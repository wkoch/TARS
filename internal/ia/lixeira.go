package ia

import (
	"context"
	"strings"

	"tars/internal/dados"
)

const LoteAnaliseLixeira = 30

type conversaLixeira struct {
	entrada    EntradaTriagem
	ultimo     int64
	quantidade int
}

type ResultadoAnaliseLixeira struct {
	Analisadas int
	Pendentes  int
}

// AnalisarLixeira atende ao clique do dono, mesmo com a triagem automática pausada.
// Se há conversas novas ou alteradas, a rodada só gasta com elas. Depois disso,
// outro clique reavalia as que estão há mais tempo sem análise manual.
func (t *Triador) AnalisarLixeira(ctx context.Context, progresso func(int, int)) (ResultadoAnaliseLixeira, error) {
	var resultado ResultadoAnaliseLixeira
	cfg, err := dados.ObterConfig(t.db)
	if err != nil {
		return resultado, err
	}
	if cfg["ia.ativa"] != "true" {
		return resultado, ErrDesligada
	}
	modelo := cfg["ia.modelo_triagem"]
	if !strings.Contains(modelo, "typesafe/jev") {
		return resultado, ErrModeloFora
	}
	lote, err := t.conversasLixeira(ctx)
	if err != nil {
		return resultado, err
	}
	limite := int(numCfg(cfg, "ia.contexto_max", 8000))
	if limite <= 0 {
		limite = 8000
	}
	perguntas := map[string]Pergunta{"descartavel": perguntaDescartavel()}
	for i, c := range lote {
		if progresso != nil {
			progresso(i+1, len(lote))
		}
		estado, err := t.textoLixeira(ctx, c.entrada, limite)
		if err != nil {
			return resultado, err
		}
		if estado == "" {
			continue
		}
		resp, err := t.cli.Decidir(ctx, "triagem", modelo, []string{estado}, perguntas, &c.entrada.ItemID)
		if err != nil {
			return resultado, err
		}
		p := *resp.Respostas["descartavel"].Noul
		// A caixa ou a decisão do dono podem mudar durante a consulta ao modelo.
		r, err := t.db.ExecContext(ctx, `INSERT INTO analise_lixeira(item_id,ultimo_email_id,quantidade,analisado_em,descartavel)
			SELECT item_id,ultimo_email_id,quantidade,?,? FROM caixa_lixeira
			WHERE item_id=? AND ultimo_email_id=? AND quantidade=? AND estado_sugestao<>'ignorada'
			ON CONFLICT(item_id) DO UPDATE SET ultimo_email_id=excluded.ultimo_email_id, quantidade=excluded.quantidade,
				analisado_em=excluded.analisado_em, descartavel=excluded.descartavel`,
			t.cli.agora().UnixNano(), p, c.entrada.ItemID, c.ultimo, c.quantidade)
		if err != nil {
			return resultado, err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return resultado, err
		}
		resultado.Analisadas += int(n)
	}
	err = t.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM caixa_lixeira WHERE atual=0 AND estado_sugestao<>'ignorada'`).Scan(&resultado.Pendentes)
	return resultado, err
}

func (t *Triador) conversasLixeira(ctx context.Context) ([]conversaLixeira, error) {
	rows, err := t.db.QueryContext(ctx, `SELECT item_id,titulo,tipo,ultimo_email_id,quantidade,atual FROM caixa_lixeira
		WHERE estado_sugestao<>'ignorada' ORDER BY atual, analisado_em, ultimo_email_id DESC LIMIT ?`, LoteAnaliseLixeira)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lote []conversaLixeira
	var novas bool
	for rows.Next() {
		var c conversaLixeira
		var atual bool
		if err := rows.Scan(&c.entrada.ItemID, &c.entrada.Titulo, &c.entrada.Tipo, &c.ultimo, &c.quantidade, &atual); err != nil {
			return nil, err
		}
		if atual && novas {
			break
		}
		novas = !atual
		lote = append(lote, c)
	}
	return lote, rows.Err()
}

func (t *Triador) textoLixeira(ctx context.Context, e EntradaTriagem, limite int) (string, error) {
	rows, err := t.db.QueryContext(ctx, `SELECT m.de, m.assunto, substr(m.corpo_texto,1,?) FROM email_caixa_lixeira ie JOIN email m ON m.id=ie.email_id
		WHERE ie.item_id=? ORDER BY m.data DESC, m.id DESC LIMIT 3`, limite, e.ItemID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var mensagens []string
	for rows.Next() {
		var de, assunto, corpo string
		if err := rows.Scan(&de, &assunto, &corpo); err != nil {
			return "", err
		}
		mensagens = append(mensagens, "De: "+de+"\nAssunto: "+assunto+"\n"+corpo)
	}
	if err := rows.Err(); err != nil || len(mensagens) == 0 {
		return "", err
	}
	e.Corpo = strings.Join(mensagens, "\n\n")
	return montarEstado(e, limite), nil
}
