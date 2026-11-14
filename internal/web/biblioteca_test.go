package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"tars/internal/biblioteca"
	"testing"
)

func TestBibliotecaTelaBuscaVersoesEConteudoEscapado(t *testing.T) {
	s := servidorFluxo(t)
	s.UsarBiblioteca(t.TempDir())
	id, err := s.biblioteca.Enviar(context.Background(), 0, biblioteca.Metadados{}, "manual.md", "", []byte("# Manual\n<script>alert(1)</script> palavra"))
	if err != nil {
		t.Fatal(err)
	}
	for _, alvo := range []string{"/biblioteca", "/biblioteca?q=palavra", fmt.Sprintf("/biblioteca/%d", id), "/biblioteca/perguntar", "/config?aba=biblioteca"} {
		w := chama(t, s, "GET", alvo, nil, false)
		if w.Code != 200 {
			t.Fatalf("%s = %d %s", alvo, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "<script>alert(1)</script>") {
			t.Fatalf("conteúdo não escapado em %s", alvo)
		}
	}
	w := chama(t, s, "GET", "/biblioteca?q=palavra", nil, false)
	if !strings.Contains(w.Body.String(), "<mark>palavra</mark>") {
		t.Fatal("sem destaque")
	}
	if w := chama(t, s, "POST", "/biblioteca/1/apagar", url.Values{"confirmo": {"1"}}, false); w.Code != 400 {
		t.Fatal("apagou documento ativo", w.Code)
	}
}
func TestPerguntaBibliotecaSemTrechosNaoChama(t *testing.T) {
	s := servidorIA(t, func(r *http.Request) *http.Response { t.Fatal("IA chamada sem trechos"); return nil })
	s.UsarBiblioteca(t.TempDir())
	resposta, err := s.ia.PerguntarBiblioteca(context.Background(), "inexistente", "")
	if err != nil || resposta.ChamadaID != 0 || resposta.Texto != "Não encontrei nada na biblioteca sobre isso." {
		t.Fatal(resposta, err)
	}
}
