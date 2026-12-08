package paineltrabalho

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"
)

type Destinatario struct{ ID, Usuario, Nome string }

func listarDelegacoes(ctx context.Context, tx *sql.Tx, destino string) ([]Delegacao, error) {
	where := ""
	var args []any
	if destino != "" {
		where = " WHERE e.destino=?"
		args = append(args, destino)
	}
	rows, err := tx.QueryContext(ctx, `SELECT d.id,d.pessoa,d.motivo,d.criado,d.previsto,d.retornou,d.resultado,
		coalesce(e.usuario,''),coalesce(e.aceita,0),`+colunasItem+`
		FROM delegacoes d JOIN itens i ON i.id=d.item LEFT JOIN delegacoes_equipe e ON e.delegacao=d.id`+where+
		" ORDER BY d.retornou<>0,d.previsto,d.id DESC", args...)
	if err != nil {
		return nil, err
	}
	lista, err := lerLinhas(rows, func(r *sql.Rows) (Delegacao, error) {
		d := Delegacao{Mudancas: []Mudanca{}}
		err := r.Scan(append([]any{&d.ID, &d.Pessoa, &d.Motivo, &d.Criado, &d.Previsto, &d.Retornou, &d.Resultado, &d.Destinatario, &d.Aceita}, camposItem(&d.Item)...)...)
		return d, err
	})
	if err != nil {
		return nil, err
	}
	if destino != "" || len(lista) == 0 {
		return lista, nil
	}
	rows, err = tx.QueryContext(ctx, "SELECT delegacao,ocorrido,anterior,novo,motivo FROM mudancas_delegacao ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	posicoes := make(map[int64]int, len(lista))
	for i, d := range lista {
		posicoes[d.ID] = i
	}
	for rows.Next() {
		var id int64
		var m Mudanca
		if err := rows.Scan(&id, &m.Em, &m.Anterior, &m.Novo, &m.Motivo); err != nil {
			return nil, err
		}
		i := posicoes[id]
		lista[i].Mudancas = append(lista[i].Mudancas, m)
	}
	return lista, rows.Err()
}

func (d *Dados) DelegacoesRecebidas(ctx context.Context, destino string) ([]Delegacao, error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	delegacoes, err := listarDelegacoes(ctx, tx, destino)
	if err != nil {
		return nil, err
	}
	return delegacoes, tx.Commit()
}

func (d *Dados) NotasDelegacao(ctx context.Context, delegacao int64, destino string) ([]Nota, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT n.id,n.tipo,n.texto,n.criado,a.autor FROM notas_delegacao a
	    JOIN notas_atividade n ON n.id=a.nota JOIN delegacoes_equipe e ON e.delegacao=a.delegacao
	    WHERE a.delegacao=? AND e.destino=? ORDER BY n.id DESC`, delegacao, destino)
	if err != nil {
		return nil, err
	}
	return lerLinhas(rows, lerNota)
}

func (d *Dados) AtuarNaDelegacao(ctx context.Context, delegacao int64, autor Destinatario, acao, texto string) error {
	texto = strings.TrimSpace(texto)
	if acao != "aceitar" && (acao != "parcial" && acao != "devolver" || texto == "" || utf8.RuneCountInString(texto) > 2000) {
		return Regra("Registre o andamento ou o resultado em até 2.000 caracteres.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var item int64
	if err = tx.QueryRowContext(ctx, `SELECT d.item FROM delegacoes d JOIN delegacoes_equipe e ON e.delegacao=d.id
	    WHERE d.id=? AND d.retornou=0 AND e.destino=?`, delegacao, autor.ID).Scan(&item); err != nil {
		return err
	}
	agora := time.Now().UnixMilli()
	if _, err = tx.ExecContext(ctx, "UPDATE delegacoes_equipe SET aceita=? WHERE delegacao=? AND aceita=0", agora, delegacao); err != nil {
		return err
	}
	if acao == "aceitar" {
		return tx.Commit()
	}
	tipo := "parcial"
	if acao == "devolver" {
		tipo = "conclusao"
		if err := devolver(ctx, tx, delegacao, texto, agora); err != nil {
			return err
		}
	}
	var nota int64
	if err = tx.QueryRowContext(ctx, "INSERT INTO notas_atividade(item,tipo,texto,criado) VALUES(?,?,?,?) RETURNING id", item, tipo, texto, agora).Scan(&nota); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO notas_delegacao(nota,delegacao,autor) VALUES(?,?,?)", nota, delegacao, autor.Nome); err != nil {
		return err
	}
	return tx.Commit()
}
