package paineltrabalho

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

type EntradaOrganizacao struct {
	Origem       string `json:"origem"`
	Item         int64  `json:"item,omitempty"`
	Titulo       string `json:"titulo"`
	Fonte        string `json:"fonte"`
	Inicio       string `json:"inicio,omitempty"`
	Fim          string `json:"fim,omitempty"`
	ProjetoAtual string `json:"projetoAtual,omitempty"`
	SecaoAtual   int64  `json:"secaoAtual,omitempty"`
}

type VinculoOrganizacao struct {
	EntradaOrganizacao
	Projeto    string `json:"projeto"`
	Secao      int64  `json:"secao,omitempty"`
	Tarefa     int64  `json:"tarefa,omitempty"`
	NomeTarefa string `json:"nomeTarefa,omitempty"`
	Motivo     string `json:"motivo"`
	Movido     bool   `json:"movido"`
}

type RegistroOrganizacao struct {
	Origem  string `json:"origem"`
	Em      int64  `json:"em"`
	Titulo  string `json:"titulo"`
	Projeto string `json:"projeto"`
	Tarefa  string `json:"tarefa"`
	Motivo  string `json:"motivo"`
	Acao    string `json:"acao"`
}

type EstadoOrganizacao struct {
	Assinatura string
	Bloqueado  bool
}

func OrigemItem(id int64) string { return "item-" + strconv.FormatInt(id, 10) }

func (d *Dados) EstadosOrganizacao(ctx context.Context) (map[string]EstadoOrganizacao, error) {
	rows, err := d.db.QueryContext(ctx, "SELECT origem,assinatura,bloqueado FROM organizacao_vinculos")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]EstadoOrganizacao{}
	for rows.Next() {
		var k string
		var e EstadoOrganizacao
		if err := rows.Scan(&k, &e.Assinatura, &e.Bloqueado); err != nil {
			return nil, err
		}
		out[k] = e
	}
	return out, rows.Err()
}

// A ausência em uma leitura completa do calendário retira o evento da vista ativa.
func (d *Dados) ReconciliarEventos(ctx context.Context, eventos []EntradaOrganizacao) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE organizacao_vinculos SET presente=0 WHERE fonte='agenda'"); err != nil {
		return err
	}
	for _, e := range eventos {
		if _, err = tx.ExecContext(ctx, `INSERT INTO organizacao_vinculos(origem,titulo,fonte,inicio,fim)
			VALUES(?,?,'agenda',?,?) ON CONFLICT(origem) DO UPDATE SET presente=1,titulo=excluded.titulo,inicio=excluded.inicio,fim=excluded.fim`,
			e.Origem, e.Titulo, e.Inicio, e.Fim); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const camposVinculo = `v.origem,coalesce(v.item,0),coalesce(nullif(CASE WHEN i.tarefa=1 THEN i.titulo_tarefa ELSE i.titulo END,''),v.titulo),
    v.fonte,v.inicio,v.fim,coalesce(v.projeto,nullif(t.projeto,''),''),coalesce(v.secao,0),coalesce(t.id,0),
    coalesce(t.titulo_tarefa,''),v.motivo,v.movido`
const tabelasVinculo = ` FROM organizacao_vinculos v LEFT JOIN itens i ON i.id=v.item
    LEFT JOIN itens t ON t.id=v.tarefa AND t.removido=0 AND (v.projeto IS NULL OR v.projeto=t.projeto) LEFT JOIN projetos p ON p.id=coalesce(v.projeto,t.projeto)`

func lerVinculo(r *sql.Rows) (VinculoOrganizacao, error) {
	var v VinculoOrganizacao
	err := r.Scan(&v.Origem, &v.Item, &v.Titulo, &v.Fonte, &v.Inicio, &v.Fim, &v.Projeto, &v.Secao, &v.Tarefa, &v.NomeTarefa, &v.Motivo, &v.Movido)
	return v, err
}

func (d *Dados) VinculosOrganizacao(ctx context.Context) ([]VinculoOrganizacao, error) {
	rows, err := d.db.QueryContext(ctx, "SELECT "+camposVinculo+tabelasVinculo+` WHERE v.bloqueado=0 AND v.presente=1 AND coalesce(i.removido,0)=0
	    AND (v.projeto IS NOT NULL OR t.id IS NOT NULL) AND coalesce(p.arquivado,0)=0 ORDER BY v.alterado DESC,v.origem`)
	if err != nil {
		return nil, err
	}
	return lerLinhas(rows, lerVinculo)
}

func (d *Dados) HistoricoOrganizacao(ctx context.Context) ([]RegistroOrganizacao, error) {
	rows, err := d.db.QueryContext(ctx, "SELECT origem,ocorrido,titulo,projeto,tarefa,motivo,acao FROM organizacao_historico ORDER BY id DESC LIMIT 60")
	if err != nil {
		return nil, err
	}
	return lerLinhas(rows, func(r *sql.Rows) (RegistroOrganizacao, error) {
		var h RegistroOrganizacao
		err := r.Scan(&h.Origem, &h.Em, &h.Titulo, &h.Projeto, &h.Tarefa, &h.Motivo, &h.Acao)
		return h, err
	})
}

type DecisaoOrganizacao struct {
	Projeto string `json:"projeto"`
	Tarefa  int64  `json:"tarefa"`
	Secao   int64  `json:"secao"`
	Motivo  string `json:"motivo"`
}

func (d *Dados) AplicarOrganizacao(ctx context.Context, e EntradaOrganizacao, assinatura string, p DecisaoOrganizacao) (bool, error) {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if e.Item != 0 {
		if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO organizacao_vinculos(origem,item,titulo,fonte)
			SELECT ?,id,?,? FROM itens WHERE id=? AND removido=0`, e.Origem, e.Titulo, e.Fonte, e.Item); err != nil {
			return false, err
		}
	}
	var anterior DecisaoOrganizacao
	var movido, bloqueado bool
	var titulo, inicio, fim string
	err = tx.QueryRowContext(ctx, `SELECT coalesce(projeto,''),coalesce(secao,0),coalesce(tarefa,0),motivo,movido,bloqueado,titulo,inicio,fim
		FROM organizacao_vinculos WHERE origem=? AND presente=1`, e.Origem).
		Scan(&anterior.Projeto, &anterior.Secao, &anterior.Tarefa, &anterior.Motivo, &movido, &bloqueado, &titulo, &inicio, &fim)
	if errors.Is(err, sql.ErrNoRows) || bloqueado {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if e.Item == 0 && (titulo != e.Titulo || inicio != e.Inicio || fim != e.Fim) {
		return false, nil
	}
	if e.Item != 0 {
		var projeto, atual string
		var secao int64
		err = tx.QueryRowContext(ctx, `SELECT projeto,coalesce(secao,0),substr(CASE WHEN tarefa=1 THEN titulo_tarefa ELSE titulo END,1,250)
            FROM itens WHERE id=? AND removido=0`, e.Item).Scan(&projeto, &secao, &atual)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if projeto != e.ProjetoAtual || secao != e.SecaoAtual || atual != e.Titulo {
			return false, nil
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE organizacao_vinculos SET assinatura=? WHERE origem=?", assinatura, e.Origem); err != nil {
		return false, err
	}
	if p.Projeto == "" && p.Tarefa == 0 {
		return false, tx.Commit()
	}
	if e.ProjetoAtual != "" && !movido {
		if p.Tarefa == 0 || (p.Projeto != "" && p.Projeto != e.ProjetoAtual) {
			return false, tx.Commit()
		}
		p.Projeto, p.Secao = e.ProjetoAtual, 0
	}
	projetoNome, tarefaNome, valido, err := validarDestino(ctx, tx, e, &p)
	if err != nil {
		return false, err
	}
	if !valido {
		return false, tx.Commit()
	}
	podeMover := e.Item != 0 && p.Projeto != "" && (e.ProjetoAtual == "" || (movido && e.ProjetoAtual == anterior.Projeto))
	if !podeMover {
		p.Secao = 0
	}
	if p.Projeto == anterior.Projeto && p.Secao == anterior.Secao && p.Tarefa == anterior.Tarefa {
		return false, tx.Commit()
	}
	if podeMover {
		if _, err = tx.ExecContext(ctx, "UPDATE itens SET projeto=?,secao=nullif(?,0) WHERE id=?", p.Projeto, p.Secao, e.Item); err != nil {
			return false, err
		}
	}
	agora := time.Now().UnixMilli()
	if _, err = tx.ExecContext(ctx, `UPDATE organizacao_vinculos SET projeto=nullif(?,''),secao=nullif(?,0),tarefa=nullif(?,0),
		motivo=?,movido=?,alterado=? WHERE origem=?`, p.Projeto, p.Secao, p.Tarefa, p.Motivo, podeMover, agora, e.Origem); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO organizacao_historico(origem,ocorrido,titulo,projeto,tarefa,motivo,acao)
		VALUES(?,?,?,?,?,?,'vincular')`, e.Origem, agora, e.Titulo, projetoNome, tarefaNome, p.Motivo); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func validarDestino(ctx context.Context, tx *sql.Tx, e EntradaOrganizacao, p *DecisaoOrganizacao) (string, string, bool, error) {
	var projetoNome, tarefaNome string
	if p.Tarefa != 0 {
		var projeto string
		err := tx.QueryRowContext(ctx, "SELECT titulo_tarefa,projeto FROM itens WHERE id=? AND tarefa=1 AND removido=0 AND id<>?", p.Tarefa, e.Item).Scan(&tarefaNome, &projeto)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", false, nil
		}
		if err != nil {
			return "", "", false, err
		}
		if p.Projeto == "" {
			p.Projeto = projeto
		}
		if p.Projeto != projeto {
			return "", "", false, nil
		}
	}
	if p.Projeto != "" {
		err := tx.QueryRowContext(ctx, "SELECT nome FROM projetos WHERE id=? AND arquivado=0", p.Projeto).Scan(&projetoNome)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", false, nil
		}
		if err != nil {
			return "", "", false, err
		}
	}
	if p.Secao != 0 {
		var n int
		err := tx.QueryRowContext(ctx, "SELECT 1 FROM secoes WHERE id=? AND projeto=?", p.Secao, p.Projeto).Scan(&n)
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", false, nil
		}
		if err != nil {
			return "", "", false, err
		}
	}
	return projetoNome, tarefaNome, true, nil
}

func (d *Dados) DesfazerOrganizacao(ctx context.Context, origem string) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE itens SET projeto='',secao=NULL WHERE id=(
		SELECT item FROM organizacao_vinculos WHERE origem=? AND movido=1 AND bloqueado=0 AND projeto=itens.projeto)`, origem); err != nil {
		return err
	}
	if err := bloquearOrganizacao(ctx, tx, origem, "desfazer"); err != nil {
		return err
	}
	return tx.Commit()
}

func preservarMovimentoManual(ctx context.Context, tx *sql.Tx, id int64, projeto string, secao int64) error {
	// Uma mudança explícita continua protegida mesmo se vier antes do primeiro ciclo.
	origem := OrigemItem(id)
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO organizacao_vinculos(origem,item,titulo,fonte)
        SELECT ?,id,coalesce(nullif(titulo_tarefa,''),titulo),fonte FROM itens
        WHERE id=? AND (projeto<>? OR coalesce(secao,0)<>?)`, origem, id, projeto, secao); err != nil {
		return err
	}
	var alterouLocal bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM organizacao_vinculos v JOIN itens i ON i.id=v.item
		WHERE i.id=? AND v.bloqueado=0 AND (i.projeto<>? OR coalesce(i.secao,0)<>?))`, id, projeto, secao).Scan(&alterouLocal)
	if err != nil || !alterouLocal {
		return err
	}
	return bloquearOrganizacao(ctx, tx, origem, "manual")
}

func bloquearOrganizacao(ctx context.Context, tx *sql.Tx, origem, acao string) error {
	r, err := tx.ExecContext(ctx, `INSERT INTO organizacao_historico(origem,ocorrido,titulo,projeto,tarefa,motivo,acao)
		SELECT v.origem,?,v.titulo,coalesce(p.nome,''),coalesce(i.titulo_tarefa,''),v.motivo,?
		FROM organizacao_vinculos v LEFT JOIN projetos p ON p.id=v.projeto LEFT JOIN itens i ON i.id=v.tarefa
		WHERE v.origem=? AND v.bloqueado=0`, time.Now().UnixMilli(), acao, origem)
	if err := alterou(r, err); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE organizacao_vinculos SET bloqueado=1,movido=0,projeto=NULL,secao=NULL,tarefa=NULL WHERE origem=?`, origem)
	return err
}
