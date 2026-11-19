package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"tars/internal/ia"
	"tars/internal/rotulo"
)

type estadoAnaliseLixeira struct {
	Rodando  bool
	Mensagem string
	Config   string
	Erro     bool
}

type analiseLixeira struct {
	mu      sync.Mutex
	estado  estadoAnaliseLixeira
	ctx     context.Context
	pedidos chan struct{}
}

func (a *analiseLixeira) estadoAtual() estadoAnaliseLixeira {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.estado
}

func (a *analiseLixeira) mostrar(e estadoAnaliseLixeira) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.estado = e
}

// Um trabalhador pertence à vida do servidor. Fechar a aba não interrompe o
// lote, e cliques de outras abas acompanham o mesmo trabalho em andamento.
func (s *Servidor) iniciarAnaliseLixeira(ctx context.Context) <-chan struct{} {
	a := &s.analiseLixeira
	a.ctx = ctx
	a.pedidos = make(chan struct{}, 1)
	fim := make(chan struct{})
	go func() {
		defer close(fim)
		for {
			select {
			case <-ctx.Done():
				return
			case <-a.pedidos:
				if ctx.Err() != nil {
					return
				}
				a.mostrar(s.sincronizarEAnalisarLixeira(ctx))
			}
		}
	}()
	return fim
}

func (s *Servidor) lixeiraSincronizar(w http.ResponseWriter, r *http.Request) {
	a := &s.analiseLixeira
	a.mu.Lock()
	if s.sync == nil || a.ctx == nil || a.ctx.Err() != nil {
		a.mu.Unlock()
		s.paginaErro(w, http.StatusServiceUnavailable, "Sincronização indisponível", "Reinicie o TARS e abra novamente a Lixeira recomendada.")
		return
	}
	if !a.estado.Rodando {
		a.estado = estadoAnaliseLixeira{Rodando: true, Mensagem: "Consultando as pastas de e-mail do Expresso…"}
		a.pedidos <- struct{}{}
	}
	a.mu.Unlock()
	http.Redirect(w, r, "/triagem/lixeira?acompanhar=1", http.StatusSeeOther)
}

func (s *Servidor) lixeiraAndamento(w http.ResponseWriter, r *http.Request) {
	if !HX(r) {
		http.Redirect(w, r, "/triagem/lixeira?acompanhar=1", http.StatusSeeOther)
		return
	}
	estado := s.analiseLixeira.estadoAtual()
	if !estado.Rodando {
		w.Header().Set("HX-Redirect", "/triagem/lixeira")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "lixeira-andamento", map[string]any{"Analise": estado, "Acompanhando": true}); err != nil {
		s.erro(w, err)
	}
}

func (s *Servidor) sincronizarEAnalisarLixeira(ctx context.Context) estadoAnaliseLixeira {
	if err := s.sync(); err != nil {
		return estadoAnaliseLixeira{Erro: true, Config: "email", Mensagem: "Não foi possível concluir a sincronização com o Expresso. Confira a conexão e a conta em Configuração → E-mail e tente novamente."}
	}
	res, err := s.triador.AnalisarLixeira(ctx, func(atual, total int) {
		s.analiseLixeira.mostrar(estadoAnaliseLixeira{Rodando: true, Mensagem: fmt.Sprintf("Caixa sincronizada. Analisando conversa %d de %d…", atual, total)})
	})
	msg := "Caixa sincronizada. "
	if res.Analisadas > 0 {
		msg += rotulo.Plural(res.Analisadas, "conversa analisada", "conversas analisadas") + ". "
	}
	if err != nil {
		switch {
		case errors.Is(err, ia.ErrDesligada):
			msg += "Ligue a IA em Configuração para analisar os e-mails."
		case errors.Is(err, ia.ErrSemChave):
			msg += "Configure a chave do OpenRouter para analisar os e-mails."
		case errors.Is(err, ia.ErrTeto):
			msg += "A análise parou no teto de gasto configurado para a IA."
		case errors.Is(err, ia.ErrModeloFora):
			msg += "Escolha um modelo Jev aprovado para a triagem em Configuração → IA."
		default:
			msg += "A análise foi interrompida. Confira o histórico em IA e tente novamente."
		}
		return estadoAnaliseLixeira{Erro: true, Mensagem: msg, Config: "ia"}
	}
	if res.Pendentes > 0 {
		msg += rotulo.Plural(res.Pendentes, "conversa ainda aguarda análise", "conversas ainda aguardam análise") + ". Clique novamente para continuar."
	} else if res.Analisadas == 0 {
		msg += "Nenhuma conversa pendente na caixa para analisar."
	}
	return estadoAnaliseLixeira{Mensagem: msg}
}
