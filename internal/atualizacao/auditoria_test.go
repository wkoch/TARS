package atualizacao

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

type transporteAuditoria func(*http.Request) (*http.Response, error)

func (f transporteAuditoria) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAuditoriaAtualizacaoNaoConservaEstadoDeOutraRelease(t *testing.T) {
	for _, tc := range []struct {
		nome, resposta     string
		status             int
		pronta, temRelease bool
	}{
		{"mesma", `{"tag_name":"v1.1.0"}`, 200, true, true},
		{"nova", `{"tag_name":"v1.2.0"}`, 200, false, true},
		{"rascunho", `{"tag_name":"v1.2.0","draft":true}`, 200, false, false},
		{"removida", `{}`, 404, false, false},
	} {
		t.Run(tc.nome, func(t *testing.T) {
			a := Novo(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), "v1.0.0", "exemplo/tars")
			a.rel = &release{Tag: "v1.1.0"}
			a.estado.Nova, a.estado.Pronta, a.estado.PodeInstalar = "v1.1.0", true, true
			a.estado.Notas = "https://github.com/exemplo/tars/releases/tag/v1.1.0"
			a.cliente.Transport = transporteAuditoria(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.resposta)), Request: r}, nil
			})
			err := a.Verificar(context.Background())
			e := a.Estado()
			if tc.status == http.StatusNotFound {
				if err == nil || !strings.Contains(e.Erro, "404") || e.VerificadoEm != "" {
					t.Fatalf("consulta sem acesso: erro=%v, estado=%+v", err, e)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if e.Notas != "" {
				t.Error("a resposta sem notas conservou o link anterior")
			}
			if e.Pronta != tc.pronta || (a.rel != nil) != tc.temRelease {
				t.Errorf("estado antigo reaproveitado: pronta=%v release=%+v", e.Pronta, a.rel)
			}
			if !tc.temRelease && e.PodeInstalar {
				t.Error("release ausente continua disponível para instalar")
			}
		})
	}
}
