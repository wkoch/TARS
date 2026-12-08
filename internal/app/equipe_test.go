package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zalando/go-keyring"

	"tars/internal/conecta"
	"tars/internal/paineltrabalho"
)

func TestEquipeIsolaContasEConfirmaAcoesDaChefia(t *testing.T) {
	keyring.MockInit()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pasta := t.TempDir()
	e, err := AbrirEquipe(ctx, pasta, "7878", "https://tars.example.test", pasta, fstest.MapFS{"index.html": {Data: []byte("TARS")}, "assets/app.js": {Data: []byte("app")}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	h := e.Handler()
	requisitar := func(metodo, path string, cookie *http.Cookie, form any, codigo int) *httptest.ResponseRecorder {
		t.Helper()
		dados, _ := json.Marshal(form)
		r := httptest.NewRequest(metodo, e.origem.String()+path, bytes.NewReader(dados))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", e.origem.String())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != codigo {
			t.Fatalf("%s %s: %d, queria %d, %s", metodo, path, w.Code, codigo, w.Body.String())
		}
		return w
	}
	obj := func(w *httptest.ResponseRecorder) map[string]json.RawMessage {
		t.Helper()
		var a map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	ativar := func(link string) *http.Cookie {
		t.Helper()
		i := strings.LastIndex(link, "/")
		token := link[i+1:]
		w := requisitar("POST", "/api/auth/ativar", nil, map[string]string{"senha": "uma-senha-ficticia-123", "token": token}, 200)
		c := w.Result().Cookies()[0]
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
			t.Fatal("cookie sem proteção")
		}
		requisitar("POST", "/api/auth/ativar", nil, map[string]string{"senha": "uma-senha-ficticia-123", "token": token}, 422)
		return c
	}
	raiz, err := e.CriarAdmin(ctx, "william", "William de Teste", "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	original := raiz
	raiz, err = e.CriarAdmin(ctx, "william", "William de Teste", "admin@example.test")
	if err != nil || raiz == original {
		t.Fatalf("reemissão do convite inicial: %v", err)
	}
	requisitar("POST", "/api/auth/ativar", nil, map[string]string{"token": original[strings.LastIndex(original, "/")+1:], "senha": "senha-de-teste-ficticia"}, 422)
	admin := ativar(raiz)
	if _, err = e.CriarAdmin(ctx, "william", "William de Teste", "admin@example.test"); err == nil {
		t.Fatal("conta ativa não pode ser recriada pelo bootstrap")
	}
	requisitar("GET", "/", nil, nil, 200)
	requisitar("GET", "/assets/app.js", nil, nil, 200)
	requisitar("GET", "/api/sessao", admin, nil, 200)
	requisitar("DELETE", "/api/painel", admin, nil, 405)
	requisitar("POST", "/api/auth/entrar", nil, map[string]string{"usuario": "william", "senha": "curta"}, 422)
	requisitar("POST", "/api/auth/ativar", nil, map[string]string{"token": "invalido", "senha": "senha-de-teste-ficticia"}, 422)
	requisitar("POST", "/api/auth/entrar", nil, map[string]string{"usuario": "william", "senha": "errada-e-longa"}, 401)
	sessao := requisitar("POST", "/api/auth/entrar", nil, map[string]string{"usuario": " WILLIAM ", "senha": "uma-senha-ficticia-123"}, 200).Result().Cookies()[0]
	requisitar("POST", "/api/auth/sair", sessao, map[string]string{}, 200)
	requisitar("GET", "/api/painel", sessao, nil, 401)
	requisitar("GET", "/api/admin/desconhecida", admin, nil, 404)
	requisitar("POST", "/api/admin/convite", admin, Conta{Usuario: "fora", Perfil: "admin"}, 422)
	requisitar("POST", "/api/admin/convite", admin, Conta{Usuario: "!", Perfil: "usuario"}, 422)
	requisitar("POST", "/api/admin/remover", admin, map[string]string{"usuario": "william"}, 404)
	criar := func(usuario, perfil string) *http.Cookie {
		t.Helper()
		w := requisitar("POST", "/api/admin/convite", admin, Conta{Usuario: usuario, Perfil: perfil, Nome: usuario, Email: usuario + "@example.test"}, 200)
		var link string
		if err := json.Unmarshal(obj(w)["link"], &link); err != nil {
			t.Fatal(err)
		}
		return ativar(link)
	}
	cChefia := criar("ana", "chefia")
	cOutra := criar("outra", "usuario")
	requisitar("POST", "/api/admin/convite", admin, Conta{Usuario: "outra", Nome: "Outro nome", Perfil: "usuario", Email: "outra@example.test"}, 422)
	requisitar("POST", "/api/admin/convite", admin, Conta{Usuario: "quarta", Nome: "Outra chefia", Perfil: "chefia", Email: "quarta@example.test"}, 422)
	requisitar("GET", "/api/chefia/desconhecida", cChefia, nil, 404)
	requisitar("GET", "/api/chefia/agenda?usuario=ausente", cChefia, nil, 404)
	requisitar("GET", "/api/chefia/agenda?usuario=william", cChefia, nil, 422)
	wzip := requisitar("GET", "/api/extensao.zip", cOutra, nil, 200)
	z, err := zip.NewReader(bytes.NewReader(wzip.Body.Bytes()), int64(wzip.Body.Len()))
	if err != nil || !slices.ContainsFunc(z.File, func(f *zip.File) bool { return f.Name == "manifest.json" }) {
		t.Fatalf("ZIP da extensão: %v", err)
	}
	pareamento := requisitar("POST", "/api/integracoes/extensao", cOutra, map[string]string{}, 200)
	var tokenExtensao string
	if err := json.Unmarshal(obj(pareamento)["token"], &tokenExtensao); err != nil {
		t.Fatal(err)
	}
	captura := func(token string, codigo int) {
		r := httptest.NewRequest("GET", e.origem.String()+"/captura/pendentes", nil)
		r.Header.Set("X-TARS-Token", token)
		r.Header.Set("Origin", "chrome-extension://teste")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != codigo {
			t.Fatalf("acesso da extensão: %d", w.Code)
		}
	}
	captura("", 401)
	captura("chave-ficticia-que-nao-existe", 401)
	captura(tokenExtensao, 200)
	for _, pergunta := range []string{" ", "@ausente Como está a Wedo?", "Priorize Wedo para todos", "Priorize @william", "Quero reunião com todos em 2099-02-30 15h", "Quero reunião com @ana 15h"} {
		requisitar("POST", "/api/chefia/chat", cChefia, map[string]string{"pergunta": pergunta}, 422)
	}
	if w := requisitar("POST", "/api/chefia/chat", cChefia, map[string]string{"pergunta": "Quais atividades de astronomia?"}, 200); !strings.Contains(w.Body.String(), "Não encontrei") {
		t.Fatal("busca vazia deve ser explícita")
	}
	requisitar("GET", "/api/painel", nil, nil, 401)
	requisitar("GET", "/api/chefia/relatorio", admin, nil, 403)
	requisitar("GET", "/api/admin/contas", cChefia, nil, 403)
	requisitar("GET", "/api/admin/ia", cChefia, nil, 403)
	requisitar("POST", "/api/admin/ia/limites", cOutra, map[string]any{"valores": []string{"0", "", ""}}, 403)
	requisitar("POST", "/api/admin/ia/limites", admin, map[string]any{"usuario": "ana", "valores": []string{"0", "1.25", ""}}, 200)
	if w := requisitar("GET", "/api/admin/ia", admin, nil, 200); !strings.Contains(w.Body.String(), "1250000000") {
		t.Fatal("painel não mostrou limite individual")
	}
	requisitar("POST", "/api/chefia/chat", cOutra, map[string]string{"pergunta": "atividade"}, 403)
	for _, u := range []string{"william", "outra"} {
		c, err := e.conta(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		p, err := e.painel(c)
		if err != nil {
			t.Fatal(err)
		}
		if err = p.app.Dados.GravarTarefa(ctx, paineltrabalho.Item{TickID: u + "-remota", Titulo: "Pendências Wedo " + u, Detalhe: "anotação interna", Ocorrido: time.Now().UnixMilli()}, 0, false, ""); err != nil {
			t.Fatal(err)
		}
	}
	local := requisitar("GET", "/api/painel", cOutra, nil, 200).Body.String()
	if strings.Contains(local, "Wedo william") {
		t.Fatal("painel pessoal vazou outra conta")
	}
	wrel := requisitar("GET", "/api/chefia/relatorio?usuario=william&atividade=wedo&estado=fila", cChefia, nil, 200).Body.String()
	if !strings.Contains(wrel, "Wedo william") || strings.Contains(wrel, "Wedo outra") || strings.Contains(wrel, "anotação interna") {
		t.Fatal("relatório exibiu campos privados ou ignorou os filtros")
	}
	wrel = requisitar("GET", "/api/chefia/relatorio?projeto=inexistente&estado=concluida", cChefia, nil, 200).Body.String()
	if strings.Contains(wrel, "Wedo") {
		t.Fatal("relatório ignorou o projeto")
	}
	porPessoa := requisitar("GET", "/api/chefia/painel?usuario=william", cChefia, nil, 200).Body.String()
	if !strings.Contains(porPessoa, "Wedo william") || strings.Contains(porPessoa, "Wedo outra") {
		t.Fatal("visualização fora do escopo")
	}
	buscar := func(q string) string {
		return requisitar("POST", "/api/chefia/chat", cChefia, map[string]string{"pergunta": q}, 200).Body.String()
	}
	if texto := buscar("@william Como estão as pendências da Wedo?"); !strings.Contains(texto, "Wedo william") || strings.Contains(texto, "Wedo outra") {
		t.Fatal("menção fora do escopo")
	}
	if texto := buscar("Quem está trabalhando na Wedo?"); !strings.Contains(texto, "Wedo william") || !strings.Contains(texto, "Wedo outra") {
		t.Fatal("a consulta geral omitiu uma conta")
	}
	proposta := requisitar("POST", "/api/chefia/chat", cChefia, map[string]string{"pergunta": "Quero que o @william resolva as pendências da Wedo."}, 200)
	var d rascunhoEquipe
	if err = json.Unmarshal(obj(proposta)["rascunho"], &d); err != nil || len(d.Itens) != 1 {
		t.Fatalf("proposta inválida: %+v %v", d, err)
	}
	w := requisitar("GET", "/api/painel", admin, nil, 200)
	if string(obj(w)["agora"]) != "[]" {
		t.Fatal("a proposta gravou antes de confirmar")
	}
	requisitar("POST", "/api/chefia/aplicar", cChefia, map[string]any{"id": d.ID, "itens": []int64{999999}}, 422)
	requisitar("POST", "/api/chefia/aplicar", cChefia, map[string]any{"id": d.ID, "itens": []int64{}}, 422)
	requisitar("POST", "/api/chefia/aplicar", cChefia, map[string]any{"id": d.ID, "itens": []int64{d.Itens[0].ID}, "motivo": "Demanda de teste"}, 200)
	w = requisitar("GET", "/api/painel", admin, nil, 200)
	if !strings.Contains(string(obj(w)["agora"]), "Demanda de teste") {
		t.Fatal("o painel não recebeu a urgência")
	}
	requisitar("POST", "/api/chefia/aplicar", cChefia, map[string]any{"id": d.ID, "itens": []int64{d.Itens[0].ID}, "motivo": "Repetição"}, 422)
	if texto := buscar("Quero reunião com todos hoje 15h."); !strings.Contains(texto, "T15:00") || !strings.Contains(texto, "outra") {
		t.Fatal("reunião não preparou a hora e os participantes")
	}
	w = requisitar("POST", "/api/chefia/chat", cChefia, map[string]string{"pergunta": "Quero reunião com @william em 2099-12-01 15:30."}, 200)
	var reuniao rascunhoEquipe
	if err = json.Unmarshal(obj(w)["rascunho"], &reuniao); err != nil || len(reuniao.Pessoas) != 1 || reuniao.Inicio != "2099-12-01T15:30" {
		t.Fatalf("rascunho: %+v, %v", reuniao, err)
	}
	m := map[string]any{"id": reuniao.ID, "titulo": "Revisão de teste", "inicio": reuniao.Inicio, "minutos": 30, "pessoas": []string{"outra"}}
	requisitar("POST", "/api/chefia/aplicar", cChefia, m, 422)
	m["pessoas"] = []string{"william", "william"}
	m["minutos"] = 5
	requisitar("POST", "/api/chefia/aplicar", cChefia, m, 422)
	m["minutos"] = 30
	requisitar("POST", "/api/chefia/aplicar", cChefia, m, 422)
	ana, err := e.conta(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	pana, err := e.painel(ana)
	if err != nil {
		t.Fatal(err)
	}
	agenda := &agendaTeste{falhar: true}
	pana.app.abrirAgenda = func(conecta.Agenda) clienteAgenda { return agenda }
	if err = pana.app.salvarAgenda(ctx, "https://conecta.pr.gov.br/SOGo/dav/test/Calendar/personal", "teste", "senha"); err != nil {
		t.Fatal(err)
	}
	requisitar("GET", "/api/chefia/agenda?usuario=ana", cChefia, nil, 422)
	requisitar("POST", "/api/chefia/aplicar", cChefia, m, 422)
	agenda.falhar = false
	requisitar("GET", "/api/chefia/agenda?usuario=ana", cChefia, nil, 200)
	requisitar("POST", "/api/chefia/aplicar", cChefia, m, 200)
	if agenda.uid != reuniao.ID || !slices.Equal(agenda.emails, []string{"admin@example.test"}) {
		t.Fatalf("reunião fora do rascunho: %+v", agenda)
	}
	requisitar("POST", "/api/admin/remover", admin, map[string]string{"usuario": "outra"}, 200)
	requisitar("GET", "/api/painel", cOutra, nil, 401)
	captura(tokenExtensao, 401)
	requisitar("GET", "/api/chefia/painel?usuario=outra", cChefia, nil, 404)
}

func TestEquipeRecusaOrigemDeFora(t *testing.T) {
	pasta := t.TempDir()
	e, err := AbrirEquipe(context.Background(), pasta, "7878", "https://tars.example.test", pasta, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	r := httptest.NewRequest("POST", "https://tars.example.test/api/auth/entrar", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://fora.example.test")
	w := httptest.NewRecorder()
	e.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("origem externa: %d", w.Code)
	}
}

type agendaTeste struct {
	falhar bool
	uid    string
	emails []string
}

func (a *agendaTeste) Buscar(context.Context, time.Time, time.Time) ([]conecta.Evento, error) {
	if a.falhar {
		return nil, errors.New("agenda indisponível")
	}
	return []conecta.Evento{{Titulo: "Reunião fictícia"}}, nil
}
func (a *agendaTeste) Criar(_ context.Context, id, titulo, email string, inicio, fim time.Time, emails []string) error {
	if a.falhar {
		return errors.New("agenda indisponível")
	}
	a.uid, a.emails = id, emails
	return nil
}

func TestEquipeLimitaTentativasEValidaHost(t *testing.T) {
	base := t.TempDir()
	e, err := AbrirEquipe(context.Background(), base, "7878", "", base, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	r := httptest.NewRequest("GET", "http://fora.example.test/api/sessao", nil)
	w := httptest.NewRecorder()
	e.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("Host externo foi aceito")
	}
	h := pedidos{t: t, h: e.Handler(), host: e.origem.String()}
	e.janela = time.Now()
	e.tentativas = 40
	form := map[string]string{"usuario": "teste", "senha": "ficticia-incorreta"}
	h.pedir("POST", "/api/auth/entrar", form, 429)
	e.janela = time.Now().Add(-time.Minute)
	for range cap(e.autenticar) {
		e.autenticar <- struct{}{}
	}
	h.pedir("POST", "/api/auth/entrar", form, 429)
	for range cap(e.autenticar) {
		<-e.autenticar
	}
	h.pedir("POST", "/api/auth/entrar", form, 401)
}
