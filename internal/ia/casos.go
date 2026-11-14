package ia

import (
	"database/sql"
	"strconv"

	"tars/internal/dados"
)

// RegistrarEscolhaProjeto anota o que o dono fez com o projeto de um item que tinha sugestão
// pendente: aceitou (igual), corrigiu (outro projeto ou nenhum) ou ignorou. Vira "caso", que
// serve para medir o acerto e comparar modelos. Sem sugestão pendente, não faz nada.
func RegistrarEscolhaProjeto(db *sql.DB, itemID int64, escolhido *int64, ignorou bool) {
	var sid int64
	var sug sql.NullInt64
	if db.QueryRow(`SELECT id, projeto_id FROM sugestao WHERE item_id = ? AND projeto_estado = '' AND estado = 'pendente'`, itemID).Scan(&sid, &sug) != nil || !sug.Valid {
		return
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
	_, _ = db.Exec(`UPDATE sugestao SET projeto_estado = ? WHERE id = ?`, map[string]string{"aceita": "aceita", "ignorada": "ignorada"}[proj], sid)
	_, _ = db.Exec(`INSERT INTO caso(sugestao_id, criado_em, campo, sugerido, escolhido) VALUES (?,?,?,?,?)`,
		sid, dados.Agora(), "projeto", strconv.FormatInt(sug.Int64, 10), esc)
}
