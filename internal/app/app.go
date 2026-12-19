// Package app serve a interface local e liga as operações do painel às fontes.
package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"

	"tars/extensao"
	"tars/internal/captura"
	"tars/internal/conecta"
	"tars/internal/fonte/imap"
	"tars/internal/openrouter"
	"tars/internal/paineltrabalho"
)

type App struct {
	Dados  *paineltrabalho.Dados
	Demo   bool
	Base   string
	Porta  string
	Assets fs.FS

	Origem            string
	Conta             string
	Nome, Email       string
	inferir           func(context.Context, []openrouter.Mensagem) (string, string, string)
	organizacao       sync.Mutex
	organizacaoAtiva  func(context.Context) bool
	propostas         sync.Map
	PastaExtensao     string
	RegistrarExtensao func(context.Context, string) error
	resolverDelegado  func(context.Context, string) (paineltrabalho.Destinatario, error)
	listarDelegados   func(context.Context) ([]participante, error)

	abrirAgenda func(conecta.Agenda) clienteAgenda
	lerCorreio  func(context.Context, string, string) ([]paineltrabalho.Item, error)

	correio  sync.Mutex
	extensao sync.Mutex
	estados  sync.Map
	plano    estadoPlanejador
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/painel", a.painel)
	mux.HandleFunc("GET /api/sessao", func(w http.ResponseWriter, _ *http.Request) { escrever(w, 200, map[string]bool{"equipe": false}) })
	mux.HandleFunc("GET /api/organizacao", a.painelOrganizacao)
	mux.HandleFunc("POST /api/organizacao/rodar", a.organizarAgora)
	mux.HandleFunc("POST /api/organizacao/desfazer", a.desfazerOrganizacao)
	mux.HandleFunc("GET /api/agenda", a.agenda)
	mux.HandleFunc("GET /api/integracoes", a.integracoes)
	mux.HandleFunc("POST /api/integracoes/{fonte}", a.configurar)
	mux.HandleFunc("POST /api/sync/{fonte}", a.sincronizar)
	mux.HandleFunc("POST /api/tarefas", a.salvarTarefa)
	mux.HandleFunc("POST /api/tarefas/{id}", a.salvarTarefa)
	mux.HandleFunc("POST /api/tarefas/{id}/reabrir", a.reabrirTarefa)
	mux.HandleFunc("POST /api/tarefas/{id}/lixeira", a.lixeiraTarefa)
	mux.HandleFunc("POST /api/tarefas/{id}/subtarefas", a.salvarSubtarefa)
	mux.HandleFunc("POST /api/projetos", a.salvarProjeto)
	mux.HandleFunc("POST /api/projetos/{id}", a.salvarProjeto)
	mux.HandleFunc("POST /api/projetos/{id}/arquivo", a.arquivarProjeto)
	mux.HandleFunc("POST /api/projetos/{projeto}/secoes", a.salvarSecao)
	mux.HandleFunc("POST /api/projetos/{projeto}/secoes/{id}", a.salvarSecao)
	mux.HandleFunc("POST /api/projetos/{projeto}/secoes/{id}/remover", a.removerSecao)
	mux.HandleFunc("POST /api/itens/{id}/foco", a.marcar)
	mux.HandleFunc("POST /api/itens/{id}/concluir", a.concluir)
	mux.HandleFunc("POST /api/itens/{id}/delegar", a.delegar)
	mux.HandleFunc("POST /api/delegacoes/{id}/retorno", a.retorno)
	mux.HandleFunc("POST /api/delegacoes/{id}/reagendar", a.reagendar)
	mux.HandleFunc("GET /api/itens/{id}/detalhes", a.detalhesAtividade)
	mux.HandleFunc("POST /api/itens/{id}/notas", a.registrarNota)
	mux.HandleFunc("POST /api/itens/{id}/triagem", a.classificarCorreio)
	mux.HandleFunc("POST /api/assistente/chat", a.chatPessoal)
	mux.HandleFunc("POST /api/assistente/foco", a.sugerirFoco)
	mux.HandleFunc("POST /api/plano/corrigir", a.corrigirPlano)
	mux.HandleFunc("POST /api/plano/preferencias/{id}", a.alterarPreferenciaPlano)
	mux.HandleFunc("POST /api/assistente/aplicar", func(w http.ResponseWriter, r *http.Request) { a.aplicarProposta(mux, w, r) })
	mux.HandleFunc("POST /api/agenda/eventos", a.criarEventoPessoal)
	mux.HandleFunc("POST /captura", a.capturar)
	mux.HandleFunc("GET /captura/pendentes", a.pendentes)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, a.Assets, "index.html") })
	mux.Handle("GET /assets/", http.FileServerFS(a.Assets))
	mux.Handle("GET /favicon.svg", http.FileServerFS(a.Assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cabecalhos(w, r)
		origem := a.Origem
		if origem == "" {
			host, porta, err := net.SplitHostPort(r.Host)
			if err != nil || porta != a.Porta || (host != "localhost" && host != "127.0.0.1") {
				falha(w, http.StatusForbidden, "Abra o endereço local exibido pelo TARS.")
				return
			}
			origem = "http://" + r.Host
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && !permitirJSON(w, r, origem) {
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func cabecalhos(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'self' 'unsafe-inline'")
	if !strings.HasPrefix(r.URL.Path, "/assets/") {
		w.Header().Set("Cache-Control", "no-store")
	}
}

func permitirJSON(w http.ResponseWriter, r *http.Request, origem string) bool {
	o := r.Header.Get("Origin")
	if (o != "" && o != origem) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		falha(w, http.StatusForbidden, "A solicitação deve partir do TARS.")
		return false
	}
	if strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0] != "application/json" {
		falha(w, http.StatusUnsupportedMediaType, "Envie os dados em JSON.")
		return false
	}
	return true
}

func escrever(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func falha(w http.ResponseWriter, status int, mensagem string) {
	escrever(w, status, map[string]string{"erro": mensagem})
}

func responder(w http.ResponseWriter, err error) {
	var regra paineltrabalho.Regra
	switch {
	case err == nil:
		escrever(w, http.StatusOK, map[string]bool{"ok": true})
	case errors.As(err, &regra):
		falha(w, http.StatusUnprocessableEntity, regra.Error())
	case errors.Is(err, sql.ErrNoRows):
		falha(w, http.StatusNotFound, "Este item não está mais disponível. Atualize o painel.")
	default:
		// Erros remotos podem incluir conteúdo institucional ou credenciais.
		slog.Error("falha de operação local", "tipo", fmt.Sprintf("%T", err))
		falha(w, http.StatusInternalServerError, "A operação falhou. Atualize o painel e tente novamente.")
	}
}

func lerJSON(w http.ResponseWriter, r *http.Request, v any, limite int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limite)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		var grande *http.MaxBytesError
		if errors.As(err, &grande) {
			falha(w, http.StatusRequestEntityTooLarge, "O envio ultrapassou o tamanho permitido.")
		} else {
			falha(w, http.StatusBadRequest, "O formato do envio é inválido.")
		}
		return false
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		falha(w, http.StatusBadRequest, "Envie um único objeto JSON.")
		return false
	}
	return true
}

func idRota(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func (a *App) painel(w http.ResponseWriter, r *http.Request) {
	agora := time.Now()
	p, err := a.Dados.Painel(r.Context(), agora)
	if err != nil {
		responder(w, err)
		return
	}
	vinculos, err := a.Dados.VinculosOrganizacao(r.Context())
	if err != nil {
		responder(w, err)
		return
	}
	plano, err := a.planoParaPainel(r.Context(), p, agora)
	if err != nil {
		responder(w, err)
		return
	}
	erros := map[string]string{}
	a.estados.Range(func(k, v any) bool { erros[k.(string)] = v.(string); return true })
	escrever(w, http.StatusOK, struct {
		paineltrabalho.Painel
		Organizacao []paineltrabalho.VinculoOrganizacao `json:"organizacao"`
		Demo        bool                                `json:"demo"`
		Erros       map[string]string                   `json:"erros"`
		Plano       planoDoDia                          `json:"plano"`
	}{p, vinculos, a.Demo, erros, plano})
}

func (a *App) nomeCofre() string {
	if a.Conta == "" {
		return cofre
	}
	return cofre + " " + a.Conta
}

func (a *App) segredo(chave string) (string, error) {
	valor, err := lerCofre(a.nomeCofre(), chave)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return valor, err
}

func (a *App) integracoes(w http.ResponseWriter, r *http.Request) {
	if a.Demo {
		escrever(w, http.StatusOK, map[string]any{"usuario": "", "cofre": true,
			"host": net.JoinHostPort(imap.HostExpresso, imap.PortaExpresso)})
		return
	}
	usuario, err := a.Dados.Config(r.Context(), "imap/usuario")
	if err != nil {
		responder(w, err)
		return
	}
	nome, _ := a.Dados.Config(r.Context(), "imap/nome")
	if nome == "" {
		nome = a.Nome
	}
	agendaURL, _ := a.Dados.Config(r.Context(), "agenda/url")
	agendaLogin, _ := a.Dados.Config(r.Context(), "agenda/login")
	ext, eExt := a.segredo("extensao")
	senha, eIMAP := a.segredo("imap/" + usuario)
	escrever(w, 200, map[string]any{"usuario": usuario, "nomeCorreio": nome, "extensao": ext != "", "conecta": usuario != "" && senha != "",
		"agenda": agendaURL != "", "agendaURL": agendaURL, "agendaLogin": agendaLogin, "cofre": eExt == nil && eIMAP == nil, "host": net.JoinHostPort(imap.HostExpresso, imap.PortaExpresso)})
}

func (a *App) configurar(w http.ResponseWriter, r *http.Request) {
	if a.Demo {
		falha(w, 422, "A demonstração usa dados de exemplo.")
		return
	}
	var form struct{ Usuario, Segredo, Link, Nome string }
	if !lerJSON(w, r, &form, 8192) {
		return
	}
	if len(form.Segredo) > 4096 || len(form.Usuario) > 254 || len(form.Link) > 2048 || len(form.Nome) > 254 {
		falha(w, 422, "Confira os dados da integração.")
		return
	}
	ctx := r.Context()
	guardar := func(chave, valor string) bool {
		if err := gravarCofre(a.nomeCofre(), chave, valor); err != nil {
			falha(w, 422, "Desbloqueie o cofre do sistema e tente salvar novamente.")
			return false
		}
		return true
	}
	switch r.PathValue("fonte") {
	case "agenda":
		responder(w, a.salvarAgenda(ctx, form.Link, form.Usuario, form.Segredo))
		return
	case "conecta":
		form.Usuario = strings.TrimSpace(form.Usuario)
		if form.Usuario == "" || form.Segredo == "" {
			falha(w, 422, "Informe o login e a senha do Conecta.")
			return
		}
		if !guardar("imap/"+form.Usuario, form.Segredo) {
			return
		}
		if err := a.Dados.SalvarConfiguracaoCorreio(ctx, form.Usuario, strings.TrimSpace(form.Nome)); err != nil {
			responder(w, err)
			return
		}
	case "extensao":
		if a.Origem == "" && a.Porta != "7878" {
			falha(w, 422, "A extensão procura o TARS na porta 7878.")
			return
		}
		a.extensao.Lock()
		defer a.extensao.Unlock()
		base := a.PastaExtensao
		if base == "" {
			base = a.Base
		}
		pasta, err := extensao.InstalarNaBase(base)
		if err != nil {
			responder(w, err)
			return
		}
		token, err := a.segredo("extensao")
		if err != nil {
			falha(w, 422, "Desbloqueie o cofre do sistema para parear a extensão.")
			return
		}
		if token == "" {
			token = rand.Text()
			if !guardar("extensao", token) {
				return
			}
		}
		if a.RegistrarExtensao != nil {
			if err := a.RegistrarExtensao(ctx, token); err != nil {
				responder(w, err)
				return
			}
		}
		servidor := a.Origem
		if servidor == "" {
			servidor = "http://127.0.0.1:7878"
		}
		escrever(w, 200, map[string]string{"token": token, "pasta": pasta, "servidor": servidor})
		return
	default:
		falha(w, 404, "Integração desconhecida.")
		return
	}
	responder(w, nil)
}

func (a *App) autorizarExtensao(w http.ResponseWriter, r *http.Request) bool {
	origem := r.Header.Get("Origin")
	if origem != "" {
		u, err := url.Parse(origem)
		if err != nil || (u.Scheme != "chrome-extension" && u.Scheme != "moz-extension") {
			falha(w, 403, "Origem da extensão recusada.")
			return false
		}
	}
	token, _ := a.segredo("extensao")
	if a.Demo || token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(r.Header.Get("X-TARS-Token"))) != 1 {
		falha(w, 401, "Confira o token nas opções da extensão.")
		return false
	}
	return true
}

func (a *App) capturar(w http.ResponseWriter, r *http.Request) {
	if !a.autorizarExtensao(w, r) {
		return
	}
	var corpo captura.Corpo
	if !lerJSON(w, r, &corpo, 5<<20) {
		return
	}
	resultados, err := a.Dados.Capturar(r.Context(), corpo, time.Now())
	if err != nil {
		responder(w, err)
		return
	}
	a.solicitarPlano()
	escrever(w, 200, map[string]any{"capturas": resultados})
}
func (a *App) pendentes(w http.ResponseWriter, r *http.Request) {
	if !a.autorizarExtensao(w, r) {
		return
	}
	iids, err := a.Dados.Pendentes(r.Context())
	if err != nil {
		responder(w, err)
		return
	}
	escrever(w, 200, map[string]any{"iids": iids})
}

func (a *App) sincronizar(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("fonte") != "conecta" {
		falha(w, 404, "Integração desconhecida.")
		return
	}
	if a.Demo {
		responder(w, nil)
		return
	}
	err := a.sync(r.Context())
	if err == nil {
		a.solicitarPlano()
	}
	responder(w, err)
}

func (a *App) sync(ctx context.Context) error {
	if !a.correio.TryLock() {
		return paineltrabalho.Regra("A sincronização já está em andamento.")
	}
	defer a.correio.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	if err := a.syncConecta(ctx); err != nil {
		var regra paineltrabalho.Regra
		if !errors.As(err, &regra) {
			regra = "A fonte não respondeu. Confira a conexão e as credenciais."
		}
		a.estados.Store("conecta", regra.Error())
		return regra
	}
	a.estados.Delete("conecta")
	return nil
}

func (a *App) syncConecta(ctx context.Context) error {
	usuario, err := a.Dados.Config(ctx, "imap/usuario")
	if err != nil {
		return err
	}
	senha, err := a.segredo("imap/" + usuario)
	if err != nil || usuario == "" || senha == "" {
		return paineltrabalho.Regra("Salve o login e a senha do Conecta em Integrações.")
	}
	ler := a.lerCorreio
	if ler == nil {
		ler = imap.Recentes
	}
	emails, err := ler(ctx, usuario, senha)
	if err != nil {
		return paineltrabalho.Regra("O Conecta não respondeu. Confira o login, a senha e a rede.")
	}
	nome, _ := a.Dados.Config(ctx, "imap/nome")
	if nome == "" {
		nome = a.Nome
	}
	for _, i := range emails {
		if i.Email != nil {
			i.Email.Direto = contemEndereco(i.Email.Para, a.Email, usuario)
			i.Email.Copia = contemEndereco(i.Email.Cc, a.Email, usuario)
			i.Email.Mencao = mencionaPessoa(i.Titulo+" "+i.Email.Texto, nome, a.Email, usuario)
		}
	}
	return a.Dados.GravarCorreio(ctx, emails, time.Now())
}

func (a *App) AtualizarPeriodicamente(ctx context.Context) {
	a.atualizarPeriodicamente(ctx, 5*time.Minute, 15*time.Minute)
}

func (a *App) atualizarPeriodicamente(ctx context.Context, sincronismo, organizacao time.Duration) {
	if a.Demo {
		return
	}
	t := time.NewTicker(sincronismo)
	defer t.Stop()
	proximaOrganizacao := time.Now().Add(sincronismo / 2)
	atualizarFontes := func() {
		if usuario, _ := a.Dados.Config(ctx, "imap/usuario"); usuario != "" {
			_ = a.sync(ctx)
		}
		a.atualizarAgendaPlano(ctx, time.Now())
	}
	atualizarOrganizacao := func() {
		if a.organizacaoAtiva != nil && time.Now().After(proximaOrganizacao) {
			proximaOrganizacao = time.Now().Add(organizacao)
			if a.organizacaoAtiva(ctx) {
				_, _ = a.organizar(ctx)
			}
		}
	}
	atualizarFontes()
	for ctx.Err() == nil {
		_ = a.atualizarPlano(ctx, time.Now())
		atualizarOrganizacao()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			atualizarFontes()
		case <-a.plano.canal():
		}
	}
}
