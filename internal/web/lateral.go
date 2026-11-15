package web

import (
	"tars/internal/foco"
	"tars/internal/itens"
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
