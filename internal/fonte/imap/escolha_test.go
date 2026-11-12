package imap

import (
	"testing"
	"time"

	gimap "github.com/emersion/go-imap/v2"
)

func TestSyncConcluidoPorImapMarcaEscolhaFeito(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(7)
	uid := falsa.anexar("Foco item", "corpo", "", time.Now())
	s := Novo(db, nil)
	cfg := cfgSync()
	syncCom(t, s, falsa, cfg)
	var itemID int64
	_ = db.QueryRow(`SELECT id FROM item LIMIT 1`).Scan(&itemID)
	_, _ = db.Exec(`UPDATE item SET estado = 'no_foco' WHERE id = ?`, itemID)
	_, _ = db.Exec(`INSERT INTO dia(data, aberto_em) VALUES ('2026-11-11', ?)`, agora())
	_, _ = db.Exec(`INSERT INTO escolha(data, posicao, item_id, criado_em) VALUES ('2026-11-11', 1, ?, ?)`, itemID, agora())
	falsa.marcar(uid, string(gimap.FlagAnswered))
	syncCom(t, s, falsa, cfg)
	var resultado string
	_ = db.QueryRow(`SELECT resultado FROM escolha WHERE item_id = ?`, itemID).Scan(&resultado)
	if resultado != "feito" {
		t.Fatalf("escolha deveria estar feito, veio %q", resultado)
	}
}
