package imap

import (
	"context"
	"fmt"
	"strings"
	"testing"

	gimap "github.com/emersion/go-imap/v2"
)

type organizadorFalso struct {
	*escritorFalso
	passos   []string
	lidos    [][]uint32
	erroLido error
	pastas   []*gimap.ListData
}

func (e *organizadorFalso) PastaOrganizacao(acao, nome string) (string, error) {
	return escolherPastaOrganizacao(e.pastas, acao, nome)
}
func (e *organizadorFalso) MarcarLidos(uids []uint32) error {
	e.passos = append(e.passos, "lido")
	e.lidos = append(e.lidos, append([]uint32(nil), uids...))
	return e.erroLido
}
func (e *organizadorFalso) Mover(uids []uint32, destino string) (Movidos, error) {
	e.passos = append(e.passos, "move")
	return e.escritorFalso.Mover(uids, destino)
}
func novoOrganizadorFalso(destino string) *organizadorFalso {
	return &organizadorFalso{escritorFalso: &escritorFalso{move: true, lixeira: destino, uidvalidity: map[string]uint32{"INBOX": 7}}, pastas: []*gimap.ListData{{Mailbox: destino}}}
}
func usarOrganizador(t *testing.T, e *organizadorFalso) {
	t.Helper()
	antigo := abrirEscritor
	abrirEscritor = func(map[string]string) (Escritor, error) { return e, nil }
	t.Cleanup(func() { abrirEscritor = antigo })
}
func TestArquivarMarcaLidoAntesDoMoveEPreservaFlags(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11, 12)
	db.Exec(`UPDATE email SET flags='\Answered personalizada'`)
	e := novoOrganizadorFalso("INBOX/Arquivo Geral")
	usarOrganizador(t, e)
	lote, err := PrepararLote(db, []int64{id})
	if err != nil {
		t.Fatal(err)
	}
	res, err := OrganizarItens(context.Background(), db, nil, []int64{id}, lote.Assinatura(), "arquivar")
	if err != nil {
		t.Fatal(err)
	}
	if res.Movidos != 2 || res.Itens != 1 || strings.Join(e.passos, ",") != "lido,move" || len(e.lidos) != 1 || len(e.lidos[0]) != 2 {
		t.Fatal(res, e.passos, e.lidos)
	}
	var estado string
	db.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado)
	if estado != "concluido" {
		t.Fatal(estado)
	}
	var flags string
	db.QueryRow(`SELECT flags FROM email LIMIT 1`).Scan(&flags)
	if flags != `\Answered personalizada \Seen` {
		t.Fatal("flags perdidas", flags)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo='email_arquivado'`).Scan(&n)
	if n != 2 {
		t.Fatal("histórico de arquivo", n)
	}
	var acao string
	var lido bool
	db.QueryRow(`SELECT acao,lido FROM lixeira_operacao`).Scan(&acao, &lido)
	if acao != "arquivar" || !lido {
		t.Fatal(acao, lido)
	}
}
func TestSpamNaoAlteraFlagsEDescarta(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11)
	db.Exec(`UPDATE email SET flags='\Flagged'`)
	e := novoOrganizadorFalso("INBOX/Spam")
	usarOrganizador(t, e)
	lote, _ := PrepararLote(db, []int64{id})
	res, err := OrganizarItens(context.Background(), db, nil, []int64{id}, lote.Assinatura(), "spam")
	if err != nil {
		t.Fatal(err)
	}
	if res.Itens != 1 || len(e.lidos) != 0 || strings.Join(e.passos, ",") != "move" {
		t.Fatal(res, e.passos)
	}
	var estado, flags string
	db.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado)
	db.QueryRow(`SELECT flags FROM email`).Scan(&flags)
	if estado != "descartado" || flags != `\Flagged` {
		t.Fatal(estado, flags)
	}
}
func TestArquivoRespeitaDestinoEscolhido(t *testing.T) {
	pastas := []*gimap.ListData{{Mailbox: "INBOX/Archive", Attrs: []gimap.MailboxAttr{gimap.MailboxAttrArchive}}, {Mailbox: "INBOX/Arquivo Geral"}}
	destino, err := escolherPastaOrganizacao(pastas, "arquivar", "")
	if err != nil || destino != "INBOX/Arquivo Geral" {
		t.Fatal(destino, err)
	}
	if _, err = escolherPastaOrganizacao(pastas, "arquivar", "Ausente"); err == nil {
		t.Fatal("trocou destino sem autorização")
	}
}
func TestArquivarRecusaSemEfeitosAntesDeValidar(t *testing.T) {
	for _, caso := range []string{"assinatura", "foco", "move", "pasta"} {
		t.Run(caso, func(t *testing.T) {
			db := bancoLixeira(t)
			id := novoEmail(t, db, "INBOX", 7, 11)
			e := novoOrganizadorFalso("INBOX/Arquivo Geral")
			usarOrganizador(t, e)
			lote, _ := PrepararLote(db, []int64{id})
			assinatura := lote.Assinatura()
			switch caso {
			case "assinatura":
				assinatura = "alterada"
			case "foco":
				db.Exec(`UPDATE item SET estado='no_foco'`)
			case "move":
				e.move = false
			case "pasta":
				e.pastas = nil
			}
			if _, err := OrganizarItens(context.Background(), db, nil, []int64{id}, assinatura, "arquivar"); err == nil {
				t.Fatal("aceitou", caso)
			}
			if len(e.passos) != 0 {
				t.Fatal("escreveu antes das validações", e.passos)
			}
		})
	}
}
func TestFalhaDoStoreNaoMove(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11)
	e := novoOrganizadorFalso("INBOX/Arquivo Geral")
	e.erroLido = fmt.Errorf("STORE recusado")
	usarOrganizador(t, e)
	lote, _ := PrepararLote(db, []int64{id})
	res, err := OrganizarItens(context.Background(), db, nil, []int64{id}, lote.Assinatura(), "arquivar")
	if err != nil || len(res.Falhas) == 0 || strings.Join(e.passos, ",") != "lido" {
		t.Fatal(res, err, e.passos)
	}
	var estado string
	db.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado)
	if estado != "novo" {
		t.Fatal("escondeu item sem MOVE", estado)
	}
	if err = ReconciliarLixeira(db); err != nil {
		t.Fatal(err)
	}
	if len(e.passos) != 1 {
		t.Fatal("repetiu STORE")
	}
}
func TestReconciliaArquivoSemRepetirStoreOuMove(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 11)
	e := novoOrganizadorFalso("INBOX/Arquivo Geral")
	usarOrganizador(t, e)
	db.Exec(`CREATE TRIGGER falha_arquivo BEFORE INSERT ON evento WHEN NEW.tipo='email_arquivado' BEGIN SELECT RAISE(FAIL,'falha sintética'); END`)
	lote, _ := PrepararLote(db, []int64{id})
	_, err := OrganizarItens(context.Background(), db, nil, []int64{id}, lote.Assinatura(), "arquivar")
	if err == nil {
		t.Fatal("ignorou falha local")
	}
	db.Exec(`DROP TRIGGER falha_arquivo`)
	for i := 0; i < 2; i++ {
		if err = ReconciliarLixeira(db); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(e.passos, ",") != "lido,move" {
		t.Fatal("repetiu escrita", e.passos)
	}
	var estado string
	db.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado)
	if estado != "concluido" {
		t.Fatal("perdeu ação original", estado)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo='email_arquivado'`).Scan(&n)
	if n != 1 {
		t.Fatal("histórico duplicado", n)
	}
}
