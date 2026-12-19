// Package paineltrabalho mantém a visão local, o foco e o histórico de delegações.
package paineltrabalho

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	_ "modernc.org/sqlite"

	"tars/internal/sqliteuri"
)

//go:embed schema.sql
var esquema string

//go:embed migrar_v2.sql
var migracaoV2 string

const LimiteFoco = 3
const Fuso = "America/Sao_Paulo"

var local = func() *time.Location {
	loc, err := time.LoadLocation(Fuso)
	if err != nil {
		panic(err)
	}
	return loc
}()

func Hoje() string { return time.Now().In(local).Format(time.DateOnly) }

type Projeto struct {
	ID        string `json:"id"`
	Nome      string `json:"nome"`
	Cor       string `json:"cor"`
	Descricao string `json:"descricao"`
	Arquivado bool   `json:"arquivado"`
}

type Item struct {
	Email      *Correio `json:"-"`
	ID         int64    `json:"id"`
	Fonte      string   `json:"fonte"`
	Referencia string   `json:"referencia"`
	Titulo     string   `json:"titulo"`
	Detalhe    string   `json:"detalhe"`
	Link       string   `json:"link"`
	Ocorrido   int64    `json:"ocorrido"`
	Visto      int64    `json:"visto"`
	Foco       string   `json:"foco"`
	Marcado    int64    `json:"-"`
	Pedido     string   `json:"pedido"`
	Tarefa     bool     `json:"tarefa"`
	Prioridade int      `json:"prioridade"`
	Secao      int64    `json:"secao"`
	Concluido  int64    `json:"concluido"`
	Removido   bool     `json:"removido"`
	Projeto    string   `json:"projeto"`
	Prazo      string   `json:"prazo"`
}

type Mudanca struct {
	Em       int64  `json:"em"`
	Anterior string `json:"anterior"`
	Novo     string `json:"novo"`
	Motivo   string `json:"motivo"`
}

type Delegacao struct {
	ID           int64     `json:"id"`
	Item         Item      `json:"item"`
	Pessoa       string    `json:"pessoa"`
	Motivo       string    `json:"motivo"`
	Criado       int64     `json:"criado"`
	Previsto     string    `json:"previsto"`
	Retornou     int64     `json:"retornou"`
	Resultado    string    `json:"resultado"`
	Mudancas     []Mudanca `json:"mudancas"`
	Destinatario string    `json:"destinatario,omitempty"`
	Aceita       int64     `json:"aceita,omitempty"`
}

type Atividade struct {
	Dia      string `json:"dia"`
	Entradas int    `json:"entradas"`
	Feitas   int    `json:"feitas"`
}

type Painel struct {
	Correio    map[int64]Correio     `json:"correio"`
	Sugestoes  []Item                `json:"sugestoes"`
	Concluidas []Item                `json:"concluidas"`
	Hoje       string                `json:"hoje"`
	Limite     int                   `json:"limite"`
	Agora      []Item                `json:"agora"`
	Foco       []Item                `json:"foco"`
	Fila       []Item                `json:"fila"`
	Tarefas    []Item                `json:"tarefas"`
	Secoes     []Secao               `json:"secoes"`
	Subtarefas map[int64][]Subtarefa `json:"subtarefas"`
	Projetos   []Projeto             `json:"projetos"`
	Delegacoes []Delegacao           `json:"delegacoes"`
	Atividade  []Atividade           `json:"atividade"`
	Fontes     map[string]string     `json:"fontes"`
}

type Dados struct{ db *sql.DB }

func Abrir(caminho string) (*Dados, error) {
	uri, err := sqliteuri.Arquivo(caminho)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", uri+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrar(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Dados{db: db}, nil
}

func migrar(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var versao int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&versao); err != nil {
		return err
	}
	switch versao {
	case 0:
		if _, err := tx.Exec(esquema); err != nil {
			return err
		}
	case 1:
		antes, depois, _ := strings.Cut(migracaoV2, "-- recriar tabelas")
		for _, sql := range []string{antes, esquema, depois} {
			if _, err := tx.Exec(sql); err != nil {
				return fmt.Errorf("migrar tarefas: %w", err)
			}
		}
	case 2, 3, 4, 5:
		if _, err := tx.Exec(esquema); err != nil {
			return err
		}
	case 6:
		return tx.Commit()
	default:
		return fmt.Errorf("versão do banco incompatível: %d", versao)
	}
	if _, err := tx.Exec("PRAGMA user_version=6"); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Dados) Close() error { return d.db.Close() }

const colunasItem = `i.id,i.fonte,i.referencia,
    CASE WHEN i.tarefa=1 THEN i.titulo_tarefa ELSE i.titulo END,
    CASE WHEN i.tarefa=1 THEN i.descricao_tarefa ELSE i.detalhe END,
    i.link,i.ocorrido,i.visto,i.foco,i.marcado,i.pedido,i.tarefa,i.projeto,
    CASE WHEN i.tarefa=1 THEN i.prazo_tarefa ELSE i.prazo END,
    i.prioridade,coalesce(i.secao,0),i.concluido,i.removido`

const projetoAtivo = `NOT EXISTS(SELECT 1 FROM projetos p WHERE p.id=i.projeto AND p.arquivado=1)`

func camposItem(i *Item) []any {
	return []any{&i.ID, &i.Fonte, &i.Referencia, &i.Titulo, &i.Detalhe, &i.Link, &i.Ocorrido, &i.Visto, &i.Foco, &i.Marcado, &i.Pedido, &i.Tarefa, &i.Projeto, &i.Prazo, &i.Prioridade, &i.Secao, &i.Concluido, &i.Removido}
}

func lerItem(r *sql.Rows) (Item, error) {
	var i Item
	err := r.Scan(camposItem(&i)...)
	return i, err
}

func (d *Dados) Item(ctx context.Context, id int64) (Item, error) {
	var i Item
	err := d.db.QueryRowContext(ctx, "SELECT "+colunasItem+" FROM itens i WHERE id=?", id).Scan(camposItem(&i)...)
	return i, err
}

func (d *Dados) Painel(ctx context.Context, agora time.Time) (Painel, error) {
	p := Painel{Correio: map[int64]Correio{}, Hoje: agora.In(local).Format(time.DateOnly), Limite: LimiteFoco,
		Agora: []Item{}, Foco: []Item{}, Fila: []Item{}, Projetos: []Projeto{}, Delegacoes: []Delegacao{}, Atividade: []Atividade{}, Fontes: map[string]string{}}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT "+colunasItem+` FROM itens i WHERE i.concluido=0
		AND (i.presente=1 OR i.tarefa=1 OR i.foco<>'') AND i.removido=0 AND `+projetoAtivo+`
        AND NOT EXISTS (SELECT 1 FROM delegacoes d WHERE d.item=i.id AND d.retornou=0)`)
	if err != nil {
		return p, err
	}
	itens, err := lerLinhas(rows, lerItem)
	if err != nil {
		return p, err
	}
	if err := carregarCorreio(ctx, tx, &p); err != nil {
		return p, err
	}
	ordenar(itens, p.Hoje)
	for _, i := range itens {
		switch i.Foco {
		case "agora":
			p.Agora = append(p.Agora, i)
		case "normal":
			p.Foco = append(p.Foco, i)
		default:
			p.Fila = append(p.Fila, i)
		}
	}
	p.Sugestoes = sugerir(p.Fila, p.Correio, p.Hoje)
	rows, err = tx.QueryContext(ctx, "SELECT "+colunasItem+" FROM itens i WHERE i.concluido>0 AND i.removido=0 ORDER BY concluido DESC,id DESC LIMIT 200")
	if err != nil {
		return p, err
	}
	p.Concluidas, err = lerLinhas(rows, lerItem)
	if err != nil {
		return p, err
	}
	if err := carregarTarefas(ctx, tx, &p); err != nil {
		return p, err
	}
	p.Delegacoes, err = listarDelegacoes(ctx, tx, "")
	if err != nil {
		return p, err
	}
	dia := agora.In(local)
	inicio := time.Date(dia.Year(), dia.Month(), dia.Day(), 0, 0, 0, 0, local).AddDate(0, 0, -6)
	for range 7 {
		fim := inicio.AddDate(0, 0, 1)
		a := Atividade{Dia: inicio.Format(time.DateOnly)}
		err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE ocorrido>=? AND ocorrido<?),
			count(*) FILTER (WHERE concluido>=? AND concluido<?) FROM itens WHERE removido=0`, inicio.UnixMilli(), fim.UnixMilli(), inicio.UnixMilli(), fim.UnixMilli()).Scan(&a.Entradas, &a.Feitas)
		if err != nil {
			return p, err
		}
		p.Atividade = append(p.Atividade, a)
		inicio = fim
	}
	rows, err = tx.QueryContext(ctx, "SELECT chave,valor FROM config WHERE chave LIKE 'sync/%'")
	if err != nil {
		return p, err
	}
	for rows.Next() {
		var chave, valor string
		if err := rows.Scan(&chave, &valor); err != nil {
			rows.Close()
			return p, err
		}
		p.Fontes[strings.TrimPrefix(chave, "sync/")] = valor
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return p, err
	}
	rows.Close()
	return p, tx.Commit()
}

func lerLinhas[T any](rows *sql.Rows, ler func(*sql.Rows) (T, error)) ([]T, error) {
	defer rows.Close()
	dados := []T{}
	for rows.Next() {
		item, err := ler(rows)
		if err != nil {
			return nil, err
		}
		dados = append(dados, item)
	}
	return dados, rows.Err()
}

// A data da fonte manda. Prazos só desempatarão timestamps iguais ou ausentes.
func ordenar(itens []Item, hoje string) {
	slices.SortFunc(itens, func(a, b Item) int {
		switch {
		case a.Foco == "agora" && b.Foco == "agora" && a.Marcado != b.Marcado:
			if a.Marcado > b.Marcado {
				return -1
			}
			return 1
		case a.Ocorrido != b.Ocorrido:
			if a.Ocorrido > b.Ocorrido {
				return -1
			}
			return 1
		}
		aVence := a.Prazo != "" && a.Prazo <= hoje
		bVence := b.Prazo != "" && b.Prazo <= hoje
		if aVence != bVence {
			if aVence {
				return -1
			}
			return 1
		}
		if a.ID > b.ID {
			return -1
		}
		if a.ID < b.ID {
			return 1
		}
		return 0
	})
}

type Regra string

func (e Regra) Error() string { return string(e) }

func (d *Dados) Marcar(ctx context.Context, id int64, foco, pedido string) error {
	if foco != "normal" && foco != "agora" && foco != "" {
		return Regra("Escolha um tipo de prioridade válido.")
	}
	pedido = strings.TrimSpace(pedido)
	if len([]rune(pedido)) > 300 {
		return Regra("Limite o motivo a 300 caracteres.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var atual string
	err = tx.QueryRowContext(ctx, `SELECT foco FROM itens i WHERE id=? AND concluido=0 AND removido=0
        AND (presente=1 OR tarefa=1 OR foco<>'') AND `+projetoAtivo+`
        AND NOT EXISTS(SELECT 1 FROM delegacoes WHERE item=i.id AND retornou=0)`, id).Scan(&atual)
	if err != nil {
		return err
	}
	if foco == "normal" && atual != "normal" {
		var n int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM itens WHERE foco='normal'").Scan(&n); err != nil {
			return err
		}
		if n >= LimiteFoco {
			return Regra("As três vagas estão ocupadas. Libere uma vaga ou use Fazer agora.")
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE itens SET foco=?,marcado=?,pedido=? WHERE id=?", foco, time.Now().UnixMilli(), pedido, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Dados) Delegar(ctx context.Context, id int64, pessoa, motivo, previsto string) error {
	return d.DelegarPara(ctx, id, pessoa, motivo, previsto, Destinatario{})
}

func (d *Dados) DelegarPara(ctx context.Context, id int64, pessoa, motivo, previsto string, destino Destinatario) error {
	pessoa, motivo = strings.TrimSpace(pessoa), strings.TrimSpace(motivo)
	if pessoa == "" || motivo == "" || len([]rune(pessoa)) > 120 || len([]rune(motivo)) > 2000 || !dataValida(previsto) {
		return Regra("Informe a pessoa, o motivo e a data combinada de retorno.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `UPDATE itens AS i SET foco='',pedido='' WHERE id=? AND concluido=0 AND removido=0 AND `+projetoAtivo+`
        AND NOT EXISTS(SELECT 1 FROM delegacoes WHERE item=i.id AND retornou=0)`, id)
	if err = alterou(r, err); err != nil {
		return err
	}
	var delegacao int64
	if err = tx.QueryRowContext(ctx, "INSERT INTO delegacoes(item,pessoa,motivo,criado,previsto) VALUES(?,?,?,?,?) RETURNING id", id, pessoa, motivo, time.Now().UnixMilli(), previsto).Scan(&delegacao); err != nil {
		return err
	}
	if destino.ID != "" {
		if _, err := tx.ExecContext(ctx, "INSERT INTO delegacoes_equipe(delegacao,destino,usuario) VALUES(?,?,?)", delegacao, destino.ID, destino.Usuario); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *Dados) Reagendar(ctx context.Context, id int64, previsto, motivo string) error {
	motivo = strings.TrimSpace(motivo)
	if !dataValida(previsto) || motivo == "" || len([]rune(motivo)) > 2000 {
		return Regra("Informe a nova data e o motivo da alteração.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var anterior string
	if err = tx.QueryRowContext(ctx, "SELECT previsto FROM delegacoes WHERE id=? AND retornou=0", id).Scan(&anterior); err != nil {
		return err
	}
	if anterior == previsto {
		return Regra("Escolha uma data diferente da atual.")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE delegacoes SET previsto=? WHERE id=?", previsto, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO mudancas_delegacao(delegacao,ocorrido,anterior,novo,motivo) VALUES(?,?,?,?,?)", id, time.Now().UnixMilli(), anterior, previsto, motivo); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Dados) Retorno(ctx context.Context, id int64, resultado string) error {
	resultado = strings.TrimSpace(resultado)
	if resultado == "" || len([]rune(resultado)) > 2000 {
		return Regra("Registre o que voltou ou o que precisa de nova ação.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := devolver(ctx, tx, id, resultado, time.Now().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

func devolver(ctx context.Context, tx *sql.Tx, id int64, resultado string, agora int64) error {
	r, err := tx.ExecContext(ctx, "UPDATE delegacoes SET retornou=?,resultado=? WHERE id=? AND retornou=0", agora, resultado, id)
	if err = alterou(r, err); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE itens SET ocorrido=max(ocorrido,?),presente=1 WHERE id=(SELECT item FROM delegacoes WHERE id=?) AND concluido=0`, agora, id)
	return err
}

func (d *Dados) Concluir(ctx context.Context, id int64) error {
	return concluir(ctx, d.db, id)
}

func concluir(ctx context.Context, db executor, id int64) error {
	r, err := db.ExecContext(ctx, `UPDATE itens AS i SET concluido=?,foco='',pedido=''
        WHERE id=? AND concluido=0 AND removido=0 AND `+projetoAtivo+`
        AND NOT EXISTS(SELECT 1 FROM delegacoes WHERE item=i.id AND retornou=0)`, time.Now().UnixMilli(), id)
	return alterou(r, err)
}

func alterou(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func dataValida(data string) bool {
	_, err := time.Parse(time.DateOnly, data)
	return err == nil
}

func (d *Dados) Config(ctx context.Context, chave string) (string, error) {
	var valor string
	err := d.db.QueryRowContext(ctx, "SELECT valor FROM config WHERE chave=?", chave).Scan(&valor)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return valor, err
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func salvarConfig(ctx context.Context, db executor, chave, valor string) error {
	_, err := db.ExecContext(ctx, "INSERT INTO config(chave,valor) VALUES(?,?) ON CONFLICT(chave) DO UPDATE SET valor=excluded.valor", chave, valor)
	return err
}
func (d *Dados) SalvarConfig(ctx context.Context, chave, valor string) error {
	return salvarConfig(ctx, d.db, chave, valor)
}

func lerData(s string) int64 {
	for _, formato := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700", "2006-01-02 15:04:05", time.DateOnly} {
		if t, err := time.ParseInLocation(formato, s, local); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func estadoSync(ctx context.Context, tx *sql.Tx, fonte string, agora time.Time) error {
	return salvarConfig(ctx, tx, "sync/"+fonte, agora.UTC().Format(time.RFC3339))
}

func (d *Dados) SalvarAgenda(ctx context.Context, link, login string) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = salvarConfig(ctx, tx, "agenda/url", link); err != nil {
		return err
	}
	if err = salvarConfig(ctx, tx, "agenda/login", login); err != nil {
		return err
	}
	return tx.Commit()
}
