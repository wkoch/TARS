package app

import (
	"net/http"
	"strings"

	"tars/internal/paineltrabalho"
)

func (a *App) marcar(w http.ResponseWriter, r *http.Request) {
	var f struct{ Foco, Pedido string }
	if !lerJSON(w, r, &f, 8192) {
		return
	}
	responder(w, a.Dados.Marcar(r.Context(), idRota(r), f.Foco, f.Pedido))
}
func (a *App) delegar(w http.ResponseWriter, r *http.Request) {
	var f struct{ Pessoa, Motivo, Previsto, Destinatario string }
	if !lerJSON(w, r, &f, 16384) {
		return
	}
	destino := paineltrabalho.Destinatario{}
	if strings.TrimSpace(f.Destinatario) != "" {
		if a.resolverDelegado == nil {
			responder(w, paineltrabalho.Regra("Delegações entre contas exigem o modo equipe."))
			return
		}
		var err error
		destino, err = a.resolverDelegado(r.Context(), f.Destinatario)
		if err != nil {
			responder(w, err)
			return
		}
		f.Pessoa = destino.Nome
	}
	responder(w, a.Dados.DelegarPara(r.Context(), idRota(r), f.Pessoa, f.Motivo, f.Previsto, destino))
}
func (a *App) reagendar(w http.ResponseWriter, r *http.Request) {
	var f struct{ Previsto, Motivo string }
	if !lerJSON(w, r, &f, 16384) {
		return
	}
	responder(w, a.Dados.Reagendar(r.Context(), idRota(r), f.Previsto, f.Motivo))
}
func (a *App) retorno(w http.ResponseWriter, r *http.Request) {
	var f struct{ Resultado string }
	if !lerJSON(w, r, &f, 16384) {
		return
	}
	responder(w, a.Dados.Retorno(r.Context(), idRota(r), f.Resultado))
}

func (a *App) concluir(w http.ResponseWriter, r *http.Request) {
	responder(w, a.Dados.Concluir(r.Context(), idRota(r)))
}
