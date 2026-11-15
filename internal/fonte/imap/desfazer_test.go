package imap

import (
	"context"
	"strings"
	"testing"
	"time"

	"tars/internal/itens"
)

// Desfazer devolve as mensagens à pasta de onde saíram, com o UID novo,
// e o item volta ao estado anterior.
func TestDesfazerDevolveAOrigem(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11, 12)
	e := &escritorFalso{move: true, lixeira: "Trash", copyuid: true, origens: map[string]bool{"INBOX": true},
		uidvalidity: map[string]uint32{"INBOX": 7, "Trash": 9}}
	usarEscritor(t, e)
	res, err := moverItensConfirmados(context.Background(), db, nil, []int64{id})
	if err != nil || len(res.Operacoes) != 1 {
		t.Fatalf("mover: %v %+v", err, res)
	}
	volta, err := DesfazerMovimento(context.Background(), db, nil, res.Operacoes)
	if err != nil || len(volta.Falhas) != 0 {
		t.Fatalf("desfazer: %v %+v", err, volta)
	}
	if got := e.destinos[len(e.destinos)-1]; got != "INBOX" {
		t.Fatalf("devolveu para %q, queria INBOX", got)
	}
	if got := e.movidos["Trash"]; len(got) != 2 || got[0] < 1000 {
		t.Fatalf("devolveu os UIDs errados: %v", got)
	}
	var removidos, uvErrado int
	db.QueryRow(`SELECT COUNT(*) FROM email WHERE removido = 1`).Scan(&removidos)
	db.QueryRow(`SELECT COUNT(*) FROM email WHERE uidvalidity <> 7 OR uid < 1000`).Scan(&uvErrado)
	if removidos != 0 || uvErrado != 0 {
		t.Fatalf("e-mails: %d removidos, %d sem o UID novo", removidos, uvErrado)
	}
	var estado string
	db.QueryRow(`SELECT estado FROM item WHERE id = ?`, id).Scan(&estado)
	if estado != "novo" {
		t.Fatalf("item ficou %q, queria novo", estado)
	}
	var ev int
	db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'email_devolvido'`).Scan(&ev)
	if ev != 2 {
		t.Fatalf("eventos de devolução = %d", ev)
	}
	if _, err := DesfazerMovimento(context.Background(), db, nil, res.Operacoes); err == nil {
		t.Fatal("desfez a mesma ação duas vezes")
	}
}

func TestDesfazerRecusaSemNumeroOuForaDoTempo(t *testing.T) {
	db := bancoLixeira(t)
	// Servidor sem UIDPLUS: nada para desfazer.
	a := novoEmail(t, db, "INBOX", 7, 11)
	usarEscritor(t, &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}})
	res, err := moverItensConfirmados(context.Background(), db, nil, []int64{a})
	if err != nil || len(res.Operacoes) != 0 {
		t.Fatalf("sem COPYUID não devia oferecer desfazer: %v %+v", err, res)
	}
	// Fora da janela.
	b := novoEmail(t, db, "INBOX", 7, 20)
	e := &escritorFalso{move: true, lixeira: "Trash", copyuid: true, origens: map[string]bool{"INBOX": true}, uidvalidity: map[string]uint32{"INBOX": 7, "Trash": 9}}
	usarEscritor(t, e)
	res, err = moverItensConfirmados(context.Background(), db, nil, []int64{b})
	if err != nil || len(res.Operacoes) != 1 {
		t.Fatal(err)
	}
	velho := time.Now().Add(-itens.JanelaDesfazer - time.Minute).UTC().Format(time.RFC3339)
	db.Exec(`UPDATE lixeira_operacao SET criado_em = ?`, velho)
	if _, err := DesfazerMovimento(context.Background(), db, nil, res.Operacoes); err == nil || !strings.Contains(err.Error(), "tempo") {
		t.Fatalf("desfez fora da janela: %v", err)
	}
	if len(e.destinos) != 1 {
		t.Fatalf("moveu ao recusar: %v", e.destinos)
	}
}

// Arquivar e desfazer: a mensagem volta, o item reabre e o \Seen continua.
func TestDesfazerArquivarMantemLido(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11)
	o := novoOrganizadorFalso("INBOX/Arquivo Geral")
	o.copyuid = true
	o.origens = map[string]bool{"INBOX": true}
	o.uidvalidity["INBOX/Arquivo Geral"] = 5
	usarOrganizador(t, o)
	lote, _ := PrepararLote(db, []int64{id})
	res, err := OrganizarItens(context.Background(), db, nil, []int64{id}, lote.Assinatura(), "arquivar")
	if err != nil || len(res.Operacoes) != 1 {
		t.Fatalf("arquivar: %v %+v", err, res)
	}
	if _, err := DesfazerMovimento(context.Background(), db, nil, res.Operacoes); err != nil {
		t.Fatal(err)
	}
	var estado, flags string
	db.QueryRow(`SELECT estado FROM item WHERE id = ?`, id).Scan(&estado)
	db.QueryRow(`SELECT flags FROM email`).Scan(&flags)
	if estado != "novo" || !strings.Contains(flags, `\Seen`) {
		t.Fatalf("depois: estado %q, flags %q", estado, flags)
	}
	for _, p := range o.passos {
		if p != "lido" && p != "move" {
			t.Fatalf("passo inesperado %q", p)
		}
	}
}
