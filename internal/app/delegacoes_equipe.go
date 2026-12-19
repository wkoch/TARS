package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"

	"tars/internal/paineltrabalho"
)

type delegacaoRecebida struct {
	paineltrabalho.Delegacao
	Dono     string `json:"dono"`
	NomeDono string `json:"nomeDono"`
	DonoID   string `json:"donoId"`
}

func (e *Equipe) destinatarios(ctx context.Context, pessoa Conta) ([]participante, error) {
	contas, err := e.contas(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]participante, 0, len(contas))
	for _, c := range contas {
		if c.ID != pessoa.ID {
			out = append(out, participante{Usuario: c.Usuario, Nome: c.Nome})
		}
	}
	return out, nil
}

func (e *Equipe) resolverDelegacao(ctx context.Context, dono Conta, usuario string) (paineltrabalho.Destinatario, error) {
	c, err := e.conta(ctx, strings.ToLower(strings.TrimPrefix(strings.TrimSpace(usuario), "@")))
	if err != nil || c.ID == dono.ID {
		return paineltrabalho.Destinatario{}, paineltrabalho.Regra("Escolha outra conta ativa do TARS.")
	}
	return paineltrabalho.Destinatario{ID: c.ID, Usuario: c.Usuario, Nome: c.Nome}, nil
}

func (e *Equipe) recebidas(w http.ResponseWriter, r *http.Request, c Conta) {
	ctx := r.Context()
	contas, err := e.contas(ctx, false)
	if err != nil {
		responder(w, err)
		return
	}
	out := []delegacaoRecebida{}
	for _, dono := range contas {
		if dono.ID == c.ID {
			continue
		}
		p, err := e.painel(dono)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			responder(w, err)
			return
		}
		delegacoes, err := p.app.Dados.DelegacoesRecebidas(ctx, c.ID)
		if err != nil {
			responder(w, err)
			return
		}
		for _, d := range delegacoes {
			d.Item.Pedido = ""
			out = append(out, delegacaoRecebida{Delegacao: d, Dono: dono.Usuario, NomeDono: dono.Nome, DonoID: dono.ID})
		}
	}
	slices.SortStableFunc(out, func(a, b delegacaoRecebida) int {
		if (a.Retornou == 0) != (b.Retornou == 0) {
			if a.Retornou == 0 {
				return -1
			}
			return 1
		}
		if a.Retornou != 0 && b.Retornou != 0 {
			if a.Retornou > b.Retornou {
				return -1
			}
			if a.Retornou < b.Retornou {
				return 1
			}
		}
		return strings.Compare(a.Previsto, b.Previsto)
	})
	escrever(w, 200, out)
}

func (e *Equipe) agirRecebida(w http.ResponseWriter, r *http.Request, c Conta) {
	var f struct {
		Dono, DonoID, Acao, Texto string
		ID                        int64
	}
	if !lerJSON(w, r, &f, 16384) {
		return
	}
	ctx := r.Context()
	dono, err := e.conta(ctx, f.Dono)
	if err != nil {
		responder(w, err)
		return
	}
	if f.DonoID != dono.ID {
		responder(w, sql.ErrNoRows)
		return
	}
	p, err := e.painel(dono)
	if err != nil {
		responder(w, err)
		return
	}
	if f.Acao == "historico" {
		n, err := p.app.Dados.NotasDelegacao(ctx, f.ID, c.ID)
		if err != nil {
			responder(w, err)
			return
		}
		escrever(w, 200, n)
		return
	}
	responder(w, p.app.Dados.AtuarNaDelegacao(ctx, f.ID, paineltrabalho.Destinatario{ID: c.ID, Nome: c.Nome}, f.Acao, f.Texto))
}
