package paineltrabalho

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type FormularioTarefa struct {
	Titulo, Descricao, Projeto, Prazo, Pedido string
	Secao, Vincular                           int64
	Prioridade                                int
	Urgente                                   bool
}

type Secao struct {
	ID      int64  `json:"id"`
	Projeto string `json:"projeto"`
	Nome    string `json:"nome"`
}

type Subtarefa struct {
	ID        int64  `json:"id"`
	Item      int64  `json:"-"`
	Titulo    string `json:"titulo"`
	Concluida bool   `json:"concluida"`
}

func carregarTarefas(ctx context.Context, tx *sql.Tx, p *Painel) error {
	rows, err := tx.QueryContext(ctx, "SELECT id,nome,cor,descricao,arquivado FROM projetos ORDER BY nome COLLATE NOCASE")
	if err != nil {
		return err
	}
	p.Projetos, err = lerLinhas(rows, func(r *sql.Rows) (Projeto, error) {
		var p Projeto
		err := r.Scan(&p.ID, &p.Nome, &p.Cor, &p.Descricao, &p.Arquivado)
		return p, err
	})
	if err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, "SELECT id,projeto,nome FROM secoes ORDER BY id")
	if err != nil {
		return err
	}
	p.Secoes, err = lerLinhas(rows, func(r *sql.Rows) (Secao, error) {
		var s Secao
		err := r.Scan(&s.ID, &s.Projeto, &s.Nome)
		return s, err
	})
	if err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, "SELECT "+colunasItem+" FROM itens i WHERE tarefa=1 ORDER BY ocorrido DESC,id DESC")
	if err != nil {
		return err
	}
	p.Tarefas, err = lerLinhas(rows, lerItem)
	if err != nil {
		return err
	}
	rows, err = tx.QueryContext(ctx, "SELECT id,item,titulo,concluida FROM subtarefas ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	p.Subtarefas = make(map[int64][]Subtarefa)
	for rows.Next() {
		var s Subtarefa
		if err := rows.Scan(&s.ID, &s.Item, &s.Titulo, &s.Concluida); err != nil {
			return err
		}
		p.Subtarefas[s.Item] = append(p.Subtarefas[s.Item], s)
	}
	return rows.Err()
}

func (d *Dados) SalvarTarefa(ctx context.Context, id int64, f FormularioTarefa) (int64, error) {
	f.Titulo, f.Pedido = strings.TrimSpace(f.Titulo), strings.TrimSpace(f.Pedido)
	if f.Titulo == "" || utf8.RuneCountInString(f.Titulo) > 250 || utf8.RuneCountInString(f.Descricao) > 4000 ||
		utf8.RuneCountInString(f.Pedido) > 300 || f.Prioridade < 0 || f.Prioridade > 3 || (f.Prazo != "" && !dataValida(f.Prazo)) {
		return 0, Regra("Confira o título, o prazo, a prioridade e o tamanho dos campos.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if f.Projeto != "" {
		if err := conferirProjeto(ctx, tx, f.Projeto); err != nil {
			return 0, err
		}
	}
	if f.Secao != 0 {
		var n int
		err = tx.QueryRowContext(ctx, "SELECT 1 FROM secoes WHERE id=? AND projeto=?", f.Secao, f.Projeto).Scan(&n)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, Regra("Escolha uma seção do projeto selecionado.")
		}
		if err != nil {
			return 0, err
		}
	}
	agora := time.Now().UnixMilli()
	existente := id != 0 || f.Vincular != 0
	if id == 0 && f.Vincular == 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO itens(fonte,referencia,titulo,ocorrido,visto,tarefa)
            VALUES('tars',?,'',?,?,1) RETURNING id`, rand.Text(), agora, agora).Scan(&id)
		if err != nil {
			return 0, err
		}
	} else if id == 0 {
		id = f.Vincular
		r, err := tx.ExecContext(ctx, "UPDATE itens SET tarefa=1 WHERE id=? AND tarefa=0 AND concluido=0", id)
		if err := alterou(r, err); err != nil {
			return 0, err
		}
	}
	if existente {
		if err := preservarMovimentoManual(ctx, tx, id, f.Projeto, f.Secao); err != nil {
			return 0, err
		}
	}
	r, err := tx.ExecContext(ctx, `UPDATE itens AS i SET titulo_tarefa=?,descricao_tarefa=?,projeto=?,
	    secao=NULLIF(?,0),prazo_tarefa=?,prioridade=?,ocorrido=?
	    WHERE id=? AND tarefa=1 AND removido=0 AND `+projetoAtivo,
		f.Titulo, f.Descricao, f.Projeto, f.Secao, f.Prazo, f.Prioridade, agora, id)
	if err := alterou(r, err); err != nil {
		return 0, err
	}
	if f.Urgente {
		r, err = tx.ExecContext(ctx, `UPDATE itens AS i SET foco='agora',marcado=?,pedido=? WHERE id=? AND concluido=0
		    AND NOT EXISTS(SELECT 1 FROM delegacoes WHERE item=i.id AND retornou=0)`, agora, f.Pedido, id)
		if err := alterou(r, err); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (d *Dados) ReabrirTarefa(ctx context.Context, id int64) error {
	r, err := d.db.ExecContext(ctx, `UPDATE itens AS i SET concluido=0,ocorrido=? WHERE id=? AND tarefa=1
        AND concluido>0 AND removido=0 AND `+projetoAtivo, time.Now().UnixMilli(), id)
	return alterou(r, err)
}

func (d *Dados) RemoverTarefa(ctx context.Context, id int64, remover bool) error {
	// A linha continua referenciada no histórico. Uma delegação ativa precisa retornar primeiro.
	r, err := d.db.ExecContext(ctx, `UPDATE itens AS i SET removido=?,foco='',pedido=''
        WHERE id=? AND tarefa=1 AND removido<>?
        AND NOT EXISTS(SELECT 1 FROM delegacoes WHERE item=i.id AND retornou=0)`, remover, id, remover)
	return alterou(r, err)
}

var corHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (d *Dados) SalvarProjeto(ctx context.Context, id string, p Projeto) (string, error) {
	p.Nome = strings.TrimSpace(p.Nome)
	if p.Cor == "" {
		p.Cor = "#6759cc"
	}
	if p.Nome == "" || utf8.RuneCountInString(p.Nome) > 120 || utf8.RuneCountInString(p.Descricao) > 2000 || !corHex.MatchString(p.Cor) {
		return "", Regra("Confira o nome, a descrição e a cor do projeto.")
	}
	if id == "" {
		id = rand.Text()
		_, err := d.db.ExecContext(ctx, "INSERT INTO projetos(id,nome,cor,descricao) VALUES(?,?,?,?)", id, p.Nome, p.Cor, p.Descricao)
		return id, err
	}
	r, err := d.db.ExecContext(ctx, "UPDATE projetos SET nome=?,cor=?,descricao=? WHERE id=? AND arquivado=0", p.Nome, p.Cor, p.Descricao, id)
	return id, alterou(r, err)
}

func (d *Dados) ArquivarProjeto(ctx context.Context, id string, arquivar bool) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, "UPDATE projetos SET arquivado=? WHERE id=? AND arquivado<>?", arquivar, id, arquivar)
	if err := alterou(r, err); err != nil {
		return err
	}
	if arquivar {
		if _, err := tx.ExecContext(ctx, "UPDATE itens SET foco='',pedido='' WHERE projeto=? AND foco<>''", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func conferirProjeto(ctx context.Context, tx *sql.Tx, id string) error {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT 1 FROM projetos WHERE id=? AND arquivado=0", id).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return Regra("Escolha um projeto ativo.")
	}
	return err
}

func (d *Dados) SalvarSecao(ctx context.Context, projeto string, id int64, nome string) error {
	nome = strings.TrimSpace(nome)
	if nome == "" || utf8.RuneCountInString(nome) > 120 {
		return Regra("Informe um nome de seção de até 120 caracteres.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := conferirProjeto(ctx, tx, projeto); err != nil {
		return err
	}
	if id == 0 {
		_, err = tx.ExecContext(ctx, "INSERT INTO secoes(projeto,nome) VALUES(?,?)", projeto, nome)
	} else {
		r, e := tx.ExecContext(ctx, "UPDATE secoes SET nome=? WHERE id=? AND projeto=?", nome, id, projeto)
		err = alterou(r, e)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Dados) RemoverSecao(ctx context.Context, projeto string, id int64) error {
	r, err := d.db.ExecContext(ctx, `DELETE FROM secoes WHERE id=? AND projeto=?
	   AND EXISTS(SELECT 1 FROM projetos p WHERE p.id=secoes.projeto AND p.arquivado=0)`, id, projeto)
	return alterou(r, err)
}

func (d *Dados) SalvarSubtarefa(ctx context.Context, item int64, s Subtarefa, remover bool) error {
	s.Titulo = strings.TrimSpace(s.Titulo)
	if !remover && (s.Titulo == "" || utf8.RuneCountInString(s.Titulo) > 250) {
		return Regra("Informe um título de subtarefa de até 250 caracteres.")
	}
	const paiAtivo = `SELECT 1 FROM itens i WHERE id=? AND tarefa=1 AND removido=0 AND concluido=0 AND ` + projetoAtivo
	var r sql.Result
	var err error
	switch {
	case remover:
		r, err = d.db.ExecContext(ctx, "DELETE FROM subtarefas WHERE item=? AND id=? AND EXISTS("+paiAtivo+")", item, s.ID, item)
	case s.ID == 0:
		r, err = d.db.ExecContext(ctx, "INSERT INTO subtarefas(item,titulo,concluida) SELECT ?,?,? WHERE EXISTS("+paiAtivo+")", item, s.Titulo, s.Concluida, item)
	default:
		r, err = d.db.ExecContext(ctx, "UPDATE subtarefas SET titulo=?,concluida=? WHERE item=? AND id=? AND EXISTS("+paiAtivo+")", s.Titulo, s.Concluida, item, s.ID, item)
	}
	return alterou(r, err)
}
