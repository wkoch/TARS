package ia

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

func TestPontuar(t *testing.T) {
	e := Esperado{UrgMin: 3, UrgMax: 4, Prazo: true, Acoes: []string{"decidir", "responder"}, Projeto: 1}
	if n, _ := Pontuar(Previsao{Urgencia: 4, Prazo: true, Acao: "decidir", Projeto: 1}, e); n != 5 {
		t.Fatalf("tudo certo = %d", n)
	}
	n, c := Pontuar(Previsao{Urgencia: 1, Prazo: true, Descartavel: true, Acao: "ler", Projeto: 0}, e)
	if n != 1 || !c["prazo"] || c["urgencia"] || c["descartavel"] || c["acao"] || c["projeto"] {
		t.Fatalf("parcial = %d %v", n, c)
	}
	// "sem providência" só vale quando o caso aceita "".
	if n, c := Pontuar(Previsao{Acao: ""}, Esperado{Acoes: []string{""}}); !c["acao"] || n < 4 {
		t.Fatalf("acao vazia: %v", c)
	}
}

func TestCasosSaoInventados(t *testing.T) {
	cs := CasosTriagem()
	if len(cs) < 10 {
		t.Fatalf("casos: %d", len(cs))
	}
	for _, k := range cs {
		for _, txt := range []string{k.E.Titulo, k.E.Corpo, k.E.Solicitante} {
			// Domínios .example e nada de endereços reais.
			if strings.Contains(txt, "@") && !strings.Contains(txt, ".example") {
				t.Errorf("%s: e-mail que não é .example: %s", k.Nome, txt)
			}
			if strings.Contains(txt, "pr.gov.br") {
				t.Errorf("%s: domínio real", k.Nome)
			}
		}
	}
}

func jevFalso(t *testing.T, custo float64) http.RoundTripper {
	return falso(func(r *http.Request) (*http.Response, error) {
		var corpo struct {
			Questions map[string]json.RawMessage `json:"questions"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &corpo)
		ans := map[string]any{}
		for id := range corpo.Questions {
			switch id {
			case "urgencia":
				ans[id] = map[string]any{"type": "score", "score": 3.0, "confidence": .9}
			case "acao":
				ans[id] = map[string]any{"type": "choice", "choice": "decidir", "probabilities": map[string]float64{"decidir": .9}}
			case "acao_cabe", "projeto_cabe":
				ans[id] = map[string]any{"type": "noul", "noul": .95}
			case "projeto":
				ans[id] = map[string]any{"type": "choice", "choice": "p1", "probabilities": map[string]float64{"p1": .9}}
			default:
				ans[id] = map[string]any{"type": "noul", "noul": .1}
			}
		}
		out, _ := json.Marshal(map[string]any{"answers": ans, "provider": "TypeSafe", "model": "typesafe/jev-1.14", "usage": map[string]any{"cost": custo}})
		return resp(200, string(out)), nil
	})
}

func TestBenchmarkJevEModeloDeTexto(t *testing.T) {
	cli := novo(t, jevFalso(t, 0.00003))
	var gasto float64
	r := cli.AvaliarTriagem(context.Background(), "~typesafe/jev-latest", 0, &gasto)
	if r.N != len(CasosTriagem()) || r.Invalidas != 0 || r.Acerto <= 0.3 || r.Acerto >= 0.95 {
		t.Fatalf("jev: %+v", r)
	}
	if r.CustoMil < 0.029 || r.CustoMil > 0.031 || r.PorCampo["urgencia"] <= 0 {
		t.Fatalf("custo por mil e por campo: %+v", r)
	}
	// Modelo de texto: a resposta é um JSON no meio de texto; uma resposta ruim conta como inválida.
	n := 0
	cli2 := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		n++
		if n%4 == 0 {
			return resp(200, `{"choices":[{"message":{"content":"não sei"}}],"usage":{"cost":0.001}}`), nil
		}
		return resp(200, `{"choices":[{"message":{"content":"Claro!\n{\"urgencia\":3,\"tem_prazo\":true,\"descartavel\":false,\"acao\":\"decidir\",\"projeto\":1}"}}],"provider":"Amazon Bedrock","usage":{"cost":0.001}}`), nil
	}))
	var g2 float64
	r2 := cli2.AvaliarTriagem(context.Background(), modeloOK, 0, &g2)
	if r2.N != len(CasosTriagem()) || r2.Invalidas != 3 || r2.CustoMil < 0.9 {
		t.Fatalf("texto: %+v", r2)
	}
	// Tudo foi registrado como avaliação, não como triagem.
	var nav, ntri int
	cli2.db.QueryRow(`SELECT COUNT(*) FROM chamada_ia WHERE finalidade = 'avaliacao'`).Scan(&nav)
	cli2.db.QueryRow(`SELECT COUNT(*) FROM chamada_ia WHERE finalidade = 'triagem'`).Scan(&ntri)
	if nav != len(CasosTriagem()) || ntri != 0 {
		t.Fatalf("finalidade: avaliacao %d triagem %d", nav, ntri)
	}
}

func TestBenchmarkParaNoTeto(t *testing.T) {
	cli := novo(t, jevFalso(t, 0.01))
	var gasto float64
	r := cli.AvaliarTriagem(context.Background(), "~typesafe/jev-latest", 0.03, &gasto)
	if r.N != 3 || gasto < 0.03 {
		t.Fatalf("devia parar no teto do benchmark: %+v gasto %v", r, gasto)
	}
}

func TestIniciarBenchmarkGravaERecusa(t *testing.T) {
	cli := novo(t, jevFalso(t, 0.00002))
	var rod Rodada
	if err := cli.IniciarBenchmark(&rod, []string{"openai/qualquer"}); err == nil {
		t.Fatal("modelo fora da lista")
	}
	if err := cli.IniciarBenchmark(&rod, nil); err == nil {
		t.Fatal("sem modelos")
	}
	if err := cli.IniciarBenchmark(&rod, []string{"~typesafe/jev-latest"}); err != nil {
		t.Fatal(err)
	}
	if err := cli.IniciarBenchmark(&rod, []string{"~typesafe/jev-latest"}); err == nil {
		t.Fatal("só uma rodada por vez")
	}
	for i := 0; i < 200 && rod.Estado().Rodando; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if rod.Estado().Rodando {
		t.Fatal("não terminou")
	}
	var n int
	var acerto float64
	cli.db.QueryRow(`SELECT n, acerto FROM avaliacao WHERE tarefa = 'triagem' AND modelo = '~typesafe/jev-latest'`).Scan(&n, &acerto)
	if n != len(CasosTriagem()) || acerto <= 0 {
		t.Fatalf("avaliacao gravada: n=%d acerto=%v", n, acerto)
	}
	_ = dados.Agora
}

func TestPercentil(t *testing.T) {
	d := []time.Duration{5, 1, 3, 2, 4, 10, 9, 8, 7, 6}
	if percentil(d, 0.5) != 5 || percentil(d, 0.95) != 10 || percentil(nil, 0.5) != 0 {
		t.Fatalf("p50 %v p95 %v", percentil(d, 0.5), percentil(d, 0.95))
	}
}
