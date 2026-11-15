package itens

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"tars/internal/dados"
)

// Delegar passa o item para outra pessoa (spec-delegacao-assistente.md 2.2).
func (r *Repositorio) Delegar(itemID int64, quem, cobrarEm, nota string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	if err := DelegarTx(tx, r.db, itemID, quem, cobrarEm, nota); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// DelegarTx deixa o item em aguardando com a pessoa, a data de cobrar e o
// momento em que foi delegado. É o único caminho de no_foco para aguardando:
// a linha aberta da folha vira 'delegado' na mesma transação e libera a
// posição. O evento guarda o necessário para o Desfazer voltar tudo.
func DelegarTx(tx *sql.Tx, db *sql.DB, itemID int64, quem, cobrarEm, nota string) error {
	quem = strings.TrimSpace(quem)
	nota = strings.TrimSpace(nota)
	if quem == "" || utf8.RuneCountInString(quem) > 80 {
		return fmt.Errorf("diga para quem (até 80 letras)")
	}
	if utf8.RuneCountInString(nota) > 500 {
		return fmt.Errorf("a anotação passa de 500 caracteres")
	}
	if _, err := time.Parse("2006-01-02", cobrarEm); err != nil {
		return fmt.Errorf("data de cobrar inválida")
	}
	if cobrarEm < dados.Hoje() {
		return fmt.Errorf("a data de cobrar não pode estar no passado")
	}
	var atual, quemAntes, movAntes string
	var ateAntes, delegAntes sql.NullString
	err := tx.QueryRow(`SELECT estado, aguardando_quem, aguardando_ate, delegado_em, ultimo_movimento FROM item WHERE id = ?`, itemID).
		Scan(&atual, &quemAntes, &ateAntes, &delegAntes, &movAntes)
	if err == sql.ErrNoRows {
		return fmt.Errorf("item não encontrado")
	}
	if err != nil {
		return err
	}
	switch atual {
	case "novo", "triado", "aguardando", "no_foco":
	default:
		return fmt.Errorf("só dá para delegar um item aberto")
	}
	agora := dados.Agora()
	delegadoEm := agora
	if atual == "aguardando" && delegAntes.Valid && delegAntes.String != "" && strings.EqualFold(quemAntes, quem) {
		delegadoEm = delegAntes.String // só mudou a data de cobrar
	}
	info := map[string]any{"delegado": true, "quem": quem, "mov_antes": movAntes,
		"quem_antes": quemAntes, "ate_antes": ateAntes.String, "delegado_antes": delegAntes.String}
	if nota != "" {
		info["nota"] = nota
	}
	if atual == "no_foco" {
		var escolhaID int64
		if err := tx.QueryRow(`SELECT id FROM escolha WHERE item_id = ? AND resultado IS NULL ORDER BY id DESC LIMIT 1`, itemID).Scan(&escolhaID); err == nil {
			if _, err := tx.Exec(`UPDATE escolha SET resultado = 'delegado', resolvido_em = ? WHERE id = ?`, agora, escolhaID); err != nil {
				return fmt.Errorf("liberar a linha: %w", err)
			}
			if err := dados.RegistrarEvento(tx, "escolha_resultado", &itemID, nil, "", "delegado", "usuario", fmt.Sprintf(`{"escolha":%d}`, escolhaID)); err != nil {
				return err
			}
			info["escolha"] = escolhaID
		}
	}
	if _, err := tx.Exec(`UPDATE item SET estado = 'aguardando', aguardando_quem = ?, aguardando_ate = ?, delegado_em = ?,
		ultimo_movimento = ?, atualizado_em = ?, encalhado = 0 WHERE id = ?`, quem, cobrarEm, delegadoEm, agora, agora, itemID); err != nil {
		return fmt.Errorf("delegar: %w", err)
	}
	b, _ := json.Marshal(info)
	if err := dados.RegistrarEvento(tx, "estado", &itemID, nil, atual, "aguardando", "usuario", string(b)); err != nil {
		return err
	}
	return RecalcularTx(tx, itemID)
}

// Cobrar registra que o dono cobrou a pessoa e marca a próxima cobrança.
func (r *Repositorio) Cobrar(itemID int64, proxima string) error {
	if _, err := time.Parse("2006-01-02", proxima); err != nil || proxima < dados.Hoje() {
		return fmt.Errorf("data de cobrar inválida")
	}
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var antes sql.NullString
	if err := tx.QueryRow(`SELECT aguardando_ate FROM item WHERE id = ? AND estado = 'aguardando' AND delegado_em IS NOT NULL`, itemID).Scan(&antes); err != nil {
		return fmt.Errorf("o item não está delegado")
	}
	if _, err := tx.Exec(`UPDATE item SET aguardando_ate = ?, atualizado_em = ? WHERE id = ?`, proxima, dados.Agora(), itemID); err != nil {
		return err
	}
	if err := dados.RegistrarEvento(tx, "cobrado", &itemID, nil, antes.String, proxima, "usuario", "{}"); err != nil {
		return err
	}
	return tx.Commit()
}
