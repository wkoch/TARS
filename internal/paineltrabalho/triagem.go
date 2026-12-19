package paineltrabalho

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"time"
)

type Correio struct {
	Texto  string   `json:"texto,omitempty"`
	Direto bool     `json:"direto"`
	Copia  bool     `json:"copia"`
	Mencao bool     `json:"mencao"`
	Ruido  bool     `json:"ruido"`
	Manual string   `json:"manual,omitempty"`
	Para   []string `json:"-"`
	Cc     []string `json:"-"`
}

func (c Correio) Oculto() bool {
	return c.Manual == "ruido" || (c.Manual == "" && c.Ruido && !c.Direto && !c.Mencao)
}

func gravarTriagem(ctx context.Context, tx *sql.Tx, id int64, c Correio) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO correio_triagem(item,texto,direto,copia,mencao,ruido) VALUES(?,?,?,?,?,?)
	    ON CONFLICT(item) DO UPDATE SET texto=coalesce(nullif(excluded.texto,''),correio_triagem.texto),direto=excluded.direto,
	    copia=excluded.copia,mencao=excluded.mencao,ruido=excluded.ruido`,
		id, c.Texto, c.Direto, c.Copia, c.Mencao, c.Ruido)
	return err
}

func carregarCorreio(ctx context.Context, tx *sql.Tx, p *Painel) error {
	// O painel carrega os sinais. O texto da mensagem é lido apenas ao abrir ou consultar o item.
	rows, err := tx.QueryContext(ctx, "SELECT item,direto,copia,mencao,ruido,manual FROM correio_triagem")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var c Correio
		if err := rows.Scan(&id, &c.Direto, &c.Copia, &c.Mencao, &c.Ruido, &c.Manual); err != nil {
			return err
		}
		p.Correio[id] = c
	}
	return rows.Err()
}

func (d *Dados) Correio(ctx context.Context, id int64) (Correio, error) {
	var c Correio
	err := d.db.QueryRowContext(ctx, `SELECT coalesce(c.texto,''),coalesce(c.direto,0),coalesce(c.copia,0),
	    coalesce(c.mencao,0),coalesce(c.ruido,0),coalesce(c.manual,'')
	    FROM itens i LEFT JOIN correio_triagem c ON c.item=i.id WHERE i.fonte='conecta' AND i.id=?`, id).
		Scan(&c.Texto, &c.Direto, &c.Copia, &c.Mencao, &c.Ruido, &c.Manual)
	return c, err
}

func (d *Dados) ClassificarCorreio(ctx context.Context, id int64, classe string) error {
	switch classe {
	case "", "manter", "ruido", "importante":
	default:
		return Regra("Escolha uma classificação válida para o e-mail.")
	}
	r, err := d.db.ExecContext(ctx, `INSERT INTO correio_triagem(item,manual)
	    SELECT id,? FROM itens WHERE id=? AND fonte='conecta'
	    ON CONFLICT(item) DO UPDATE SET manual=excluded.manual`, classe, id)
	return alterou(r, err)
}

func sugerir(fila []Item, correio map[int64]Correio, hoje string) []Item {
	var candidatos []Item
	for _, i := range fila {
		if !correio[i.ID].Oculto() {
			candidatos = append(candidatos, i)
		}
	}
	peso := func(i Item) int64 {
		c := correio[i.ID]
		peso := i.Ocorrido
		if i.Prazo != "" && i.Prazo <= hoje {
			peso += (12 * time.Hour).Milliseconds()
		}
		if c.Direto || c.Mencao || c.Manual == "importante" {
			peso += (8 * time.Hour).Milliseconds()
		}
		return peso + (time.Duration(i.Prioridade) * time.Hour).Milliseconds()
	}
	slices.SortStableFunc(candidatos, func(a, b Item) int {
		return cmp.Compare(peso(b), peso(a))
	})
	return candidatos[:min(len(candidatos), 20)]
}

func (d *Dados) SalvarConfiguracaoCorreio(ctx context.Context, usuario, nome string) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := salvarConfig(ctx, tx, "imap/usuario", usuario); err != nil {
		return err
	}
	if err := salvarConfig(ctx, tx, "imap/nome", nome); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Dados) TrechosDeBusca(ctx context.Context) (map[int64]string, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT item,texto FROM correio_triagem WHERE texto<>''
	    UNION ALL SELECT n.item,n.texto FROM notas_atividade n
	    JOIN (SELECT max(id) id FROM notas_atividade GROUP BY item) recentes ON recentes.id=n.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	trechos := map[int64]string{}
	for rows.Next() {
		var id int64
		var trecho string
		if err := rows.Scan(&id, &trecho); err != nil {
			return nil, err
		}
		trechos[id] += " " + trecho
	}
	return trechos, rows.Err()
}
