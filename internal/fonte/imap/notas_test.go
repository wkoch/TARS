package imap

import (
	"testing"
)

func TestEhNota(t *testing.T) {
	cfg := map[string]string{"notas.marcador": "[TARS]", "notas.remetente": "eu@exemplo.com"}
	ok := Campos{Assunto: "[TARS] ideia", DeEndereco: "eu@exemplo.com"}
	if !ehNota(ok, cfg) {
		t.Fatal("deveria ser nota")
	}
	minusculo := Campos{Assunto: "[tars] ideia", DeEndereco: "eu@exemplo.com"}
	if !ehNota(minusculo, cfg) {
		t.Fatal("marcador minúsculo deveria funcionar")
	}
	outro := Campos{Assunto: "[TARS] ideia", DeEndereco: "outro@exemplo.com"}
	if !ehNota(outro, cfg) {
		t.Fatal("qualquer remetente com marcador vira nota (decisão do dono)")
	}
	vazio := Campos{Assunto: "[TARS] ideia", DeEndereco: ""}
	if !ehNota(vazio, map[string]string{}) {
		t.Fatal("sem remetente configurado também vira nota")
	}
	semMarcador := Campos{Assunto: "ideia", DeEndereco: "eu@exemplo.com"}
	if ehNota(semMarcador, cfg) {
		t.Fatal("sem marcador não é nota")
	}
}

func TestBuscarItemConversa(t *testing.T) {
	db := bancoMemoria(t)
	tx, _ := db.Begin()
	_, _ = tx.Exec(`INSERT INTO email(pasta, uidvalidity, uid, message_id, sincronizado_em, data) VALUES ('INBOX', 1, 1, 'orig@e', ?, ?)`, agora(), agora())
	res, _ := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('email','imap','msg:orig@e','t','concluido',?,?,?,?)`, agora(), agora(), agora(), agora())
	itemID, _ := res.LastInsertId()
	var emailID int64
	_ = tx.QueryRow(`SELECT id FROM email WHERE message_id = 'orig@e'`).Scan(&emailID)
	_, _ = tx.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, itemID, emailID)
	tx.Commit()

	tx2, _ := db.Begin()
	achou := buscarItemConversa(tx2, []string{"resposta@e", "orig@e"})
	if achou != itemID {
		t.Fatalf("In-Reply-To não anexou: %d", achou)
	}
	achou2 := buscarItemConversa(tx2, []string{"orig@e"})
	if achou2 != itemID {
		t.Fatalf("References não anexou: %d", achou2)
	}
	tx2.Rollback()
	if got := buscarItemConversa(nilTx(t, db), []string{"nada@e"}); got != 0 {
		t.Fatalf("sem conversa deveria ser 0, veio %d", got)
	}
}
