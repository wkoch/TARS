package itens

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"tars/internal/dados"
)

// JanelaDesfazer é quanto tempo depois de uma mudança de estado o dono ainda
// pode desfazê-la pelo aviso. Fora dela, a mudança segue as transições normais.
const JanelaDesfazer = 2 * time.Minute

// UltimaMudanca devolve o id do último evento de estado do item, se ele foi
// feito pelo dono; 0 quando não há o que desfazer.
func (r *Repositorio) UltimaMudanca(itemID int64) int64 {
	var id int64
	var origem string
	err := r.db.QueryRow(`SELECT id, origem FROM evento WHERE item_id = ? AND tipo = 'estado' ORDER BY id DESC LIMIT 1`, itemID).Scan(&id, &origem)
	if err != nil || origem != "usuario" {
		return 0
	}
	return id
}

// Desfazer devolve o item ao estado anterior à mudança registrada no evento.
func (r *Repositorio) Desfazer(itemID, eventoID int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	if err := DesfazerTx(tx, r.db, itemID, eventoID); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// DesfazerTx é a única volta fora da máquina de estados (decisão do dono em
// 15/11/2026): só a última mudança de estado do item, feita pelo dono, dentro
// de JanelaDesfazer e com o item ainda no estado a que ela levou. Restaura o
// estado anterior (inclusive "novo"), a espera e o encalhe, reabre a escolha
// resolvida por um Concluir e grava um evento novo de estado; nenhum evento
// é alterado ou apagado.
func DesfazerTx(tx *sql.Tx, db *sql.DB, itemID, eventoID int64) error {
	var em, de, para, origem, dadosEv string
	err := tx.QueryRow(`SELECT em, COALESCE(de,''), COALESCE(para,''), origem, dados FROM evento WHERE id = ? AND item_id = ? AND tipo = 'estado'`, eventoID, itemID).
		Scan(&em, &de, &para, &origem, &dadosEv)
	if err == sql.ErrNoRows {
		return fmt.Errorf("não há mudança para desfazer")
	}
	if err != nil {
		return err
	}
	if origem != "usuario" {
		return fmt.Errorf("só dá para desfazer o que você mesmo fez")
	}
	quando, err := time.Parse(time.RFC3339, em)
	if err != nil || time.Since(quando) > JanelaDesfazer {
		return fmt.Errorf("passou o tempo de desfazer")
	}
	var info map[string]any
	_ = json.Unmarshal([]byte(dadosEv), &info)
	if _, ok := info["desfaz"]; ok {
		return fmt.Errorf("essa mudança já era um desfazer")
	}
	var depois int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM evento WHERE item_id = ? AND tipo = 'estado' AND id > ?`, itemID, eventoID).Scan(&depois); err != nil {
		return err
	}
	var atual string
	if err := tx.QueryRow(`SELECT estado FROM item WHERE id = ?`, itemID).Scan(&atual); err != nil {
		return err
	}
	if depois > 0 || atual != para {
		return fmt.Errorf("o item mudou depois disso; nada foi desfeito")
	}
	if !tiposEstado[de] {
		return fmt.Errorf("estado anterior desconhecido")
	}
	mov, _ := info["mov_antes"].(string)
	if mov == "" {
		mov = dados.Agora()
	}
	sets := []string{"estado = ?", "ultimo_movimento = ?", "atualizado_em = ?"}
	args := []any{de, mov, dados.Agora()}
	if _, deleg := info["delegado"]; deleg {
		// Desfazer um delegar: volta a pessoa, a data e o "delegado em" de antes
		// (ou limpa, se não estava delegado) e devolve a linha da folha.
		quem, _ := info["quem_antes"].(string)
		ate, _ := info["ate_antes"].(string)
		dlg, _ := info["delegado_antes"].(string)
		sets = append(sets, "aguardando_quem = ?", "aguardando_ate = ?", "delegado_em = ?")
		args = append(args, quem, nulo(ate), nulo(dlg))
		if e, ok := info["escolha"].(float64); ok {
			if _, err := tx.Exec(`UPDATE escolha SET resultado = NULL, resolvido_em = NULL WHERE id = ? AND resultado = 'delegado'`, int64(e)); err != nil {
				return fmt.Errorf("devolver a linha: %w", err)
			}
		}
	} else if de == "aguardando" {
		ate, _ := info["aguardando_ate"].(string)
		quem, _ := info["aguardando_quem"].(string)
		if ate != "" {
			sets = append(sets, "aguardando_ate = ?", "aguardando_quem = ?")
			args = append(args, ate, quem)
		}
		if dlg, _ := info["delegado_em"].(string); dlg != "" {
			sets = append(sets, "delegado_em = ?")
			args = append(args, dlg)
		}
	}
	var desencalhou int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM evento WHERE item_id = ? AND tipo = 'desencalhou' AND id > ?`, itemID, eventoID).Scan(&desencalhou); err != nil {
		return err
	}
	if desencalhou > 0 {
		sets = append(sets, "encalhado = 1")
	}
	args = append(args, itemID)
	if _, err := tx.Exec(`UPDATE item SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
		return fmt.Errorf("desfazer: %w", err)
	}
	if para == "concluido" {
		if _, err := tx.Exec(`UPDATE escolha SET resultado = NULL, resolvido_em = NULL WHERE item_id = ? AND resultado = 'feito' AND resolvido_em >= ?`, itemID, em); err != nil {
			return fmt.Errorf("reabrir escolha: %w", err)
		}
	}
	b, _ := json.Marshal(map[string]any{"desfaz": eventoID})
	if err := dados.RegistrarEvento(tx, "estado", &itemID, nil, para, de, "usuario", string(b)); err != nil {
		return err
	}
	return RecalcularTx(tx, itemID)
}

var tiposEstado = map[string]bool{"novo": true, "triado": true, "no_foco": true, "aguardando": true, "concluido": true, "descartado": true}

func nulo(v string) any {
	if v == "" {
		return nil
	}
	return v
}
