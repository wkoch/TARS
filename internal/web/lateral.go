package web

import (
	"tars/internal/dados"
	"tars/internal/foco"
	"tars/internal/itens"
	"time"
)

// projetoLateral é um projeto ativo mostrado na barra lateral.
type projetoLateral struct {
	ID      int64
	Nome    string
	Cor     string
	Abertas int
}

// dadosLateral acrescenta à moldura os contadores e os projetos da barra lateral.
// Os 5 projetos são os ativos atualizados mais recentemente (decisão do dono em 14/11/2026).
func (s *Servidor) dadosLateral(d map[string]any) {
	hoje := hojeLocal()
	rep := foco.Novo(s.db)
	if rep.DiaAberto(hoje) && !rep.DiaFechado(hoje) {
		d["PodeFechar"] = true
	}
	if rep.DiaAberto(hoje) {
		if escolhas, err := rep.EscolhasDoDia(hoje); err == nil && len(escolhas) > 0 {
			feitos := 0
			for _, e := range escolhas {
				if e.Resultado == "feito" {
					feitos++
				}
			}
			d["ContHoje"] = itoa(feitos) + "/" + itoa(len(escolhas))
			if rep.DiaFechado(hoje) {
				d["ContHoje"] = "fechado"
			}
		}
	}
	s.dadosDelegar(d, hoje)
	_, fila, _, _ := itens.Novo(s.db).ContarAbas()
	if fila > 0 {
		d["ContFilaNav"] = fila
	}
	rows, err := s.db.Query(`SELECT p.id, p.nome, p.cor,
	 (SELECT COUNT(*) FROM item i WHERE i.projeto_id = p.id AND i.estado NOT IN ('concluido','descartado'))
	 FROM projeto p WHERE p.estado = 'ativo' ORDER BY p.atualizado_em DESC, p.id DESC LIMIT 5`)
	if err != nil {
		return
	}
	defer rows.Close()
	var ps []projetoLateral
	for rows.Next() {
		var p projetoLateral
		if rows.Scan(&p.ID, &p.Nome, &p.Cor, &p.Abertas) == nil {
			ps = append(ps, p)
		}
	}
	d["ProjetosLateral"] = ps
}

// opcaoCobrar é um atalho de data no popover Delegar.
type opcaoCobrar struct {
	Rotulo, Data string
	Padrao       bool
}

// dadosDelegar enche o popover Delegar (em toda tela): os nomes já usados,
// os atalhos de data de cobrar e a contagem da barra lateral.
func (s *Servidor) dadosDelegar(d map[string]any, hoje string) {
	var pessoas []string
	if rows, err := s.db.Query(`SELECT aguardando_quem FROM item WHERE aguardando_quem <> ''
		GROUP BY lower(aguardando_quem) ORDER BY COUNT(*) DESC, MAX(atualizado_em) DESC LIMIT 30`); err == nil {
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil {
				pessoas = append(pessoas, p)
			}
		}
		rows.Close()
	}
	d["Pessoas"] = pessoas
	feriados, _ := dados.CarregarFeriados(s.db)
	t, _ := time.Parse("2006-01-02", hoje)
	sexta := t.AddDate(0, 0, (int(time.Friday)-int(t.Weekday())+7)%7)
	if !sexta.After(t) {
		sexta = sexta.AddDate(0, 0, 7)
	}
	d["OpcoesCobrar"] = []opcaoCobrar{
		{Rotulo: "Amanhã", Data: t.AddDate(0, 0, 1).Format("2006-01-02")},
		{Rotulo: "Em 3 dias úteis", Data: dados.SomarDiasUteis(hoje, 3, feriados), Padrao: true},
		{Rotulo: "Sexta", Data: sexta.Format("2006-01-02")},
		{Rotulo: "Em 1 semana", Data: t.AddDate(0, 0, 7).Format("2006-01-02")},
	}
	var n, atrasados int
	_ = s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(CASE WHEN aguardando_ate <= ? THEN 1 ELSE 0 END),0)
		FROM item WHERE estado = 'aguardando' AND delegado_em IS NOT NULL`, hoje).Scan(&n, &atrasados)
	if n > 0 {
		d["ContDelegados"] = n
		d["DelegadosAtrasados"] = atrasados > 0
	}
}
