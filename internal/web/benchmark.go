package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
)

type linhaBench struct {
	Tarefa    string
	Modelo    string
	N         int
	Acerto    int // %
	Invalidas int
	P50, P95  int
	CustoMil  string
	Campos    string
	Melhor    bool
	Simulada  bool
	Preco     string
}

func fmtUSD(v float64) string {
	if v == 0 {
		return "0"
	}
	s := fmt.Sprintf("%.2f", v)
	if v < 0.01 {
		s = fmt.Sprintf("%.4f", v)
	}
	return strings.Replace(s, ".", ",", 1)
}

func (s *Servidor) benchmarkTela(w http.ResponseWriter, r *http.Request) {
	cfg, _ := dados.ObterConfig(s.db)
	ctx, cancelar := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancelar()
	precos, _ := s.ia.Precos(ctx)
	type opcao struct {
		Modelo, Preco string
	}
	var opcoes []opcao
	for _, m := range ia.Aprovados(cfg) {
		p := "Decisões: US$ 0,042 / 0 por milhão"
		if !ehJev(m) {
			if pr, ok := precos[m]; ok {
				p = fmt.Sprintf("US$ %s / %s por milhão", fmtUSD(pr.Entrada), fmtUSD(pr.Saida))
			} else {
				p = "preço indisponível"
			}
		}
		opcoes = append(opcoes, opcao{m, p})
	}
	var rodada string
	_ = s.db.QueryRow(`SELECT COALESCE(MAX(rodada),'') FROM avaliacao`).Scan(&rodada)
	var linhas []linhaBench
	var recomendacao, forte string
	var demonstracao bool
	if rodada != "" {
		rows, err := s.db.Query(`SELECT tarefa, modelo, n, acerto, invalidas, lat_p50_ms, lat_p95_ms, custo_mil, detalhe FROM avaliacao WHERE rodada = ? ORDER BY tarefa, acerto DESC, custo_mil ASC`, rodada)
		if err == nil {
			for rows.Next() {
				var l linhaBench
				var acerto, custo float64
				var det string
				if rows.Scan(&l.Tarefa, &l.Modelo, &l.N, &acerto, &l.Invalidas, &l.P50, &l.P95, &custo, &det) == nil {
					l.Acerto, l.CustoMil = int(acerto*100+0.5), fmtUSD(custo)
					var meta struct {
						Demonstracao bool `json:"demonstracao"`
					}
					_ = jsonUnmarshal(det, &meta)
					l.Simulada = meta.Demonstracao
					demonstracao = demonstracao || l.Simulada
					l.Campos = camposTexto(det)
					if pr, ok := precos[l.Modelo]; ok {
						l.Preco = fmt.Sprintf("%s / %s", fmtUSD(pr.Entrada), fmtUSD(pr.Saida))
					}
					linhas = append(linhas, l)
				}
			}
			rows.Close()
		}
		for i := range linhas {
			if !linhas[i].Simulada && linhas[i].Tarefa == "triagem" && linhas[i].Invalidas*10 <= linhas[i].N { // até 10% de respostas inválidas
				linhas[i].Melhor = true
				recomendacao = "Para a triagem: " + linhas[i].Modelo + ", com " + itoa(linhas[i].Acerto) + "% de acerto e US$ " + linhas[i].CustoMil + " por mil itens."
				break
			}
		}
		for i := range linhas {
			if !linhas[i].Simulada && linhas[i].Tarefa == "plano" && linhas[i].Invalidas*10 <= linhas[i].N {
				linhas[i].Melhor = true
				forte = "Para planos: " + linhas[i].Modelo + ", com " + itoa(linhas[i].Acerto) + "% de acerto e US$ " + linhas[i].CustoMil + " por mil planos."
				break
			}
		}
	}
	est := s.benchmark.Estado()
	if est.Rodando {
		w.Header().Set("Refresh", "5")
	}
	s.render(w, "ia_benchmark.html", base{Titulo: "Benchmark de modelos"}, map[string]any{
		"DemonstracaoBenchmark": demonstracao, "Opcoes": opcoes, "Linhas": linhas, "Rodada": fmtLocal(rodada), "Estado": est, "Recomendacao": recomendacao,
		"RecomendacaoForte": forte, "Teto": cfg["ia.teto_benchmark_usd"], "IALigada": cfg["ia.ativa"] == "true", "Casos": len(ia.CasosTriagem()),
	})
}

func camposTexto(det string) string {
	var bruto map[string]any
	if jsonUnmarshal(det, &bruto) != nil {
		return ""
	}
	m := map[string]float64{}
	for k, v := range bruto {
		if n, ok := v.(float64); ok {
			m[k] = n
		}
	}
	nomes := []struct{ k, n string }{{"urgencia", "urgência"}, {"acao", "ação"}, {"projeto", "projeto"}, {"descartavel", "descartável"}, {"prazo", "prazo"}}
	var p []string
	for _, x := range nomes {
		p = append(p, fmt.Sprintf("%s %d%%", x.n, int(m[x.k]*100+0.5)))
	}
	if v, ok := m["calibracao_brier"]; ok {
		p = append(p, fmt.Sprintf("calibração Brier %.3f (menor é melhor)", v))
	}
	if v, ok := m["urgencia_erro_medio"]; ok {
		p = append(p, fmt.Sprintf("erro médio urgência %.2f", v))
	}
	return strings.Join(p, " · ")
}

func (s *Servidor) benchmarkIniciar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := s.ia.IniciarBenchmark(s.benchmark, r.Form["modelo"]); err != nil {
		s.paginaErro(w, http.StatusBadRequest, "O benchmark não começou", err.Error()+".")
		return
	}
	http.Redirect(w, r, "/ia/benchmark", http.StatusSeeOther)
}
