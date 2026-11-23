package web

import (
	"fmt"
	"net/url"
	"testing"
)

// idsDeItens devolve os ids dos itens criados no teste, na ordem de criação.
func idsDeItens(t *testing.T, s *Servidor) []string {
	t.Helper()
	rows, err := s.db.Query(`SELECT id FROM item ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, fmt.Sprint(id))
	}
	return ids
}

func TestLoteItensVoltaSegura(t *testing.T) {
	s := servidorFluxo(t)
	for i := 0; i < 2; i++ {
		chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"email"}, "titulo": {fmt.Sprintf("L%d", i)}}, false)
	}
	ids := idsDeItens(t, s)
	if len(ids) < 2 {
		t.Fatalf("esperava 2 itens, veio %d", len(ids))
	}

	// Da Fila, a volta é a própria Fila.
	w := chama(t, s, "POST", "/itens/estado", url.Values{"id": {ids[0], ids[1]}, "estado": {"concluido"}, "volta": {"/fila"}}, false)
	if w.Code != 303 || w.Header().Get("Location") != "/fila" {
		t.Fatalf("volta da fila: código %d, Location %q", w.Code, w.Header().Get("Location"))
	}

	// Volta externa é recusada: cai na Entrada.
	w = chama(t, s, "POST", "/itens/estado", url.Values{"id": {ids[0]}, "estado": {"descartado"}, "volta": {"https://evil.example/"}}, false)
	if w.Code != 303 || w.Header().Get("Location") != "/triagem" {
		t.Fatalf("volta externa: código %d, Location %q", w.Code, w.Header().Get("Location"))
	}
}

func TestLoteSemMarcadosRecusado(t *testing.T) {
	s := servidorFluxo(t)
	casos := []struct {
		caminho string
		campos  url.Values
	}{
		{"/itens/projeto", url.Values{"projeto_id": {""}}},
		{"/itens/cobrar", url.Values{"cobrar_em": {"2026-12-01"}}},
		{"/trabalho/lote", url.Values{"acao": {"feito"}}},
		{"/biblioteca/lote", url.Values{"acao": {"arquivar"}}},
		{"/ia/prompts/lote", url.Values{"acao": {"pausar"}}},
		{"/fechamento/lote", url.Values{"resultado": {"feito"}}},
		{"/memoria/lembrancas/lote", url.Values{"acao": {"arquivar"}}},
	}
	for _, c := range casos {
		w := chama(t, s, "POST", c.caminho, c.campos, false)
		if w.Code != 400 {
			t.Errorf("%s sem marcados: código %d, esperava 400", c.caminho, w.Code)
		}
	}
}

func TestLoteAcaoDesconhecidaNaoAltera(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"email"}, "titulo": {"Intacto"}}, false)
	ids := idsDeItens(t, s)
	var antes string
	if err := s.db.QueryRow(`SELECT estado FROM item WHERE id = ?`, ids[0]).Scan(&antes); err != nil {
		t.Fatal(err)
	}
	// Ação fora da lista não pode mexer no item; o lote acusa a falha.
	w := chama(t, s, "POST", "/ia/prompts/lote", url.Values{"id": {ids[0]}, "acao": {"inventada"}}, false)
	if w.Code != 400 {
		t.Fatalf("ação inventada: código %d, esperava 400", w.Code)
	}
	var depois string
	if err := s.db.QueryRow(`SELECT estado FROM item WHERE id = ?`, ids[0]).Scan(&depois); err != nil {
		t.Fatal(err)
	}
	if depois != antes {
		t.Fatalf("o item mudou de %q para %q", antes, depois)
	}
}
