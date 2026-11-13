package projetos

import (
	"testing"

	"tars/internal/dados"
	"tars/internal/itens"
)

func TestProjetoTarefas(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/p.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	rep := Novo(db)
	it := itens.Novo(db)

	id, err := rep.Criar("Migração", "desc", "#2a55b8", "")
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, titulo := range []string{"um", "dois", "três"} {
		tid, err := it.CriarTarefa(id, titulo, "", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tid)
	}
	if err := it.TrocarOrdem(ids[2], -1); err != nil {
		t.Fatal(err)
	}
	if err := it.MudarEstado(ids[0], "concluido", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	lista, err := rep.Listar()
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 1 {
		t.Fatalf("projetos=%d", len(lista))
	}
	if lista[0].Progresso != 33 {
		t.Fatalf("progresso=%d, queria 33", lista[0].Progresso)
	}
	if lista[0].ProxTarefa == "" {
		t.Fatal("sem próxima tarefa")
	}
}

func TestProjetoErros(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/p2.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	rep := Novo(db)

	if _, err := rep.Criar("", "", "", ""); err == nil {
		t.Fatal("nome vazio deveria falhar")
	}
	if _, err := rep.Criar("P", "", "invalida", ""); err == nil {
		t.Fatal("cor inválida deveria falhar")
	}
	id, err := rep.Criar("P", "d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rep.Obter(9999); err == nil {
		t.Fatal("obter some deveria falhar")
	}
	if err := rep.Atualizar(9999, "x", "", "#2a55b8", "ativo", ""); err == nil {
		t.Fatal("atualizar some deveria falhar")
	}
	if err := rep.Atualizar(id, "", "", "#2a55b8", "ativo", ""); err == nil {
		t.Fatal("nome vazio deveria falhar")
	}
	if err := rep.Atualizar(id, "x", "", "#2a55b8", "nope", ""); err == nil {
		t.Fatal("estado inválido deveria falhar")
	}
	if err := rep.Atualizar(id, "x", "", "nope", "ativo", ""); err == nil {
		t.Fatal("cor inválida deveria falhar")
	}
	if err := rep.Atualizar(id, "Novo", "d2", "#22643e", "pausado", "2026-12-01"); err != nil {
		t.Fatal(err)
	}
	p, _ := rep.Obter(id)
	if p.Estado != "pausado" || p.Prazo != "2026-12-01" {
		t.Fatalf("não atualizou: %+v", p)
	}
	if err := rep.ConcluirComDescarte(9999, false); err == nil {
		t.Fatal("concluir some deveria falhar")
	}
	it := itens.Novo(db)
	if _, err := it.CriarTarefa(id, "Aberta", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := rep.ConcluirComDescarte(id, false); err == nil {
		t.Fatal("concluir com abertas sem descartar deveria falhar")
	}
	if err := rep.ConcluirComDescarte(id, true); err != nil {
		t.Fatal(err)
	}
	var abertas int
	_ = db.QueryRow(`SELECT COUNT(*) FROM item WHERE tipo='tarefa' AND estado != 'descartado'`).Scan(&abertas)
	if abertas != 0 {
		t.Fatalf("abertas = %d", abertas)
	}
	if err := rep.ConcluirComDescarte(id, false); err != nil {
		t.Fatal("concluir concluído deveria ser no-op")
	}
	if progressoPct(0, 0) != 0 {
		t.Fatal("progresso zero")
	}
	p2, _ := rep.Criar("P2", "", "", "")
	if err := rep.Atualizar(p2, "P2", "", "#2a55b8", "pausado", ""); err != nil {
		t.Fatal(err)
	}
	lista, err := rep.Listar()
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 2 {
		t.Fatalf("projetos = %d", len(lista))
	}
	db.Close()
	if _, err := rep.Listar(); err == nil {
		t.Fatal("listar com banco fechado deveria falhar")
	}
	if _, err := rep.Criar("x", "", "", ""); err == nil {
		t.Fatal("criar com banco fechado deveria falhar")
	}
}

func TestConcluirComDescarte(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/p3.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	rep := Novo(db)
	it := itens.Novo(db)
	id, err := rep.Criar("Faxina", "desc", "#8f4d08", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := it.CriarTarefa(id, "aberta", "", ""); err != nil {
		t.Fatal(err)
	}
	// Sem descartar e com tarefa aberta: falha.
	if err := rep.ConcluirComDescarte(id, false); err == nil {
		t.Error("com tarefa aberta devia falhar")
	}
	// Com descartar: conclui e descarta a tarefa.
	if err := rep.ConcluirComDescarte(id, true); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id = ? AND estado = 'descartado'`, id).Scan(&n)
	if n != 1 {
		t.Errorf("descartadas = %d, queria 1", n)
	}
	// Já concluído: sem erro, sem nada.
	if err := rep.ConcluirComDescarte(id, true); err != nil {
		t.Errorf("re-concluir = %v", err)
	}
}

func TestProgressoLimites(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/p4.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	rep := Novo(db)
	it := itens.Novo(db)
	vazio, err := rep.Criar("Vazio", "", "#2a55b8", "")
	if err != nil {
		t.Fatal(err)
	}
	lista, err := rep.Listar()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range lista {
		if p.ID == vazio && (p.Progresso != 0 || p.ProxTarefa != "") {
			t.Errorf("vazio = %d%% %q", p.Progresso, p.ProxTarefa)
		}
	}
	cheio, err := rep.Criar("Cheio", "", "#2a55b8", "")
	if err != nil {
		t.Fatal(err)
	}
	tid, err := it.CriarTarefa(cheio, "única", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := it.MudarEstado(tid, "concluido", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	lista, err = rep.Listar()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range lista {
		if p.ID == cheio && (p.Progresso != 100 || p.ProxTarefa != "") {
			t.Errorf("cheio = %d%% %q", p.Progresso, p.ProxTarefa)
		}
	}
}
