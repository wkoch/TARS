package ia

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"tars/internal/dados"
	"time"
)

type ResultadoCaso struct {
	Campo                  string
	Igual                  bool
	Esperado, Obtido, Erro string
	Custo                  float64
}

func (c *Cliente) AvaliarCasos(ctx context.Context, modelo string, limite int) ([]ResultadoCaso, error) {
	gasto := 0.0
	return c.avaliarCasos(ctx, modelo, limite, numCfg(c.cfg(), "ia.teto_benchmark_usd", 2), &gasto)
}
func (c *Cliente) avaliarCasos(ctx context.Context, modelo string, limite int, teto float64, gasto *float64) ([]ResultadoCaso, error) {
	if limite < 1 || limite > 500 {
		return nil, fmt.Errorf("limite deve ser de 1 a 500")
	}
	if !aprovado(c.cfg(), modelo) {
		return nil, ErrModeloFora
	}
	rows, err := c.db.Query(`SELECT c.campo,c.escolhido,c.contexto FROM caso c WHERE c.contexto<>'' ORDER BY c.id DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	type entrada struct{ campo, escolhido, contexto string }
	var casos []entrada
	for rows.Next() {
		var e entrada
		if err := rows.Scan(&e.campo, &e.escolhido, &e.contexto); err != nil {
			rows.Close()
			return nil, err
		}
		casos = append(casos, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var out []ResultadoCaso
	for _, k := range casos {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if teto > 0 && *gasto >= teto {
			return out, ErrTeto
		}
		e := EntradaTriagem{Contexto: k.contexto, Projetos: projetosDoContexto(k.contexto)}
		r := ResultadoCaso{Campo: k.campo, Esperado: k.escolhido}
		var s *SugestaoIA
		if ehModeloDecisoes(modelo) {
			s, err = c.triar(ctx, "avaliacao", modelo, e)
			if err == nil && k.campo == "prazo" {
				err = c.completarPrazo(ctx, "avaliacao", c.cfg()["ia.modelo_forte"], e, s)
			}
		} else {
			s, err = c.triarEstruturado(ctx, modelo, e)
		}
		if s != nil {
			r.Custo = s.CustoUSD
			*gasto += r.Custo
			switch k.campo {
			case "projeto":
				if s.ProjetoID > 0 {
					r.Obtido = strconv.FormatInt(s.ProjetoID, 10)
				}
			case "prazo":
				r.Obtido = s.Prazo
			case "acao":
				r.Obtido = s.Acao
			case "urgencia":
				r.Obtido = strconv.FormatFloat(s.Urgencia, 'f', 3, 64)
			case "descarte":
				if s.Descartavel >= .8 {
					r.Obtido = "descarte"
				}
			}
		}
		if err != nil {
			r.Erro = err.Error()
			out = append(out, r)
			if err == ErrTeto {
				return out, err
			}
			continue
		}
		r.Igual = r.Obtido == r.Esperado
		if k.campo == "urgencia" {
			a, e1 := strconv.ParseFloat(r.Obtido, 64)
			b, e2 := strconv.ParseFloat(r.Esperado, 64)
			r.Igual = e1 == nil && e2 == nil && math.Abs(a-b) <= .25
		}
		out = append(out, r)
	}
	return out, nil
}

// Os candidatos também vêm do contexto da época, sem depender de projetos renomeados.
func projetosDoContexto(contexto string) []ProjetoCand {
	var ps []ProjetoCand
	for _, linha := range strings.Split(contexto, "\n") {
		if !strings.HasPrefix(linha, "Projeto ativo: ") {
			continue
		}
		p := strings.SplitN(strings.TrimPrefix(linha, "Projeto ativo: "), "=", 2)
		if len(p) != 2 {
			continue
		}
		id, err := strconv.ParseInt(p[0], 10, 64)
		if err == nil && id > 0 {
			ps = append(ps, ProjetoCand{ID: id, Nome: p[1]})
		}
	}
	return ps
}
func (c *Cliente) triarEstruturado(ctx context.Context, modelo string, e EntradaTriagem) (*SugestaoIA, error) {
	r, err := c.Chat(ctx, Pedido{Finalidade: "avaliacao", Modelo: modelo, Sistema: sistemaTriagemTexto + ` Inclua prazo (AAAA-MM-DD ou null), prazo_trecho (citação literal), resumo, urgencia_motivo.`, Usuario: montarEstado(e, 8000), MaxTokens: 600, SemRaciocinio: true})
	s := &SugestaoIA{}
	if r != nil {
		s.CustoUSD = r.CustoUSD
		s.Duracao = r.Duracao
	}
	if err != nil {
		return s, err
	}
	var v struct {
		Urgencia float64 `json:"urgencia"`
		Projeto  int64   `json:"projeto"`
		Acao     string  `json:"acao"`
		Desc     bool    `json:"descartavel"`
		Prazo    *string `json:"prazo"`
		Trecho   string  `json:"prazo_trecho"`
	}
	if err := json.Unmarshal([]byte(r.Texto), &v); err != nil {
		return s, err
	}
	s.Urgencia = v.Urgencia / 4
	s.ProjetoID = v.Projeto
	s.Acao = v.Acao
	if v.Desc {
		s.Descartavel = 1
	}
	if v.Prazo != nil {
		s.Prazo = *v.Prazo
		s.PrazoTrecho = v.Trecho
	}
	return s, nil
}
func EscreverCasos(w io.Writer, rs []ResultadoCaso) error {
	if _, err := fmt.Fprintln(w, "Campo\tIgual\tEsperado\tObtido\tErro"); err != nil {
		return err
	}
	custo := 0.0
	for _, r := range rs {
		if _, err := fmt.Fprintf(w, "%s\t%t\t%s\t%s\t%s\n", r.Campo, r.Igual, r.Esperado, r.Obtido, r.Erro); err != nil {
			return err
		}
		custo += r.Custo
	}
	_, err := fmt.Fprintf(w, "Custo total: US$ %.6f\n", custo)
	return err
}
func EscreverMarkdown(db *sql.DB, dir, rodada string) error {
	rows, err := db.Query(`SELECT tarefa,modelo,n,acerto,invalidas,lat_p50_ms,lat_p95_ms,custo_mil,detalhe FROM avaliacao WHERE rodada=? ORDER BY tarefa,acerto DESC,custo_mil`, rodada)
	if err != nil {
		return err
	}
	defer rows.Close()
	var b strings.Builder
	fmt.Fprintf(&b, "# Avaliação TARS — %s\n\n| Tarefa | Modelo | Casos | Acerto | Inválidas | p50/p95 ms | US$ por mil | Detalhes |\n|---|---|---:|---:|---:|---:|---:|---|\n", rodada)
	melhores := map[string]bool{}
	var recomendacoes []string
	for rows.Next() {
		var tarefa, modelo, det string
		var n, invalidas, p50, p95 int
		var acerto, custo float64
		if err := rows.Scan(&tarefa, &modelo, &n, &acerto, &invalidas, &p50, &p95, &custo, &det); err != nil {
			return err
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %.1f%% | %d | %d/%d | %.4f | %s |\n", tarefa, strings.ReplaceAll(modelo, "|", "\\|"), n, acerto*100, invalidas, p50, p95, custo, det)
		if !melhores[tarefa] && invalidas*10 <= n {
			recomendacoes = append(recomendacoes, fmt.Sprintf("Recomendação para %s: %s (melhor acerto entre os medidos, até 10%% de respostas inválidas).", tarefa, modelo))
			melhores[tarefa] = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range recomendacoes {
		fmt.Fprintf(&b, "\n%s\n", r)
	}
	if err := dados.DiretorioPrivado(dir); err != nil {
		return err
	}
	nome := "ia-benchmark-" + strings.NewReplacer(":", "", "-", "").Replace(rodada) + ".md"
	p := filepath.Join(dir, nome)
	if err := os.WriteFile(p, []byte(b.String()), 0600); err != nil {
		return err
	}
	return dados.RestringirArquivo(p)
}

// AvaliarPrazos usa datas fixas e relativas, sem dados reais.
func (c *Cliente) AvaliarPrazos(ctx context.Context, modelo string, teto float64, gasto *float64) ResultadoModelo {
	res := ResultadoModelo{Tarefa: "prazo", Modelo: modelo, PorCampo: map[string]float64{}}
	var lats []time.Duration
	for _, k := range []struct{ texto, data string }{{"Entregar até 20/11/2026.", "2026-11-20"}, {"Responder até amanhã.", "2026-11-15"}, {"Sem prazo definido.", ""}} {
		if ctx.Err() != nil || (teto > 0 && *gasto >= teto) {
			break
		}
		e := EntradaTriagem{Hoje: "2026-11-14", Corpo: k.texto}
		s := &SugestaoIA{}
		err := c.completarPrazo(ctx, "avaliacao", modelo, e, s)
		*gasto += s.CustoUSD
		res.CustoTotal += s.CustoUSD
		res.N++
		lats = append(lats, s.Duracao)
		if err != nil {
			res.Invalidas++
		} else if s.Prazo == k.data {
			res.Acerto++
		}
	}
	if res.N > 0 {
		res.Acerto /= float64(res.N)
		res.CustoMil = res.CustoTotal / float64(res.N) * 1000
	}
	res.P50, res.P95 = percentil(lats, .5), percentil(lats, .95)
	return res
}
