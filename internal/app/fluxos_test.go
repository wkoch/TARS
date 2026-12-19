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
	h.pedir(post, "/api/sync/conecta", map[string]string{}, 200)
	h.pedir(post, "/api/sync/nao-existe", map[string]string{}, 404)
	h.pedir(post, "/api/projetos", map[string]string{"nome": " "}, 422)
	h.pedir(post, "/api/projetos", map[string]string{"nome": "Projeto de teste"}, 200)
	p := respostaJSON[paineltrabalho.Painel](t, h.pedir(get, "/api/painel", nil, 200))
	projeto := p.Projetos[0].ID
	h.pedir(post, "/api/projetos/"+projeto, map[string]string{"nome": "Projeto revisado"}, 200)
	h.pedir(post, "/api/tarefas", map[string]string{"titulo": "Atividade", "prazo": "2099-02-30"}, 422)
	h.pedir(post, "/api/tarefas", map[string]string{"titulo": "Atividade", "projeto": "ausente"}, 422)
	h.pedir(post, "/api/tarefas", map[string]any{"titulo": "Atividade", "projeto": projeto, "prazo": "2099-02-28", "urgente": true, "pedido": "Pedido fictício"}, 200)
	p = respostaJSON[paineltrabalho.Painel](t, h.pedir(get, "/api/painel", nil, 200))
	if len(p.Agora) != 1 || p.Agora[0].Pedido != "Pedido fictício" || p.Projetos[0].Nome != "Projeto revisado" {
		t.Fatalf("estado: %+v", p)
	}
	id := fmt.Sprintf("/api/itens/%d", p.Agora[0].ID)
	h.pedir(post, fmt.Sprintf("/api/tarefas/%d", p.Agora[0].ID), map[string]string{"titulo": "Atividade revisada", "projeto": projeto}, 200)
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

func TestIntegracoesEResultadosPreservadosEmFalha(t *testing.T) {
	a := testarApp(t, false)
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	ctx := context.Background()
	post, get := http.MethodPost, http.MethodGet
	mailFalha := false
	a.lerCorreio = func(_ context.Context, u, s string) ([]paineltrabalho.Item, error) {
		if u != "login-teste" || s != "senha-teste" {
			t.Fatal("credenciais IMAP erradas")
		}
		if mailFalha {
			return nil, errors.New("servidor indisponível")
		}
		return []paineltrabalho.Item{{Referencia: "email-1", Titulo: "E-mail de teste", Ocorrido: time.Now().UnixMilli(),
			Email: &paineltrabalho.Correio{Para: []string{"login-teste@example.test"}, Cc: []string{"outro@example.test"}, Texto: "Olá, Pessoa Teste. Seu material chegou."}}}, nil
	}
	h.pedir(post, "/api/sync/conecta", map[string]string{}, 422)
	h.pedir(post, "/api/sync/ticktick", map[string]string{}, 404)
	h.pedir(post, "/api/integracoes/ticktick", map[string]string{"segredo": "token-ficticio"}, 404)
	h.pedir(post, "/api/integracoes/conecta", map[string]string{"usuario": "login-teste"}, 422)
	h.pedir(post, "/api/integracoes/desconhecida", map[string]string{}, 404)
	h.pedir(post, "/api/integracoes/conecta", map[string]string{"usuario": "login-teste", "segredo": "senha-teste", "nome": "Pessoa Teste"}, 200)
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
	a.correio.Lock()
	h.pedir(post, "/api/sync/conecta", map[string]string{}, 422)
	a.correio.Unlock()
	h.pedir(post, "/api/sync/conecta", map[string]string{}, 200)
	mailFalha = true
	h.pedir(post, "/api/sync/conecta", map[string]string{}, 422)
	p := respostaJSON[struct {
		paineltrabalho.Painel
		Erros map[string]string
	}](t, h.pedir(get, "/api/painel", nil, 200))
	if len(p.Erros) != 1 || len(p.Fila) != 1 || len(p.Fontes) != 1 {
		t.Fatalf("falha de sincronismo apagou a última visão: %+v", p)
	}
	origem := p.Fila[0]
	if c := p.Correio[origem.ID]; !c.Direto || !c.Mencao || c.Copia {
		t.Fatalf("sinais de destinatário: %+v", c)
	}
	vincular := map[string]any{"titulo": "Acompanhar e-mail", "vincular": origem.ID}
	h.pedir(post, "/api/tarefas", vincular, 200)
	h.pedir(post, "/api/tarefas", vincular, 404)
	item, err := a.Dados.Item(ctx, origem.ID)
	if err != nil || !item.Tarefa || item.Fonte != "conecta" || item.Referencia != origem.Referencia || item.Titulo != "Acompanhar e-mail" {
		t.Fatalf("vínculo local divergente: %+v, %v", item, err)
	}
	mailFalha = false
	h.pedir(post, "/api/sync/conecta", map[string]string{}, 200)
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
