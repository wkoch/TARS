package web

import (
	"strings"
	"testing"
)

func TestGraficoArea(t *testing.T) {
	if Area(nil, 100, 50) != nil || Area([][]float64{{}}, 100, 50) != nil {
		t.Fatal("série vazia devia dar gráfico vazio")
	}
	if Area([][]float64{{1, 2}, {1}}, 100, 50) != nil {
		t.Fatal("séries de tamanhos diferentes não podem ser desenhadas")
	}
	um := Area([][]float64{{3}}, 100, 50)
	if len(um) != 1 || !strings.HasPrefix(um[0].Linha, "M") || !strings.HasSuffix(um[0].Area, "Z") {
		t.Fatalf("um ponto: %+v", um)
	}
	dois := Area([][]float64{{0, 1, 2}, {2, 1, 0}}, 100, 50)
	if len(dois) != 2 || strings.Count(dois[0].Linha, "L") != 2 {
		t.Fatalf("duas séries: %+v", dois)
	}
	// O maior valor encosta no topo (margem) e o zero na base.
	if !strings.Contains(dois[0].Linha, " 8.0") || !strings.HasPrefix(dois[0].Linha, "M34.0 32.0") {
		t.Fatalf("escala errada: %s", dois[0].Linha)
	}
}

func TestAtalhosPrazo(t *testing.T) {
	a := atalhosPrazo("2026-11-13", map[string]bool{"2026-11-20": true}) // sexta
	quer := []string{"2026-11-13", "2026-11-14", "2026-11-20", "2026-11-23"}
	for i, q := range quer {
		if a[i].Data != q {
			t.Errorf("%s = %s, queria %s", a[i].Rotulo, a[i].Data, q)
		}
	}
}
