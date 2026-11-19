package web

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"tars/internal/acesso"
	"tars/internal/atualizacao"
	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/fonte/imap"
	"tars/internal/ia"
	"tars/internal/itens"
	"tars/internal/memoria"
	"tars/internal/painel"
	"tars/internal/prompts"
	"tars/internal/rotulo"
	"tars/internal/segredo"
	webfs "tars/web"
)

type Servidor struct {
	biblioteca    *biblioteca.Repositorio
	dirDados      string
	pastaExtensao string
	erroExtensao  error
	Mux           *http.ServeMux
	log           *slog.Logger
	csrf          string
	Porta         int
	db            *sql.DB
	tpls          *template.Template
	sync          func() error
	tokenExt      *tokenExtensao
	acesso        *acesso.Guarda
	muAcesso      sync.Mutex
	// exigirLogin é sempre true em produção; só os testes antigos o desligam.
	exigirLogin    bool
	atualizador    *atualizacao.Atualizador
	painel         *painel.Painel
	ia             *ia.Cliente
	triador        *ia.Triador
	analiseLixeira analiseLixeira
	agente         *ia.Agente
	prompts        *prompts.Executor
	benchmark      *ia.Rodada
	// moverLixeira e testarLixeira falam com o Expresso; os testes trocam por versões falsas.
	moverLixeira   func(ctx context.Context, ids []int64, assinatura string) (*imap.Resultado, error)
	testarLixeira  func() (string, error)
	organizarEmail func(ctx context.Context, ids []int64, assinatura, acao string) (*imap.Resultado, error)
	desfazerEmail  func(ctx context.Context, ops []int64) (*imap.Resultado, error)
	lixeiraChave   []byte
	// O resumo rolante da conversa roda depois da resposta (spec de memória 3.4).
	mem      *memoria.Motor
	benchMem memoria.EstadoBenchmark
	muResumo sync.Mutex
	resumos  sync.WaitGroup
}

func (s *Servidor) Agendar(fn func() error) {
	s.sync = fn
}

// UsarPainel liga o painel público da chefe ao controle em Configuração.
func (s *Servidor) UsarPainel(p *painel.Painel) { s.painel = p }

// UsarAtualizador liga a verificação de versão nova ao aviso e à Configuração.
func (s *Servidor) UsarAtualizador(a *atualizacao.Atualizador) { s.atualizador = a }

func (s *Servidor) syncAgora(w http.ResponseWriter, r *http.Request) {
	if s.sync == nil {
		http.Error(w, "A sincronização não está rodando. Reinicie o TARS.", http.StatusServiceUnavailable)
		return
	}
	if err := s.sync(); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>" + templateEscape(s.frescor()) + "</span>"))
}

func Novo(log *slog.Logger, porta int, db *sql.DB) (*Servidor, error) {
	var b [64]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	tpls, err := template.New("tars").Funcs(template.FuncMap{
		"menuDe": func(l linhaFilaVisao, ps []opcaoMenu) menuProj {
			m := menuProj{ItemID: l.ID, Projetos: ps, ProjetoNome: l.ProjetoNome, ProjetoCor: l.ProjetoCor}
			if l.ProjetoID != nil {
				m.ProjetoID = *l.ProjetoID
			}
			return m
		},
		"dataHora": fmtLocal, "data": dataLegivel, "vazias": vazias, "rotulo": rotulo.De, "dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				if k, ok := kv[i].(string); ok {
					m[k] = kv[i+1]
				}
			}
			return m
		}, "pl": rotulo.Plural, "nomeCor": func(c string) string {
			return map[string]string{"#5f6d7d": "Ardósia", "#727645": "Oliva", "#807262": "Areia", "#a2567c": "Ameixa", "#7a62a9": "Violeta", "#227982": "Petróleo"}[c]
		},
		"icoTipo":           iconeTipoItem,
		"snippetBiblioteca": destacarBiblioteca,
		"score":             func(f float64) string { return formatarPts(f) },
		"pts":               func(f float64) string { return formatarPts(f) },
		"neg":               func(f float64) float64 { return -f },
		"usd":               func(f float64) string { return strings.Replace(fmt.Sprintf("%.3f", f), ".", ",", 1) },
		"pct":               func(f float64) string { return fmt.Sprintf("%.0f%%", f*100) },
		"corClasse": func(cor string) string {
			cor = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(cor)), "#")
			return cor
		},
		"vazioTitulo": func(aba string) string {
			switch aba {
			case "novos":
				return "Nada novo"
			case "fila":
				return "Fila vazia"
			case "aguardando":
				return "Ninguém devendo resposta"
			case "encalhados":
				return "Nada encalhado"
			default:
				return "Nada saiu das fontes"
			}
		},
		"vazioTexto": func(aba string) string {
			switch aba {
			case "novos":
				return "Tudo o que chegou já foi triado. O próximo e-mail ou captura aparece aqui."
			case "fila":
				return "Nada triado esperando."
			case "aguardando":
				return "Itens que você marcar como aguardando aparecem aqui."
			case "encalhados":
				return "Nenhum item parado além do limite."
			default:
				return "Quando um protocolo ou chamado sumir da lista do sistema, ele aparece aqui."
			}
		},
	}).ParseFS(webfs.Templates, "templates/*.html")
	if err != nil {
		return nil, err
	}
	if err := recuperarPlanos(db); err != nil {
		return nil, fmt.Errorf("recuperar planos: %w", err)
	}
	guarda, err := acesso.Novo(db)
	if err != nil {
		return nil, err
	}
	s := &Servidor{
		Mux:          http.NewServeMux(),
		log:          log,
		csrf:         hex.EncodeToString(b[:32]),
		Porta:        porta,
		lixeiraChave: append([]byte(nil), b[32:]...),
		db:           db,
		tpls:         tpls,
		tokenExt:     &tokenExtensao{hex: carregarTokenExtensao()},
		acesso:       guarda,
		ia:           ia.Novo(db, segredo.LerOpenRouter),
		// Sempre ligado em produção; só os testes que não tratam de login o desligam.
		exigirLogin: true,
	}
	s.triador = ia.NovoTriador(db, s.ia, log)
	s.agente = ia.NovoAgente(s.ia)
	s.mem = memoria.NovoMotor(db, s.ia, log)
	s.agente.UsarMemoria(s.mem)
	s.prompts = prompts.NovoExecutor(db, s.ia, log)
	s.benchmark = &ia.Rodada{}
	s.moverLixeira = s.moverLixeiraReal
	s.organizarEmail = func(ctx context.Context, ids []int64, assinatura, acao string) (*imap.Resultado, error) {
		return imap.OrganizarItens(ctx, s.db, s.log, ids, assinatura, acao)
	}
	s.testarLixeira = func() (string, error) { return imap.TestarLixeira(s.db) }
	s.desfazerEmail = func(ctx context.Context, ops []int64) (*imap.Resultado, error) {
		return imap.DesfazerMovimento(ctx, s.db, s.log, ops)
	}
	s.rotas()
	return s, nil
}

func (s *Servidor) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		iniciarPrazosHTTP(w, r)
		s.cabecalhos(w.Header())
		if r.URL.Path == "/captura" || r.URL.Path == "/captura/pendentes" {
			// Fora do CSRF e do login: a extensão autentica com X-TARS-Token (5.1).
			s.Mux.ServeHTTP(w, r)
			return
		}
		if !s.checarHost(r) {
			http.Error(w, "origem recusada", http.StatusForbidden)
			return
		}
		// Recusar antes de ler o corpo: multipart pode ocupar memória e disco.
		if s.exigirLogin && !rotaLivre(r.URL.Path) && !s.logado(r) {
			s.negarSemLogin(w, r)
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				r.MultipartForm.RemoveAll()
			}
		}()
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// O limite precede toda leitura, inclusive PostFormValue no CSRF.
			// 10 MiB preserva o limite anterior dos formulários comuns de net/http.
			limite := int64(10 << 20)
			mensagem := "O formulário ultrapassa o limite de 10 MB."
			if r.URL.Path == "/config/dados/importar" {
				limite = (64 << 30) + (1 << 20)
				mensagem = "O backup ultrapassa o limite de 64 GB."
			} else if strings.HasPrefix(r.URL.Path, "/biblioteca") {
				limite = 51 << 20
				mensagem = "O arquivo ultrapassa o limite de 50 MB."
			} else if r.URL.Path == "/assistente/arquivo" {
				limite = 30 << 20
				mensagem = "O envio ao assistente ultrapassa o limite de 30 MB."
			}
			r.Body = http.MaxBytesReader(w, r.Body, limite)
			var err error
			tipo, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if tipo == "multipart/form-data" {
				err = r.ParseMultipartForm(1 << 20)
			} else {
				err = r.ParseForm()
			}
			if err != nil {
				var grande *http.MaxBytesError
				switch {
				case errors.As(err, &grande):
					http.Error(w, mensagem, http.StatusRequestEntityTooLarge)
				case errors.Is(err, os.ErrDeadlineExceeded):
					http.Error(w, "O envio demorou demais. Tente de novo.", http.StatusRequestTimeout)
				default:
					http.Error(w, "Não foi possível ler o formulário ou arquivo enviado.", http.StatusBadRequest)
				}
				return
			}
			if !s.checarCSRF(r) {
				http.Error(w, "A página expirou. Recarregue a página e tente de novo.", http.StatusForbidden)
				return
			}
		}
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !rotaLivre(r.URL.Path) {
			if _, padrao := s.Mux.Handler(r); padrao == "" {
				s.naoEncontrado(w, r)
				return
			}
		}
		s.Mux.ServeHTTP(w, r)
	})
}

// status responde um recado curto para o lugar ao lado do formulário.
func (s *Servidor) status(w http.ResponseWriter, tipo, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(`<span class="status ` + tipo + `" role="status">` + templateEscape(msg) + `</span>`))
}

// naoEncontrado mostra uma página de verdade, com o menu, em vez de texto solto.
func (s *Servidor) naoEncontrado(w http.ResponseWriter, r *http.Request) {
	s.paginaErro(w, http.StatusNotFound, "Página não encontrada",
		"Esse endereço não existe no TARS, ou o item foi apagado.")
}

func (s *Servidor) paginaErro(w http.ResponseWriter, status int, titulo, texto string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	d := s.dadosBase("nao-encontrado.html", titulo)
	d["Mensagem"] = texto
	if err := s.tpls.ExecuteTemplate(w, "nao-encontrado.html", d); err != nil {
		s.log.Error("renderizar erro", "erro", err)
	}
}

func (s *Servidor) cabecalhos(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
}

func (s *Servidor) checarHost(r *http.Request) bool {
	h := r.Host
	porta := itoa(s.Porta)
	return h == "127.0.0.1:"+porta || h == "localhost:"+porta
}

func (s *Servidor) checarCSRF(r *http.Request) bool {
	if r.Header.Get("X-CSRF-Token") == s.csrf && s.csrf != "" {
		return true
	}
	// Formulário comum do navegador: o campo escondido "csrf" carrega o token.
	if s.csrf != "" && r.PostFormValue("csrf") == s.csrf {
		return true
	}
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" && origemLocal(r, s.Porta) {
		return true
	}
	return false
}

func origemLocal(r *http.Request, porta int) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	p := itoa(porta)
	return o == "http://127.0.0.1:"+p || o == "http://localhost:"+p
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func (s *Servidor) servirEstatico(w http.ResponseWriter, r *http.Request) {
	nome := strings.TrimPrefix(r.URL.Path, "/static/")
	if nome == "" || strings.Contains(nome, "..") || strings.ContainsRune(nome, '/') {
		http.NotFound(w, r)
		return
	}
	b, err := webfs.Static.ReadFile("static/" + nome)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch {
	case strings.HasSuffix(nome, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(nome, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(nome, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	case strings.HasSuffix(nome, ".ttf"):
		w.Header().Set("Content-Type", "font/ttf")
	case strings.HasSuffix(nome, ".txt"):
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	w.Write(b)
}

type base struct {
	CSRF         string
	Titulo       string
	FrescorTexto string
}

func (s *Servidor) dadosBase(pagina, titulo string) map[string]any {
	novos, _, _, _ := itens.Novo(s.db).ContarAbas()
	d := map[string]any{
		"CSRF":           s.csrf,
		"Titulo":         titulo,
		"FrescorTexto":   s.frescor(),
		"FrescorDetalhe": s.detalheFrescor(),
		"Nav":            navDe(pagina),
		"Frescor":        s.selosFrescor(),
		"ClasseCorpo":    "",
	}
	if novos > 0 {
		d["NovosNav"] = novos
	}
	s.dadosLateral(d)
	// Falhas, atualização e hábitos vão para o sino, não para faixas no topo.
	d["Sino"] = s.sino()
	if s.ia != nil {
		if c := s.ia.Custo(); c != nil {
			d["CustoIA"] = c
			d["IAAtiva"] = true
		}
	}
	return d
}

func (s *Servidor) render(w http.ResponseWriter, pagina string, base base, extra map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	d := s.dadosBase(pagina, base.Titulo)
	d["NavProjeto"] = int64(0)
	for k, v := range extra {
		d[k] = v
	}
	if id, _ := d["NavProjeto"].(int64); id > 0 {
		ps, _ := d["ProjetosLateral"].([]projetoLateral)
		for _, p := range ps {
			if p.ID == id {
				d["NavProjetoNaLista"] = true
			}
		}
	}
	if err := s.tpls.ExecuteTemplate(w, pagina, d); err != nil {
		s.log.Error("renderizar", "pagina", pagina, "erro", err)
		http.Error(w, "Algo falhou no TARS. Tente de novo.", http.StatusInternalServerError)
	}
}

// navDe deriva a aba da navegação a partir do nome do template.
func navDe(pagina string) string {
	switch pagina {
	case "biblioteca.html", "documento.html", "biblioteca_pergunta.html":
		return "biblioteca"
	case "hoje.html", "abrir.html", "fechamento.html", "trabalho.html":
		return "hoje"
	case "triagem.html", "item.html", "faxina.html", "lixeira.html", "lixeira_resultado.html":
		return "entrada"
	case "fila.html":
		return "fila"
	case "delegados.html":
		return "delegados"
	case "projetos.html", "projeto.html":
		return "projetos"
	case "config.html":
		return "config"
	case "ia.html", "ia_planos.html", "ia_plano.html", "ia_prompts.html", "ia_benchmark.html", "memoria.html":
		return "ia"
	}
	return ""
}

func (s *Servidor) erro(w http.ResponseWriter, err error) {
	s.log.Error("handler", "erro", err)
	http.Error(w, "Algo falhou no TARS. Tente de novo.", http.StatusInternalServerError)
}

type SeloFrescor struct {
	Rotulo string // "e-mail", "eProtocolo", "Workflow"
	Idade  string // "4 min", "3 h"; vazio quando sem captura
	Sufixo string // " (parcial)", " (divergente)", " (!)" ou "sem captura"
	Estado string // "ok" | "aviso" | "erro" | "sem"
}

// selosFrescor resume a captura mais recente de cada fonte com estado
// para a moldura. Mesma lógica de frescor(): verde → ok, âmbar → aviso,
// vermelho e vermelho! → erro, sem captura → sem.
func (s *Servidor) selosFrescor() []SeloFrescor {
	cfg, _ := dados.ObterConfig(s.db)
	verde, ambar := numeroCfg(cfg, "frescor.verde_h", 4), numeroCfg(cfg, "frescor.ambar_h", 24)
	selos := []SeloFrescor{}
	for _, f := range []struct {
		nome, rotulo string
	}{{"imap", "e-mail"}, {"eprotocolo", "eProtocolo"}, {"workflow", "Workflow"}} {
		idade, completa, divergente, erro, tem := seloFonte(s.db, f.nome)
		if !tem {
			selos = append(selos, SeloFrescor{Rotulo: f.rotulo, Sufixo: "sem captura", Estado: "sem"})
			continue
		}
		estado := "ok"
		switch {
		case erro || divergente:
			estado = "erro"
		case idade > float64(ambar):
			estado = "erro"
		case idade > float64(verde):
			estado = "aviso"
		}
		sufixo := ""
		if !completa {
			sufixo += " (parcial)"
		}
		if divergente {
			sufixo += " (divergente)"
		}
		if erro {
			sufixo += " (!)"
		}
		selos = append(selos, SeloFrescor{Rotulo: f.rotulo, Idade: idadeTexto(idade), Sufixo: sufixo, Estado: estado})
	}
	return selos
}

func (s *Servidor) frescor() string {
	cor := map[string]string{"ok": "verde", "aviso": "âmbar", "erro": "vermelho", "sem": ""}
	partes := []string{}
	for _, selo := range s.selosFrescor() {
		texto := selo.Rotulo
		if selo.Estado != "sem" {
			texto += " há " + selo.Idade
		}
		texto += selo.Sufixo
		if c := cor[selo.Estado]; c != "" {
			texto += " [" + c + "]"
		}
		partes = append(partes, texto)
	}
	return strings.Join(partes, " · ")
}

// seloFonte resume a captura mais recente de uma fonte: idade em horas,
// se a última foi completa, se divergiu e se teve erro nas últimas 24h.
func seloFonte(db *sql.DB, fonte string) (idadeHoras float64, completa, divergente, erro bool, tem bool) {
	var recebida sql.NullString
	err := db.QueryRow(`SELECT recebida_em FROM captura WHERE fonte = ? ORDER BY recebida_em DESC LIMIT 1`, fonte).Scan(&recebida)
	if err != nil || !recebida.Valid || recebida.String == "" {
		var ultima sql.NullString
		if err := db.QueryRow(`SELECT ultima_sync FROM fonte WHERE id = ?`, fonte).Scan(&ultima); err != nil || !ultima.Valid || ultima.String == "" {
			return 0, false, false, false, false
		}
		t, err := time.Parse(time.RFC3339, ultima.String)
		if err != nil {
			return 0, false, false, false, false
		}
		return time.Since(t).Hours(), true, false, false, true
	}
	t, err := time.Parse(time.RFC3339, recebida.String)
	if err != nil {
		return 0, false, false, false, false
	}
	var comp, div int
	_ = db.QueryRow(`SELECT COALESCE(completa,0), COALESCE(divergente,0) FROM captura WHERE fonte = ? ORDER BY recebida_em DESC LIMIT 1`, fonte).Scan(&comp, &div)
	var n int
	corte := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	_ = db.QueryRow(`SELECT COUNT(*) FROM captura WHERE fonte = ? AND recebida_em >= ? AND (COALESCE(erro,'') <> '' OR COALESCE(divergente,0) = 1)`, fonte, corte).Scan(&n)
	return time.Since(t).Hours(), comp == 1, div == 1, n > 0, true
}

func temCaptura(db *sql.DB) (bool, error) {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM captura`).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// detalheFrescor lista cada lista com hora, linhas e completa/parcial/divergente.
func (s *Servidor) detalheFrescor() string {
	rows, err := s.db.Query(`SELECT fonte, lista, escopo, recebida_em, linhas, completa, divergente, COALESCE(erro,'') FROM captura ORDER BY recebida_em DESC LIMIT 20`)
	if err != nil {
		return ""
	}
	defer rows.Close()
	var partes []string
	for rows.Next() {
		var fonte, lista, escopo, recebida string
		var linhas, comp, div int
		var erro string
		if err := rows.Scan(&fonte, &lista, &escopo, &recebida, &linhas, &comp, &div, &erro); err != nil {
			continue
		}
		estado := "completa"
		if comp == 0 {
			estado = "parcial"
		}
		if div == 1 {
			estado += "/divergente"
		}
		p := fonte + "/" + lista + " " + recebida + " " + itoa(linhas) + " linhas " + estado
		if erro != "" {
			p += " erro: " + erro
		}
		_ = escopo
		partes = append(partes, p)
	}
	return strings.Join(partes, "\n")
}

func numeroCfg(cfg map[string]string, chave string, padrao float64) float64 {
	var v float64
	if _, err := fmt.Sscanf(cfg[chave], "%f", &v); err != nil {
		return padrao
	}
	return v
}

func idadeTexto(horas float64) string {
	if horas < 1.0/60.0 {
		return "menos de 1 min"
	}
	if horas < 1 {
		return itoa(int(horas*60)) + " min"
	}
	if horas < 48 {
		return itoa(int(horas)) + " h"
	}
	return itoa(int(horas/24)) + " dias"
}
