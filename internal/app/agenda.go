package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"tars/internal/conecta"
	"tars/internal/paineltrabalho"
)

type clienteAgenda interface {
	Buscar(context.Context, time.Time, time.Time) ([]conecta.Evento, error)
	Criar(context.Context, string, string, string, time.Time, time.Time, []string) error
}

func (a *App) caldav(ctx context.Context) (clienteAgenda, error) {
	link, err := a.Dados.Config(ctx, "agenda/url")
	if err != nil {
		return nil, err
	}
	if link == "" {
		return nil, paineltrabalho.Regra("Conecte o calendário CalDAV nas Integrações.")
	}
	login, err := a.Dados.Config(ctx, "agenda/login")
	if err != nil {
		return nil, err
	}
	senha, err := a.segredo("agenda")
	if err != nil || senha == "" {
		return nil, paineltrabalho.Regra("Confira a senha do calendário no cofre do sistema.")
	}
	agenda := conecta.Agenda{URL: link, Login: login, Senha: senha}
	if a.abrirAgenda != nil {
		return a.abrirAgenda(agenda), nil
	}
	return agenda, nil
}

func (a *App) agenda(w http.ResponseWriter, r *http.Request) {
	if a.Demo {
		agora := time.Now()
		escrever(w, 200, []conecta.Evento{{Titulo: "Revisão de atividades da equipe", Inicio: agora.Add(4 * time.Hour), Fim: agora.Add(5 * time.Hour)}})
		return
	}
	c, err := a.caldav(r.Context())
	if err != nil {
		responder(w, err)
		return
	}
	loc, _ := time.LoadLocation(paineltrabalho.Fuso)
	dia := time.Now().In(loc)
	inicio := time.Date(dia.Year(), dia.Month(), dia.Day(), 0, 0, 0, 0, loc)
	eventos, err := c.Buscar(r.Context(), inicio, inicio.AddDate(0, 0, 15))
	if err != nil {
		falha(w, 422, "A agenda do Conecta não respondeu. Confira o link, o login e a senha.")
		return
	}
	escrever(w, 200, eventos)
}

func (a *App) salvarAgenda(ctx context.Context, link, login, senha string) error {
	link, err := conecta.ValidarColecao(link)
	login = strings.TrimSpace(login)
	if err != nil || login == "" || senha == "" {
		return paineltrabalho.Regra("Informe a URL CalDAV do Conecta, o login institucional e a senha.")
	}
	if err = gravarCofre(a.nomeCofre(), "agenda", senha); err != nil {
		return paineltrabalho.Regra("Desbloqueie o cofre do sistema para salvar a agenda.")
	}
	return a.Dados.SalvarAgenda(ctx, link, login)
}
