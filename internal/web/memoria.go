package web

import (
	"net/http"
	"strconv"

	"tars/internal/memoria"
)

// memoriaTela é IA → Memória. Nesta etapa só há a aba Hábitos.
func (s *Servidor) memoriaTela(w http.ResponseWriter, r *http.Request) {
	hs, err := memoria.Lista(s.db)
	if err != nil {
		s.erro(w, err)
		return
	}
	grupos := map[string][]memoria.Habito{}
	for _, h := range hs {
		grupos[h.Estado] = append(grupos[h.Estado], h)
	}
	s.render(w, "memoria.html", base{Titulo: "Memória"}, map[string]any{
		"Propostos": grupos["proposto"], "Ativos": grupos["ativo"], "Pausados": grupos["pausado"], "Recusados": grupos["recusado"],
		"Observando": memoria.Observando(s.db), "Pausada": memoria.Pausada(s.db),
	})
}

var frasesDecisao = map[string]string{
	memoria.Aplicar:  "Combinado: passo a aplicar. Dá para desfazer em IA → Memória.",
	memoria.Recusar:  "Certo, não aplico. Só volto a propor com muito mais evidência.",
	memoria.Adiar:    "Pergunto de novo daqui a uma semana.",
	memoria.Pausar:   "Pausado. Continuo observando.",
	memoria.Desfazer: "Desfeito: não aplico mais.",
	memoria.Reativar: "Reativado.",
	memoria.Visto:    "",
}

// memoriaDecidir recebe Aplicar sempre, Não, Agora não, Pausar, Desfazer,
// Reativar e o "Entendi" do aviso de pausa. Com HTMX devolve só o recado que
// substitui a proposta; sem HTMX, volta para a tela de onde veio.
func (s *Servidor) memoriaDecidir(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "hábito inválido", http.StatusBadRequest)
		return
	}
	decisao := r.PathValue("decisao")
	frase, ok := frasesDecisao[decisao]
	if !ok {
		http.Error(w, "decisão inválida", http.StatusBadRequest)
		return
	}
	if _, err := memoria.Decidir(s.db, id, decisao); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if !HX(r) {
		http.Redirect(w, r, voltaSegura(r, "/memoria"), http.StatusSeeOther)
		return
	}
	if r.FormValue("volta") == "lista" {
		w.Header().Set("HX-Refresh", "true")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if frase == "" {
		return
	}
	_ = s.tpls.ExecuteTemplate(w, "habito-feito", frase)
}

// memoriaPausa é o interruptor geral: "Pausar memória e aprendizado".
func (s *Servidor) memoriaPausa(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	if err := memoria.DefinirPausa(s.db, r.FormValue("pausar") == "1"); err != nil {
		s.erro(w, err)
		return
	}
	http.Redirect(w, r, "/memoria", http.StatusSeeOther)
}
