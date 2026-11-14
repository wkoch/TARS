package ia

import (
	"database/sql"
	"fmt"
	"tars/internal/itens"
)

func AceitarPrazo(db *sql.DB, id int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var prazo string
	if err := tx.QueryRow(`SELECT prazo FROM sugestao WHERE item_id=? AND estado<>'ignorada' AND prazo<>'' AND prazo_estado=''`, id).Scan(&prazo); err != nil {
		return fmt.Errorf("não há prazo pendente")
	}
	if err := itens.EditarPrazoTx(tx, id, prazo, "ia"); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE sugestao SET prazo_estado='aceita' WHERE item_id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func AceitarProjeto(db *sql.DB, id int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var pid int64
	if err := tx.QueryRow(`SELECT s.projeto_id FROM sugestao s JOIN projeto p ON p.id=s.projeto_id WHERE s.item_id=? AND s.estado<>'ignorada' AND s.projeto_estado='' AND p.estado='ativo'`, id).Scan(&pid); err != nil {
		return fmt.Errorf("não há projeto pendente")
	}
	if err := itens.EditarProjetoTx(tx, id, &pid, "ia"); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE sugestao SET projeto_estado='aceita' WHERE item_id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
