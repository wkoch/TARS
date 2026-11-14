package imap

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAuditoriaFalhaEventoLixeira(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11)
	e := &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}}
	usarEscritor(t, e)
	if _, err := db.Exec(`CREATE TRIGGER auditoria_recusa_evento BEFORE INSERT ON evento WHEN NEW.tipo = 'email_lixeira' BEGIN SELECT RAISE(FAIL, 'falha de auditoria simulada'); END`); err != nil {
		t.Fatal(err)
	}
	res, err := moverItensConfirmados(context.Background(), db, nil, []int64{id})
	var eventos, removidos int
	if err := db.QueryRow(`SELECT count(*) FROM evento WHERE tipo = 'email_lixeira'`).Scan(&eventos); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM email WHERE removido = 1`).Scan(&removidos); err != nil {
		t.Fatal(err)
	}
	t.Logf("retorno=%+v erro=%v eventos=%d removidos=%d moveIMAP=%v", res, err, eventos, removidos, e.movidos)
	if err == nil && len(res.Falhas) == 0 && eventos == 0 {
		t.Fatal("BUG: MOVE apresentado como sucesso sem o evento obrigatório")
	}
}

func TestAuditoriaFalhaMarcaLixeira(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11)
	e := &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}}
	usarEscritor(t, e)
	if _, err := db.Exec(`CREATE TRIGGER auditoria_recusa_marca BEFORE UPDATE OF removido ON email BEGIN SELECT RAISE(FAIL, 'falha de persistência simulada'); END`); err != nil {
		t.Fatal(err)
	}
	res, err := moverItensConfirmados(context.Background(), db, nil, []int64{id})
	var removidos int
	if err := db.QueryRow(`SELECT count(*) FROM email WHERE removido = 1`).Scan(&removidos); err != nil {
		t.Fatal(err)
	}
	t.Logf("retorno=%+v erro=%v removidos=%d moveIMAP=%v", res, err, removidos, e.movidos)
	if err == nil && len(res.Falhas) == 0 && removidos == 0 {
		t.Fatal("BUG: MOVE apresentado como sucesso mas mensagem continua ativa no banco")
	}
}

func TestReconciliarLixeiraSemRepetirMove(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11)
	e := &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}}
	usarEscritor(t, e)
	if _, err := db.Exec(`CREATE TRIGGER falha_evento BEFORE INSERT ON evento WHEN NEW.tipo='email_lixeira' BEGIN SELECT RAISE(FAIL,'falha'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := moverItensConfirmados(context.Background(), db, nil, []int64{id}); err == nil {
		t.Fatal("falha não propagada")
	}
	if _, err := db.Exec(`DROP TRIGGER falha_evento`); err != nil {
		t.Fatal(err)
	}
	if err := ReconciliarLixeira(db); err != nil {
		t.Fatal(err)
	}
	if err := ReconciliarLixeira(db); err != nil {
		t.Fatal(err)
	}
	var n int
	db.QueryRow(`SELECT count(*) FROM evento WHERE tipo='email_lixeira'`).Scan(&n)
	if n != 1 {
		t.Fatal("evento duplicado ou ausente", n)
	}
	if len(e.movidos["INBOX"]) != 1 {
		t.Fatal("MOVE repetido", e.movidos)
	}
}

func TestResultadoIncertoExigeConferenciaDoDono(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11)
	e := &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}}
	usarEscritor(t, e)
	alvos, _, err := alvosDe(db, []int64{id})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(alvos)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO lixeira_operacao(alvos,destino,estado,criado_em) VALUES (?,'Trash','preparada','x')`, string(b)); err != nil {
		t.Fatal(err)
	}
	if _, err := moverItensConfirmados(context.Background(), db, nil, []int64{id}); err == nil {
		t.Fatal("repetiu resultado incerto")
	}
	if len(e.movidos) != 0 {
		t.Fatal(e.movidos)
	}
	if err := ConfirmarResultadoLixeira(db, 1, true, 2); err == nil {
		t.Fatal("contagem incorreta")
	}
	if err := ConfirmarResultadoLixeira(db, 1, true, 1); err != nil {
		t.Fatal(err)
	}
	var estado string
	db.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado)
	if estado != "descartado" {
		t.Fatal(estado)
	}
}
