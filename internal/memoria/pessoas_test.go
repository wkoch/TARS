package memoria

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"tars/internal/itens"
)

func delegarTeste(t *testing.T, rep *itens.Repositorio, id int64, quem string) {
	t.Helper()
	if err := rep.Delegar(id, quem, time.Now().AddDate(0, 0, 3).Format("2006-01-02"), ""); err != nil {
		t.Fatal(err)
	}
}

func TestFichaDePessoa(t *testing.T) {
	db := banco(t)
	rep := itens.Novo(db)
	p := projetoTeste(t, db, "Rede")
	for i := 0; i < 3; i++ {
		itemNoProjeto(t, db, p, fmt.Sprintf("Pedido %d", i), "Carla Souza")
	}
	var delegados []int64
	for i := 0; i < 2; i++ {
		id := itemNoProjeto(t, db, p, fmt.Sprintf("Cabear sala %d", i), "Outro")
		delegarTeste(t, rep, id, "Diego")
		delegados = append(delegados, id)
	}
	// Um volta dois dias depois.
	tres := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339)
	db.Exec(`UPDATE evento SET em = ? WHERE item_id = ? AND tipo = 'estado'`, tres, delegados[0])
	rep.MudarEstado(delegados[0], "concluido", "usuario", "{}", "", "")
	delegarTeste(t, rep, itemNoProjeto(t, db, p, "Mais um", "Outro"), "Diego")
	m := NovoMotor(db, nil, nil)
	m.criar("A Carla prefere ser cobrada por telefone.", "pessoa", "pessoa:Carla Souza", "dono", 0)

	ps, err := Pessoas(db)
	if err != nil {
		t.Fatal(err)
	}
	por := map[string]FichaPessoa{}
	for _, f := range ps {
		por[chavePessoa(f.Nome)] = f
	}
	c := por["carla souza"]
	if c.Pedidos != 3 || len(c.Projetos) != 1 || !strings.Contains(c.Anotacao, "telefone") {
		t.Fatalf("Carla: %+v", c)
	}
	d := por["diego"]
	if d.Delegados != 3 || d.EmAberto != 2 || d.DiasRetorno < 1.9 || d.DiasRetorno > 2.1 {
		t.Fatalf("Diego: %+v", d)
	}
	if _, ok := por["outro"]; !ok {
		t.Fatal("quem pediu 3 vezes devia ter ficha")
	}
	if !strings.Contains(m.FichaPessoa("carla"), "telefone") {
		t.Fatal("a ferramenta não achou pelo primeiro nome")
	}
}

// Quem recebeu itens parecidos vem primeiro.
func TestSugestaoDeDelegacao(t *testing.T) {
	db := banco(t)
	rep := itens.Novo(db)
	rede := projetoTeste(t, db, "Rede")
	outro := projetoTeste(t, db, "Compras")
	delegarTeste(t, rep, itemNoProjeto(t, db, rede, "Cabear a sala de reuniões", "X"), "Diego")
	delegarTeste(t, rep, itemNoProjeto(t, db, rede, "Trocar o switch do anexo", "X"), "Diego")
	delegarTeste(t, rep, itemNoProjeto(t, db, outro, "Cotar cadeiras", "X"), "Elisa")
	novo := itemNoProjeto(t, db, rede, "Cabear o auditório", "X")
	s := SugerirDelegacao(db, novo)
	if len(s) != 2 || s[0].Nome != "Diego" || !strings.Contains(s[0].Motivo, "1 item parecido") || !strings.Contains(s[0].Motivo, "2 em Rede") {
		t.Fatalf("sugestões: %+v", s)
	}
}
