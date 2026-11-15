package web

import (
	"fmt"
	"math"
	"strings"
	"time"

	"tars/internal/dados"
)

// Grafico é um gráfico de área desenhado no servidor, sem biblioteca.
type Grafico struct {
	Larg, Alt int
	Series    []SerieArea
	Grade     []LinhaGrade
	Rotulos   []RotuloX
	Rotulo    string // frase para aria-label
}

// SerieArea traz os caminhos SVG de uma série: a área preenchida e a linha.
type SerieArea struct{ Area, Linha string }

// LinhaGrade é uma linha horizontal com o valor que ela marca.
type LinhaGrade struct {
	Y     int
	Texto string
}

// RotuloX é um rótulo do eixo horizontal.
type RotuloX struct {
	X      int
	Texto  string
	Ancora string // start, middle ou end: o primeiro e o último não saem do quadro
}

const margemEsq, margemBaixo, margemTopo = 34, 18, 8

// Area calcula os caminhos de séries de mesmo tamanho num retângulo larg×alt.
// Séries vazias ou de tamanhos diferentes viram gráfico sem séries.
func Area(series [][]float64, larg, alt int) []SerieArea {
	return AreaAte(series, larg, alt, 0)
}

// AreaAte é Area com o topo da escala fixado (0 usa o maior valor).
func AreaAte(series [][]float64, larg, alt int, topo float64) []SerieArea {
	if len(series) == 0 || len(series[0]) == 0 {
		return nil
	}
	n := len(series[0])
	max := 0.0
	for _, s := range series {
		if len(s) != n {
			return nil
		}
		for _, v := range s {
			if v > max {
				max = v
			}
		}
	}
	if topo > max {
		max = topo
	}
	if max <= 0 {
		max = 1
	}
	base := float64(alt - margemBaixo)
	altura := base - margemTopo
	x := func(i int) float64 {
		if n == 1 {
			return float64(margemEsq)
		}
		return float64(margemEsq) + float64(i)*float64(larg-margemEsq-4)/float64(n-1)
	}
	var out []SerieArea
	for _, s := range series {
		var l strings.Builder
		for i, v := range s {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&l, "%s%.1f %.1f ", cmd, x(i), base-v/max*altura)
		}
		linha := strings.TrimSpace(l.String())
		area := fmt.Sprintf("%s L%.1f %.1f L%.1f %.1fZ", linha, x(n-1), base, x(0), base)
		out = append(out, SerieArea{Area: area, Linha: linha})
	}
	return out
}

// graficoGastoIA monta o gasto diário do mês corrente: triagem e o resto.
func (s *Servidor) graficoGastoIA() *Grafico {
	agora := time.Now().In(dados.Local())
	inicio := time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, dados.Local())
	dias := agora.Day()
	triagem, resto := make([]float64, dias), make([]float64, dias)
	rows, err := s.db.Query(`SELECT em, finalidade, custo_usd FROM chamada_ia WHERE em >= ?`, inicio.UTC().Add(-24*time.Hour).Format(time.RFC3339))
	if err != nil {
		return nil
	}
	defer rows.Close()
	total := 0.0
	for rows.Next() {
		var em, fin string
		var custo float64
		if rows.Scan(&em, &fin, &custo) != nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, em)
		if err != nil {
			continue
		}
		t = t.In(dados.Local())
		if t.Before(inicio) || t.Day() > dias {
			continue
		}
		total += custo
		if fin == "triagem" {
			triagem[t.Day()-1] += custo
		} else {
			resto[t.Day()-1] += custo
		}
	}
	if total == 0 {
		return nil
	}
	const larg, alt = 560, 180
	max := 0.0
	for i := range triagem {
		max = maxF(max, maxF(triagem[i], resto[i]))
	}
	topo, casas := escalaGrafico(max)
	g := &Grafico{Larg: larg, Alt: alt, Series: AreaAte([][]float64{triagem, resto}, larg, alt, topo),
		Rotulo: fmt.Sprintf("Gasto diário com IA em %s: total US$ %s", agora.Format("01/2006"), strings.Replace(fmt.Sprintf("%.2f", total), ".", ",", 1))}
	base := float64(alt - margemBaixo)
	for _, f := range []float64{0, .5, 1} {
		y := int(base - f*(base-margemTopo))
		g.Grade = append(g.Grade, LinhaGrade{Y: y, Texto: strings.Replace(fmt.Sprintf("%.*f", casas, f*topo), ".", ",", 1)})
	}
	marcas := []int{1, (dias + 1) / 2, dias}
	if dias < 3 {
		marcas = []int{1, dias}[:dias]
	}
	for i, d := range marcas {
		x := margemEsq
		if dias > 1 {
			x = margemEsq + (d-1)*(larg-margemEsq-4)/(dias-1)
		}
		ancora := "middle"
		if i == 0 {
			ancora = "start"
		} else if i == len(marcas)-1 {
			ancora = "end"
		}
		g.Rotulos = append(g.Rotulos, RotuloX{X: x, Texto: itoa(d), Ancora: ancora})
	}
	return g
}

// escalaGrafico arredonda o topo para 1, 2 ou 5 × 10^k e diz quantas casas
// decimais deixam as marcas 0, metade e topo diferentes entre si.
func escalaGrafico(max float64) (topo float64, casas int) {
	if max <= 0 {
		return 1, 0
	}
	p := math.Pow(10, math.Floor(math.Log10(max)))
	for _, m := range []float64{1, 2, 5, 10} {
		if m*p >= max*(1-1e-9) {
			topo = m * p
			break
		}
	}
	meio := topo / 2
	casas = 2
	for casas < 6 && math.Abs(math.Round(meio*math.Pow(10, float64(casas)))/math.Pow(10, float64(casas))-meio) > meio*1e-6 {
		casas++
	}
	return topo, casas
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
