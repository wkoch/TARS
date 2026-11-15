package web

import (
	"math"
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

func TestDataLegivel(t *testing.T) {
	casos := map[string]string{
		"2026-10-03":          "03/10/2026",
		"2026-10-03 14:05:00": "03/10/2026 14:05",
		"":                    "",
		"ontem":               "ontem",
	}
	for v, quer := range casos {
		if got := dataLegivel(v); got != quer {
			t.Errorf("dataLegivel(%q) = %q, quer %q", v, got, quer)
		}
	}
	if got := dataLegivel("2026-10-03T14:05:00Z"); len(got) != 16 || got[:6] != "03/10/" && got[:6] != "02/10/" {
		t.Errorf("RFC 3339: %q", got)
	}
}

func TestEscalaGrafico(t *testing.T) {
	for _, c := range []struct {
		max   float64
		topo  float64
		casas int
	}{{0.013, 0.02, 2}, {0.0031, 0.005, 4}, {0.8, 1, 2}, {3.2, 5, 2}, {0, 1, 0}} {
		topo, casas := escalaGrafico(c.max)
		if math.Abs(topo-c.topo) > 1e-12 || casas != c.casas {
			t.Errorf("escalaGrafico(%v) = %v, %d; queria %v, %d", c.max, topo, casas, c.topo, c.casas)
		}
	}
}
