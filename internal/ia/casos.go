package ia

import (
	"database/sql"
	"strconv"

	"tars/internal/dados"
)

// RegistrarEscolhaProjeto anota o que o dono fez com o projeto de um item que tinha sugestão
// pendente: aceitou (igual), corrigiu (outro projeto ou nenhum) ou ignorou. Vira "caso", que
// serve para medir o acerto e comparar modelos. Sem sugestão pendente, não faz nada.
func RegistrarEscolhaProjeto(db *sql.DB, itemID int64, escolhido *int64, ignorou bool) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var sid int64
	var sug sql.NullInt64
	var contexto string
	err = tx.QueryRow(`SELECT id, projeto_id, contexto FROM sugestao WHERE item_id = ? AND projeto_estado = '' AND estado = 'pendente'`, itemID).Scan(&sid, &sug, &contexto)
	if err == sql.ErrNoRows || (err == nil && !sug.Valid) {
		return nil
	}
	if err != nil {
		return err
	}

	esc := ""
	if escolhido != nil {
		esc = strconv.FormatInt(*escolhido, 10)
	}
	estado := "corrigida"
	switch {
	case ignorou:
		estado = "ignorada"
	case escolhido != nil && *escolhido == sug.Int64:
		estado = "aceita"
	}
	proj := estado
	if proj == "corrigida" {
		proj = "ignorada"
	}
	if _, err := tx.Exec(`UPDATE sugestao SET projeto_estado = ? WHERE id = ?`, proj, sid); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO caso(sugestao_id, criado_em, campo, sugerido, escolhido,contexto) VALUES (?,?,?,?,?,?)`,
		sid, dados.Agora(), "projeto", strconv.FormatInt(sug.Int64, 10), esc, contexto)
	if err != nil {
		return err
	}
	return tx.Commit()
}
