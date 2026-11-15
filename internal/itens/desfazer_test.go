package itens

import (
	"testing"
	"time"
)

func TestDesfazerVoltaAoEstadoAnterior(t *testing.T) {
	r := bancoTeste(t)
	id := criarItemTeste(t, r, "nota", "novo")
	if err := r.MudarEstado(id, "descartado", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	ev := r.UltimaMudanca(id)
	if ev == 0 {
		t.Fatal("a mudança do dono devia poder ser desfeita")
	}
	if err := r.Desfazer(id, ev); err != nil {
		t.Fatal(err)
	}
	var estado string
	r.db.QueryRow(`SELECT estado FROM item WHERE id = ?`, id).Scan(&estado)
	if estado != "novo" {
		t.Fatalf("estado = %q, queria novo", estado)
	}
	var n int
	r.db.QueryRow(`SELECT COUNT(*) FROM evento WHERE item_id = ? AND tipo = 'estado'`, id).Scan(&n)
	if n != 2 {
		t.Fatalf("eventos de estado = %d, queria 2 (a mudança e o desfazer)", n)
	}
	// Desfazer o desfazer não vale, e o mesmo evento não volta duas vezes.
	if err := r.Desfazer(id, r.UltimaMudanca(id)); err == nil {
		t.Fatal("desfez um desfazer")
	}
	if err := r.Desfazer(id, ev); err == nil {
		t.Fatal("desfez a mesma mudança duas vezes")
	}
}

func TestDesfazerRecusa(t *testing.T) {
	r := bancoTeste(t)
	// Fora da janela.
	a := criarItemTeste(t, r, "nota", "novo")
	r.MudarEstado(a, "triado", "usuario", "{}", "", "")
	ev := r.UltimaMudanca(a)
	velho := time.Now().Add(-JanelaDesfazer - time.Minute).UTC().Format(time.RFC3339)
	if _, err := r.db.Exec(`UPDATE evento SET em = ? WHERE id = ?`, velho, ev); err != nil {
		t.Fatal(err)
	}
	if err := r.Desfazer(a, ev); err == nil {
		t.Fatal("desfez fora da janela")
	}
	// Mudança que não foi do dono.
	b := criarItemTeste(t, r, "nota", "novo")
	r.MudarEstado(b, "triado", "imap", "{}", "", "")
	if r.UltimaMudanca(b) != 0 {
		t.Fatal("ofereceu desfazer de uma mudança automática")
	}
	// Item que mudou de novo depois.
	c := criarItemTeste(t, r, "nota", "novo")
	r.MudarEstado(c, "triado", "usuario", "{}", "", "")
	primeiro := r.UltimaMudanca(c)
	r.MudarEstado(c, "concluido", "usuario", "{}", "", "")
	if err := r.Desfazer(c, primeiro); err == nil {
		t.Fatal("desfez uma mudança que não era a última")
	}
}

func TestDesfazerRestauraEspera(t *testing.T) {
	r := bancoTeste(t)
	id := criarItemTeste(t, r, "nota", "novo")
	if err := r.MudarEstado(id, "aguardando", "usuario", "{}", "2099-01-05", "Fulano"); err != nil {
		t.Fatal(err)
	}
	r.MudarEstado(id, "concluido", "usuario", "{}", "", "")
	if err := r.Desfazer(id, r.UltimaMudanca(id)); err != nil {
		t.Fatal(err)
	}
	var estado, ate, quem string
	r.db.QueryRow(`SELECT estado, COALESCE(aguardando_ate,''), aguardando_quem FROM item WHERE id = ?`, id).Scan(&estado, &ate, &quem)
	if estado != "aguardando" || ate != "2099-01-05" || quem != "Fulano" {
		t.Fatalf("depois: %s %s %s", estado, ate, quem)
	}
}

// O desfazer devolve o tempo parado: o score volta igual.
func TestDesfazerMantemScore(t *testing.T) {
	r := bancoTeste(t)
	id := criarItemTeste(t, r, "nota", "novo")
	antigo := time.Now().AddDate(0, 0, -9).UTC().Format(time.RFC3339)
	if _, err := r.db.Exec(`UPDATE item SET ultimo_movimento = ? WHERE id = ?`, antigo, id); err != nil {
		t.Fatal(err)
	}
	tx, _ := r.db.Begin()
	if err := RecalcularTx(tx, id); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	var antes float64
	r.db.QueryRow(`SELECT score FROM item WHERE id = ?`, id).Scan(&antes)
	r.MudarEstado(id, "triado", "usuario", "{}", "", "")
	if err := r.Desfazer(id, r.UltimaMudanca(id)); err != nil {
		t.Fatal(err)
	}
	var depois float64
	var mov string
	r.db.QueryRow(`SELECT score, ultimo_movimento FROM item WHERE id = ?`, id).Scan(&depois, &mov)
	if mov != antigo || depois != antes {
		t.Fatalf("depois do desfazer: score %v (antes %v), movimento %q (antes %q)", depois, antes, mov, antigo)
	}
}
