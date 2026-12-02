package foco

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"tars/internal/dados"
	"tars/internal/itens"
)

type Escolha struct {
	ID            int64
	Posicao       int
	ItemID        int64
	Titulo        string
	Tipo          string
	Score         float64
	Motivo        string
	ProntoQuando  string
	Resultado     string
	CategoriaID   *int64
	Justificativa string
}

type Repositorio struct {
	db *sql.DB
	it *itens.Repositorio
}

var ErrDiaNaoAberto = errors.New("não há folha aberta para essa data")

func Novo(db *sql.DB) *Repositorio {
	return &Repositorio{db: db, it: itens.Novo(db)}
}

func (r *Repositorio) DiaAberto(hoje string) bool {
	var n int
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM dia WHERE data = ?`, hoje).Scan(&n)
	return n > 0
}

func (r *Repositorio) DiaFechado(hoje string) bool {
	var f sql.NullString
	err := r.db.QueryRow(`SELECT fechado_em FROM dia WHERE data = ?`, hoje).Scan(&f)
	return err == nil && f.Valid && f.String != ""
}

// FechamentoPendente devolve a folha mais antiga, anterior a hoje, que ficou sem fechar
// (esquecida por um dia, um fim de semana, férias). Enquanto existir, ela vem antes de
// qualquer coisa: só depois de fechada se abre a folha de hoje.
func (r *Repositorio) FechamentoPendente(hoje string) string {
	var data string
	err := r.db.QueryRow(`SELECT data FROM dia WHERE fechado_em IS NULL AND data < ? ORDER BY data ASC LIMIT 1`, hoje).Scan(&data)
	if err != nil {
		return ""
	}
	return data
}

// Sugestao monta a lista do Abrir o dia: primeiro os e-mails diretos
// recentes (para mim, com meu nome ou resposta a e-mail meu; hoje, depois
// ontem...), depois as próximas tarefas dos projetos e, por fim, a fila por score.
func (r *Repositorio) Sugestao(hoje string, limite int) ([]itens.LinhaFila, error) {
	vistas := map[int64]bool{}
	var out []itens.LinhaFila
	diretos, err := itens.Novo(r.db).ListarDiretos()
	if err != nil {
		return nil, err
	}
	for _, d := range diretos {
		if len(out) >= limite {
			break
		}
		vistas[d.ID] = true
		out = append(out, d)
	}
	proximas, err := r.proximasTarefas()
	if err != nil {
		return nil, err
	}
	for _, p := range proximas {
		if len(out) >= limite {
			break
		}
		if vistas[p.ID] {
			continue
		}
		vistas[p.ID] = true
		out = append(out, p)
	}
	rep := itens.Novo(r.db)
	fila, err := rep.ListarAba("fila")
	if err != nil {
		return nil, err
	}
	for _, l := range fila {
		if len(out) >= limite {
			break
		}
		if vistas[l.ID] {
			continue
		}
		vistas[l.ID] = true
		out = append(out, l)
	}
	return out, nil
}

func (r *Repositorio) proximasTarefas() ([]itens.LinhaFila, error) {
	rows, err := r.db.Query(`SELECT ` + itens.Colunas() + ` FROM item
		WHERE tipo = 'tarefa' AND estado = 'triado' AND encalhado = 0 AND projeto_id IS NOT NULL
		AND projeto_id IN (SELECT id FROM projeto WHERE estado = 'ativo')
		AND id IN (SELECT MIN(id) FROM item WHERE tipo = 'tarefa' AND estado IN ('novo','triado','no_foco','aguardando') GROUP BY projeto_id)
		ORDER BY score DESC`)
	if err != nil {
		return nil, fmt.Errorf("próximas tarefas: %w", err)
	}
	defer rows.Close()
	var out []itens.LinhaFila
	for rows.Next() {
		l, err := itens.Escanear(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *Repositorio) AbrirDia(hoje string, ids []int64) error {
	if len(ids) < 1 || len(ids) > 6 {
		return fmt.Errorf("escolha de 1 a 6 itens")
	}
	vistos := map[int64]bool{}
	for _, id := range ids {
		if vistos[id] {
			return fmt.Errorf("item repetido")
		}
		vistos[id] = true
	}
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("abrir dia: %w", err)
	}
	if _, err := tx.Exec(`INSERT INTO dia(data, aberto_em) VALUES (?, ?)`, hoje, dados.Agora()); err != nil {
		tx.Rollback()
		return fmt.Errorf("abrir dia: %w", err)
	}
	for pos, id := range ids {
		var estado string
		if err := tx.QueryRow(`SELECT estado FROM item WHERE id = ?`, id).Scan(&estado); err != nil {
			tx.Rollback()
			return fmt.Errorf("item %d não encontrado", id)
		}
		if estado == "concluido" || estado == "descartado" {
			tx.Rollback()
			return fmt.Errorf("item %d está %s", id, estado)
		}
		if estado == "novo" {
			var atual string
			_ = tx.QueryRow(`SELECT estado FROM item WHERE id = ?`, id).Scan(&atual)
			if err := mudarTx(tx, r.db, id, "triado", "sistema", "{}"); err != nil {
				tx.Rollback()
				return err
			}
		}
		if err := mudarTx(tx, r.db, id, "no_foco", "sistema", "{}"); err != nil {
			tx.Rollback()
			return err
		}
		if _, err := tx.Exec(`INSERT INTO escolha(data, posicao, item_id, criado_em) VALUES (?, ?, ?, ?)`, hoje, pos+1, id, dados.Agora()); err != nil {
			tx.Rollback()
			return fmt.Errorf("escolha: %w", err)
		}
	}
	// Os eventos vêm depois de todas as escolhas, para que "acima" só liste o
	// que ficou de fora (hábitos de prioridade, spec de memória 4.1).
	for pos, id := range ids {
		if err := dados.RegistrarEvento(tx, "escolha_feita", &id, nil, "", fmt.Sprintf("%d", pos+1), "usuario", preteridos(tx, id)); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := dados.RegistrarEvento(tx, "dia_aberto", nil, nil, "", hoje, "usuario", "{}"); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// preteridos guarda, no evento da escolha, o score do item escolhido e os itens
// abertos que tinham score maior e ficaram de fora (até 10). É o que os
// hábitos de prioridade comparam depois, sem depender do estado de hoje.
func preteridos(tx *sql.Tx, itemID int64) string {
	var score float64
	if tx.QueryRow(`SELECT score FROM item WHERE id = ?`, itemID).Scan(&score) != nil {
		return "{}"
	}
	rows, err := tx.Query(`SELECT id FROM item WHERE estado IN ('novo','triado') AND encalhado = 0 AND score > ? AND id <> ? ORDER BY score DESC, id LIMIT 10`, score, itemID)
	if err != nil {
		return "{}"
	}
	acima := []int64{}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			acima = append(acima, id)
		}
	}
	rows.Close()
	b, _ := json.Marshal(map[string]any{"score": score, "acima": acima})
	return string(b)
}

func mudarTx(tx *sql.Tx, db *sql.DB, itemID int64, novo, origem, dadosJSON string) error {
	return itens.MudarEstado_tx(tx, db, itemID, novo, origem, dadosJSON, "", "")
}

func (r *Repositorio) EscolhasDoDia(hoje string) ([]Escolha, error) {
	rows, err := r.db.Query(`SELECT e.id, e.posicao, e.item_id, i.titulo, i.tipo, i.score, i.score_detalhe, i.pronto_quando,
		COALESCE(e.resultado,''), e.categoria_id, e.justificativa
		FROM escolha e JOIN item i ON i.id = e.item_id WHERE e.data = ? AND COALESCE(e.resultado,'') NOT IN ('trocado','delegado') ORDER BY e.posicao, e.id`, hoje)
	if err != nil {
		return nil, fmt.Errorf("escolhas: %w", err)
	}
	defer rows.Close()
	var out []Escolha
	for rows.Next() {
		var e Escolha
		var det, res string
		var cat sql.NullInt64
		if err := rows.Scan(&e.ID, &e.Posicao, &e.ItemID, &e.Titulo, &e.Tipo, &e.Score, &det, &e.ProntoQuando, &res, &cat, &e.Justificativa); err != nil {
			return nil, fmt.Errorf("escolhas: %w", err)
		}
		e.Resultado = res
		if cat.Valid {
			v := cat.Int64
			e.CategoriaID = &v
		}
		e.Motivo = motivoPrincipal(det)
		out = append(out, e)
	}
	return out, rows.Err()
}

func motivoPrincipal(detJSON string) string {
	melhor, melhorPts := "", 0.0
	for _, k := range []string{"prazo", "solicitante", "parado", "tipo", "habito"} {
		pts, txt := extrairComp(detJSON, k)
		if txt != "" && pts > melhorPts {
			melhor, melhorPts = txt, pts
		}
	}
	return melhor
}

func extrairComp(detJSON, comp string) (float64, string) {
	marca := `"` + comp + `":{"v":`
	i := strings.Index(detJSON, marca)
	if i < 0 {
		return 0, ""
	}
	resto := detJSON[i+len(marca):]
	var v float64
	fmt.Sscanf(resto, "%f", &v)
	pts := 0.0
	if j := strings.Index(resto, `"pts":`); j >= 0 {
		fmt.Sscanf(resto[j+6:], "%f", &pts)
	}
	txt := ""
	if j := strings.Index(resto, `"txt":"`); j >= 0 {
		fim := strings.Index(resto[j+7:], `"`)
		if fim >= 0 {
			txt = resto[j+7 : j+7+fim]
		}
	}
	return pts, txt
}

func (r *Repositorio) MarcarFeito(escolhaID int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("marcar feito: %w", err)
	}
	var itemID int64
	var data string
	if err := tx.QueryRow(`SELECT item_id, data FROM escolha WHERE id = ? AND resultado IS NULL`, escolhaID).Scan(&itemID, &data); err != nil {
		tx.Rollback()
		return fmt.Errorf("escolha não encontrada ou já resolvida")
	}
	if err := mudarTx(tx, r.db, itemID, "concluido", "usuario", "{}"); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// DesmarcarFeito reabre uma linha marcada como feita enquanto o dia está aberto
// (decisão do dono em 16/11/2026: a bolinha de Feito alterna). Usa a máquina de
// estados normal (concluido → triado → no_foco), não o desfazer de 2 minutos, e
// grava a volta como evento novo. Se o item mudou depois do Feito, recusa.
func (r *Repositorio) DesmarcarFeito(escolhaID int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("desmarcar: %w", err)
	}
	defer tx.Rollback()
	var itemID int64
	var data, estado string
	err = tx.QueryRow(`SELECT e.item_id, e.data, i.estado FROM escolha e JOIN item i ON i.id = e.item_id WHERE e.id = ? AND e.resultado = 'feito'`, escolhaID).Scan(&itemID, &data, &estado)
	if err != nil {
		return fmt.Errorf("essa linha não está marcada como feita")
	}
	var fechado sql.NullString
	_ = tx.QueryRow(`SELECT fechado_em FROM dia WHERE data = ?`, data).Scan(&fechado)
	if fechado.Valid && fechado.String != "" {
		return fmt.Errorf("o dia já foi fechado")
	}
	if estado != "concluido" {
		return fmt.Errorf("o item mudou depois disso; abra o item para decidir")
	}
	if err := mudarTx(tx, r.db, itemID, "triado", "usuario", `{"motivo":"desmarcar"}`); err != nil {
		return err
	}
	if err := mudarTx(tx, r.db, itemID, "no_foco", "usuario", `{"motivo":"desmarcar"}`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE escolha SET resultado = NULL, resolvido_em = NULL WHERE id = ?`, escolhaID); err != nil {
		return fmt.Errorf("desmarcar: %w", err)
	}
	if err := dados.RegistrarEvento(tx, "escolha_resultado", &itemID, nil, "feito", "", "usuario", `{"motivo":"desmarcar"}`); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repositorio) Trocar(escolhaID, novoItemID int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("trocar: %w", err)
	}
	var itemAntigo int64
	var data string
	var posicao int
	if err := tx.QueryRow(`SELECT item_id, data, posicao FROM escolha WHERE id = ? AND resultado IS NULL`, escolhaID).Scan(&itemAntigo, &data, &posicao); err != nil {
		tx.Rollback()
		return fmt.Errorf("escolha não encontrada ou já resolvida")
	}
	var catUrgente int64
	if err := tx.QueryRow(`SELECT id FROM categoria_justificativa WHERE nome = 'Entrou urgente'`).Scan(&catUrgente); err != nil {
		tx.Rollback()
		return fmt.Errorf("categoria urgente: %w", err)
	}
	var estadoNovo string
	if err := tx.QueryRow(`SELECT estado FROM item WHERE id = ?`, novoItemID).Scan(&estadoNovo); err != nil {
		tx.Rollback()
		return fmt.Errorf("item novo não encontrado")
	}
	if estadoNovo == "concluido" || estadoNovo == "descartado" {
		tx.Rollback()
		return fmt.Errorf("item novo está %s", estadoNovo)
	}
	if estadoNovo == "novo" {
		if err := mudarTx(tx, r.db, novoItemID, "triado", "sistema", "{}"); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := mudarTx(tx, r.db, novoItemID, "no_foco", "sistema", "{}"); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`UPDATE escolha SET resultado = 'trocado', categoria_id = ?, resolvido_em = ? WHERE id = ?`,
		catUrgente, dados.Agora(), escolhaID); err != nil {
		tx.Rollback()
		return fmt.Errorf("trocar: %w", err)
	}
	res, err := tx.Exec(`INSERT INTO escolha(data, posicao, item_id, criado_em) VALUES (?, ?, ?, ?)`, data, posicao, novoItemID, dados.Agora())
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("trocar: %w", err)
	}
	novaID, _ := res.LastInsertId()
	if _, err := tx.Exec(`UPDATE escolha SET substituida_por = ? WHERE id = ?`, novaID, escolhaID); err != nil {
		tx.Rollback()
		return fmt.Errorf("trocar: %w", err)
	}
	if err := mudarTx(tx, r.db, itemAntigo, "triado", "sistema", "{}"); err != nil {
		tx.Rollback()
		return err
	}
	if err := dados.RegistrarEvento(tx, "escolha_trocada", &itemAntigo, nil, fmt.Sprintf("%d", escolhaID), fmt.Sprintf("%d", novaID), "usuario", "{}"); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (r *Repositorio) Adicionar(data string, itemID int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("adicionar: %w", err)
	}
	defer tx.Rollback()
	fechado, err := diaFechadoTx(tx, data)
	if err != nil {
		return err
	}
	if fechado {
		return fmt.Errorf("o dia já foi fechado")
	}
	var ativas int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM escolha WHERE data = ? AND resultado IS NULL`, data).Scan(&ativas); err != nil {
		return fmt.Errorf("adicionar: %w", err)
	}
	if ativas >= 6 {
		return fmt.Errorf("já há 6 linhas em aberto; conclua uma para puxar outra")
	}
	posicao := 1
	for p := 1; p <= 6; p++ {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM escolha WHERE data = ? AND posicao = ? AND resultado IS NULL`, data, p).Scan(&n); err != nil {
			return fmt.Errorf("adicionar: %w", err)
		}
		if n == 0 {
			posicao = p
			break
		}
	}
	var estado string
	if err := tx.QueryRow(`SELECT estado FROM item WHERE id = ?`, itemID).Scan(&estado); err != nil {
		return fmt.Errorf("item não encontrado")
	}
	if estado == "concluido" || estado == "descartado" {
		return fmt.Errorf("item está %s", estado)
	}
	if estado == "novo" {
		if err := mudarTx(tx, r.db, itemID, "triado", "sistema", "{}"); err != nil {
			return err
		}
	}
	if err := mudarTx(tx, r.db, itemID, "no_foco", "sistema", "{}"); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO escolha(data, posicao, item_id, criado_em) VALUES (?, ?, ?, ?)`, data, posicao, itemID, dados.Agora()); err != nil {
		return fmt.Errorf("adicionar: %w", err)
	}
	if err := dados.RegistrarEvento(tx, "escolha_feita", &itemID, nil, "", fmt.Sprintf("%d", posicao), "usuario", preteridos(tx, itemID)); err != nil {
		return err
	}
	return tx.Commit()
}

type Pendencia struct {
	EscolhaID int64
	ItemID    int64
	Titulo    string
	Tipo      string
}

func (r *Repositorio) Pendencias(data string) ([]Pendencia, error) {
	rows, err := r.db.Query(`SELECT e.id, e.item_id, i.titulo, i.tipo FROM escolha e JOIN item i ON i.id = e.item_id
		WHERE e.data = ? AND e.resultado IS NULL ORDER BY e.posicao`, data)
	if err != nil {
		return nil, fmt.Errorf("pendências: %w", err)
	}
	defer rows.Close()
	var out []Pendencia
	for rows.Next() {
		var p Pendencia
		if err := rows.Scan(&p.EscolhaID, &p.ItemID, &p.Titulo, &p.Tipo); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repositorio) Resolver(escolhaID int64, resultado string, categoriaID *int64, justificativa string) error {
	if resultado != "feito" && resultado != "nao_feito" {
		return fmt.Errorf("resultado inválido")
	}
	if utf8.RuneCountInString(justificativa) > 500 {
		return fmt.Errorf("justificativa passa de 500 caracteres")
	}
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("resolver: %w", err)
	}
	var itemID int64
	if err := tx.QueryRow(`SELECT item_id FROM escolha WHERE id = ? AND resultado IS NULL`, escolhaID).Scan(&itemID); err != nil {
		tx.Rollback()
		return fmt.Errorf("escolha não encontrada ou já resolvida")
	}
	if resultado == "nao_feito" {
		if categoriaID == nil {
			tx.Rollback()
			return fmt.Errorf("não feito exige categoria")
		}
		var ativa int
		if err := tx.QueryRow(`SELECT ativa FROM categoria_justificativa WHERE id = ?`, *categoriaID).Scan(&ativa); err != nil || ativa != 1 {
			tx.Rollback()
			return fmt.Errorf("categoria inválida")
		}
	}
	if resultado == "feito" {
		if err := mudarTx(tx, r.db, itemID, "concluido", "usuario", "{}"); err != nil {
			tx.Rollback()
			return err
		}
	} else {
		if err := mudarTx(tx, r.db, itemID, "triado", "usuario", "{}"); err != nil {
			tx.Rollback()
			return err
		}
	}
	var cat any
	if categoriaID != nil {
		cat = *categoriaID
	}
	if _, err := tx.Exec(`UPDATE escolha SET resultado = ?, categoria_id = ?, justificativa = ?, resolvido_em = ? WHERE id = ?`,
		resultado, cat, justificativa, dados.Agora(), escolhaID); err != nil {
		tx.Rollback()
		return fmt.Errorf("resolver: %w", err)
	}
	if resultado != "feito" {
		if err := dados.RegistrarEvento(tx, "escolha_resultado", &itemID, nil, "", resultado, "usuario", "{}"); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// Reabrir desfaz um "não feito" do fechamento enquanto o dia não fecha
// ("mudar" na folha): a linha volta a esperar motivo e o item volta à folha.
func (r *Repositorio) Reabrir(escolhaID int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("reabrir: %w", err)
	}
	defer tx.Rollback()
	var itemID int64
	var data, estado string
	err = tx.QueryRow(`SELECT e.item_id, e.data, i.estado FROM escolha e JOIN item i ON i.id = e.item_id WHERE e.id = ? AND e.resultado = 'nao_feito'`, escolhaID).Scan(&itemID, &data, &estado)
	if err != nil {
		return fmt.Errorf("só dá para mudar um não feito")
	}
	var fechado sql.NullString
	_ = tx.QueryRow(`SELECT fechado_em FROM dia WHERE data = ?`, data).Scan(&fechado)
	if fechado.Valid && fechado.String != "" {
		return fmt.Errorf("o dia já foi fechado")
	}
	if estado != "triado" {
		return fmt.Errorf("o item mudou depois disso; abra o item para decidir")
	}
	if err := mudarTx(tx, r.db, itemID, "no_foco", "usuario", "{}"); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE escolha SET resultado = NULL, categoria_id = NULL, justificativa = '', resolvido_em = NULL WHERE id = ?`, escolhaID); err != nil {
		return fmt.Errorf("reabrir: %w", err)
	}
	if err := dados.RegistrarEvento(tx, "escolha_resultado", &itemID, nil, "nao_feito", "", "usuario", `{"motivo":"mudar"}`); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repositorio) FecharDia(data string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("fechar dia: %w", err)
	}
	defer tx.Rollback()
	fechado, err := diaFechadoTx(tx, data)
	if err != nil || fechado {
		return err
	}
	var pendentes, feitos, naoFeitos, trocados, delegados int
	if err := tx.QueryRow(`SELECT COUNT(*) FILTER (WHERE resultado IS NULL),
		COUNT(*) FILTER (WHERE resultado = 'feito'), COUNT(*) FILTER (WHERE resultado = 'nao_feito'),
		COUNT(*) FILTER (WHERE resultado = 'trocado'), COUNT(*) FILTER (WHERE resultado = 'delegado')
		FROM escolha WHERE data = ?`, data).Scan(&pendentes, &feitos, &naoFeitos, &trocados, &delegados); err != nil {
		return fmt.Errorf("fechar dia: %w", err)
	}
	if pendentes > 0 {
		return fmt.Errorf("ainda há %d escolhas sem resultado", pendentes)
	}
	res, err := tx.Exec(`UPDATE dia SET fechado_em = ? WHERE data = ? AND NULLIF(fechado_em, '') IS NULL`, dados.Agora(), data)
	if err != nil {
		return fmt.Errorf("fechar dia: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("fechar dia: %w", err)
	}
	if n != 1 {
		return fmt.Errorf("a folha mudou; recarregue antes de fechar")
	}
	if err := dados.RegistrarEvento(tx, "dia_fechado", nil, nil, "", data, "usuario",
		fmt.Sprintf(`{"feitos":%d,"nao_feitos":%d,"trocados":%d,"delegados":%d}`, feitos, naoFeitos, trocados, delegados)); err != nil {
		return err
	}
	return tx.Commit()
}

func diaFechadoTx(tx *sql.Tx, data string) (bool, error) {
	var fechado bool
	err := tx.QueryRow(`SELECT NULLIF(fechado_em, '') IS NOT NULL FROM dia WHERE data = ?`, data).Scan(&fechado)
	if err == sql.ErrNoRows {
		return false, ErrDiaNaoAberto
	}
	return fechado, err
}
