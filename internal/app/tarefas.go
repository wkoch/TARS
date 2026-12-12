package app

import (
	"database/sql"
	"net/http"

	"tars/internal/paineltrabalho"
)

func (a *App) salvarTarefa(w http.ResponseWriter, r *http.Request) {
	var f paineltrabalho.FormularioTarefa
	if !lerJSON(w, r, &f, 32768) {
		return
	}
	id := idRota(r)
	if r.PathValue("id") != "" && id <= 0 {
		responder(w, sql.ErrNoRows)
		return
	}
	id, err := a.Dados.SalvarTarefa(r.Context(), id, f)
	if err != nil {
		responder(w, err)
		return
	}
	escrever(w, http.StatusOK, map[string]int64{"id": id})
}

func (a *App) reabrirTarefa(w http.ResponseWriter, r *http.Request) {
	responder(w, a.Dados.ReabrirTarefa(r.Context(), idRota(r)))
}

func (a *App) lixeiraTarefa(w http.ResponseWriter, r *http.Request) {
	var f struct{ Remover bool }
	if lerJSON(w, r, &f, 8192) {
		responder(w, a.Dados.RemoverTarefa(r.Context(), idRota(r), f.Remover))
	}
}

func (a *App) salvarProjeto(w http.ResponseWriter, r *http.Request) {
	var p paineltrabalho.Projeto
	if !lerJSON(w, r, &p, 16384) {
		return
	}
	id, err := a.Dados.SalvarProjeto(r.Context(), r.PathValue("id"), p)
	if err != nil {
		responder(w, err)
		return
	}
	escrever(w, http.StatusOK, map[string]string{"id": id})
}

func (a *App) arquivarProjeto(w http.ResponseWriter, r *http.Request) {
	var f struct{ Arquivar bool }
	if lerJSON(w, r, &f, 8192) {
		responder(w, a.Dados.ArquivarProjeto(r.Context(), r.PathValue("id"), f.Arquivar))
	}
}

func (a *App) salvarSecao(w http.ResponseWriter, r *http.Request) {
	var f struct{ Nome string }
	if !lerJSON(w, r, &f, 8192) {
		return
	}
	id := idRota(r)
	if r.PathValue("id") != "" && id <= 0 {
		responder(w, sql.ErrNoRows)
		return
	}
	responder(w, a.Dados.SalvarSecao(r.Context(), r.PathValue("projeto"), id, f.Nome))
}

func (a *App) removerSecao(w http.ResponseWriter, r *http.Request) {
	responder(w, a.Dados.RemoverSecao(r.Context(), r.PathValue("projeto"), idRota(r)))
}

func (a *App) salvarSubtarefa(w http.ResponseWriter, r *http.Request) {
	var f struct {
		paineltrabalho.Subtarefa
		Remover bool
	}
	if lerJSON(w, r, &f, 8192) {
		responder(w, a.Dados.SalvarSubtarefa(r.Context(), idRota(r), f.Subtarefa, f.Remover))
	}
}
