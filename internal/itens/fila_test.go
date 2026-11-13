package itens

import (
	"testing"

	"tars/internal/dados"
)

func bancoFila(t *testing.T) *Repositorio {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/fila.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return Novo(db)
}

func inserirFila(t *testing.T, r *Repositorio, tipo, estado string, setor int, saiu string) int64 {
	t.Helper()
	var id int64
	err := r.db.QueryRow(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em, do_setor, saiu_da_fonte)
		VALUES (?, 'manual', ?, ?, ?, '2026-11-01', '2026-11-01T00:00:00Z', '2026-11-01T00:00:00Z', '2026-11-01T00:00:00Z', ?, ?) RETURNING id`,
		tipo, "k:"+tipo+estado, "T", estado, setor, saiu).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Aba sairam + filtro de dono (12): Todos · Meus · Do setor.
func TestAbaSairamEFiltroDono(t *testing.T) {
	r := bancoFila(t)
	inserirFila(t, r, "protocolo", "novo", 0, "2026-11-12T10:00:00Z")
	inserirFila(t, r, "chamado", "novo", 1, "2026-11-12T10:00:00Z")
	inserirFila(t, r, "email", "novo", 0, "")
	if n := r.ContarSairam(); n != 2 {
		t.Errorf("sairam = %d, queria 2", n)
	}
	todas, err := r.ListarAba("sairam")
	if err != nil || len(todas) != 2 {
		t.Fatalf("aba sairam = %d, %v; queria 2", len(todas), err)
	}
	for _, l := range todas {
		if l.SaiuEm() != "12/11" {
			t.Errorf("SaiuEm = %q, queria 12/11", l.SaiuEm())
		}
	}
	meus, err := r.ListarAbaDono("sairam", "meus")
	if err != nil || len(meus) != 1 {
		t.Fatalf("meus = %d, %v; queria 1", len(meus), err)
	}
	setor, err := r.ListarAbaDono("sairam", "setor")
	if err != nil || len(setor) != 1 {
		t.Fatalf("setor = %d, %v; queria 1", len(setor), err)
	}
	if _, err := r.ListarAbaDono("sairam", "dono?"); err == nil {
		t.Error("filtro inválido devia falhar")
	}
	if _, err := r.ListarAba("aba?"); err == nil {
		t.Error("aba inválida devia falhar")
	}
	lv := LinhaFila{}
	lv.SaiuDaFonte = ""
	if lv.SaiuEm() != "" {
		t.Error("vazio devia dar vazio")
	}
	lv.SaiuDaFonte = "curto"
	if lv.SaiuEm() != "curto" {
		t.Errorf("curto = %q", lv.SaiuEm())
	}
}
