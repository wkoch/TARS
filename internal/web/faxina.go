package web

import (
	"net/http"
	"strings"

	"tars/internal/dados"
	"tars/internal/faxina"
)

func (s *Servidor) faxinaTela(w http.ResponseWriter, r *http.Request) {
	lotes, err := faxina.Listar(s.db)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.render(w, "faxina.html", base{Titulo: "Faxina"}, map[string]any{
		"Lotes": lotes,
	})
}

func (s *Servidor) faxinaFoco(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	id := strings.TrimSpace(r.FormValue("lote"))
	if id == "" {
		http.Error(w, "Lote não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	tarefaID, err := faxina.PonerNoFoco(s.db, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Tarefa criada (<a href=\"/item/" + itoa(int(tarefaID)) + "\">abrir</a>).</span>"))
}

func (s *Servidor) faxinaDescartar(w http.ResponseWriter, r *http.Request) {
	// Só o TARS: descarta os e-mails antigos (muda estado, nunca toca fora).
	n, err := faxina.DescartarEmailsAntigos(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>" + itoa(n) + " e-mails descartados no TARS.</span>"))
}

var _ = dados.Agora
