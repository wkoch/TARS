package ia

import (
	"encoding/json"
	"strings"
	"testing"
)

// Toda ferramenta manda "required" como lista (vazia se for o caso), nunca
// null: os modelos da OpenAI recusam o catálogo inteiro por causa de uma só.
func TestEsquemaDasFerramentasSemNull(t *testing.T) {
	var todas []any
	todas = append(todas, catalogo()...)
	todas = append(todas, catalogoAssistente()...)
	todas = append(todas, catalogoMemoria()...)
	for _, f := range todas {
		b, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "null") {
			t.Errorf("ferramenta com null no esquema: %s", b)
		}
	}
}
