package imap

import (
	"testing"
	"time"
)

func TestAuditoriaRespostaNoFocoNaoConcluiEscolha(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(7)
	falsa.anexar("Original", "corpo", "", time.Now().Add(-time.Hour))
	s := Novo(db, nil)
	syncCom(t, s, falsa, cfgSync())
	var id int64
	if err := db.QueryRow(`SELECT id FROM item LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE item SET estado='no_foco' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO dia(data,aberto_em) VALUES ('2026-11-14','2026-11-14T10:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO escolha(data,posicao,item_id,criado_em) VALUES ('2026-11-14',1,?,'2026-11-14T10:00:00Z')`, id); err != nil {
		t.Fatal(err)
	}
	falsa.msgs = append(falsa.msgs, &msgFalsa{uid: 2, data: time.Now(), corpo: []byte("From: colega@exemplo.com\r\nSubject: Re: Original\r\nMessage-ID: <resposta@exemplo.com>\r\nIn-Reply-To: <id1@e>\r\nContent-Type: text/plain\r\n\r\nAinda precisa revisar\r\n")})
	syncCom(t, s, falsa, cfgSync())
	var estado, resultado string
	if err := db.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COALESCE(resultado,'pendente') FROM escolha WHERE item_id=?`, id).Scan(&resultado); err != nil {
		t.Fatal(err)
	}
	if estado != "no_foco" || resultado != "pendente" {
		t.Fatalf("resposta recebida: item=%s escolha=%s; deveria continuar no_foco/pendente", estado, resultado)
	}
}

func TestAuditoriaRespostaReabreRespondido(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(7)
	uid := falsa.anexar("Original", "corpo", "", time.Now().Add(-time.Hour))
	s := Novo(db, nil)
	syncCom(t, s, falsa, cfgSync())
	falsa.marcar(uid, `\Answered`)
	syncCom(t, s, falsa, cfgSync())
	falsa.msgs = append(falsa.msgs, &msgFalsa{uid: 2, data: time.Now(), corpo: []byte("From: colega@exemplo.com\r\nSubject: Re: Original\r\nMessage-ID: <resposta@exemplo.com>\r\nIn-Reply-To: <id1@e>\r\nContent-Type: text/plain\r\n\r\nNova demanda\r\n")})
	syncCom(t, s, falsa, cfgSync())
	var estado string
	if err := db.QueryRow(`SELECT estado FROM item LIMIT 1`).Scan(&estado); err != nil {
		t.Fatal(err)
	}
	if estado != "triado" {
		t.Fatalf("item após nova resposta: %s; deveria reabrir para triado", estado)
	}
}
