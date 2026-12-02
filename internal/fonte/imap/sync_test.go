package imap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	gimap "github.com/emersion/go-imap/v2"
)

type msgFalsa struct {
	uid   uint32
	flags string
	data  time.Time
	corpo []byte
}

type conexaoFalsa struct {
	validity uint32
	msgs     []*msgFalsa
	proximo  uint32
}

func novaFalsa(validity uint32) *conexaoFalsa {
	return &conexaoFalsa{validity: validity, proximo: 1}
}

func (c *conexaoFalsa) anexar(assunto, corpo string, flags string, data time.Time) uint32 {
	uid := c.proximo
	c.proximo++
	m := &msgFalsa{uid: uid, flags: flags, data: data,
		corpo: []byte("From: chefe@exemplo.com\r\nTo: eu@exemplo.com\r\nSubject: " + assunto + "\r\nDate: " + data.Format(time.RFC1123Z) + "\r\nMessage-ID: <id" + fmt.Sprint(uid) + "@e>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + corpo + "\r\n")}
	c.msgs = append(c.msgs, m)
	return uid
}

func (c *conexaoFalsa) Selecionar(pasta string) (uint32, error) { return c.validity, nil }

func (c *conexaoFalsa) BuscarNovos(pasta string, desde time.Time, aposUID uint32) ([]uint32, error) {
	var out []uint32
	for _, m := range c.msgs {
		if m.uid > aposUID && (desde.IsZero() || !m.data.Before(desde)) {
			out = append(out, m.uid)
		}
	}
	return out, nil
}

func (c *conexaoFalsa) BuscarTodos(pasta string) ([]uint32, error) {
	var out []uint32
	for _, m := range c.msgs {
		out = append(out, m.uid)
	}
	return out, nil
}

func (c *conexaoFalsa) BuscarMetadados(uids []uint32) ([]metaMsg, error) {
	quer := map[uint32]bool{}
	for _, u := range uids {
		quer[u] = true
	}
	var out []metaMsg
	for _, m := range c.msgs {
		if quer[m.uid] {
			out = append(out, metaMsg{UID: m.uid, Flags: m.flags, InternalDate: m.data, Tamanho: uint32(len(m.corpo))})
		}
	}
	return out, nil
}

func (c *conexaoFalsa) BuscarCorpo(pasta string, uid, tamanho uint32) ([]byte, error) {
	for _, m := range c.msgs {
		if m.uid == uid {
			if tamanho == 0 {
				parte := m.corpo
				if i := strings.Index(string(parte), "\r\n\r\n"); i >= 0 {
					return parte[:i], nil
				}
				return parte, nil
			}
			return m.corpo, nil
		}
	}
	return nil, fmt.Errorf("uid %d sumiu", uid)
}

func (c *conexaoFalsa) BuscarFlags(uids []uint32) (map[uint32]string, error) {
	quer := map[uint32]bool{}
	for _, u := range uids {
		quer[u] = true
	}
	out := map[uint32]string{}
	for _, m := range c.msgs {
		if quer[m.uid] {
			out[m.uid] = m.flags
		}
	}
	return out, nil
}

func (c *conexaoFalsa) Fechar() error { return nil }

func (c *conexaoFalsa) marcar(uid uint32, flag string) {
	for _, m := range c.msgs {
		if m.uid == uid && !strings.Contains(m.flags, flag) {
			m.flags = strings.TrimSpace(m.flags + " " + flag)
		}
	}
}

func (c *conexaoFalsa) remover(uid uint32) {
	var resto []*msgFalsa
	for _, m := range c.msgs {
		if m.uid != uid {
			resto = append(resto, m)
		}
	}
	c.msgs = resto
}

func cfgSync() map[string]string {
	return map[string]string{
		"imap.usuario": "eu", "imap.pastas": "INBOX", "imap.dias_iniciais": "30",
		"imap.respondido_conclui": "true", "imap.removido_conclui": "true",
		"notas.marcador": "[TARS]", "notas.remetente": "eu@exemplo.com",
	}
}

func syncCom(t *testing.T, s *Sincronizador, c *conexaoFalsa, cfg map[string]string) int {
	t.Helper()
	novos, err := s.sincronizarPasta(c, cfg, "INBOX", false)
	if err != nil {
		t.Fatal(err)
	}
	return novos
}

func TestSyncPrimeiraEIncremental(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(42)
	falsa.anexar("Primeiro", "corpo um", "", time.Now().Add(-time.Hour))
	falsa.anexar("Segundo", "corpo dois", "", time.Now().Add(-time.Hour))
	s := Novo(db, nil)
	cfg := cfgSync()
	syncCom(t, s, falsa, cfg)
	falsa.validity = 99
	falsa2 := novaFalsa(99)
	falsa2.anexar("Novo", "corpo novo", "", time.Now())
	_ = falsa
	if n := syncCom(t, s, falsa2, cfg); n != 1 {
		t.Fatalf("validity novo: %d novos, queria 1", n)
	}
}

func TestSyncRespondidoConclui(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(7)
	uid := falsa.anexar("Responder", "corpo", "", time.Now())
	s := Novo(db, nil)
	cfg := cfgSync()
	syncCom(t, s, falsa, cfg)
	falsa.marcar(uid, string(gimap.FlagAnswered))
	syncCom(t, s, falsa, cfg)
	var estado string
	_ = db.QueryRow(`SELECT estado FROM item LIMIT 1`).Scan(&estado)
	if estado != "concluido" {
		t.Fatalf("respondido deveria concluir, estado=%s", estado)
	}
	for _, m := range falsa.msgs {
		if strings.Contains(m.flags, `\Seen`) {
			t.Fatalf("Seen apareceu no servidor")
		}
	}
}

func TestSyncRemovidoConclui(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(7)
	uid := falsa.anexar("Saiu", "corpo", "", time.Now())
	s := Novo(db, nil)
	cfg := cfgSync()
	syncCom(t, s, falsa, cfg)
	falsa.remover(uid)
	syncCom(t, s, falsa, cfg)
	var estado string
	_ = db.QueryRow(`SELECT estado FROM item LIMIT 1`).Scan(&estado)
	if estado != "concluido" {
		t.Fatalf("removido deveria concluir, estado=%s", estado)
	}
	var removido int
	_ = db.QueryRow(`SELECT removido FROM email LIMIT 1`).Scan(&removido)
	if removido != 1 {
		t.Fatalf("e-mail deveria estar marcado removido")
	}
}

func TestSyncMensagemGrande(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(7)
	grande := strings.Repeat("x", tamanhoMaxCorpo+100)
	falsa.anexar("Grande", grande, "", time.Now())
	s := Novo(db, nil)
	cfg := cfgSync()
	if n := syncCom(t, s, falsa, cfg); n != 1 {
		t.Fatalf("grande: %d novos, queria 1", n)
	}
	var corpo string
	_ = db.QueryRow(`SELECT corpo_texto FROM email LIMIT 1`).Scan(&corpo)
	if corpo != "[mensagem grande, abra no Expresso]" {
		t.Fatalf("corpo grande não isolado: %d chars", len(corpo))
	}
}

func TestSyncRespostaAnexaEConcluidoVolta(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(7)
	falsa.anexar("Original", "corpo", "", time.Now().Add(-2*time.Hour))
	s := Novo(db, nil)
	cfg := cfgSync()
	syncCom(t, s, falsa, cfg)
	var itemID int64
	_ = db.QueryRow(`SELECT id FROM item LIMIT 1`).Scan(&itemID)
	_, _ = db.Exec(`UPDATE item SET estado = 'concluido' WHERE id = ?`, itemID)
	var msgID string
	_ = db.QueryRow(`SELECT message_id FROM email LIMIT 1`).Scan(&msgID)
	resposta := &msgFalsa{uid: 99, flags: "", data: time.Now(),
		corpo: []byte("From: chefe@exemplo.com\r\nTo: eu@exemplo.com\r\nSubject: Re: Original\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <resp@e>\r\nIn-Reply-To: <" + msgID + ">\r\nContent-Type: text/plain\r\n\r\nresposta\r\n")}
	falsa.msgs = append(falsa.msgs, resposta)
	falsa.proximo = 100
	syncCom(t, s, falsa, cfg)
	var estado string
	_ = db.QueryRow(`SELECT estado FROM item WHERE id = ?`, itemID).Scan(&estado)
	if estado != "triado" {
		t.Fatalf("resposta deveria reabrir para triado, veio %s", estado)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM item`).Scan(&n)
	if n != 1 {
		t.Fatalf("resposta não deveria criar item novo, total=%d", n)
	}
}

func TestSyncNotaPorEmail(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(7)
	falsa.msgs = append(falsa.msgs, &msgFalsa{uid: 1, flags: "", data: time.Now(),
		corpo: []byte("From: Eu <eu@exemplo.com>\r\nTo: eu@exemplo.com\r\nSubject: [TARS] comprar pilhas\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <nota1@e>\r\nContent-Type: text/plain\r\n\r\nlista\r\n")})
	falsa.proximo = 2
	s := Novo(db, nil)
	cfg := cfgSync()
	syncCom(t, s, falsa, cfg)
	var tipo, titulo, fonte string
	_ = db.QueryRow(`SELECT tipo, titulo, fonte FROM item LIMIT 1`).Scan(&tipo, &titulo, &fonte)
	if tipo != "nota" || fonte != "notas" {
		t.Fatalf("tipo=%s fonte=%s, queria nota/notas", tipo, fonte)
	}
	if titulo != "comprar pilhas" {
		t.Fatalf("titulo=%q", titulo)
	}
}

// As mensagens permanecem na caixa: a falha é só uma leitura temporária.
type conexaoComFalha struct {
	*conexaoFalsa
	falharUID uint32
}

func (c *conexaoComFalha) BuscarCorpo(pasta string, uid, tamanho uint32) ([]byte, error) {
	if c.falharUID == uid {
		c.falharUID = 0
		return nil, fmt.Errorf("falha temporária")
	}
	return c.conexaoFalsa.BuscarCorpo(pasta, uid, tamanho)
}
func TestSyncRetomaNoUIDQueFalhouAposReabrir(t *testing.T) {
	db := bancoMemoria(t)
	f := novaFalsa(1)
	for i := 0; i < 3; i++ {
		f.anexar(fmt.Sprint(i), "corpo", "", time.Now())
	}
	c := &conexaoComFalha{conexaoFalsa: f, falharUID: 2}
	if n, err := Novo(db, nil).sincronizarPasta(c, cfgSync(), "INBOX", false); n != 1 || err == nil {
		t.Fatalf("primeiro ciclo: %d, %v", n, err)
	}
	var cursor int
	db.QueryRow(`SELECT ultimo_uid FROM imap_estado WHERE pasta='INBOX'`).Scan(&cursor)
	if cursor != 1 {
		t.Fatalf("cursor ultrapassou falha: %d", cursor)
	}
	if n, err := Novo(db, nil).sincronizarPasta(c, cfgSync(), "INBOX", false); n != 2 || err != nil {
		t.Fatalf("retomada: %d, %v", n, err)
	}
	var total int
	db.QueryRow(`SELECT COUNT(*) FROM email`).Scan(&total)
	if total != 3 {
		t.Fatalf("mensagens: %d", total)
	}
}
func TestSyncManualRecuperaEmailAntigoSemRebobinarCursor(t *testing.T) {
	db := bancoMemoria(t)
	s := Novo(db, nil)
	f := novaFalsa(7)
	agora := time.Now()
	f.anexar("Fora da primeira leitura", "lote antigo", "", agora.AddDate(0, 0, -45))
	f.anexar("Já lido pelo TARS", "lote recente", "", agora)
	cfg := cfgSync()
	if n := syncCom(t, s, f, cfg); n != 1 {
		t.Fatalf("carga inicial leu %d mensagens", n)
	}
	cfg["imap.dias_iniciais"] = "60"
	if n := syncCom(t, s, f, cfg); n != 0 {
		t.Fatalf("sincronização periódica releu %d mensagens", n)
	}
	for _, espera := range []int{1, 0} {
		if n, err := s.sincronizarPasta(f, cfg, "INBOX", true); err != nil || n != espera {
			t.Fatalf("conferência da janela = %d, %v; esperado %d", n, err, espera)
		}
		var cursor int
		if err := db.QueryRow(`SELECT ultimo_uid FROM imap_estado WHERE pasta='INBOX'`).Scan(&cursor); err != nil || cursor != 2 {
			t.Fatalf("cursor = %d, %v", cursor, err)
		}
	}
	f.anexar("Mensagem seguinte", "normal", "", agora)
	if n := syncCom(t, s, f, cfg); n != 1 {
		t.Fatalf("sincronização seguinte trouxe %d mensagens", n)
	}
}

func TestSyncManualAnexaHistoricoSemReabrirConversa(t *testing.T) {
	db := bancoMemoria(t)
	s := Novo(db, nil)
	f := novaFalsa(7)
	agora := time.Now()
	f.anexar("Original", "primeira mensagem", "", agora.AddDate(0, 0, -45))
	f.anexar("Uma resposta antiga", "segunda mensagem", "", agora.AddDate(0, 0, -40))
	f.anexar("Última resposta", "terceira mensagem", "", agora)
	for _, k := range []int{1, 2} {
		f.msgs[k].corpo = []byte(strings.Replace(string(f.msgs[k].corpo), "Subject:", "In-Reply-To: <id1@e>\r\nSubject:", 1))
	}
	cfg := cfgSync()
	if n := syncCom(t, s, f, cfg); n != 1 {
		t.Fatalf("esperava começar só com a resposta recente, recebeu %d", n)
	}
	if _, err := db.Exec(`UPDATE item SET estado='concluido', ultimo_movimento='2026-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	cfg["imap.dias_iniciais"] = "60"
	if n, err := s.sincronizarPasta(f, cfg, "INBOX", true); err != nil || n != 2 {
		t.Fatalf("histórico: %d, %v", n, err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM item_email ie JOIN item i ON ie.item_id=i.id
		WHERE i.estado='concluido' AND i.ultimo_movimento='2026-01-01T00:00:00Z'`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("o histórico deve pertencer à mesma conversa já concluída: %d, %v", n, err)
	}
}

func TestSyncReiniciaCursorAoMudarUIDValidity(t *testing.T) {
	db := bancoMemoria(t)
	db.Exec(`INSERT INTO imap_estado(pasta,uidvalidity,ultimo_uid) VALUES('INBOX',1,100)`)
	f := novaFalsa(2)
	f.anexar("A", "corpo", "", time.Now())
	s := Novo(db, nil)
	syncCom(t, s, f, cfgSync())
	f.anexar("B", "corpo", "", time.Now())
	if n := syncCom(t, s, f, cfgSync()); n != 1 {
		t.Fatalf("nova mensagem ignorada: %d", n)
	}
	var cursor int
	db.QueryRow(`SELECT ultimo_uid FROM imap_estado`).Scan(&cursor)
	if cursor != 2 {
		t.Fatalf("cursor antigo: %d", cursor)
	}
}

type conexaoSemFlags struct{ *conexaoFalsa }

func (c *conexaoSemFlags) BuscarFlags([]uint32) (map[uint32]string, error) {
	return nil, fmt.Errorf("flags indisponíveis")
}
func TestFalhaDeFlagsNaoViraSyncBemSucedida(t *testing.T) {
	db := bancoMemoria(t)
	f := novaFalsa(1)
	f.anexar("A", "corpo", "", time.Now())
	s := Novo(db, nil)
	if _, err := s.sincronizarPasta(&conexaoSemFlags{f}, cfgSync(), "INBOX", false); err == nil {
		t.Fatal("falha de flags ignorada")
	}
	if n := syncCom(t, s, f, cfgSync()); n != 0 {
		t.Fatalf("mensagem já gravada foi repetida: %d", n)
	}
}

type conexaoInterrompivel struct {
	*conexaoFalsa
	interrompida bool
}

func (c *conexaoInterrompivel) Interromper() error { c.interrompida = true; return nil }
func TestCancelarSyncInterrompeTransporteENaoAbreOutro(t *testing.T) {
	s := Novo(bancoMemoria(t), nil)
	c := &conexaoInterrompivel{conexaoFalsa: novaFalsa(1)}
	s.ativa = c
	s.Cancelar()
	if !c.interrompida {
		t.Fatal("I/O não foi interrompido")
	}
	if err := s.SincronizarAgora(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// A pasta de enviados só guarda o e-mail (para reconhecer respostas): não cria item.
func TestSyncEnviadosNaoCriaItem(t *testing.T) {
	db := bancoMemoria(t)
	falsa := novaFalsa(5)
	falsa.anexar("Enviado por mim", "corpo", "", time.Now().Add(-time.Hour))
	s := Novo(db, nil)
	cfg := cfgSync()
	cfg["imap.enviados"] = "Enviados"
	if n, err := s.sincronizarPasta(falsa, cfg, "Enviados", false); err != nil || n != 1 {
		t.Fatalf("enviados: %d %v", n, err)
	}
	var itens, ignorados int
	_ = db.QueryRow(`SELECT COUNT(*) FROM item`).Scan(&itens)
	_ = db.QueryRow(`SELECT COUNT(*) FROM email WHERE pasta = 'Enviados' AND ignorado = 1`).Scan(&ignorados)
	if itens != 0 || ignorados != 1 {
		t.Fatalf("itens=%d ignorados=%d, queria 0 e 1", itens, ignorados)
	}
}
