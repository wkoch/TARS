package itens

import (
	"testing"

	"tars/internal/dados"
)

func TestEdicaoCompleta(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/e.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r := Novo(db)

	if _, err := r.CriarManual("invalido", "t", nil); err == nil {
		t.Fatal("tipo inválido deveria falhar")
	}
	if _, err := r.CriarManual("email", " ", nil); err == nil {
		t.Fatal("título vazio deveria falhar")
	}
	id, err := r.CriarManual("email", "T", nil)
	if err != nil {
		t.Fatal(err)
	}
	nid, err := r.CriarManual("nota", "N", nil)
	if err != nil {
		t.Fatal(err)
	}
	it, _ := r.Obter(nid)
	if it.Estado != "novo" {
		t.Fatalf("nota nasce novo, veio %s", it.Estado)
	}

	if _, err := r.CriarTarefa(9999, "t", "", ""); err == nil {
		t.Fatal("projeto some deveria falhar")
	}
	if _, err := r.CriarTarefa(0, "", "", ""); err == nil {
		t.Fatal("título vazio deveria falhar")
	}
	db.Exec(`INSERT INTO projeto(nome, criado_em, atualizado_em) VALUES ('P', ?, ?)`, dados.Agora(), dados.Agora())
	var pid int64
	_ = db.QueryRow(`SELECT id FROM projeto`).Scan(&pid)
	if _, err := r.CriarTarefa(pid, "T1", "", ""); err != nil {
		t.Fatal(err)
	}
	t2, err := r.CriarTarefa(pid, "T2", "2026-12-01", "pronto x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.CriarTarefa(pid, "T3", "", string(make([]byte, 201))); err == nil {
		t.Fatal("pronto longo deveria falhar")
	}
	if err := r.TrocarOrdem(t2, -1); err != nil {
		t.Fatal(err)
	}
	if err := r.TrocarOrdem(t2, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.TrocarOrdem(9999, -1); err == nil {
		t.Fatal("tarefa some deveria falhar")
	}

	if _, err := r.ColarNota("   "); err == nil {
		t.Fatal("nota vazia deveria falhar")
	}
	cola, err := r.ColarNota("Primeira linha bem longa que passa de cento e vinte caracteres para testar o corte do título da nota colada com certeza absoluta\nresto aqui")
	if err != nil {
		t.Fatal(err)
	}
	nc, _ := r.Obter(cola)
	if len(nc.Titulo) > 120 {
		t.Fatalf("título não cortado: %d", len(nc.Titulo))
	}

	if err := r.EditarPrazo(id, "2026-12-25"); err != nil {
		t.Fatal(err)
	}
	if err := r.EditarPrazo(9999, "2026-12-25"); err == nil {
		t.Fatal("prazo em some deveria falhar")
	}
	if err := r.EditarProjeto(id, &pid); err != nil {
		t.Fatal(err)
	}
	if err := r.EditarProjeto(id, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.EditarProjeto(9999, nil); err == nil {
		t.Fatal("projeto em some deveria falhar")
	}
	if err := r.EditarProntoQuando(id, string(make([]byte, 201))); err == nil {
		t.Fatal("pronto longo deveria falhar")
	}
	if err := r.EditarProntoQuando(id, "feito quando X"); err != nil {
		t.Fatal(err)
	}
	if err := r.EditarProntoQuando(9999, "x"); err == nil {
		t.Fatal("pronto em some deveria falhar")
	}

	if !Aberto("novo") || Aberto("concluido") {
		t.Fatal("Aberto errado")
	}
	if r.DB() != db {
		t.Fatal("DB errado")
	}
	if _, err := r.Obter(9999); err == nil {
		t.Fatal("obter some deveria falhar")
	}
	if nomeTipo("xyz") != "xyz" {
		t.Fatal("nomeTipo desconhecido")
	}
	d := parseDetalhe("")
	if d.Prazo.V != 0 {
		t.Fatal("detalhe vazio")
	}
	_ = Colunas()
	_ = Escanear
	l, err := r.ListarAba("fila")
	if err != nil || len(l) == 0 {
		t.Fatalf("fila = %d, %v", len(l), err)
	}
	if _, err := r.ListarAba("x"); err == nil {
		t.Fatal("aba inválida deveria falhar")
	}
	novos, fila, ag, enc := r.ContarAbas()
	if novos+fila+ag+enc == 0 {
		t.Fatal("contagens zeradas")
	}
	b, err := r.Buscar("T1", 5)
	if err != nil || len(b) == 0 {
		t.Fatalf("busca = %d, %v", len(b), err)
	}
	if _, err := r.Buscar("T1", 999); err != nil {
		t.Fatal(err)
	}
	typePorTipo := map[string]int{}
	rows, _ := db.Query(`SELECT tipo FROM item`)
	for rows.Next() {
		var tp string
		rows.Scan(&tp)
		typePorTipo[tp]++
	}
	rows.Close()
	if typePorTipo["tarefa"] < 2 {
		t.Fatalf("tarefas = %d", typePorTipo["tarefa"])
	}

	d2 := parseDetalhe(`{"prazo":{"v":1,"pts":30,"txt":"x"}}`)
	if d2.Prazo.Txt != "x" {
		t.Fatalf("parse = %+v", d2.Prazo)
	}
	d3 := parseDetalhe(`{"prazo":`)
	if d3.Prazo.Txt != "" {
		t.Fatalf("parse quebrado = %+v", d3.Prazo)
	}

	db2, err := dados.Abrir(t.TempDir() + "/q.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	r2 := Novo(db2)
	if _, err := db2.Exec(`DROP TABLE item`); err != nil {
		t.Fatal(err)
	}
	if _, err := r2.CriarManual("email", "t", nil); err == nil {
		t.Fatal("sem tabela deveria falhar")
	}
	if _, err := r2.ColarNota("a\nb"); err == nil {
		t.Fatal("sem tabela deveria falhar")
	}
	if err := r2.EditarPrazo(1, "2026-01-01"); err == nil {
		t.Fatal("sem tabela deveria falhar")
	}
	if err := r2.EditarProntoQuando(1, "x"); err == nil {
		t.Fatal("sem tabela deveria falhar")
	}
	if err := r2.TrocarOrdem(1, -1); err == nil {
		t.Fatal("sem tabela deveria falhar")
	}
	if _, err := r2.ListarAba("fila"); err == nil {
		t.Fatal("sem tabela deveria falhar")
	}
	if _, err := r2.Buscar("x", 5); err == nil {
		t.Fatal("sem tabela deveria falhar")
	}

	tx, _ := db.Begin()
	if err := RecalcularTx(tx, 9999); err == nil {
		t.Fatal("recalcular some deveria falhar")
	}
	tx.Rollback()
	if err := r.MudarEstado(9999, "triado", "u", "{}", "", ""); err == nil {
		t.Fatal("mudar some deveria falhar")
	}
	db.Close()
	if _, err := carregarCfgScore(db); err == nil {
		t.Fatal("banco fechado deveria falhar")
	}
}

func TestNovoID(t *testing.T) {
	a, b := NovoID(), NovoID()
	if len(a) != 32 || len(b) != 32 || a == b {
		t.Fatalf("ids invalidos: %q %q", a, b)
	}
	for _, c := range a {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			t.Fatalf("id nao-hex: %q", a)
		}
	}
}
