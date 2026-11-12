package imap

import (
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

func TestDividirPastas(t *testing.T) {
	if p := dividirPastas(""); len(p) != 1 || p[0] != "INBOX" {
		t.Fatalf("vazio = %v", p)
	}
	if p := dividirPastas("A, B ,,C"); len(p) != 3 {
		t.Fatalf("lista = %v", p)
	}
}

func TestSincronizarAgoraSemConfig(t *testing.T) {
	keyring.MockInit()
	db := bancoMemoria(t)
	s := Novo(db, nil)
	if err := s.SincronizarAgora(); err == nil {
		t.Fatal("sem host deveria falhar")
	}
	if err := s.SincronizarAgora(); !strings.Contains(err.Error(), "configure o e-mail") {
		t.Fatalf("erro = %v", err)
	}
	if _, err := db.Exec(`UPDATE config SET valor = 'h' WHERE chave = 'imap.host'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE config SET valor = 'u' WHERE chave = 'imap.usuario'`); err != nil {
		t.Fatal(err)
	}
	if err := s.SincronizarAgora(); !strings.Contains(err.Error(), "configure o e-mail") {
		t.Fatalf("sem senha = %v", err)
	}
}

func TestMilhar(t *testing.T) {
	if milhar(5) != "5" || milhar(1234) != "1.234" || milhar(1234567) != "1.234.567" {
		t.Fatalf("milhar: %s %s %s", milhar(5), milhar(1234), milhar(1234567))
	}
}

func TestTestarConexaoInvalida(t *testing.T) {
	cfg := map[string]string{
		"imap.host": "invalid.invalid", "imap.porta": "1", "imap.tls": "implicito",
		"imap.usuario": "u", "imap.pastas": "INBOX",
	}
	if _, err := Testar(cfg, "x"); err == nil {
		t.Fatal("host inválido deveria falhar")
	}
}

func TestFiltrosENotas(t *testing.T) {
	db := bancoMemoria(t)
	tx := nilTx(t, db)
	if casaFiltro(tx, "de", "qualquer coisa") {
		t.Fatal("sem filtros não casa")
	}
	tx.Rollback()
	db.Exec(`INSERT INTO filtro_ignorar(campo, padrao) VALUES ('assunto', 'newsletter')`)
	tx2 := nilTx(t, db)
	if !casaFiltro(tx2, "assunto", "Newsletter semanal") {
		t.Fatal("deveria casar")
	}
	tx2.Rollback()
	c := Campos{Assunto: "[TARS] t", DeEndereco: "EU@EXEMPLO.COM"}
	cfg := map[string]string{"notas.marcador": "", "notas.remetente": "eu@exemplo.com"}
	if !ehNota(c, cfg) {
		t.Fatal("marcador padrão deveria funcionar")
	}
}

func TestProcessarRamos(t *testing.T) {
	db := bancoMemoria(t)
	s := Novo(db, nil)
	cfg := cfgSync()
	falsa := novaFalsa(7)
	falsa.msgs = append(falsa.msgs, &msgFalsa{uid: 1, flags: "", data: time.Now(),
		corpo: []byte("From: Eu <eu@exemplo.com>\r\nTo: eu@exemplo.com\r\nSubject: [TARS]\r\nDate: " + time.Now().Format("Mon, 02 Jan 2006 15:04:05 -0700") + "\r\nMessage-ID: <dup@e>\r\nContent-Type: text/plain\r\n\r\n\r\n")})
	falsa.proximo = 2
	syncCom(t, s, falsa, cfg)
	if n := syncCom(t, s, falsa, cfg); n != 0 {
		t.Fatalf("nota duplicada deveria dar 0 novos, veio %d", n)
	}
	var tipo string
	_ = db.QueryRow(`SELECT tipo FROM item`).Scan(&tipo)
	if tipo != "nota" {
		t.Fatalf("tipo = %s", tipo)
	}

	db.Exec(`INSERT INTO filtro_ignorar(campo, padrao) VALUES ('assunto', 'promo')`)
	falsa2 := novaFalsa(8)
	falsa2.anexar("Promo imperdível", "compre", "", time.Now())
	syncCom(t, s, falsa2, cfg)
	var ign int
	_ = db.QueryRow(`SELECT ignorado FROM email WHERE assunto LIKE '%Promo%'`).Scan(&ign)
	if ign != 1 {
		t.Fatal("filtro deveria ignorar")
	}
	var itens int
	_ = db.QueryRow(`SELECT COUNT(*) FROM item WHERE titulo LIKE '%Promo%'`).Scan(&itens)
	if itens != 0 {
		t.Fatal("filtrado não cria item")
	}

	cfgOff := cfgSync()
	cfgOff["imap.respondido_conclui"] = "false"
	cfgOff["imap.removido_conclui"] = "false"
	falsa3 := novaFalsa(9)
	falsa3.anexar("Nada", "x", "", time.Now())
	syncCom(t, s, falsa3, cfgOff)

	grande := &msgFalsa{uid: 5, flags: "", data: time.Now(),
		corpo: []byte("From: a@e\r\nSubject: g\r\nMessage-ID: <g5@e>\r\nContent-Type: text/plain\r\n\r\n" + string(make([]byte, tamanhoMaxCorpo+10)) + "\r\n")}
	falsa4 := novaFalsa(10)
	falsa4.msgs = append(falsa4.msgs, grande)
	falsa4.proximo = 6
	syncCom(t, s, falsa4, cfg)
	var corpo string
	_ = db.QueryRow(`SELECT corpo_texto FROM email WHERE message_id = 'g5@e'`).Scan(&corpo)
	if corpo != "[mensagem grande, abra no Expresso]" {
		t.Fatalf("corpo grande = %d chars", len(corpo))
	}

	if !ehNota(Campos{Assunto: "[TARS] x", DeEndereco: "outro@e"}, cfg) {
		t.Fatal("qualquer remetente com marcador vira nota")
	}
}
