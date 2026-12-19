package app

import (
	"context"
	"crypto/rand"
	"net/http"
	"slices"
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

func fusoAgenda() *time.Location {
	loc, _ := time.LoadLocation(paineltrabalho.Fuso)
	return loc
}

func (a *App) eventos(ctx context.Context) ([]conecta.Evento, error) {
	if a.Demo {
		agora := time.Now()
		return []conecta.Evento{{UID: "demo-revisao", Titulo: "Revisão do Portal de serviços", Inicio: agora.Add(4 * time.Hour), Fim: agora.Add(5 * time.Hour)}}, nil
	}
	c, err := a.caldav(ctx)
	if err != nil {
		return nil, err
	}
	dia := time.Now().In(fusoAgenda())
	inicio := time.Date(dia.Year(), dia.Month(), dia.Day(), 0, 0, 0, 0, dia.Location())
	eventos, err := c.Buscar(ctx, inicio, inicio.AddDate(0, 0, 15))
	if err != nil {
		return nil, paineltrabalho.Regra("A agenda do Conecta não respondeu. Confira o link, o login e a senha.")
	}
	return eventos, nil
}

func (a *App) agenda(w http.ResponseWriter, r *http.Request) {
	eventos, err := a.eventos(r.Context())
	if err != nil {
		responder(w, err)
		return
	}
	for i := range eventos {
		eventos[i].Organizacao = origemEvento(eventos[i])
	}
	escrever(w, 200, eventos)
}

func (a *App) criarEventoPessoal(w http.ResponseWriter, r *http.Request) {
	var f struct {
		Titulo, Inicio string
		Minutos        int
		Emails         []string
	}
	if !lerJSON(w, r, &f, 16384) {
		return
	}
	ctx := r.Context()
	horario, err := time.ParseInLocation("2006-01-02T15:04", f.Inicio, fusoAgenda())
	titulo := strings.TrimSpace(f.Titulo)
	if err != nil || !horario.After(time.Now()) || titulo == "" || len([]rune(titulo)) > 150 || f.Minutos < 15 || f.Minutos > 480 || len(f.Emails) > 50 {
		falha(w, 422, "Confira o título, o horário futuro e a duração de 15 a 480 minutos.")
		return
	}
	organizador := a.Email
	if organizador == "" {
		organizador, _ = a.Dados.Config(ctx, "agenda/login")
	}
	organizador, ok := emailNormal(organizador)
	if !ok {
		falha(w, 422, "Use seu endereço institucional como login da agenda.")
		return
	}
	var emails []string
	for _, e := range f.Emails {
		p, ok := emailNormal(e)
		if !ok {
			falha(w, 422, "Confira os endereços dos participantes.")
			return
		}
		if p != organizador && !slices.Contains(emails, p) {
			emails = append(emails, p)
		}
	}
	c, err := a.caldav(ctx)
	if err != nil {
		responder(w, err)
		return
	}
	if err := c.Criar(ctx, rand.Text(), titulo, organizador, horario, horario.Add(time.Duration(f.Minutos)*time.Minute), emails); err != nil {
		falha(w, 422, "O Conecta não confirmou o evento. Confira a agenda antes de tentar novamente.")
		return
	}
	responder(w, nil)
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
