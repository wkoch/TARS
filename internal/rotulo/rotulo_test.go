package rotulo

import "testing"

func TestDe(t *testing.T) {
	for v, quer := range map[string]string{"no_foco": "na folha", "concluido": "concluído", "avaliacao": "avaliação de modelos", "outra": "outra"} {
		if got := De(v); got != quer {
			t.Errorf("De(%q) = %q, queria %q", v, got, quer)
		}
	}
}
