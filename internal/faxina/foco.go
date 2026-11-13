package faxina

import (
	"database/sql"
	"fmt"
	"strings"

	"tars/internal/dados"
	"tars/internal/itens"
)

// PonerNoFoco cria (ou reaproveita, via faxina_lote) uma tarefa no projeto
// Faxina (criado na 1ª vez, cor âmbar): título "Arquivar N protocolos
// (LOCAL)" e pronto_quando "a lista no eProtocolo chegar a zero".
// A cada captura, o título acompanha a contagem; 0 -> concluido (origem faxina).
func PonerNoFoco(db *sql.DB, loteID string) (int64, error) {
	lotes, err := Listar(db)
	if err != nil {
		return 0, err
	}
	var lote *Lote
	for i := range lotes {
		if lotes[i].ID == loteID {
			lote = &lotes[i]
			break
		}
	}
	if lote == nil {
		return 0, fmt.Errorf("lote não encontrado: %s", loteID)
	}
	agora := dados.Agora()
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	projetoID, err := garantirProjetoFaxinaTx(tx, agora)
	if err != nil {
		tx.Rollback()
		return 0, err
	}
	var tarefaID sql.NullInt64
	_ = tx.QueryRow(`SELECT tarefa_item_id FROM faxina_lote WHERE id = ?`, loteID).Scan(&tarefaID)
	if tarefaID.Valid {
		var existe int
		_ = tx.QueryRow(`SELECT COUNT(*) FROM item WHERE id = ?`, tarefaID.Int64).Scan(&existe)
		if existe == 0 {
			tarefaID.Valid = false
		}
	}
	if !tarefaID.Valid {
		res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, projeto_id, pronto_quando, entrou_em, ultimo_movimento, criado_em, atualizado_em)
			VALUES ('tarefa','manual',?,?,'triado',?,? ,?,?,?,?)`,
			"faxina:"+loteID, lote.Titulo, projetoID, prontoQuando(), agora, agora, agora, agora)
		if err != nil {
			tx.Rollback()
			return 0, err
		}
		nid, _ := res.LastInsertId()
		if _, err := tx.Exec(`INSERT INTO faxina_lote(id, tarefa_item_id, criado_em) VALUES (?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET tarefa_item_id=excluded.tarefa_item_id`, loteID, nid, agora); err != nil {
			tx.Rollback()
			return 0, err
		}
		var pid = projetoID
		if err := dados.RegistrarEvento(tx, "item_criado", &nid, &pid, "", lote.Titulo, "faxina", "{}"); err != nil {
			tx.Rollback()
			return 0, err
		}
		if err := itens.RecalcularTx(tx, nid); err != nil {
			tx.Rollback()
			return 0, err
		}
		if err := tx.Commit(); err != nil {
			return 0, err
		}
		return nid, nil
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return tarefaID.Int64, atualizarTitulo(db, loteID)
}

func prontoQuando() string { return "a lista no eProtocolo chegar a zero" }

func garantirProjetoFaxinaTx(tx *sql.Tx, agora string) (int64, error) {
	var id int64
	if err := tx.QueryRow(`SELECT id FROM projeto WHERE nome = 'Faxina'`).Scan(&id); err == nil {
		return id, nil
	}
	res, err := tx.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Faxina','Lotes de fechamento da Faxina','#8f4d08','ativo',?,?)`, agora, agora)
	if err != nil {
		return 0, err
	}
	id, _ = res.LastInsertId()
	if err := dados.RegistrarEvento(tx, "projeto_criado", nil, &id, "", "Faxina", "faxina", "{}"); err != nil {
		return 0, err
	}
	return id, nil
}

// atualizarTitulo acompanha a contagem; 0 -> concluido com origem faxina.
func atualizarTitulo(db *sql.DB, loteID string) error {
	lotes, err := Listar(db)
	if err != nil {
		return err
	}
	titulo := ""
	contagem := 0
	for _, l := range lotes {
		if l.ID == loteID {
			titulo, contagem = l.Titulo, l.Contagem
		}
	}
	var tarefaID int64
	if err := db.QueryRow(`SELECT tarefa_item_id FROM faxina_lote WHERE id = ?`, loteID).Scan(&tarefaID); err != nil {
		return nil
	}
	if contagem == 0 {
		var estado string
		if err := db.QueryRow(`SELECT estado FROM item WHERE id = ?`, tarefaID).Scan(&estado); err != nil {
			return nil
		}
		if estado != "concluido" {
			tx, err := db.Begin()
			if err != nil {
				return err
			}
			if err := itens.MudarEstado_tx(tx, db, tarefaID, "concluido", "faxina", "{}", "", ""); err != nil {
				tx.Rollback()
				return err
			}
			return tx.Commit()
		}
		return nil
	}
	if titulo != "" {
		var atual string
		_ = db.QueryRow(`SELECT titulo FROM item WHERE id = ?`, tarefaID).Scan(&atual)
		if atual != titulo {
			tx, err := db.Begin()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE item SET titulo = ?, atualizado_em = ? WHERE id = ?`, titulo, dados.Agora(), tarefaID); err != nil {
				tx.Rollback()
				return err
			}
			if err := dados.RegistrarEvento(tx, "titulo", &tarefaID, nil, atual, titulo, "faxina", "{}"); err != nil {
				tx.Rollback()
				return err
			}
			if err := itens.RecalcularTx(tx, tarefaID); err != nil {
				tx.Rollback()
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
		}
	}
	return nil
}

// AtualizarAposCaptura acompanha a contagem de todos os lotes com tarefa.
func AtualizarAposCaptura(db *sql.DB) error {
	rows, err := db.Query(`SELECT id FROM faxina_lote`)
	if err != nil {
		return nil
	}
	var ids []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		_ = atualizarTitulo(db, id)
	}
	return nil
}

// DescartarEmailsAntigos marca concluido os e-mails do lote (só no TARS).
func DescartarEmailsAntigos(db *sql.DB) (int, error) {
	dias := cfgInt(db, "faxina.email_dias", 30)
	limite := dados.Hoje()
	rows, err := db.Query(`SELECT id, entrou_em FROM item WHERE tipo = 'email' AND estado = 'novo'`)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var entrou string
		rows.Scan(&id, &entrou)
		data := entrou
		if len(data) > 10 {
			data = data[:10]
		}
		if diasEntre(data, limite) <= dias {
			continue
		}
		ids = append(ids, id)
	}
	rows.Close()
	n := 0
	for _, id := range ids {
		tx, err := db.Begin()
		if err != nil {
			continue
		}
		if err := itens.MudarEstado_tx(tx, db, id, "descartado", "faxina", "{}", "", ""); err != nil {
			tx.Rollback()
			continue
		}
		if err := tx.Commit(); err != nil {
			continue
		}
		n++
	}
	_ = strings.TrimSpace("")
	return n, nil
}
