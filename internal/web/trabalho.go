package web

import (
	"net/http"
	"strconv"

	"tars/internal/foco"
	"tars/internal/itens"
)

// linhaTrab é uma linha do modo trabalho: a folha mais o link para o sistema de origem.
type linhaTrab struct {
	LinhaFolha
	Sistema string
}

// dadosTrabalho monta só o que o modo trabalho mostra: as linhas da folha de hoje.
func (s *Servidor) dadosTrabalho(hoje string) (map[string]any, error) {
	escolhas, err := foco.Novo(s.db).EscolhasDoDia(hoje)
	if err != nil {
		return nil, err
	}
	rep := itens.Novo(s.db)
	linhas := linhasFolha(s.db, escolhas)
	out := make([]linhaTrab, 0, len(linhas))
	feitos, resolvidas, abertas := 0, 0, 0
	for _, l := range linhas {
		t := linhaTrab{LinhaFolha: l}
		if it, err := rep.Obter(l.ItemID); err == nil {
			t.Sistema = linkSistema(it)
		}
		if l.Feito {
			feitos++
		}
		if l.Resultado != "" {
			resolvidas++
		} else {
			abertas++
		}
		out = append(out, t)
	}
	return map[string]any{
		"Folha": montarFolha(s.db, hoje), "Linhas": out, "Feitos": feitos, "Total": len(out),
		"Todos": len(out) > 0 && resolvidas == len(out), "Titulo": "Focar",
		"Abertas": abertas, "Livre": abertas < 6,
	}, nil
}

// trabalhoTela é a tela de foco: nada além das linhas que você escolheu para hoje.
func (s *Servidor) trabalhoTela(w http.ResponseWriter, r *http.Request) {
	if s.exigirFechamento(w, r) {
		return
	}
	hoje := hojeLocal()
	if !foco.Novo(s.db).DiaAberto(hoje) || foco.Novo(s.db).DiaFechado(hoje) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	d, err := s.dadosTrabalho(hoje)
	if err != nil {
		s.erro(w, err)
		return
	}
	// Focar usa a moldura inteira, com a barra lateral recolhida: a busca
	// (Ctrl K), o assistente, o sino e os atalhos continuam funcionando.
	d["ClasseCorpo"] = "modo-trabalho"
	s.render(w, "trabalho.html", base{Titulo: "Focar"}, d)
}

// trabalhoFeito marca a linha e devolve só a lista do modo trabalho.
func (s *Servidor) trabalhoFeito(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Linha do dia não encontrada. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := foco.Novo(s.db).MarcarFeito(id); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	d, err := s.dadosTrabalho(hojeLocal())
	if err != nil {
		s.erro(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "trabalho-lista", d); err != nil {
		s.erro(w, err)
	}
}

// trabalhoDesmarcar reabre uma linha feita no Focar, como a bolinha da folha.
func (s *Servidor) trabalhoDesmarcar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Linha do dia não encontrada. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := foco.Novo(s.db).DesmarcarFeito(id); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	d, err := s.dadosTrabalho(hojeLocal())
	if err != nil {
		s.erro(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "trabalho-lista", d); err != nil {
		s.erro(w, err)
	}
}
