package memoria

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

func banco(t *testing.T) *sql.DB {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/teste.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

var seq int

// emailDe cria um item de e-mail novo, com uma mensagem na caixa.
func emailDe(t *testing.T, db *sql.DB, de string) int64 {
	t.Helper()
	seq++
	agora := dados.Agora()
	res, err := db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('email', 'imap', ?, 'boletim', 'novo', ?, ?, ?, ?)`, fmt.Sprintf("k%d", seq), agora, agora, agora, agora)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	r, err := db.Exec(`INSERT INTO email(pasta, uidvalidity, uid, de, assunto, data, sincronizado_em) VALUES ('INBOX', 1, ?, ?, 'x', ?, ?)`, seq, de, agora, agora)
	if err != nil {
		t.Fatal(err)
	}
	eid, _ := r.LastInsertId()
	if _, err := db.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, id, eid); err != nil {
		t.Fatal(err)
	}
	return id
}

// decidir faz o que o dono faria na Entrada: muda o estado do item.
func decidir(t *testing.T, db *sql.DB, id int64, estado string) {
	t.Helper()
	if err := itens.Novo(db).MudarEstado(id, estado, "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
}

// depois roda o ciclo como se a janela de desfazer já tivesse passado.
func depois(t *testing.T, db *sql.DB) Resultado {
	t.Helper()
	r, err := Ciclo(db, time.Now().Add(Espera+time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func habitoDe(t *testing.T, db *sql.DB, sinal, campo, valor string) *Habito {
	t.Helper()
	hs, err := buscar(db, `h.sinal = ? AND h.campo = ? AND h.valor = ?`, sinal, campo, valor)
	if err != nil {
		t.Fatal(err)
	}
	if len(hs) == 0 {
		return nil
	}
	return &hs[0]
}

func TestWilson(t *testing.T) {
	if l := Wilson(6, 6); l >= LimiarPadrao {
		t.Fatalf("6 de 6 já passa (%v): a evidência mínima ficaria fraca demais", l)
	}
	if l := Wilson(12, 12); l < LimiarPadrao {
		t.Fatalf("12 de 12 não passa (%v)", l)
	}
	if l := Wilson(9, 12); l >= LimiarPadrao {
		t.Fatalf("9 de 12 passa (%v)", l)
	}
}

func TestCursorNaoContaDuasVezes(t *testing.T) {
	db := banco(t)
	a := emailDe(t, db, "Boletim <boletim@exemplo.invalid>")
	decidir(t, db, a, "descartado")
	if r := depois(t, db); r.Observados == 0 {
		t.Fatal("o ciclo não leu o evento")
	}
	if r := depois(t, db); r.Observados != 0 {
		t.Fatalf("leu de novo: %d", r.Observados)
	}
	// O mesmo item decidido outra vez não conta de novo.
	decidir(t, db, a, "triado")
	depois(t, db)
	var k int
	db.QueryRow(`SELECT COALESCE(SUM(k),0) FROM habito_conta WHERE sinal = 'destino' AND campo = 'remetente'`).Scan(&k)
	if k != 1 {
		t.Fatalf("contagem = %d, queria 1", k)
	}
}

func TestEsperaAJanelaDeDesfazer(t *testing.T) {
	db := banco(t)
	a := emailDe(t, db, "boletim@exemplo.invalid")
	decidir(t, db, a, "descartado")
	if r, _ := Ciclo(db, time.Now()); r.Observados != 0 {
		t.Fatal("contou antes de passar a janela de desfazer")
	}
	rep := itens.Novo(db)
	if err := rep.Desfazer(a, rep.UltimaMudanca(a)); err != nil {
		t.Fatal(err)
	}
	depois(t, db)
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM habito_obs`).Scan(&n)
	if n != 0 {
		t.Fatal("contou uma decisão desfeita")
	}
}

func TestCandidataPrecisaDeEvidencia(t *testing.T) {
	db := banco(t)
	for i := 0; i < 8; i++ {
		decidir(t, db, emailDe(t, db, "boletim@exemplo.invalid"), "descartado")
	}
	depois(t, db)
	if h := habitoDe(t, db, "destino", "remetente", "boletim@exemplo.invalid"); h != nil {
		t.Fatalf("propôs com 8 de 8 (limite %.2f)", h.Limite)
	}
	for i := 0; i < 4; i++ {
		decidir(t, db, emailDe(t, db, "boletim@exemplo.invalid"), "descartado")
	}
	depois(t, db)
	h := habitoDe(t, db, "destino", "remetente", "boletim@exemplo.invalid")
	if h == nil || h.Estado != "proposto" || h.Resultado != "descartado" || h.N != 12 {
		t.Fatalf("depois de 12 de 12: %+v", h)
	}
	if !strings.Contains(h.Texto, "boletim@exemplo.invalid") || h.Evidencia != "12 de 12" {
		t.Fatalf("texto: %q %q", h.Texto, h.Evidencia)
	}
	// O domínio também vira candidato, mas a Entrada mostra o mais específico.
	_, prop := ParaItem(db, emailDe(t, db, "boletim@exemplo.invalid"))
	if prop == nil || prop.Campo != "remetente" {
		t.Fatalf("proposta no item: %+v", prop)
	}
}

func TestRecusaVoltaSoDepoisDe90DiasEDobro(t *testing.T) {
	db := banco(t)
	for i := 0; i < 12; i++ {
		decidir(t, db, emailDe(t, db, "a@exemplo.invalid"), "descartado")
	}
	depois(t, db)
	h := habitoDe(t, db, "destino", "remetente", "a@exemplo.invalid")
	if _, err := Decidir(db, h.ID, Recusar); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		decidir(t, db, emailDe(t, db, "a@exemplo.invalid"), "descartado")
	}
	depois(t, db)
	if h = habitoDe(t, db, "destino", "remetente", "a@exemplo.invalid"); h.Estado != "recusado" {
		t.Fatalf("voltou antes dos 90 dias: %s", h.Estado)
	}
	velho := time.Now().AddDate(0, 0, -91).UTC().Format(time.RFC3339)
	db.Exec(`UPDATE habito SET decidido_em = ? WHERE id = ?`, velho, h.ID)
	decidir(t, db, emailDe(t, db, "a@exemplo.invalid"), "descartado")
	depois(t, db)
	if h = habitoDe(t, db, "destino", "remetente", "a@exemplo.invalid"); h.Estado != "proposto" {
		t.Fatalf("com 90 dias e o dobro: %s (n=%d)", h.Estado, h.N)
	}
}

func TestPausaComTresContrariasEmDez(t *testing.T) {
	db := banco(t)
	for i := 0; i < 12; i++ {
		decidir(t, db, emailDe(t, db, "b@exemplo.invalid"), "descartado")
	}
	depois(t, db)
	h := habitoDe(t, db, "destino", "remetente", "b@exemplo.invalid")
	if _, err := Decidir(db, h.ID, Aplicar); err != nil {
		t.Fatal(err)
	}
	for i, estado := range []string{"triado", "descartado", "triado"} {
		decidir(t, db, emailDe(t, db, "b@exemplo.invalid"), estado)
		depois(t, db)
		if h = habitoDe(t, db, "destino", "remetente", "b@exemplo.invalid"); h.Estado != "ativo" {
			t.Fatalf("pausou cedo, na %dª", i+1)
		}
	}
	decidir(t, db, emailDe(t, db, "b@exemplo.invalid"), "triado")
	depois(t, db)
	h = habitoDe(t, db, "destino", "remetente", "b@exemplo.invalid")
	if h.Estado != "pausado" || !h.Aviso {
		t.Fatalf("depois de 3 contrárias: %s aviso=%v", h.Estado, h.Aviso)
	}
	if AvisoPausa(db) == nil {
		t.Fatal("sem aviso da pausa")
	}
	Decidir(db, h.ID, Visto)
	if AvisoPausa(db) != nil {
		t.Fatal("o aviso não sumiu")
	}
}

// A regra de lixeira aprovada só propõe: o item aparece na lista e nada sai da caixa.
func TestLixeiraPorHabitoNaoMove(t *testing.T) {
	db := banco(t)
	for i := 0; i < 12; i++ {
		id := emailDe(t, db, "c@exemplo.invalid")
		tx, _ := db.Begin()
		dados.RegistrarEvento(tx, "email_lixeira", &id, nil, "INBOX", "Lixeira", "usuario", "{}")
		tx.Commit()
		db.Exec(`UPDATE email SET removido = 1 WHERE id IN (SELECT email_id FROM item_email WHERE item_id = ?)`, id)
	}
	depois(t, db)
	h := habitoDe(t, db, "destino", "remetente", "c@exemplo.invalid")
	if h == nil || h.Resultado != "lixeira" {
		t.Fatalf("hábito: %+v", h)
	}
	novo := emailDe(t, db, "C <c@exemplo.invalid>")
	if len(Lixeira(db)) != 0 {
		t.Fatal("propôs à lixeira antes da aprovação")
	}
	Decidir(db, h.ID, Aplicar)
	l := Lixeira(db)
	if len(l) != 1 || l[0].ItemID != novo || !strings.HasPrefix(l[0].Motivo, "Hábito:") {
		t.Fatalf("lixeira: %+v", l)
	}
	var removido int
	db.QueryRow(`SELECT removido FROM email e JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = ?`, novo).Scan(&removido)
	var estado string
	db.QueryRow(`SELECT estado FROM item WHERE id = ?`, novo).Scan(&estado)
	if removido != 0 || estado != "novo" {
		t.Fatalf("a regra agiu sozinha: removido=%d estado=%s", removido, estado)
	}
	DefinirPausa(db, true)
	if len(Lixeira(db)) != 0 {
		t.Fatal("com a memória pausada, a regra continuou")
	}
}

func TestPrioridadeSomaNoScore(t *testing.T) {
	db := banco(t)
	rep := itens.Novo(db)
	// Doze vezes, o dono põe no dia um pedido da Ana que estava abaixo de outro.
	for i := 0; i < 12; i++ {
		ana := emailDe(t, db, "ana@exemplo.invalid")
		outro := emailDe(t, db, "x@exemplo.invalid")
		db.Exec(`UPDATE item SET solicitante = 'Ana', score = 10 WHERE id = ?`, ana)
		db.Exec(`UPDATE item SET solicitante = 'Beto', score = 50, estado = 'triado' WHERE id = ?`, outro)
		tx, _ := db.Begin()
		dados.RegistrarEvento(tx, "escolha_feita", &ana, nil, "", "1", "usuario", fmt.Sprintf(`{"score":10,"acima":[%d]}`, outro))
		tx.Commit()
	}
	depois(t, db)
	h := habitoDe(t, db, "prioridade", "solicitante", "ana")
	if h == nil || h.Estado != "proposto" || h.Resultado != "mais" {
		t.Fatalf("hábito da Ana: %+v", h)
	}
	if PropostaPrioridade(db) == nil {
		t.Fatal("sem proposta em Hoje")
	}
	if beto := habitoDe(t, db, "prioridade", "solicitante", "beto"); beto == nil || beto.Resultado != "menos" || beto.Efeito >= 0 {
		t.Fatalf("hábito do Beto: %+v", beto)
	}
	Decidir(db, h.ID, Aplicar)
	novo := emailDe(t, db, "ana@exemplo.invalid")
	db.Exec(`UPDATE item SET solicitante = 'Ana' WHERE id = ?`, novo)
	if err := rep.RecalcularTodos(); err != nil {
		t.Fatal(err)
	}
	it, err := rep.Obter(novo)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(it.ScoreDetalhe, `"habito":{"v":1,"pts":15,"txt":"hábito: Ana"}`) || it.Score != 19 {
		t.Fatalf("score %v, detalhe %s", it.Score, it.ScoreDetalhe)
	}
}

func TestFatorHabitoTemTeto(t *testing.T) {
	hs := []itens.HabitoScore{{Campo: "solicitante", Valor: "ana", Pts: 15, Rotulo: "ana"}, {Campo: "tipo", Valor: "email", Pts: 12, Rotulo: "e-mail"}}
	if d := itens.FatorHabito(hs, "Ana", "email", 0); d.Pts != itens.HabitoMax {
		t.Fatalf("teto: %v", d.Pts)
	}
	neg := []itens.HabitoScore{{Campo: "tipo", Valor: "nota", Pts: -14}, {Campo: "solicitante", Valor: "zé", Pts: -9}}
	if d := itens.FatorHabito(neg, "Zé", "nota", 0); d.Pts != -itens.HabitoMax {
		t.Fatalf("piso: %v", d.Pts)
	}
	if d := itens.FatorHabito(hs, "Outro", "nota", 0); d.Txt != "" {
		t.Fatalf("somou sem casar: %+v", d)
	}
}

func TestProjetoAprendidoLigaOsNovos(t *testing.T) {
	db := banco(t)
	res, _ := db.Exec(`INSERT INTO projeto(nome, criado_em, atualizado_em) VALUES ('Obras', ?, ?)`, dados.Agora(), dados.Agora())
	p, _ := res.LastInsertId()
	rep := itens.Novo(db)
	for i := 0; i < 12; i++ {
		id := emailDe(t, db, "obra@exemplo.invalid")
		if err := rep.EditarProjeto(id, &p); err != nil {
			t.Fatal(err)
		}
	}
	depois(t, db)
	h := habitoDe(t, db, "projeto", "remetente", "obra@exemplo.invalid")
	if h == nil || h.Estado != "proposto" || h.ResultadoTxt != "Obras" {
		t.Fatalf("hábito: %+v", h)
	}
	Decidir(db, h.ID, Aplicar)
	novo := emailDe(t, db, "obra@exemplo.invalid")
	depois(t, db)
	var proj sql.NullInt64
	db.QueryRow(`SELECT projeto_id FROM item WHERE id = ?`, novo).Scan(&proj)
	if proj.Int64 != p || !LigadoPorHabito(db, novo) {
		t.Fatalf("não ligou: %v", proj)
	}
	// O próprio vínculo automático não vira evidência.
	var k int
	db.QueryRow(`SELECT k FROM habito_conta WHERE sinal = 'projeto' AND campo = 'remetente'`).Scan(&k)
	if k != 12 {
		t.Fatalf("contou o vínculo do hábito: k=%d", k)
	}
}
