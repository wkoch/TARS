package projetos

import (
	"testing"

	"tars/internal/dados"
	"tars/internal/itens"
)

func TestAuditoriaDescarteGravaEvento(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/audit.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rep := Novo(db)
	pid, err := rep.Criar("Projeto sintético", "", "#8f4d08", "")
	if err != nil {
		t.Fatal(err)
	}
	tid, err := itens.Novo(db).CriarTarefa(pid, "Tarefa sintética", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := rep.ConcluirComDescarte(pid, true); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM evento WHERE item_id=? AND tipo='estado' AND para='descartado'`, tid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("tarefa descartada com %d evento(s) de estado; deveria 1", n)
	}
}

func TestConcluirProjetoBloqueiaTarefaNoFoco(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/foco.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := Novo(db)
	pid, err := r.Criar("Projeto sintético", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	id, err := itens.Novo(db).CriarTarefa(pid, "Tarefa sintética", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := itens.Novo(db).MudarEstado(id, "no_foco", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.ConcluirComDescarte(pid, true); err == nil {
		t.Fatal("descartou tarefa no foco")
	}
	p, err := r.Obter(pid)
	if err != nil || p.Estado != "ativo" {
		t.Fatal(p, err)
	}
}
