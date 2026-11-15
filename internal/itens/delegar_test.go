package itens

import (
	"testing"
	"time"

	"tars/internal/dados"
)

func amanha() string { return time.Now().In(dados.Local()).AddDate(0, 0, 1).Format("2006-01-02") }

func TestDelegarDeQualquerEstadoAberto(t *testing.T) {
	r := bancoTeste(t)
	for _, est := range []string{"novo", "triado", "aguardando"} {
		id := criarItemTeste(t, r, "tarefa", est)
		if err := r.Delegar(id, "Ana", amanha(), "combinado na reunião"); err != nil {
			t.Fatalf("%s: %v", est, err)
		}
		var estado, quem, ate string
		var dlg *string
		r.db.QueryRow(`SELECT estado, aguardando_quem, aguardando_ate, delegado_em FROM item WHERE id = ?`, id).Scan(&estado, &quem, &ate, &dlg)
		if estado != "aguardando" || quem != "Ana" || ate != amanha() || dlg == nil {
			t.Fatalf("%s: %s %s %s %v", est, estado, quem, ate, dlg)
		}
	}
	fechado := criarItemTeste(t, r, "tarefa", "concluido")
	if err := r.Delegar(fechado, "Ana", amanha(), ""); err == nil {
		t.Fatal("delegou item concluído")
	}
	if err := r.Delegar(criarItemTeste(t, r, "tarefa", "novo"), "", amanha(), ""); err == nil {
		t.Fatal("delegou sem pessoa")
	}
	if err := r.Delegar(criarItemTeste(t, r, "tarefa", "novo"), "Ana", "2000-01-01", ""); err == nil {
		t.Fatal("aceitou cobrança no passado")
	}
}

// Linha da folha delegada sai como 'delegado' e o Desfazer devolve a linha.
func TestDelegarLinhaDaFolhaEDesfazer(t *testing.T) {
	r := bancoTeste(t)
	id := criarItemTeste(t, r, "tarefa", "no_foco")
	hoje := dados.Hoje()
	r.db.Exec(`INSERT INTO dia(data, aberto_em) VALUES (?, ?)`, hoje, dados.Agora())
	res, err := r.db.Exec(`INSERT INTO escolha(data, posicao, item_id, criado_em) VALUES (?, 1, ?, ?)`, hoje, id, dados.Agora())
	if err != nil {
		t.Fatal(err)
	}
	esc, _ := res.LastInsertId()
	if err := r.Delegar(id, "Bruno", amanha(), ""); err != nil {
		t.Fatal(err)
	}
	var resultado *string
	r.db.QueryRow(`SELECT resultado FROM escolha WHERE id = ?`, esc).Scan(&resultado)
	if resultado == nil || *resultado != "delegado" {
		t.Fatalf("linha = %v, queria delegado", resultado)
	}
	// A posição ficou livre para outra tarefa.
	outro := criarItemTeste(t, r, "tarefa", "triado")
	if _, err := r.db.Exec(`INSERT INTO escolha(data, posicao, item_id, criado_em) VALUES (?, 1, ?, ?)`, hoje, outro, dados.Agora()); err != nil {
		t.Fatalf("posição não foi liberada: %v", err)
	}
	r.db.Exec(`DELETE FROM escolha WHERE item_id = ?`, outro)
	if err := r.Desfazer(id, r.UltimaMudanca(id)); err != nil {
		t.Fatal(err)
	}
	var estado string
	var dlg *string
	r.db.QueryRow(`SELECT estado, delegado_em FROM item WHERE id = ?`, id).Scan(&estado, &dlg)
	r.db.QueryRow(`SELECT resultado FROM escolha WHERE id = ?`, esc).Scan(&resultado)
	if estado != "no_foco" || dlg != nil || resultado != nil {
		t.Fatalf("depois do desfazer: %s %v %v", estado, dlg, resultado)
	}
}

func TestSairDeAguardandoLimpaDelegacao(t *testing.T) {
	r := bancoTeste(t)
	id := criarItemTeste(t, r, "tarefa", "triado")
	r.Delegar(id, "Ana", amanha(), "")
	if err := r.MudarEstado(id, "triado", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	var dlg *string
	r.db.QueryRow(`SELECT delegado_em FROM item WHERE id = ?`, id).Scan(&dlg)
	if dlg != nil {
		t.Fatal("voltou para a fila e continuou delegado")
	}
	if err := r.Desfazer(id, r.UltimaMudanca(id)); err != nil {
		t.Fatal(err)
	}
	r.db.QueryRow(`SELECT delegado_em FROM item WHERE id = ?`, id).Scan(&dlg)
	if dlg == nil {
		t.Fatal("o desfazer não devolveu a delegação")
	}
}
