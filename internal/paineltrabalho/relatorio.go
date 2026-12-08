package paineltrabalho

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

type Registro struct {
	Item
	Estado      string `json:"estado"`
	NomeProjeto string `json:"nomeProjeto"`
	Conclusao   int64  `json:"conclusao,omitempty"`
	Responsavel string `json:"responsavel,omitempty"`
	Retorno     string `json:"retorno,omitempty"`
}

func (d *Dados) Relatorio(ctx context.Context) ([]Registro, error) {
	rows, err := d.db.QueryContext(ctx, "SELECT "+colunasItem+`,
		CASE WHEN i.concluido>0 THEN 'concluida' WHEN d.id IS NOT NULL THEN 'delegada'
		WHEN i.foco='agora' THEN 'urgente' WHEN i.foco='normal' THEN 'foco'
		WHEN i.presente=0 THEN 'fora' ELSE 'fila' END,
		coalesce(p.nome,''),i.concluido,coalesce(d.pessoa,''),coalesce(d.previsto,'')
		FROM itens i LEFT JOIN delegacoes d ON d.item=i.id AND d.retornou=0
		LEFT JOIN projetos p ON p.id=i.projeto ORDER BY i.ocorrido DESC,i.id DESC`)
	if err != nil {
		return nil, err
	}
	return lerLinhas(rows, func(r *sql.Rows) (Registro, error) {
		var i Registro
		err := r.Scan(append(camposItem(&i.Item), &i.Estado, &i.NomeProjeto, &i.Conclusao, &i.Responsavel, &i.Retorno)...)
		return i, err
	})
}

// PriorizarEmLote aplica o pedido da chefia ou preserva a fila inteira se algum item mudou.
func (d *Dados) PriorizarEmLote(ctx context.Context, ids []int64, motivo string) error {
	if len(ids) == 0 || len(ids) > 25 {
		return Regra("Selecione de uma a 25 atividades.")
	}
	motivo = strings.TrimSpace(motivo)
	if motivo == "" || len([]rune(motivo)) > 300 {
		return Regra("Informe um motivo de até 300 caracteres.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	agora := time.Now().UnixMilli()
	for i, id := range ids {
		r, err := tx.ExecContext(ctx, `UPDATE itens SET foco='agora',marcado=?,pedido=? WHERE id=? AND concluido=0
			AND (presente=1 OR foco<>'') AND NOT EXISTS(SELECT 1 FROM delegacoes WHERE item=itens.id AND retornou=0)`, agora+int64(i), motivo, id)
		if err := alterou(r, err); err != nil {
			return Regra("Uma das atividades mudou. Gere uma nova proposta para revisar a lista.")
		}
	}
	return tx.Commit()
}
