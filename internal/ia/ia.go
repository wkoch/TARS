// Package ia é a única porta do TARS para modelos de linguagem. Só fala com
// openrouter.ai, só por provedores de retenção zero, com o texto mascarado,
// e registra cada chamada (modelo, custo, resultado) em chamada_ia.
//
// A IA aqui não executa nada: recebe texto (ou perguntas tipadas) e devolve
// texto (ou respostas tipadas). Nenhum pedido leva ferramentas nesta etapa.
package ia

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"tars/internal/dados"
)

// Hospedagem e caminhos: nada além disto é chamado.
const (
	HostOpenRouter  = "openrouter.ai"
	BaseOpenRouter  = "https://" + HostOpenRouter
	CaminhoChat     = "/api/v1/chat/completions"
	CaminhoDecisoes = "/api/alpha/decisions"
)

// Erros que a tela mostra com texto próprio.
var (
	ErrDesligada      = errors.New("a IA está desligada")
	ErrSemChave       = errors.New("falta a chave do OpenRouter")
	ErrModeloFora     = errors.New("modelo fora da lista aprovada")
	ErrTeto           = errors.New("teto de gasto atingido")
	ErrHostNaoPermite = errors.New("host não permitido")
)

// Cliente faz as chamadas. Uma por vez no programa todo.
type Cliente struct {
	atualizarBiblioteca func(context.Context, int64) error
	db                  *sql.DB
	http                *http.Client
	chave               func() (string, error)
	agora               func() time.Time
	esperas             []time.Duration
	fila                filaChamadas
	falhaMu             sync.RWMutex
	falhaContabilizacao error
	mem                 Memoria // bloco de memória nos prompts e na Biblioteca
}

// transporteSeguro recusa qualquer host diferente de openrouter.ai.
type transporteSeguro struct{ base http.RoundTripper }

func (t transporteSeguro) RoundTrip(r *http.Request) (*http.Response, error) {
	if (r.URL.Hostname() != HostOpenRouter || r.URL.Scheme != "https" || (r.URL.Port() != "" && r.URL.Port() != "443") || r.URL.User != nil) && !permitirTeste(r) {
		return nil, fmt.Errorf("%w: %s", ErrHostNaoPermite, r.URL.Host)
	}
	return t.base.RoundTrip(r)
}

// permitirTeste é falso em produção; os testes trocam o Transport inteiro, nunca a URL.
func permitirTeste(*http.Request) bool { return false }

// Novo cria o cliente; chave devolve a chave do OpenRouter (do cofre).
func Novo(db *sql.DB, chave func() (string, error)) *Cliente {
	return &Cliente{
		db:      db,
		http:    &http.Client{Timeout: 90 * time.Second, Transport: transporteSeguro{base: http.DefaultTransport}},
		chave:   chave,
		agora:   time.Now,
		esperas: []time.Duration{5 * time.Second, 20 * time.Second},
	}
}

// UsarTransporte troca o transporte de rede (só para testes).
func (c *Cliente) UsarTransporte(rt http.RoundTripper) {
	c.http.Transport = rt
}

// UsarEsperas troca as esperas entre tentativas (só para testes).
func (c *Cliente) UsarEsperas(e []time.Duration) { c.esperas = e }

// UsarRelogio troca o relógio (só para testes).
func (c *Cliente) UsarRelogio(f func() time.Time) { c.agora = f }

func (c *Cliente) cfg() map[string]string {
	m, err := dados.ObterConfig(c.db)
	if err != nil {
		return map[string]string{}
	}
	return m
}

// Ativa diz se a IA está ligada.
func (c *Cliente) Ativa() bool { return c.cfg()["ia.ativa"] == "true" }

// Aprovados devolve a lista de modelos aprovados, um por linha na configuração.
func Aprovados(cfg map[string]string) []string {
	var out []string
	for _, l := range strings.Split(cfg["ia.modelos_aprovados"], "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func aprovado(cfg map[string]string, modelo string) bool {
	for _, m := range Aprovados(cfg) {
		if m == modelo {
			return true
		}
	}
	return false
}

// Pedido é o que quem chama informa.
type Pedido struct {
	Finalidade string // teste, triagem, prompt, biblioteca, avaliacao, agente, memoria
	Modelo     string
	Sistema    string
	Usuario    string
	MaxTokens  int
	ItemID     *int64
	PromptID   *int64
	Formato    map[string]any
	// SemRaciocinio desliga o raciocínio interno do modelo. Vale para as
	// extrações curtas com formato fixo: medido em 15/11/2026, o Haiku 5.5
	// gastava os 500 tokens de saída pensando e cortava o JSON no meio.
	SemRaciocinio bool
}

// Resposta é o que volta de uma chamada de texto.
type Resposta struct {
	Texto     string
	ChamadaID int64
	Provedor  string
	Modelo    string
	TokensIn  int
	TokensOut int
	CustoUSD  float64
	Duracao   time.Duration
	Reserva   bool // respondeu o modelo de reserva, não o principal
}

type usoResp struct {
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	InputTokens      int     `json:"input_tokens"`
	OutputTokens     int     `json:"output_tokens"`
	Cost             float64 `json:"cost"`
}

func (u usoResp) entrada() int {
	if u.PromptTokens > 0 {
		return u.PromptTokens
	}
	return u.InputTokens
}

func (u usoResp) saida() int {
	if u.CompletionTokens > 0 {
		return u.CompletionTokens
	}
	return u.OutputTokens
}

// provedorRetencaoZero é o bloco que vai em todo pedido: só provedores que não guardam o texto.
func provedorRetencaoZero() map[string]any {
	return map[string]any{"zdr": true, "data_collection": "deny", "require_parameters": true, "allow_fallbacks": true}
}

// prepara confere tudo o que vale antes de gastar: ligada, chave, modelo aprovado, teto.
func (c *Cliente) prepara(finalidade, modelo string, itemID, promptID *int64) (string, map[string]string, error) {
	if err := c.erroContabilizacao(); err != nil {
		return "", nil, err
	}
	cfg, err := dados.ObterConfig(c.db)
	if err != nil {
		return "", nil, c.pausarContabilizacao(err)
	}
	if cfg["ia.ativa"] != "true" && finalidade != "teste" && finalidade != "avaliacao" {
		return "", cfg, ErrDesligada
	}
	chave, err := c.chave()
	if err != nil {
		return "", cfg, err
	}
	if chave == "" {
		return "", cfg, ErrSemChave
	}
	if !aprovado(cfg, modelo) {
		return "", cfg, fmt.Errorf("%w: %s", ErrModeloFora, modelo)
	}
	dia, mes, err := c.Gasto()
	if err != nil {
		return "", cfg, c.pausarContabilizacao(err)
	}
	if motivo := excedeu(cfg, dia, mes); motivo != "" {
		if _, err := c.registrar(finalidade, modelo, "", usoResp{}, 0, "teto", motivo, itemID, promptID); err != nil {
			return "", cfg, err
		}
		return "", cfg, fmt.Errorf("%w (%s)", ErrTeto, motivo)
	}
	return chave, cfg, nil
}

func excedeu(cfg map[string]string, dia, mes float64) string {
	if t, err := strconv.ParseFloat(cfg["ia.teto_dia_usd"], 64); err == nil && t > 0 && dia >= t {
		return fmt.Sprintf("dia: US$ %.2f", t)
	}
	if t, err := strconv.ParseFloat(cfg["ia.teto_mes_usd"], 64); err == nil && t > 0 && mes >= t {
		return fmt.Sprintf("mês: US$ %.2f", t)
	}
	return ""
}

// Chat faz uma chamada de texto. Prompts agendados e perguntas à Biblioteca
// levam o bloco de memória (spec-memoria-aprendizado.md 5).
func (c *Cliente) Chat(ctx context.Context, p Pedido) (*Resposta, error) {
	memTokens := 0
	if p.Finalidade == "prompt" || p.Finalidade == "biblioteca" {
		p.Sistema, memTokens = c.blocoMemoria(ctx, p.Sistema, p.Usuario)
	}
	r, err := c.chatComReserva(ctx, p)
	if r != nil {
		c.marcarTokensMemoria(r.ChamadaID, memTokens)
	}
	return r, err
}

func (c *Cliente) chatComReserva(ctx context.Context, p Pedido) (*Resposta, error) {
	r, err := c.chat(ctx, p)
	if justificaReserva(err) {
		if reserva := c.modeloDeReserva(ctx, p.Modelo); reserva != "" {
			p2 := p
			p2.Modelo = reserva
			if r2, err2 := c.chat(ctx, p2); err2 == nil {
				r2.Reserva = true
				return r2, nil
			}
		}
	}
	return r, err
}

func (c *Cliente) chat(ctx context.Context, p Pedido) (*Resposta, error) {
	liberar, err := c.fila.entrar(ctx, p.Finalidade == "prompt")
	if err != nil {
		return nil, err
	}
	defer liberar()
	chave, cfg, err := c.prepara(p.Finalidade, p.Modelo, p.ItemID, p.PromptID)
	if err != nil {
		return nil, err
	}
	usuario, sistema := Mascarar(p.Usuario), Mascarar(p.Sistema)
	max := p.MaxTokens
	if max <= 0 {
		max = 800
	}
	msgs := []map[string]string{}
	if sistema != "" {
		msgs = append(msgs, map[string]string{"role": "system", "content": sistema})
	}
	msgs = append(msgs, map[string]string{"role": "user", "content": usuario})
	corpo := map[string]any{
		"model": p.Modelo, "messages": msgs, "max_tokens": max,
		"provider": provedorRetencaoZero(), "usage": map[string]any{"include": true},
	}
	if p.Formato != nil {
		corpo["response_format"] = p.Formato
	}
	if p.SemRaciocinio {
		corpo["reasoning"] = map[string]any{"enabled": false}
	} else if r := cfg["ia.raciocinio"]; r != "" {
		corpo["reasoning"] = map[string]any{"effort": r}
	}
	var saida struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Provider string  `json:"provider"`
		Model    string  `json:"model"`
		Usage    usoResp `json:"usage"`
	}
	ini := c.agora()
	chamadaErr := c.enviar(ctx, CaminhoChat, chave, corpo, &saida)
	// Alguns modelos (os Gemini, medido em 15/11/2026) não aceitam o raciocínio
	// desligado: uma nova tentativa com esforço baixo e o triplo de saída.
	if p.SemRaciocinio && errors.Is(chamadaErr, errRaciocinioObrigatorio) {
		corpo["reasoning"] = map[string]any{"effort": "low"}
		corpo["max_tokens"] = max * 3
		chamadaErr = c.enviar(ctx, CaminhoChat, chave, corpo, &saida)
	}
	dur := c.agora().Sub(ini)
	res := &Resposta{Provedor: saida.Provider, Modelo: saida.Model, TokensIn: saida.Usage.entrada(), TokensOut: saida.Usage.saida(), CustoUSD: saida.Usage.Cost, Duracao: dur}
	status := "ok"
	if chamadaErr != nil {
		status = "erro"
	} else if len(saida.Choices) == 0 {
		status = "json_invalido"
		chamadaErr = errors.New("resposta sem conteúdo")
	} else {
		res.Texto = saida.Choices[0].Message.Content
	}
	msg := ""
	if chamadaErr != nil {
		msg = chamadaErr.Error()
	}
	id, registroErr := c.registrar(p.Finalidade, p.Modelo, saida.Provider, saida.Usage, dur, status, msg, p.ItemID, p.PromptID)
	res.ChamadaID = id
	return res, errors.Join(chamadaErr, registroErr)
}

// enviar faz o POST com até 2 novas tentativas em 429 e 5xx (4xx não repete).
func (c *Cliente) enviar(ctx context.Context, caminho, chave string, corpo any, saida any) error {
	b, err := json.Marshal(corpo)
	if err != nil {
		return err
	}
	// A máscara é obrigatória na última fronteira de saída, inclusive em mensagens
	// de ferramentas reapresentadas ao modelo. Não altera o contexto guardado localmente.
	var seguro any
	if err := json.Unmarshal(b, &seguro); err != nil {
		return err
	}
	b, err = json.Marshal(mascararSaida(seguro))
	if err != nil {
		return err
	}
	var ultimo error
	for tentativa := 0; tentativa <= len(c.esperas); tentativa++ {
		if tentativa > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.esperas[tentativa-1]):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, BaseOpenRouter+caminho, bytes.NewReader(b))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+chave)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Title", "TARS")
		resp, err := c.http.Do(req)
		if err != nil {
			if errors.Is(err, ErrHostNaoPermite) {
				return err
			}
			ultimo = fmt.Errorf("rede: %w", err)
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			resp.Body.Close()
			ultimo = fmt.Errorf("OpenRouter respondeu %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusBadRequest {
				// Reconhece a opção incompatível sem persistir texto livre do provedor.
				msg, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
				if err == nil && bytes.Contains(msg, []byte("Reasoning is mandatory")) {
					return fmt.Errorf("OpenRouter respondeu %d: %w", resp.StatusCode, errRaciocinioObrigatorio)
				}
			}
			return fmt.Errorf("OpenRouter respondeu %d", resp.StatusCode)
		}
		const limite = 4 << 20
		dados, err := io.ReadAll(io.LimitReader(resp.Body, limite+1))
		resp.Body.Close()
		if err != nil || len(dados) > limite {
			return errors.New("resposta do OpenRouter incompleta ou grande demais")
		}
		if err := json.Unmarshal(dados, saida); err != nil {
			return fmt.Errorf("resposta ilegível: %w", err)
		}
		return nil
	}
	return ultimo
}

var errRaciocinioObrigatorio = errors.New("o modelo exige raciocínio")

// registrar grava a chamada. Nunca guarda o texto enviado nem o recebido.
func (c *Cliente) registrar(finalidade, modelo, provedor string, u usoResp, dur time.Duration, status, erro string, itemID, promptID *int64) (int64, error) {
	var e any
	if erro != "" {
		e = erro
	}
	r, err := c.db.Exec(`INSERT INTO chamada_ia(em, finalidade, modelo, provedor, tokens_entrada, tokens_saida, custo_usd, duracao_ms, status, erro, item_id, prompt_id)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		c.agora().UTC().Format(time.RFC3339), finalidade, modelo, provedor, u.entrada(), u.saida(), u.Cost, dur.Milliseconds(), status, e, itemID, promptID)
	if err != nil {
		return 0, c.pausarContabilizacao(err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		return 0, c.pausarContabilizacao(err)
	}
	return id, nil
}

// ErrContabilizacao impede novas requisições quando o gasto local não é confiável.
var ErrContabilizacao = errors.New("IA pausada: falha na contabilização; confira o uso no OpenRouter antes de ligar a IA novamente")

func (c *Cliente) erroContabilizacao() error {
	c.falhaMu.RLock()
	defer c.falhaMu.RUnlock()
	return c.falhaContabilizacao
}
func (c *Cliente) pausarContabilizacao(causa error) error {
	err := fmt.Errorf("%w: %v", ErrContabilizacao, causa)
	c.falhaMu.Lock()
	c.falhaContabilizacao = err
	c.falhaMu.Unlock()
	// Mantém os ciclos automáticos desligados mesmo após reiniciar o processo.
	if e := dados.GravarConfig(c.db, map[string]string{"ia.ativa": "false"}); e != nil {
		return errors.Join(err, e)
	}
	return err
}
