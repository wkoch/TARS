package projetos

import (
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

// O projeto envelhece pelos dias sem item de serviço concluído; uma nota
// concluída não rejuvenesce, um chamado concluído sim.
func TestEnvelhecimentoDosProjetos(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/p.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	rep, it := Novo(db), itens.Novo(db)
	id, err := rep.Criar("Portal", "", "#2a55b8", "")
	if err != nil {
		t.Fatal(err)
	}
	limites := [3]int{3, 14, 30}
	nivel := func(agora time.Time) Projeto {
		l, _ := rep.Listar()
		rep.Envelhecer(l, limites, agora)
		return l[0]
	}
	if p := nivel(time.Now()); p.Nivel != 0 {
		t.Fatalf("projeto novo é fresco: %+v", p)
	}
	if p := nivel(time.Now().AddDate(0, 0, 20)); p.Nivel != 2 || p.DiasParado < 19 {
		t.Fatalf("20 dias sem serviço: %+v", p)
	}
	// Nota concluída não conta.
	nota, _ := it.CriarManual("nota", "Anotação", &id)
	it.MudarEstado(nota, "concluido", "usuario", "{}", "", "")
	if p := nivel(time.Now().AddDate(0, 0, 40)); p.Nivel != 3 {
		t.Fatalf("nota não rejuvenesce: %+v", p)
	}
	// Chamado concluído conta.
	ch, _ := it.CriarManual("chamado", "Chamado", &id)
	it.MudarEstado(ch, "concluido", "usuario", "{}", "", "")
	if p := nivel(time.Now().AddDate(0, 0, 4)); p.Nivel != 1 || p.DiasParado != 4 {
		t.Fatalf("depois de um chamado concluído, conta de novo do zero: %+v", p)
	}
	// Concluído não envelhece.
	db.Exec(`UPDATE projeto SET estado = 'concluido' WHERE id = ?`, id)
	if p := nivel(time.Now().AddDate(1, 0, 0)); p.Nivel != 0 {
		t.Fatalf("projeto concluído não envelhece: %+v", p)
	}
}

// O projeto concluído sabe quando foi concluído; reaberto, a data some.
func TestDataDeConclusao(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/p.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	rep := Novo(db)
	id, _ := rep.Criar("Portal", "", "#2a55b8", "")
	if err := rep.ConcluirComDescarte(id, true); err != nil {
		t.Fatal(err)
	}
	p, _ := rep.Obter(id)
	if p.ConcluidoEm != dados.Hoje() {
		t.Fatalf("data de conclusão: %q", p.ConcluidoEm)
	}
	if l, _ := rep.Listar(); len(l) != 1 || l[0].ConcluidoEm != dados.Hoje() {
		t.Fatalf("lista sem a data: %+v", l)
	}
	if err := rep.Atualizar(id, "Portal", "", "#2a55b8", "ativo", ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := rep.Obter(id); p.ConcluidoEm != "" {
		t.Fatal("reaberto não tem data de conclusão")
	}
}
