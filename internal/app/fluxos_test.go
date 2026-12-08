package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zalando/go-keyring"

	"tars/internal/captura"
	"tars/internal/conecta"
	"tars/internal/paineltrabalho"
)

func testarApp(t *testing.T, demo bool) *App {
	t.Helper()
	keyring.MockInit()
	base := t.TempDir()
	d, err := paineltrabalho.Abrir(filepath.Join(base, "trabalho.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return &App{Dados: d, Demo: demo, Base: base, Porta: "7878", Assets: fstest.MapFS{
		"index.html": {Data: []byte("TARS")}, "assets/app.js": {Data: []byte("const exemplo = true;")},
	}}
}

type pedidos struct {
	t      *testing.T
	h      http.Handler
	host   string
	cookie *http.Cookie
}

func (p pedidos) pedir(metodo, rota string, corpo any, codigo int) *httptest.ResponseRecorder {
	p.t.Helper()
	var leitor io.Reader
	if corpo != nil {
		b, err := json.Marshal(corpo)
		if err != nil {
			p.t.Fatal(err)
		}
		leitor = strings.NewReader(string(b))
	}
	r := httptest.NewRequest(metodo, p.host+rota, leitor)
	if p.cookie != nil {
		r.AddCookie(p.cookie)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", p.host)
	w := httptest.NewRecorder()
	p.h.ServeHTTP(w, r)
	if w.Code != codigo {
		p.t.Fatalf("%s %s = %d (esperava %d): %s", metodo, rota, w.Code, codigo, w.Body.String())
	}
	return w
}

func respostaJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTrabalhoViaAPI(t *testing.T) {
	a := testarApp(t, true)
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	post, get := http.MethodPost, http.MethodGet
	h.pedir(get, "/", nil, 200)
	h.pedir(get, "/assets/app.js", nil, 200)
	h.pedir(get, "/api/sessao", nil, 200)
	h.pedir(get, "/api/agenda", nil, 200)
	h.pedir(get, "/api/integracoes", nil, 200)
	h.pedir(post, "/api/integracoes/agenda", map[string]string{}, 422)
	h.pedir(post, "/api/sync/ticktick", map[string]string{}, 200)
	h.pedir(post, "/api/sync/nao-existe", map[string]string{}, 404)
	h.pedir(post, "/api/projetos", map[string]string{"nome": " "}, 422)
	h.pedir(post, "/api/projetos", map[string]string{"nome": "Projeto de teste"}, 200)
	p := respostaJSON[paineltrabalho.Painel](t, h.pedir(get, "/api/painel", nil, 200))
	projeto := p.Projetos[0].ID
	h.pedir(post, "/api/projetos/"+projeto+"/renomear", map[string]string{"nome": "Projeto revisado"}, 200)
	h.pedir(post, "/api/tarefas", map[string]string{"titulo": "Atividade", "prazo": "2099-02-30"}, 422)
	h.pedir(post, "/api/tarefas", map[string]string{"titulo": "Atividade", "projeto": "ausente"}, 422)
	a.tick.Lock()
	h.pedir(post, "/api/tarefas", map[string]string{"titulo": "Atividade"}, 422)
	a.tick.Unlock()
	h.pedir(post, "/api/tarefas", map[string]any{"titulo": "Atividade", "projeto": projeto, "prazo": "2099-02-28", "urgente": true, "pedido": "Pedido fictício"}, 200)
	p = respostaJSON[paineltrabalho.Painel](t, h.pedir(get, "/api/painel", nil, 200))
	if len(p.Agora) != 1 || p.Agora[0].Pedido != "Pedido fictício" || p.Projetos[0].Nome != "Projeto revisado" {
		t.Fatalf("estado: %+v", p)
	}
	id := fmt.Sprintf("/api/itens/%d", p.Agora[0].ID)
	h.pedir(post, id+"/renomear", map[string]string{"titulo": "Atividade revisada"}, 200)
	h.pedir(post, id+"/foco", map[string]string{"foco": "normal"}, 200)
	h.pedir(post, id+"/delegar", map[string]string{"pessoa": "Pessoa de teste", "motivo": "Conferência", "previsto": "2099-02-28"}, 200)
	h.pedir(post, id+"/concluir", map[string]string{}, 404)
	h.pedir(post, id+"/foco", map[string]string{"foco": "agora"}, 404)
	p = respostaJSON[paineltrabalho.Painel](t, h.pedir(get, "/api/painel", nil, 200))
	if len(p.Delegacoes) != 1 || len(p.Foco) != 0 || len(p.Fila) != 0 {
		t.Fatalf("delegada não saiu da fila: %+v", p)
	}
	d := fmt.Sprintf("/api/delegacoes/%d", p.Delegacoes[0].ID)
	h.pedir(post, d+"/reagendar", map[string]string{"previsto": "2099-02-28", "motivo": "Mesma data"}, 422)
	h.pedir(post, d+"/reagendar", map[string]string{"previsto": "2099-03-01", "motivo": "Nova janela"}, 200)
	h.pedir(post, d+"/retorno", map[string]string{"resultado": " "}, 422)
	h.pedir(post, d+"/retorno", map[string]string{"resultado": "Revisão entregue"}, 200)
	h.pedir(post, d+"/retorno", map[string]string{"resultado": "Repetição"}, 404)
	h.pedir(post, id+"/concluir", map[string]string{}, 200)
	h.pedir(post, id+"/concluir", map[string]string{}, 404)
	p = respostaJSON[paineltrabalho.Painel](t, h.pedir(get, "/api/painel", nil, 200))
	if d := p.Delegacoes[0]; d.Resultado != "Revisão entregue" || d.Item.Titulo != "Atividade revisada" || len(d.Mudancas) != 1 || d.Mudancas[0].Anterior != "2099-02-28" {
		t.Fatalf("histórico: %+v", d)
	}
}

type tickTeste struct {
	falhar     string
	realizadas []string
}

func (c *tickTeste) executar(nome string) error {
	c.realizadas = append(c.realizadas, nome)
	if c.falhar == nome {
		return errors.New("falha fictícia")
	}
	return nil
}
func (c *tickTeste) Close() error { return c.executar("fechar") }
func (c *tickTeste) Listar(context.Context) ([]paineltrabalho.Projeto, []paineltrabalho.Item, error) {
	return []paineltrabalho.Projeto{{ID: "p", Nome: "Infra de teste"}}, []paineltrabalho.Item{
		{TickID: "t", Projeto: "p", Titulo: "Atividade externa", Ocorrido: time.Now().UnixMilli()},
	}, c.executar("listar")
}
func (c *tickTeste) CriarProjeto(_ context.Context, n string) (paineltrabalho.Projeto, error) {
	return paineltrabalho.Projeto{ID: "novo", Nome: n}, c.executar("criar projeto")
}
func (c *tickTeste) CriarTarefa(_ context.Context, t, d, p, prazo string, _ bool) (paineltrabalho.Item, error) {
	return paineltrabalho.Item{TickID: "vinculo", Titulo: t, Detalhe: d, Projeto: p, Prazo: prazo}, c.executar("criar tarefa")
}
func (c *tickTeste) Concluir(context.Context, string, string) error { return c.executar("concluir") }
func (c *tickTeste) RenomearProjeto(context.Context, string, string) error {
	return c.executar("renomear projeto")
}
func (c *tickTeste) RenomearTarefa(context.Context, paineltrabalho.Item, string) error {
	return c.executar("renomear tarefa")
}

func TestIntegracoesEResultadosPreservadosEmFalha(t *testing.T) {
	a := testarApp(t, false)
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	ctx := context.Background()
	post, get := http.MethodPost, http.MethodGet
	c := &tickTeste{}
	a.abrirTickTick = func(_ context.Context, chave string) (clienteTickTick, error) {
		if chave != "token-ficticio" {
			t.Fatalf("token não veio do cofre: %q", chave)
		}
		if c.falhar == "abrir" {
			return nil, errors.New("indisponível")
		}
		return c, nil
	}
	mailFalha := false
	a.lerCorreio = func(_ context.Context, u, s string) ([]paineltrabalho.Item, error) {
		if u != "login-teste" || s != "senha-teste" {
			t.Fatal("credenciais IMAP erradas")
		}
		if mailFalha {
			return nil, errors.New("servidor indisponível")
		}
		return []paineltrabalho.Item{{Referencia: "email-1", Titulo: "E-mail de teste", Ocorrido: time.Now().UnixMilli()}}, nil
	}
	for _, f := range []string{"ticktick", "conecta"} {
		h.pedir(post, "/api/sync/"+f, map[string]string{}, 422)
	}
	h.pedir(post, "/api/integracoes/ticktick", map[string]string{"segredo": "\r\n"}, 422)
	h.pedir(post, "/api/integracoes/conecta", map[string]string{"usuario": "login-teste"}, 422)
	h.pedir(post, "/api/integracoes/desconhecida", map[string]string{}, 404)
	h.pedir(post, "/api/integracoes/ticktick", map[string]string{"segredo": "token-ficticio"}, 200)
	h.pedir(post, "/api/integracoes/conecta", map[string]string{"usuario": "login-teste", "segredo": "senha-teste"}, 200)
	h.pedir(get, "/api/agenda", nil, 422)
	h.pedir(post, "/api/integracoes/agenda", map[string]string{"link": "https://fora.example.test"}, 422)
	h.pedir(post, "/api/integracoes/agenda", map[string]string{"link": "http://conecta.pr.gov.br/SOGo/dav/conta/Calendar/personal", "usuario": "login-teste", "segredo": "senha-agenda"}, 200)
	obtida, err := a.caldav(ctx)
	agenda, ok := obtida.(conecta.Agenda)
	if err != nil || !ok || agenda.Login != "login-teste" || agenda.Senha != "senha-agenda" || !strings.HasPrefix(agenda.URL, "https://") {
		t.Fatalf("agenda: %s %v", agenda.URL, err)
	}
	if w := h.pedir(get, "/api/integracoes", nil, 200); strings.Contains(w.Body.String(), "token-ficticio") || strings.Contains(w.Body.String(), "senha-") {
		t.Fatal("configuração expôs segredo")
	}
	c.falhar = "abrir"
	h.pedir(post, "/api/sync/ticktick", map[string]string{}, 422)
	c.falhar = ""
	h.pedir(post, "/api/sync/ticktick", map[string]string{}, 200)
	h.pedir(post, "/api/sync/conecta", map[string]string{}, 200)
	c.falhar = "listar"
	mailFalha = true
	h.pedir(post, "/api/sync/ticktick", map[string]string{}, 422)
	h.pedir(post, "/api/sync/conecta", map[string]string{}, 422)
	p := respostaJSON[struct {
		paineltrabalho.Painel
		Erros map[string]string
	}](t, h.pedir(get, "/api/painel", nil, 200))
	if len(p.Erros) != 2 || len(p.Fila) != 2 || len(p.Fontes) != 2 {
		t.Fatalf("falha de sincronismo apagou a última visão: %+v", p)
	}
	cam := map[string]int64{}
	for _, i := range p.Fila {
		cam[i.Fonte] = i.ID
	}
	c.falhar = "criar projeto"
	h.pedir(post, "/api/projetos", map[string]string{"nome": "Novo"}, 422)
	c.falhar = ""
	h.pedir(post, "/api/projetos", map[string]string{"nome": "Novo"}, 200)
	c.falhar = "renomear projeto"
	h.pedir(post, "/api/projetos/novo/renomear", map[string]string{"nome": "Atual"}, 422)
	c.falhar = ""
	h.pedir(post, "/api/projetos/novo/renomear", map[string]string{"nome": "Atual"}, 200)
	vincular := map[string]any{"titulo": "Acompanhar e-mail", "projeto": "novo", "vincular": cam["conecta"]}
	c.falhar = "criar tarefa"
	h.pedir(post, "/api/tarefas", vincular, 422)
	c.falhar = ""
	h.pedir(post, "/api/tarefas", vincular, 200)
	h.pedir(post, "/api/tarefas", vincular, 422)
	h.pedir(post, fmt.Sprintf("/api/itens/%d/renomear", cam["conecta"]), map[string]string{"titulo": "Editar origem"}, 422)
	rota := fmt.Sprintf("/api/itens/%d", cam["ticktick"])
	c.falhar = "renomear tarefa"
	h.pedir(post, rota+"/renomear", map[string]string{"titulo": "Nova versão"}, 422)
	c.falhar = ""
	h.pedir(post, rota+"/renomear", map[string]string{"titulo": "Nova versão"}, 200)
	c.falhar = "concluir"
	h.pedir(post, rota+"/concluir", map[string]string{}, 422)
	if _, err := a.Dados.ItemParaConcluir(ctx, cam["ticktick"]); err != nil {
		t.Fatal("falha remota não pode concluir localmente")
	}
	c.falhar = ""
	h.pedir(post, rota+"/concluir", map[string]string{}, 200)
}

func TestCapturaAutenticadaValidaTamanhoERepeticao(t *testing.T) {
	a := testarApp(t, false)
	if err := gravarCofre(cofre, "extensao", "segredo-de-teste"); err != nil {
		t.Fatal(err)
	}
	h := a.Handler()
	pedir := func(body, token, origem string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7878/captura", strings.NewReader(body))
		r.Header.Set("X-TARS-Token", token)
		r.Header.Set("Origin", origem)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("captura: %d, queria %d: %s", w.Code, status, w.Body.String())
		}
		return w
	}
	const tok = "segredo-de-teste"
	const origem = "chrome-extension://teste"
	pedir(`{}`, "outro", origem, 401)
	pedir(`{}`, tok, "https://fora.example.test", 403)
	pedir(`{}`, tok, origem, 422)
	pedir(`{} {}`, tok, origem, 400)
	pedir(`{"html":"`+strings.Repeat("x", 6<<20)+`"}`, tok, origem, 413)
	b, err := os.ReadFile("../../testdata/workflow/inbox.html")
	if err != nil {
		t.Fatal(err)
	}
	d := captura.Corpo{Fonte: "workflow", CapturadoEm: time.Now().UTC().Format(time.RFC3339Nano), Partes: map[string]string{"table_elements_inbox": string(b)}}
	j, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	repetida := pedir(string(j), tok, origem, 200)
	repetida = pedir(string(j), tok, origem, 200)
	if !strings.Contains(repetida.Body.String(), `"ignorada":true`) {
		t.Fatal("captura repetida não foi reconhecida")
	}
}
