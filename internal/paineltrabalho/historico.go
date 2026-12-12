package paineltrabalho

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"
)

type Nota struct {
	ID     int64  `json:"id"`
	Tipo   string `json:"tipo"`
	Texto  string `json:"texto"`
	Criado int64  `json:"criado"`
	Autor  string `json:"autor,omitempty"`
}

func (d *Dados) Notas(ctx context.Context, item int64) ([]Nota, error) {
	rows, err := d.db.QueryContext(ctx, "SELECT n.id,n.tipo,n.texto,n.criado,coalesce(a.autor,'') FROM notas_atividade n LEFT JOIN notas_delegacao a ON a.nota=n.id WHERE n.item=? ORDER BY n.id DESC", item)
	if err != nil {
		return nil, err
	}
	return lerLinhas(rows, lerNota)
}

func lerNota(r *sql.Rows) (Nota, error) {
	var n Nota
	err := r.Scan(&n.ID, &n.Tipo, &n.Texto, &n.Criado, &n.Autor)
	return n, err
}

func (d *Dados) RegistrarNota(ctx context.Context, item int64, tipo, texto string, finalizar bool) error {
	texto = strings.TrimSpace(texto)
	if (tipo != "nota" && tipo != "parcial" && tipo != "conclusao") || texto == "" || utf8.RuneCountInString(texto) > 4000 || (finalizar && tipo != "conclusao") {
		return Regra("Escolha o tipo de registro e escreva um texto de até 4.000 caracteres.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if finalizar {
		if err := concluir(ctx, tx, item); err != nil {
			return err
		}
	}
	r, err := tx.ExecContext(ctx, `INSERT INTO notas_atividade(item,tipo,texto,criado)
		SELECT id,?,?,? FROM itens WHERE id=? AND removido=0`, tipo, texto, time.Now().UnixMilli(), item)
	if err := alterou(r, err); err != nil {
		return err
	}
	return tx.Commit()
}
