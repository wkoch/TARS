package ia

import (
	"context"
	"net/http"
	"testing"
)

func TestAuditoriaBenchmarkFalhaPaga(t *testing.T) {
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		return resp(200, `{"answers":{},"usage":{"cost":0.01}}`), nil
	}))
	var gasto float64
	resultado := cli.AvaliarTriagem(context.Background(), "~typesafe/jev-latest", 0.03, &gasto)
	var banco float64
	if err := cli.db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia`).Scan(&banco); err != nil {
		t.Fatal(err)
	}
	t.Logf("casos=%d invalidos=%d gasto_benchmark=%f gasto_banco=%f", resultado.N, resultado.Invalidas, gasto, banco)
	if resultado.N > 3 || gasto != banco {
		t.Errorf("benchmark ignorou respostas pagas inválidas e ultrapassou teto próprio")
	}
}
