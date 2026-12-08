package paineltrabalho

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type CorrecaoPlano struct {
	Item      int64  `json:"item"`
	Delegacao int64  `json:"delegacao"`
	Acao      string `json:"acao"`
	Texto     string `json:"texto"`
	Criada    int64  `json:"criada"`
}

type PreferenciaPlano struct {
	ID    int64  `json:"id"`
	Texto string `json:"texto"`
}

type EstadoPlano struct {
	Correcoes    []CorrecaoPlano
	Preferencias []PreferenciaPlano
}

type MensagemPlano struct {
	ID       int64
	Titulo   string
	Texto    string
	Ocorrido int64
}

func (d *Dados) MensagensPlano(ctx context.Context, desde int64) ([]MensagemPlano, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT i.id,i.titulo,c.texto,i.ocorrido
		FROM itens i JOIN correio_triagem c ON c.item=i.id
		WHERE i.fonte='conecta' AND i.ocorrido>? AND i.removido=0
		ORDER BY i.ocorrido DESC,i.id DESC LIMIT 200`, desde)
	if err != nil {
		return nil, err
	}
	return lerLinhas(rows, func(r *sql.Rows) (MensagemPlano, error) {
		var m MensagemPlano
		err := r.Scan(&m.ID, &m.Titulo, &m.Texto, &m.Ocorrido)
		return m, err
	})
}

func (d *Dados) TrechosPlano(ctx context.Context, ids []int64) (map[int64]string, error) {
	chaves, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := d.db.QueryContext(ctx, `SELECT i.id,coalesce(c.texto,''),
		coalesce((SELECT n.texto FROM notas_atividade n WHERE n.item=i.id ORDER BY n.id DESC LIMIT 1),'')
		FROM itens i LEFT JOIN correio_triagem c ON c.item=i.id
		WHERE i.id IN (SELECT value FROM json_each(?))`, string(chaves))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	trechos := make(map[int64]string, len(ids))
	for rows.Next() {
		var id int64
		var previa, nota string
		if err := rows.Scan(&id, &previa, &nota); err != nil {
			return nil, err
		}
		trechos[id] = strings.TrimSpace(previa + " " + nota)
	}
	return trechos, rows.Err()
}

const limitePreferenciasPlano = 20

func (d *Dados) EstadoPlano(ctx context.Context, dia string) (EstadoPlano, error) {
	var estado EstadoPlano
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return estado, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT item,delegacao,acao,texto,criada
		FROM plano_correcoes WHERE dia=? ORDER BY item,delegacao`, dia)
	if err != nil {
		return estado, err
	}
	estado.Correcoes, err = lerLinhas(rows, func(r *sql.Rows) (CorrecaoPlano, error) {
		var c CorrecaoPlano
		err := r.Scan(&c.Item, &c.Delegacao, &c.Acao, &c.Texto, &c.Criada)
		return c, err
	})
	if err != nil {
		return estado, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT id,texto FROM plano_preferencias WHERE revogada=0 ORDER BY id")
	if err != nil {
		return estado, err
	}
	estado.Preferencias, err = lerLinhas(rows, func(r *sql.Rows) (PreferenciaPlano, error) {
		var p PreferenciaPlano
		err := r.Scan(&p.ID, &p.Texto)
		return p, err
	})
	if err != nil {
		return estado, err
	}
	return estado, tx.Commit()
}

func (d *Dados) CorrigirPlano(ctx context.Context, c CorrecaoPlano, lembrar bool, agora time.Time) error {
	c.Texto = strings.TrimSpace(c.Texto)
	acaoValida := c.Acao == "priorizar" || c.Acao == "adiar" || (c.Acao == "cobrada" && c.Delegacao > 0 && !lembrar)
	if c.Item <= 0 || c.Delegacao < 0 || !acaoValida ||
		utf8.RuneCountInString(c.Texto) > 400 || (lembrar && c.Texto == "") {
		return Regra("Escolha uma correção. Para lembrar a preferência, explique o critério em até 400 caracteres.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `INSERT INTO plano_correcoes(item,delegacao,dia,acao,texto,criada)
		SELECT i.id,?,?,?,?,? FROM itens i
		WHERE i.id=? AND i.concluido=0 AND i.removido=0 AND `+projetoAtivo+`
		AND (i.presente=1 OR i.tarefa=1 OR i.foco<>'' OR ?<>0)
		AND coalesce((SELECT d.id FROM delegacoes d WHERE d.item=i.id AND d.retornou=0),0)=?
		ON CONFLICT(item,delegacao,dia) DO UPDATE SET acao=excluded.acao,texto=excluded.texto,
		criada=CASE WHEN plano_correcoes.acao='cobrada' AND excluded.acao='cobrada'
			THEN plano_correcoes.criada ELSE excluded.criada END`,
		c.Delegacao, agora.In(local).Format(time.DateOnly), c.Acao, c.Texto, agora.UnixMilli(), c.Item, c.Delegacao, c.Delegacao)
	if err := alterou(r, err); errors.Is(err, sql.ErrNoRows) {
		return Regra("A atividade mudou. Abra o plano atualizado e tente de novo.")
	} else if err != nil {
		return err
	}
	if lembrar {
		if err := adicionarPreferenciaPlano(ctx, tx, c.Texto, agora); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func adicionarPreferenciaPlano(ctx context.Context, tx *sql.Tx, texto string, agora time.Time) error {
	var usadas, repetidas int
	err := tx.QueryRowContext(ctx, "SELECT count(*),count(*) FILTER (WHERE texto=?) FROM plano_preferencias WHERE revogada=0", texto).Scan(&usadas, &repetidas)
	if err != nil || repetidas > 0 {
		return err
	}
	if usadas >= limitePreferenciasPlano {
		return Regra("O plano tem 20 preferências ativas. Edite ou esqueça uma preferência para continuar.")
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO plano_preferencias(texto,criada) VALUES(?,?)", texto, agora.UnixMilli())
	return err
}

func (d *Dados) AlterarPreferenciaPlano(ctx context.Context, id int64, texto string, esquecer bool, agora time.Time) error {
	texto = strings.TrimSpace(texto)
	if id <= 0 || (!esquecer && (texto == "" || utf8.RuneCountInString(texto) > 400)) {
		return Regra("Escreva uma preferência de até 400 caracteres.")
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, "UPDATE plano_preferencias SET revogada=? WHERE id=? AND revogada=0", agora.UnixMilli(), id)
	if err := alterou(r, err); err != nil {
		return err
	}
	if !esquecer {
		if err := adicionarPreferenciaPlano(ctx, tx, texto, agora); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *Dados) LerDecisaoPlano(ctx context.Context, assinatura string) (json.RawMessage, error) {
	var dados []byte
	err := d.db.QueryRowContext(ctx, "SELECT decisao FROM plano_decisoes WHERE assinatura=?", assinatura).Scan(&dados)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return dados, err
}

func (d *Dados) GravarDecisaoPlano(ctx context.Context, assinatura string, decisao, contexto []byte, agora time.Time) error {
	_, err := d.db.ExecContext(ctx, `INSERT INTO plano_decisoes(assinatura,decisao,contexto,criada) VALUES(?,?,?,?)
		ON CONFLICT(assinatura) DO NOTHING`, assinatura, decisao, contexto, agora.UnixMilli())
	return err
}
