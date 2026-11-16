package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
	"tars/internal/memoria"
)

func emailTeste(t *testing.T, s *Servidor, n int, de string) int64 {
	t.Helper()
	agora := dados.Agora()
	res, err := s.db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('email', 'imap', ?, 'Boletim semanal', 'novo', ?, ?, ?, ?)`, fmt.Sprintf("hab-%d", n), agora, agora, agora, agora)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	r, err := s.db.Exec(`INSERT INTO email(pasta, uidvalidity, uid, de, assunto, data, sincronizado_em) VALUES ('INBOX', 1, ?, ?, 'Boletim', ?, ?)`, 9000+n, de, agora, agora)
	if err != nil {
		t.Fatal(err)
	}
	eid, _ := r.LastInsertId()
	s.db.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, id, eid)
	return id
}

// O hábito aparece onde se aplica, uma vez; aprovado, só sugere o botão.
func TestHabitoNaEntradaENaMemoria(t *testing.T) {
	s := servidorFluxo(t)
	rep := itens.Novo(s.db)
	for i := 0; i < 12; i++ {
		id := emailTeste(t, s, i, "Boletim <boletim@exemplo.invalid>")
		if err := rep.MudarEstado(id, "descartado", "usuario", "{}", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := memoria.Ciclo(s.db, time.Now().Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	b := chama(t, s, "GET", "/memoria", nil, false).Body.String()
	if !strings.Contains(b, "Você descarta os e-mails de boletim@exemplo.invalid.") || !strings.Contains(b, "Aplicar sempre") {
		t.Fatalf("aba Hábitos: %s", b)
	}
	novo := emailTeste(t, s, 99, "boletim@exemplo.invalid")
	rev := chama(t, s, "GET", fmt.Sprintf("/triagem/%d/revisao", novo), nil, true).Body.String()
	if !strings.Contains(rev, "Aprendi:") {
		t.Fatalf("sem proposta na Entrada: %s", rev)
	}
	var hid int64
	s.db.QueryRow(`SELECT id FROM habito WHERE campo = 'remetente'`).Scan(&hid)
	ok := chama(t, s, "POST", fmt.Sprintf("/memoria/habito/%d/aplicar", hid), nil, true).Body.String()
	if !strings.Contains(ok, "Combinado") {
		t.Fatalf("aplicar: %s", ok)
	}
	rev = chama(t, s, "GET", fmt.Sprintf("/triagem/%d/revisao", novo), nil, true).Body.String()
	if strings.Contains(rev, "Aprendi:") || !strings.Contains(rev, `class="chip habito"`) {
		t.Fatalf("depois de aplicar: %s", rev)
	}
	var estado string
	s.db.QueryRow(`SELECT estado FROM item WHERE id = ?`, novo).Scan(&estado)
	if estado != "novo" {
		t.Fatalf("o hábito agiu sozinho: %s", estado)
	}
	// Pausar tudo tira a dica.
	chama(t, s, "POST", "/memoria/pausa", map[string][]string{"pausar": {"1"}}, false)
	rev = chama(t, s, "GET", fmt.Sprintf("/triagem/%d/revisao", novo), nil, true).Body.String()
	if strings.Contains(rev, `class="chip habito"`) {
		t.Fatal("com a memória pausada a dica continuou")
	}
}

// Auditoria 16/11/2026, problema 09: "Agora não" tira a proposta de "Para
// você decidir" e mostra até quando ela ficou adiada.
func TestHabitoAdiadoApareceComData(t *testing.T) {
	s := servidorFluxo(t)
	rep := itens.Novo(s.db)
	for i := 0; i < 12; i++ {
		id := emailTeste(t, s, i, "Boletim <boletim@exemplo.invalid>")
		if err := rep.MudarEstado(id, "descartado", "usuario", "{}", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := memoria.Ciclo(s.db, time.Now().Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	var hid int64
	s.db.QueryRow(`SELECT id FROM habito WHERE campo = 'remetente'`).Scan(&hid)
	chama(t, s, "POST", fmt.Sprintf("/memoria/habito/%d/depois", hid), url.Values{"volta": {"lista"}}, true)
	b := chama(t, s, "GET", "/memoria", nil, false).Body.String()
	if !strings.Contains(b, "Adiados por você") || !strings.Contains(b, "Adiado até") {
		t.Fatalf("o hábito adiado devia aparecer à parte, com a data: %s", b)
	}
	ini, fim := strings.Index(b, `id="h-propostos"`), strings.Index(b, `id="h-adiados"`)
	alvo := fmt.Sprintf(`id="habito-%d"`, hid)
	if ini < 0 || fim < ini || strings.Contains(b[ini:fim], alvo) || !strings.Contains(b[fim:], alvo) {
		t.Errorf("o hábito adiado devia sair de Para você decidir e ir para Adiados")
	}
}
