package web

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
	"tars/internal/itens"
)

// sugVisao é a sugestão da IA como a tela mostra.
type sugVisao struct {
	Prazo, PrazoTrecho, Resumo, UrgenciaMotivo string
	PodePrazo                                  bool
	ItemID                                     int64
	ProjetoID                                  int64
	ProjetoNome                                string
	PodeProjeto                                bool
	AcaoNome                                   string
	Descartavel                                bool
	Urgencia                                   string
	TemPrazo                                   bool
	Estado                                     string
	Ignorada                                   bool
}

var nomesAcaoIA = map[string]string{
	"responder": "responder", "decidir": "decidir", "assinar": "assinar", "ler": "só ler", "aguardar": "aguardar retorno",
}

func nivelUrgenciaTexto(v float64) string {
	switch {
	case v >= 0.875:
		return "crítica"
	case v >= 0.625:
		return "alta"
	case v >= 0.375:
		return "média"
	case v > 0:
		return "baixa"
	}
	return ""
}

// sugestoes carrega as sugestões dos itens de uma lista (uma consulta só).
func sugestoesDe(db *sql.DB, ids []int64) map[int64]*sugVisao {
	out := map[int64]*sugVisao{}
	if len(ids) == 0 {
		return out
	}
	marcas := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := db.Query(`SELECT g.item_id, g.projeto_id, COALESCE(p.nome,''), g.acao, g.descartavel, g.urgencia, g.tem_prazo, g.projeto_estado, g.estado, i.projeto_id, g.prazo, g.prazo_trecho, g.resumo, g.urgencia_motivo, g.prazo_estado, i.estado
		FROM sugestao g JOIN item i ON i.id = g.item_id LEFT JOIN projeto p ON p.id = g.projeto_id
		WHERE g.item_id IN (`+marcas+`)`, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var v sugVisao
		var pid, ipid *int64
		var acao, pest, prazoEstado, itemEstado string
		var desc, urg, prazo float64
		if rows.Scan(&v.ItemID, &pid, &v.ProjetoNome, &acao, &desc, &urg, &prazo, &pest, &v.Estado, &ipid, &v.Prazo, &v.PrazoTrecho, &v.Resumo, &v.UrgenciaMotivo, &prazoEstado, &itemEstado) != nil {
			continue
		}
		v.Ignorada = v.Estado == "ignorada"
		if v.Ignorada {
			continue
		}
		if pid != nil {
			v.ProjetoID = *pid
			v.PodeProjeto = ipid == nil && pest == ""
		}
		v.AcaoNome = nomesAcaoIA[acao]
		v.Descartavel = desc >= 0.8
		v.Urgencia = nivelUrgenciaTexto(urg)
		v.TemPrazo = prazo >= 0.7
		v.PodePrazo = v.Prazo != "" && prazoEstado == "" && itens.Aberto(itemEstado)
		x := v
		out[v.ItemID] = &x
	}
	return out
}

func (s *Servidor) sugestaoDoItem(id int64) *sugVisao {
	return sugestoesDe(s.db, []int64{id})[id]
}

// itemSugestaoProjeto aceita ou ignora o projeto sugerido pela IA.
func (s *Servidor) itemSugestaoProjeto(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	v := s.sugestaoDoItem(id)
	if v == nil || v.ProjetoID == 0 {
		s.naoEncontrado(w, r)
		return
	}
	if r.FormValue("decisao") == "aceitar" {
		if err := ia.AceitarProjeto(s.db, id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	} else {
		if err := ia.RegistrarEscolhaProjeto(s.db, id, nil, true); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
	}
	if !HX(r) {
		http.Redirect(w, r, voltaSegura(r, "/item/"+itoa(int(id))), http.StatusSeeOther)
		return
	}
	// A sugestão some; o botão de projeto da linha é atualizado junto (troca fora de banda).
	m := s.menuDoItem(id)
	m.Oob = true
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "menu-proj", m); err != nil {
		s.erro(w, err)
	}
}

// itemSugestaoIgnorar descarta todas as sugestões da IA para o item (a urgência sai do score).
func (s *Servidor) itemSugestaoIgnorar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	_, _ = s.db.Exec(`UPDATE sugestao SET estado = 'ignorada' WHERE item_id = ?`, id)
	if tx, err := s.db.Begin(); err == nil {
		if itens.RecalcularTx(tx, id) == nil {
			tx.Commit()
		} else {
			tx.Rollback()
		}
	}
	http.Redirect(w, r, "/item/"+itoa(int(id)), http.StatusSeeOther)
}

// itemSugestaoPedir pede agora a sugestão da IA para o item.
func (s *Servidor) itemSugestaoPedir(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancelar()
	if err := s.triador.TriarItem(ctx, id); err != nil {
		s.paginaErro(w, http.StatusBadGateway, "A IA não respondeu", err.Error()+".")
		return
	}
	http.Redirect(w, r, "/item/"+itoa(int(id)), http.StatusSeeOther)
}

// IniciarIA liga o triador em segundo plano (chamado por main).
func (s *Servidor) IniciarIA(ctx context.Context) func() {
	triagem := s.triador.Iniciar(ctx)
	prompts := s.prompts.Iniciar(ctx)
	mem := s.mem.Iniciar(ctx)
	lixeira := s.iniciarAnaliseLixeira(ctx)
	return func() { <-triagem; <-prompts; <-mem; <-lixeira }
}

var _ = dados.Hoje

func (s *Servidor) itemSugestaoPrazo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", 400)
		return
	}
	if err := ia.AceitarPrazo(s.db, id); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if HX(r) {
		w.Header().Set("HX-Redirect", "/item/"+strconv.FormatInt(id, 10))
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/item/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}
