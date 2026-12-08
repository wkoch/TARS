package app

import (
	"context"
	"crypto/rand"
	"net/http"
	"strings"
	"time"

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
	var f struct{ Pessoa, Motivo, Previsto string }
	if !lerJSON(w, r, &f, 16384) {
		return
	}
	a.movimentos.Lock()
	defer a.movimentos.Unlock()
	responder(w, a.Dados.Delegar(r.Context(), idRota(r), f.Pessoa, f.Motivo, f.Previsto))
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

func (a *App) escreverTickTick(ctx context.Context, acao func(context.Context, clienteTickTick) error) error {
	if !a.tick.TryLock() {
		return paineltrabalho.Regra("Aguarde a operação em andamento no TickTick.")
	}
	defer a.tick.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	if a.Demo {
		return acao(ctx, nil)
	}
	return a.comTickTick(ctx, func(c clienteTickTick) error { return acao(ctx, c) })
}

func (a *App) criarTarefa(w http.ResponseWriter, r *http.Request) {
	var f struct {
		Titulo, Descricao, Projeto, Prazo, Pedido string
		Vincular                                  int64
		Urgente                                   bool
	}
	if !lerJSON(w, r, &f, 16384) {
		return
	}
	f.Titulo = strings.TrimSpace(f.Titulo)
	f.Pedido = strings.TrimSpace(f.Pedido)
	if f.Titulo == "" || len([]rune(f.Titulo)) > 250 || len([]rune(f.Descricao)) > 4000 || len([]rune(f.Pedido)) > 300 || paineltrabalho.ValidarPrazo(f.Prazo) != nil {
		falha(w, 422, "Confira o título, o prazo e o tamanho dos campos.")
		return
	}
	err := a.escreverTickTick(r.Context(), func(ctx context.Context, c clienteTickTick) error {
		if err := a.Dados.ProjetoExiste(ctx, f.Projeto); err != nil {
			return err
		}
		if f.Vincular != 0 {
			i, err := a.Dados.Item(ctx, f.Vincular)
			if err != nil {
				return err
			}
			if i.TickID != "" {
				return paineltrabalho.Regra("Este item já está vinculado ao TickTick.")
			}
		}
		var i paineltrabalho.Item
		if c == nil {
			i = paineltrabalho.Item{TickID: novoID(), Projeto: f.Projeto, Titulo: f.Titulo, Detalhe: f.Descricao, Prazo: f.Prazo, Ocorrido: time.Now().UnixMilli()}
		} else {
			var err error
			i, err = c.CriarTarefa(ctx, f.Titulo, f.Descricao, f.Projeto, f.Prazo, f.Urgente)
			if err != nil {
				return paineltrabalho.Regra("A criação não foi confirmada. Sincronize o TickTick antes de tentar de novo.")
			}
		}
		if err := a.Dados.GravarTarefa(ctx, i, f.Vincular, f.Urgente, f.Pedido); err != nil && c != nil {
			return paineltrabalho.Regra("O TickTick recebeu a tarefa. Sincronize para recuperar a cópia local.")
		} else {
			return err
		}
	})
	responder(w, err)
}

func (a *App) criarProjeto(w http.ResponseWriter, r *http.Request) {
	var f struct{ Nome string }
	if !lerJSON(w, r, &f, 8192) {
		return
	}
	f.Nome = strings.TrimSpace(f.Nome)
	if f.Nome == "" || len([]rune(f.Nome)) > 120 {
		falha(w, 422, "Informe um nome de até 120 caracteres.")
		return
	}
	err := a.escreverTickTick(r.Context(), func(ctx context.Context, c clienteTickTick) error {
		p := paineltrabalho.Projeto{ID: novoID(), Nome: f.Nome, Cor: "#9eaaed"}
		if c != nil {
			var err error
			p, err = c.CriarProjeto(ctx, f.Nome)
			if err != nil {
				return paineltrabalho.Regra("A criação do projeto não foi confirmada. Sincronize antes de tentar de novo.")
			}
		}
		if err := a.Dados.GravarProjeto(ctx, p); err != nil && c != nil {
			return paineltrabalho.Regra("O TickTick recebeu o projeto. Sincronize para recuperar a cópia local.")
		} else {
			return err
		}
	})
	responder(w, err)
}

func (a *App) concluir(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a.movimentos.Lock()
	defer a.movimentos.Unlock()
	// Serializa com criar/vincular e lê o vínculo após adquirir a trava.
	if !a.tick.TryLock() {
		responder(w, paineltrabalho.Regra("Aguarde a operação em andamento no TickTick."))
		return
	}
	defer a.tick.Unlock()
	item, err := a.Dados.ItemParaConcluir(ctx, idRota(r))
	if err != nil {
		responder(w, err)
		return
	}
	if item.TickID != "" && !a.Demo {
		remoto, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		err = a.comTickTick(remoto, func(c clienteTickTick) error {
			if err := c.Concluir(remoto, item.Projeto, item.TickID); err != nil {
				return paineltrabalho.Regra("O TickTick não confirmou a conclusão. Sincronize e confira a tarefa.")
			}
			return nil
		})
		if err != nil {
			responder(w, err)
			return
		}
	}
	responder(w, a.Dados.Concluir(ctx, item.ID))
}

func novoID() string { return "demo-" + rand.Text() }

func (a *App) renomearProjeto(w http.ResponseWriter, r *http.Request) {
	var f struct{ Nome string }
	if !lerJSON(w, r, &f, 8192) {
		return
	}
	id := r.PathValue("id")
	f.Nome = strings.TrimSpace(f.Nome)
	if id == "" || f.Nome == "" || len([]rune(f.Nome)) > 120 {
		falha(w, 422, "Informe um nome de até 120 caracteres.")
		return
	}
	err := a.escreverTickTick(r.Context(), func(ctx context.Context, c clienteTickTick) error {
		if err := a.Dados.ProjetoExiste(ctx, id); err != nil {
			return err
		}
		if c != nil {
			if err := c.RenomearProjeto(ctx, id, f.Nome); err != nil {
				return paineltrabalho.Regra("O TickTick não confirmou a alteração. Sincronize e confira o projeto.")
			}
		}
		return a.Dados.RenomearProjeto(ctx, id, f.Nome)
	})
	responder(w, err)
}

func (a *App) renomearTarefa(w http.ResponseWriter, r *http.Request) {
	var f struct{ Titulo string }
	if !lerJSON(w, r, &f, 8192) {
		return
	}
	f.Titulo = strings.TrimSpace(f.Titulo)
	if f.Titulo == "" || len([]rune(f.Titulo)) > 250 {
		falha(w, 422, "Informe um título de até 250 caracteres.")
		return
	}
	err := a.escreverTickTick(r.Context(), func(ctx context.Context, c clienteTickTick) error {
		item, err := a.Dados.Item(ctx, idRota(r))
		if err != nil {
			return err
		}
		if item.Fonte != "ticktick" || item.TickID == "" {
			return paineltrabalho.Regra("Edite o título pela fonte desta atividade.")
		}
		if c != nil {
			if err := c.RenomearTarefa(ctx, item, f.Titulo); err != nil {
				return paineltrabalho.Regra("O TickTick não confirmou a alteração. Sincronize e confira a tarefa.")
			}
		}
		return a.Dados.RenomearTarefa(ctx, item.ID, f.Titulo)
	})
	responder(w, err)
}
