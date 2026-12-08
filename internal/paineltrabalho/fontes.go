package paineltrabalho

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tars/internal/captura"
)

func (d *Dados) Capturar(ctx context.Context, corpo captura.Corpo, agora time.Time) ([]captura.Resultado, error) {
	data := lerData(corpo.CapturadoEm)
	if data <= 0 || data > agora.Add(5*time.Minute).UnixMilli() {
		return nil, Regra("Confira a data e hora do navegador.")
	}
	if len(corpo.Partes) == 0 {
		return nil, Regra("A captura não contém listas.")
	}
	leituras := make([]captura.Leitura, 0, len(corpo.Partes))
	for parte, html := range corpo.Partes {
		lista, err := captura.ParteLista(corpo.Fonte, parte)
		if err != nil {
			return nil, Regra(err.Error())
		}
		leitura, err := captura.LerParte(corpo.Fonte, parte, lista, captura.LimparHTML(html), corpo.URL, corpo.Formulario)
		if err != nil {
			return nil, Regra(err.Error())
		}
		leituras = append(leituras, leitura)
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	resultados := make([]captura.Resultado, 0, len(leituras))
	for _, l := range leituras {
		r, err := gravarCaptura(ctx, tx, l, data)
		if err != nil {
			return nil, err
		}
		resultados = append(resultados, r)
	}
	for _, r := range resultados {
		if !r.Ignorada {
			if err := estadoSync(ctx, tx, corpo.Fonte, agora); err != nil {
				return nil, err
			}
			break
		}
	}
	return resultados, tx.Commit()
}

func gravarCaptura(ctx context.Context, tx *sql.Tx, l captura.Leitura, data int64) (captura.Resultado, error) {
	r := captura.Resultado{Lista: l.Lista, Linhas: len(l.Linhas), Completa: l.Completa, Divergente: l.Divergente}
	grupo := l.Fonte + "/" + l.Lista + "/" + l.Escopo
	detalhe := l.Lista == "chamado_detalhe"
	if detalhe && len(l.Linhas) == 1 {
		grupo += "/" + l.Linhas[0].Chave
	}
	completa := !detalhe && l.Completa && !l.Divergente && l.Paginas <= 1
	pagina := l.Pagina
	if completa {
		pagina = 0
	}
	var anterior int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(ocorrido),0) FROM capturas WHERE grupo=? AND (pagina=? OR pagina=0 OR ?)", grupo, pagina, completa).Scan(&anterior); err != nil {
		return r, err
	}
	if data <= anterior {
		r.Ignorada = true
		return r, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO capturas(grupo,pagina,ocorrido) VALUES(?,?,?)
		ON CONFLICT(grupo,pagina) DO UPDATE SET ocorrido=excluded.ocorrido`, grupo, pagina, data); err != nil {
		return r, err
	}
	for _, linha := range l.Linhas {
		if linha.Chave == "" {
			continue
		}
		i := itemCapturado(l, linha, data)
		if detalhe {
			_, err := tx.ExecContext(ctx, `INSERT INTO itens(fonte,referencia,titulo,detalhe,link,ocorrido,visto)
				VALUES(?,?,?,?,?,?,?) ON CONFLICT(fonte,referencia) DO UPDATE SET detalhe=excluded.detalhe
				WHERE excluded.detalhe<>''`, i.Fonte, i.Referencia, i.Titulo, i.Detalhe, i.Link, dataEntrada(i), i.Visto)
			if err != nil {
				return r, err
			}
			continue
		}
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO itens(fonte,referencia,titulo,detalhe,link,ocorrido,visto,prazo)
			VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(fonte,referencia) DO UPDATE SET
			titulo=excluded.titulo,link=excluded.link,ocorrido=max(itens.ocorrido,?),
			detalhe=CASE WHEN itens.fonte='workflow' AND itens.detalhe<>'' THEN itens.detalhe ELSE excluded.detalhe END,
			visto=max(itens.visto,excluded.visto),presente=1,prazo=excluded.prazo RETURNING id`,
			i.Fonte, i.Referencia, i.Titulo, i.Detalhe, i.Link, dataEntrada(i), i.Visto, i.Prazo, i.Ocorrido).Scan(&id)
		if err != nil {
			return r, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO capturas_itens(grupo,item,visto) VALUES(?,?,?)
			ON CONFLICT(grupo,item) DO UPDATE SET visto=max(visto,excluded.visto)`, grupo, id, data); err != nil {
			return r, err
		}
	}
	if completa {
		rp, err := tx.ExecContext(ctx, `UPDATE itens SET presente=0 WHERE presente=1
			AND id IN (SELECT item FROM capturas_itens WHERE grupo=? AND visto<?)
			AND NOT EXISTS(SELECT 1 FROM capturas_itens m WHERE m.item=itens.id AND m.grupo<>?)`, grupo, data, grupo)
		if err != nil {
			return r, err
		}
		n, err := rp.RowsAffected()
		if err != nil {
			return r, err
		}
		r.Sairam = int(n)
		if _, err = tx.ExecContext(ctx, "DELETE FROM capturas_itens WHERE grupo=? AND visto<?", grupo, data); err != nil {
			return r, err
		}
	}

	return r, nil
}

func itemCapturado(l captura.Leitura, linha captura.Linha, data int64) Item {
	campo := func(nomes ...string) string {
		for _, n := range nomes {
			s, _ := linha.Dados[n].(string)
			if s = strings.TrimSpace(s); s != "" {
				return s
			}
		}
		return ""
	}
	ref := linha.Chave
	i := Item{Fonte: l.Fonte, Referencia: ref, Visto: data}
	if l.Fonte == "workflow" {
		i.Titulo = campo("Servico", "Processo", "Atividade")
		i.Detalhe = campo("Descricao")
		i.Link = "https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=" + url.QueryEscape(ref) + "&activity_id=984"
	} else {
		if l.Lista == "assinaturas" {
			i.Referencia = "assinatura/" + ref
		}
		i.Titulo = campo("Assunto", "Descricao", "Documento", "Especie", "Tipo", "Numero")
		i.Detalhe = campo("Detalhamento", "Interessado", "Solicitante")
		i.Link = "https://www.eprotocolo.pr.gov.br/spiweb/"
	}
	if i.Titulo == "" {
		i.Titulo = ref
	}
	i.Ocorrido = lerData(campo("Data", "Envio", "Criada", "RecebidoEm", "EnviadoEm", "EntradaEm", "DataEnvio", "DataEntrada", "DataInclusao", "IncluidoEm"))
	if i.Ocorrido < 0 || i.Ocorrido > data {
		i.Ocorrido = 0
	}
	if p := lerData(campo("Prazo", "PrazoPendencia")); p > 0 {
		i.Prazo = time.UnixMilli(p).In(local).Format(time.DateOnly)
	}
	return i
}

func dataEntrada(i Item) int64 {
	if i.Ocorrido > 0 {
		return i.Ocorrido
	}
	return i.Visto
}

func (d *Dados) Pendentes(ctx context.Context) ([]int, error) {
	rows, err := d.db.QueryContext(ctx, `SELECT referencia FROM itens i WHERE fonte='workflow' AND presente=1
		AND concluido=0 AND NOT EXISTS(SELECT 1 FROM capturas WHERE grupo='workflow/chamado_detalhe//' || i.referencia)
		ORDER BY ocorrido DESC LIMIT 10`)
	if err != nil {
		return nil, err
	}
	return lerLinhas(rows, func(r *sql.Rows) (int, error) {
		var ref string
		if err := r.Scan(&ref); err != nil {
			return 0, err
		}
		return strconv.Atoi(ref)
	})
}

func (d *Dados) GravarCorreio(ctx context.Context, email []Item, agora time.Time) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, i := range email {
		if _, err := tx.ExecContext(ctx, `INSERT INTO itens(fonte,referencia,titulo,detalhe,link,ocorrido,visto)
			VALUES('conecta',?,?,?,?,?,?) ON CONFLICT(fonte,referencia) DO UPDATE SET visto=excluded.visto`,
			i.Referencia, i.Titulo, i.Detalhe, i.Link, i.Ocorrido, agora.UnixMilli()); err != nil {
			return err
		}
	}
	if err := estadoSync(ctx, tx, "conecta", agora); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Dados) GravarTickTick(ctx context.Context, projetos []Projeto, tarefas []Item, agora time.Time) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM projetos"); err != nil {
		return err
	}
	for _, p := range projetos {
		if err = gravarProjeto(ctx, tx, p); err != nil {
			return err
		}
	}
	for _, i := range tarefas {
		if err = gravarTarefa(ctx, tx, i, agora); err != nil {
			return err
		}
	}
	// Itens de fontes institucionais mantêm sua presença própria, mesmo quando vinculados.
	if _, err = tx.ExecContext(ctx, "UPDATE itens SET presente=0,foco='',pedido='' WHERE fonte='ticktick' AND visto<?", agora.UnixMilli()); err != nil {
		return err
	}
	if err = estadoSync(ctx, tx, "ticktick", agora); err != nil {
		return err
	}
	return tx.Commit()
}

func gravarTarefa(ctx context.Context, tx executor, i Item, agora time.Time) error {
	if err := checkID(i.TickID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO itens(fonte,referencia,titulo,detalhe,ocorrido,visto,tick_id,projeto,prazo)
		VALUES('ticktick',?,?,?,?,?,?,?,?)
		ON CONFLICT(tick_id) DO UPDATE SET projeto=excluded.projeto,
		titulo=CASE WHEN itens.fonte='ticktick' THEN excluded.titulo ELSE itens.titulo END,
		detalhe=CASE WHEN itens.fonte='ticktick' THEN excluded.detalhe ELSE itens.detalhe END,
		ocorrido=CASE WHEN itens.fonte='ticktick' THEN max(itens.ocorrido,excluded.ocorrido) ELSE itens.ocorrido END,
		visto=CASE WHEN itens.fonte='ticktick' THEN excluded.visto ELSE itens.visto END,
		presente=CASE WHEN itens.fonte='ticktick' THEN 1 ELSE itens.presente END,
		prazo=CASE WHEN itens.fonte='ticktick' THEN excluded.prazo ELSE itens.prazo END,
		concluido=CASE WHEN itens.fonte='ticktick' AND itens.presente=0 THEN 0 ELSE itens.concluido END`,
		i.TickID, i.Titulo, i.Detalhe, i.Ocorrido, agora.UnixMilli(), i.TickID, i.Projeto, i.Prazo)
	return err
}

func (d *Dados) GravarTarefa(ctx context.Context, i Item, vincular int64, urgente bool, pedido string) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	agora := time.Now()
	if vincular != 0 {
		if err = checkID(i.TickID); err != nil {
			return err
		}
		r, err := tx.ExecContext(ctx, "UPDATE itens SET tick_id=?,projeto=? WHERE id=? AND tick_id IS NULL", i.TickID, i.Projeto, vincular)
		if err = alterou(r, err); err != nil {
			return err
		}
	} else if err = gravarTarefa(ctx, tx, i, agora); err != nil {
		return err
	}
	if urgente {
		if _, err = tx.ExecContext(ctx, "UPDATE itens SET foco='agora',marcado=?,pedido=? WHERE tick_id=?", agora.UnixMilli(), pedido, i.TickID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func gravarProjeto(ctx context.Context, tx executor, p Projeto) error {
	if err := checkID(p.ID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO projetos(id,nome,cor) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET nome=excluded.nome,cor=excluded.cor`, p.ID, p.Nome, p.Cor)
	return err
}

func (d *Dados) GravarProjeto(ctx context.Context, p Projeto) error {
	return gravarProjeto(ctx, d.db, p)
}

func (d *Dados) ProjetoExiste(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	var n int
	err := d.db.QueryRowContext(ctx, "SELECT 1 FROM projetos WHERE id=?", id).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return Regra("Selecione um projeto atual do TickTick.")
	}
	return err
}

func DataTickTick(s string) int64 { return lerData(s) }

func PrazoTickTick(s string) string {
	if len(s) >= 10 && dataValida(s[:10]) {
		return s[:10]
	}
	return ""
}

func ValidarPrazo(s string) error {
	if s != "" && !dataValida(s) {
		return fmt.Errorf("Informe uma data válida.")
	}
	return nil
}

func (d *Dados) RenomearProjeto(ctx context.Context, id, nome string) error {
	r, err := d.db.ExecContext(ctx, "UPDATE projetos SET nome=? WHERE id=?", nome, id)
	return alterou(r, err)
}

func (d *Dados) RenomearTarefa(ctx context.Context, id int64, titulo string) error {
	r, err := d.db.ExecContext(ctx, "UPDATE itens SET titulo=?,ocorrido=max(ocorrido,?) WHERE id=? AND fonte='ticktick'", titulo, time.Now().UnixMilli(), id)
	return alterou(r, err)
}
