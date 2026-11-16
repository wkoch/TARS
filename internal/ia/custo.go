package ia

import (
	"fmt"
	"strconv"
	"time"

	"tars/internal/dados"
)

func inicioUTC(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// Gasto soma o custo de hoje e do mês, no fuso de São Paulo.
func (c *Cliente) Gasto() (dia, mes float64, err error) {
	agora := c.agora().In(dados.Local())
	hoje := time.Date(agora.Year(), agora.Month(), agora.Day(), 0, 0, 0, 0, agora.Location())
	primeiro := time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, agora.Location())
	if err = c.db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia WHERE em >= ?`, inicioUTC(hoje)).Scan(&dia); err != nil {
		return
	}
	err = c.db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia WHERE em >= ?`, inicioUTC(primeiro)).Scan(&mes)
	return
}

// Custo é a linha discreta do rodapé.
type Custo struct {
	Dia, Mes         string // "0,03"
	Tom              string // "", "aviso" (80% do teto) ou "teto"
	TetoDia, TetoMes float64
}

func usd(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	if v > 0 && v < 0.01 {
		s = "0,01"
	}
	out := []byte(s)
	for i, ch := range out {
		if ch == '.' {
			out[i] = ','
		}
	}
	return string(out)
}

// Custo devolve o gasto formatado; nil com a IA desligada (a linha não aparece).
func (c *Cliente) Custo() *Custo {
	cfg := c.cfg()
	if cfg["ia.ativa"] != "true" {
		return nil
	}
	dia, mes, gastoErr := c.Gasto()
	td, _ := strconv.ParseFloat(cfg["ia.teto_dia_usd"], 64)
	tm, _ := strconv.ParseFloat(cfg["ia.teto_mes_usd"], 64)
	cu := &Custo{Dia: usd(dia), Mes: usd(mes), TetoDia: td, TetoMes: tm}
	if gastoErr != nil {
		cu.Dia, cu.Mes, cu.Tom = "indisponível", "indisponível", "teto"
		return cu
	}
	switch {
	case (td > 0 && dia >= td) || (tm > 0 && mes >= tm):
		cu.Tom = "teto"
	case (td > 0 && dia >= 0.8*td) || (tm > 0 && mes >= 0.8*tm):
		cu.Tom = "aviso"
	}
	return cu
}

// Aviso é a faixa que aparece em todas as telas quando algo precisa da atenção do dono.
type Aviso struct {
	Tipo   string // "falha" ou "teto"
	Texto  string
	Modelo string
	// Chave muda a cada falha nova (o id da última chamada que falhou) e a
	// cada dia de teto: dispensar o aviso no sino vale até a próxima.
	Chave string
}

// Aviso devolve a faixa de falha ou de teto; nil quando está tudo bem.
// Falha de modelo nunca é silenciosa: a faixa fica até 3 chamadas seguidas darem certo.
func (c *Cliente) Aviso() *Aviso {
	if c.erroContabilizacao() != nil {
		return &Aviso{Tipo: "falha", Texto: ErrContabilizacao.Error(), Chave: "contabilizacao"}
	}
	cfg := c.cfg()
	if cfg["ia.ativa"] != "true" {
		return nil
	}
	if _, _, err := c.Gasto(); err != nil {
		return &Aviso{Tipo: "falha", Texto: ErrContabilizacao.Error(), Chave: "contabilizacao"}
	}
	if cu := c.Custo(); cu != nil && cu.Tom == "teto" {
		return &Aviso{Tipo: "teto", Texto: "IA pausada: teto de gasto atingido (dia US$ " + usd(cu.TetoDia) + ", mês US$ " + usd(cu.TetoMes) + ").",
			Chave: "teto:" + c.agora().In(dados.Local()).Format("2006-01-02")}
	}
	corte := inicioUTC(c.agora().Add(-24 * time.Hour))
	rows, err := c.db.Query(`SELECT id, modelo, status, COALESCE(erro,'') FROM chamada_ia WHERE em >= ? AND status <> 'teto' ORDER BY id DESC LIMIT 300`, corte)
	if err != nil {
		return nil
	}
	defer rows.Close()
	type est struct {
		oks, falhas int
		parou       bool
		ultimo      string
		ultimoID    int64
		abrir       bool
	}
	por := map[string]*est{}
	var ordem []string
	for rows.Next() {
		var id int64
		var m, st, erro string
		if rows.Scan(&id, &m, &st, &erro) != nil {
			continue
		}
		e := por[m]
		if e == nil {
			e = &est{}
			por[m] = e
			ordem = append(ordem, m)
		}
		if st == "ok" {
			if !e.parou {
				e.oks++
			}
			continue
		}
		if !e.parou {
			e.parou = true
			e.ultimo = erro
			e.ultimoID = id
			e.abrir = e.oks < 3
		}
		e.falhas++
	}
	for _, m := range ordem {
		e := por[m]
		if e.parou && e.abrir {
			return &Aviso{Tipo: "falha", Modelo: m, Chave: fmt.Sprintf("ia:%d", e.ultimoID),
				Texto: fmt.Sprintf("IA: o modelo %s falhou %d %s nas últimas 24 h (último erro: %s).", m, e.falhas, vez(e.falhas), e.ultimo)}
		}
	}
	return nil
}

func vez(n int) string {
	if n == 1 {
		return "vez"
	}
	return "vezes"
}

// LinhaUso é uma linha das tabelas da tela de uso.
type LinhaUso struct {
	Chave    string
	Chamadas int
	Custo    string
}

// Chamada é uma linha do histórico.
type Chamada struct {
	Em, Finalidade, Modelo, Provedor, Status, Erro string
	TokensIn, TokensOut, DuracaoMs                 int
	Custo                                          string
}

// Uso reúne o que a tela /ia mostra.
type Uso struct {
	Dia, Mes      string
	TetoDia       string
	TetoMes       string
	PorFinalidade []LinhaUso
	PorModelo     []LinhaUso
	Ultimas       []Chamada
	Falhas        []Chamada
}

func (c *Cliente) agrupa(coluna string, desde string) []LinhaUso {
	rows, err := c.db.Query(`SELECT `+coluna+`, COUNT(*), COALESCE(SUM(custo_usd),0) FROM chamada_ia WHERE em >= ? GROUP BY 1 ORDER BY 3 DESC, 2 DESC`, desde)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []LinhaUso
	for rows.Next() {
		var l LinhaUso
		var v float64
		if rows.Scan(&l.Chave, &l.Chamadas, &v) == nil {
			l.Custo = usd(v)
			out = append(out, l)
		}
	}
	return out
}

func (c *Cliente) chamadas(onde string, limite int) []Chamada {
	rows, err := c.db.Query(`SELECT em, finalidade, modelo, provedor, tokens_entrada, tokens_saida, duracao_ms, custo_usd, status, COALESCE(erro,'') FROM chamada_ia `+onde+` ORDER BY id DESC LIMIT ?`, limite)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Chamada
	for rows.Next() {
		var x Chamada
		var v float64
		var em string
		if rows.Scan(&em, &x.Finalidade, &x.Modelo, &x.Provedor, &x.TokensIn, &x.TokensOut, &x.DuracaoMs, &v, &x.Status, &x.Erro) != nil {
			continue
		}
		if t, err := time.Parse(time.RFC3339, em); err == nil {
			x.Em = t.In(dados.Local()).Format("02/01 15:04")
		}
		x.Custo = usd(v)
		out = append(out, x)
	}
	return out
}

// Uso monta a tela de uso: custo do dia e do mês, por finalidade e por modelo no mês, últimas chamadas e falhas.
func (c *Cliente) Uso() Uso {
	cfg := c.cfg()
	dia, mes, gastoErr := c.Gasto()
	agora := c.agora().In(dados.Local())
	primeiro := inicioUTC(time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, agora.Location()))
	td, _ := strconv.ParseFloat(cfg["ia.teto_dia_usd"], 64)
	tm, _ := strconv.ParseFloat(cfg["ia.teto_mes_usd"], 64)
	diaTexto, mesTexto := usd(dia), usd(mes)
	if gastoErr != nil {
		diaTexto, mesTexto = "indisponível", "indisponível"
	}
	return Uso{
		Dia: diaTexto, Mes: mesTexto, TetoDia: usd(td), TetoMes: usd(tm),
		PorFinalidade: c.agrupa("finalidade", primeiro), PorModelo: c.agrupa("modelo", primeiro),
		Ultimas: c.chamadas("", 50), Falhas: c.chamadas("WHERE status IN ('erro','json_invalido')", 20),
	}
}
