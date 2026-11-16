package web

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

// linhaDelegada é um item delegado, com há quanto tempo e quando cobrar.
type linhaDelegada struct {
	ID                   int64
	Titulo, Referencia   string
	Quem                 string
	HaDias               int
	Cobrar               string // AAAA-MM-DD
	CobrarTexto, Classe  string // "cobrar hoje" / "vencido", "perto" ou ""
	ProjetoNome, Projeto string
}

// grupoDelegado junta os itens de uma pessoa.
type grupoDelegado struct {
	Quem   string
	Linhas []linhaDelegada
}

// delegadosAbertos lê tudo o que está delegado, da cobrança mais antiga para a mais nova.
func (s *Servidor) delegadosAbertos(hoje string, limite int) []linhaDelegada {
	q := `SELECT i.id, i.titulo, COALESCE(i.referencia,''), i.aguardando_quem, COALESCE(i.aguardando_ate,''), i.delegado_em, COALESCE(p.nome,'')
		FROM item i LEFT JOIN projeto p ON p.id = i.projeto_id
		WHERE i.estado = 'aguardando' AND i.delegado_em IS NOT NULL ORDER BY i.aguardando_ate, i.delegado_em`
	if limite > 0 {
		q += " LIMIT " + strconv.Itoa(limite)
	}
	// Os feriados vêm antes da consulta: o banco tem uma conexão só.
	feriados, _ := dados.CarregarFeriados(s.db)
	rows, err := s.db.Query(q)
	if err != nil {
		return nil
	}
	defer rows.Close()
	h, _ := time.Parse("2006-01-02", hoje)
	var out []linhaDelegada
	for rows.Next() {
		var l linhaDelegada
		var desde string
		if rows.Scan(&l.ID, &l.Titulo, &l.Referencia, &l.Quem, &l.Cobrar, &desde, &l.ProjetoNome) != nil {
			continue
		}
		if t, err := time.Parse(time.RFC3339, desde); err == nil {
			d := t.In(dados.Local())
			l.HaDias = int(h.Sub(time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
		}
		switch {
		case l.Cobrar == "":
		case l.Cobrar < hoje:
			c, _ := time.Parse("2006-01-02", l.Cobrar)
			n := int(h.Sub(c).Hours() / 24)
			l.CobrarTexto, l.Classe = "cobrança atrasada há "+plural(n, "dia", "dias"), "vencido"
		case l.Cobrar == hoje:
			l.CobrarTexto, l.Classe = "cobrar hoje", "vencido"
		default:
			l.CobrarTexto = "cobrar em " + dataLegivel(l.Cobrar)[:5]
			if dados.SomarDiasUteis(hoje, 2, feriados) >= l.Cobrar {
				l.Classe = "perto"
			}
		}
		out = append(out, l)
	}
	return out
}

func plural(n int, um, varios string) string {
	if n == 1 {
		return "1 " + um
	}
	return strconv.Itoa(n) + " " + varios
}

// delegados é a tela de tudo o que está com outras pessoas.
func (s *Servidor) delegados(w http.ResponseWriter, r *http.Request) {
	hoje := hojeLocal()
	linhas := s.delegadosAbertos(hoje, 0)
	porCobranca := r.URL.Query().Get("ordem") == "cobranca"
	var grupos []grupoDelegado
	if !porCobranca {
		idx := map[string]int{}
		for _, l := range linhas {
			k := strings.ToLower(strings.TrimSpace(l.Quem))
			i, ok := idx[k]
			if !ok {
				i = len(grupos)
				idx[k] = i
				grupos = append(grupos, grupoDelegado{Quem: l.Quem})
			}
			grupos[i].Linhas = append(grupos[i].Linhas, l)
		}
		// As linhas já vêm pela cobrança; o grupo com a cobrança mais antiga vem primeiro.
		sort.SliceStable(grupos, func(a, b int) bool {
			ca, cb := grupos[a].Linhas[0].Cobrar, grupos[b].Linhas[0].Cobrar
			if ca != cb {
				return ca < cb
			}
			return strings.ToLower(grupos[a].Quem) < strings.ToLower(grupos[b].Quem)
		})
	}
	atrasados := 0
	for _, l := range linhas {
		if l.Classe == "vencido" {
			atrasados++
		}
	}
	s.render(w, "delegados.html", base{Titulo: "Delegados"}, map[string]any{
		"Linhas": linhas, "Grupos": grupos, "PorCobranca": porCobranca, "Total": len(linhas),
		"Atrasados": atrasados, "CSRF": s.csrf,
	})
}

// itemCobrar registra que o dono cobrou e marca a próxima cobrança.
func (s *Servidor) itemCobrar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	proxima := r.FormValue("cobrar_em")
	if proxima == "outra" {
		proxima = r.FormValue("cobrar_data")
	}
	if err := itens.Novo(s.db).Cobrar(id, proxima); err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Não foi possível registrar a cobrança", err.Error()+".")
		return
	}
	http.Redirect(w, r, voltaSegura(r, "/delegados"), http.StatusSeeOther)
}
