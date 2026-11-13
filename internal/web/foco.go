package web

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/foco"
	"tars/internal/itens"
)

func hojeLocal() string {
	return dados.Hoje()
}

func (s *Servidor) hoje(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	rep := foco.Novo(s.db)
	hoje := hojeLocal()
	if pend := rep.FechamentoPendente(); pend != "" && pend != hoje {
		http.Redirect(w, r, "/fechamento?data="+pend, http.StatusSeeOther)
		return
	}
	if !rep.DiaAberto(hoje) {
		s.abrirTela(w, r, hoje)
		return
	}
	escolhas, err := rep.EscolhasDoDia(hoje)
	if err != nil {
		s.erro(w, err)
		return
	}
	novos, fila, aguardando, encalhados := itens.Novo(s.db).ContarAbas()
	sairam := itens.Novo(s.db).ContarSairam()
	avisoAbrir, avisoFechar := "", ""
	cfg, _ := dados.ObterConfig(s.db)
	agoraHM := time.Now().In(dados.Local()).Format("15:04")
	if la := cfg["foco.lembrete_abrir"]; la != "" && agoraHM >= la && len(escolhas) == 0 {
		avisoAbrir = "abra o dia"
	}
	if lf := cfg["foco.lembrete_fechar"]; lf != "" && agoraHM >= lf {
		avisoFechar = "feche o dia"
	}
	s.render(w, "hoje.html", base{Titulo: "Hoje"}, map[string]any{
		"Data": hoje, "Escolhas": escolhas,
		"Novos": novos, "Fila": fila, "Aguardando": aguardando, "Encalhados": encalhados,
		"Sairam":     sairam,
		"AvisoAbrir": avisoAbrir, "AvisoFechar": avisoFechar,
	})
}

func (s *Servidor) abrirTela(w http.ResponseWriter, r *http.Request, hoje string) {
	rep := foco.Novo(s.db)
	sug, err := rep.Sugestao(hoje, 12)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.render(w, "abrir.html", base{Titulo: "Abrir o dia"}, map[string]any{
		"Data": hoje, "Sugestao": sug, "CSRF": s.csrf,
	})
}

func (s *Servidor) diaAbrir(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	var ids []int64
	for _, v := range r.Form["id"] {
		id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			http.Error(w, "item inválido", http.StatusBadRequest)
			return
		}
		ids = append(ids, id)
	}
	if len(ids) > 6 {
		http.Error(w, "escolha no máximo 6", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.AbrirDia(hojeLocal(), ids); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("HX-Redirect", "/")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Servidor) escolhaFeito(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "escolha inválida", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.MarcarFeito(id); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.fragmentoEscolhas(w, hojeLocal())
}

func (s *Servidor) escolhaTrocar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "escolha inválida", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	novoID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("item_id")), 10, 64)
	if err != nil {
		http.Error(w, "informe o item urgente", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.Trocar(id, novoID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.fragmentoEscolhas(w, hojeLocal())
}

func (s *Servidor) diaAdicionar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	itemID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("item_id")), 10, 64)
	if err != nil {
		http.Error(w, "informe o item", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.Adicionar(hojeLocal(), itemID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.fragmentoEscolhas(w, hojeLocal())
}

func (s *Servidor) fragmentoEscolhas(w http.ResponseWriter, hoje string) {
	rep := foco.Novo(s.db)
	escolhas, err := rep.EscolhasDoDia(hoje)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for _, e := range escolhas {
		if e.Resultado != "" {
			continue
		}
		w.Write([]byte("<div id=\"escolha-" + itoa(int(e.ID)) + "\">" + templateEscape(e.Titulo) + "</div>"))
	}
}

func (s *Servidor) fechamentoTela(w http.ResponseWriter, r *http.Request) {
	data := r.URL.Query().Get("data")
	if data == "" {
		data = hojeLocal()
	}
	rep := foco.Novo(s.db)
	pend, err := rep.Pendencias(data)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.render(w, "fechamento.html", base{Titulo: "Fechamento"}, map[string]any{
		"Data": data, "Pendencias": pend, "Categorias": s.listaCategorias(), "CSRF": s.csrf,
	})
}

func (s *Servidor) fechamentoResolver(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "escolha inválida", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	resultado := r.FormValue("resultado")
	var cat *int64
	if c := strings.TrimSpace(r.FormValue("categoria_id")); c != "" {
		v, err := strconv.ParseInt(c, 10, 64)
		if err != nil {
			http.Error(w, "categoria inválida", http.StatusBadRequest)
			return
		}
		cat = &v
	}
	rep := foco.Novo(s.db)
	if err := rep.Resolver(id, resultado, cat, strings.TrimSpace(r.FormValue("justificativa"))); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Resolvido.</span>"))
}

func (s *Servidor) diaFechar(w http.ResponseWriter, r *http.Request) {
	rep := foco.Novo(s.db)
	data := hojeLocal()
	if p := rep.FechamentoPendente(); p != "" {
		data = p
	}
	if err := rep.FecharDia(data); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("HX-Redirect", "/")
	w.WriteHeader(http.StatusNoContent)
}

var _ = sql.ErrNoRows
