package web

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"tars/internal/captura"
	"tars/internal/conciliador"
	"tars/internal/dados"
	"tars/internal/faxina"
	"tars/internal/itens"
	"tars/internal/segredo"
)

// tokenExtensão guarda o token em memória depois de lido do cofre na
// inicialização; trocado quando o usuário gera outro (seção 7).
type tokenExtensao struct {
	mu  sync.RWMutex
	hex string
}

func (t *tokenExtensao) obter() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.hex
}

func (t *tokenExtensao) trocar(novo string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hex = novo
}

func carregarTokenExtensao() string {
	tok, _ := segredo.LerExtensao()
	return tok
}

// travasCaptura aplica as travas de 5.1 nesta ordem:
// 1) Host 127.0.0.1:<porta>/localhost:<porta>; 2) Origin ausente ou prefixo
// chrome-extension:// ou extension:// senão 403; 3) header X-TARS-Token ==
// cofre (subtle.ConstantTimeCompare) senão 401; 4) corpo ≤5MB + JSON.
// Devolve "" se passou, senão o código HTTP.
func (s *Servidor) travasCaptura(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !s.checarHost(r) {
		http.Error(w, "origem recusada", http.StatusForbidden)
		return "", false
	}
	origem := r.Header.Get("Origin")
	if origem != "" && !strings.HasPrefix(origem, "chrome-extension://") && !strings.HasPrefix(origem, "extension://") {
		http.Error(w, "origem recusada", http.StatusForbidden)
		return "", false
	}
	esperado := s.tokenExt.obter()
	dado := r.Header.Get("X-TARS-Token")
	if esperado == "" || dado == "" || subtle.ConstantTimeCompare([]byte(dado), []byte(esperado)) != 1 {
		http.Error(w, "não autorizado", http.StatusUnauthorized)
		return "", false
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		http.Error(w, "esperava application/json", http.StatusBadRequest)
		return "", false
	}
	return dado, true
}

type capturaResposta struct {
	Capturas []captura.Resultado `json:"capturas"`
}

type capturaErro struct {
	Erro string `json:"erro"`
}

// capturaReceber implementa POST /captura (5.1). Fora do CSRF (registrado
// direto no Mux e isentado no Handler). Numa transação por parte, na ordem
// 5.5: limpar -> ler -> gravar captura+captura_html -> registro ->
// itens -> fonte.ultima_sync -> recalcular tocados.
func (s *Servidor) capturaReceber(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "método inválido", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := s.travasCaptura(w, r); !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	var corpo captura.Corpo
	dec := json.NewDecoder(r.Body)
	err := dec.Decode(&corpo)
	if err == nil {
		if resto := dec.Decode(new(json.RawMessage)); resto != io.EOF {
			err = resto
			if err == nil {
				err = errors.New("esperado somente um objeto JSON")
			}
		}
	}
	if err != nil {
		var grande *http.MaxBytesError
		switch {
		case errors.As(err, &grande):
			http.Error(w, "corpo excede 5MB", http.StatusRequestEntityTooLarge)
			return
		case errors.Is(err, os.ErrDeadlineExceeded):
			http.Error(w, "O envio demorou demais. Tente de novo.", http.StatusRequestTimeout)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(capturaErro{Erro: "corpo inválido: " + err.Error()})
		return
	}
	if corpo.Fonte != "eprotocolo" && corpo.Fonte != "workflow" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(capturaErro{Erro: "fonte desconhecida: " + corpo.Fonte})
		return
	}
	// Valida todas as partes antes de aplicar qualquer uma: parte
	// desconhecida -> 422 e nada é gravado (5.2).
	for parte := range corpo.Partes {
		if _, err := captura.ParteLista(corpo.Fonte, parte); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(capturaErro{Erro: err.Error()})
			return
		}
	}
	if len(corpo.Partes) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(capturaErro{Erro: "nenhuma parte"})
		return
	}
	var resp capturaResposta
	recebida := time.Now()
	aplicou := false
	for parte, html := range corpo.Partes {
		res, tocados, erroMsg, err := captura.ProcessarParte(s.db, corpo, parte, html, func() time.Time { return recebida }, s.aplicarLeitura)
		if err != nil {
			status := http.StatusUnprocessableEntity
			if erroMsg == "" {
				s.log.Warn("gravar captura", "erro", err)
				status = http.StatusInternalServerError
				erroMsg = "Não foi possível gravar a captura. Tente novamente."
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(capturaErro{Erro: erroMsg})
			return
		}
		resp.Capturas = append(resp.Capturas, res)
		aplicou = aplicou || !res.Ignorada
		for _, id := range tocados {
			_ = s.recalcularTocado(id)
		}
	}
	// Faxina: a cada captura, os lotes acompanham a contagem; 0 -> conclui (11).
	if aplicou {
		_ = faxina.AtualizarAposCaptura(s.db)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Servidor) aplicarLeitura(tx *sql.Tx, l captura.Leitura, capturadoEm string) (novos, atualizados, sairam int, tocados []int64, err error) {
	lc := conciliador.Leitura{Fonte: l.Fonte, Lista: l.Lista, Escopo: l.Escopo, Pagina: l.Pagina, Paginas: l.Paginas, Total: l.Total, Completa: l.Completa, Divergente: l.Divergente}
	for _, ln := range l.Linhas {
		lc.Linhas = append(lc.Linhas, conciliador.Linha{Chave: ln.Chave, Dados: ln.Dados})
	}
	return conciliador.Aplicar(tx, s.db, lc, capturadoEm)
}

func (s *Servidor) recalcularTocado(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := itens.RecalcularTx(tx, id); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// capturaPendentes implementa GET /captura/pendentes (5.4): até 10 iid de
// chamados abertos sem detalhe ou com detalhe de mais de 24h, do mais antigo
// para o novo. workflow.detalhe_ativo=false -> {"iids":[]}.
func (s *Servidor) capturaPendentes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "método inválido", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := s.travasCaptura(w, r); !ok {
		return
	}
	out := map[string]any{"iids": []string{}}
	var ativo string
	_ = s.db.QueryRow(`SELECT valor FROM config WHERE chave = 'workflow.detalhe_ativo'`).Scan(&ativo)
	if ativo == "false" || ativo == "0" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	limite := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	rows, err := s.db.Query(`SELECT chave_fonte, COALESCE(entrou_em,'') FROM item
		WHERE fonte = 'workflow' AND tipo = 'chamado' AND chave_fonte LIKE 'wf:%'
		AND estado IN ('novo','triado','no_foco','aguardando')
		ORDER BY entrou_em ASC LIMIT 10`)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	type cand struct{ chave, entrou string }
	var cands []cand
	for rows.Next() {
		var c cand
		rows.Scan(&c.chave, &c.entrou)
		cands = append(cands, c)
	}
	rows.Close()
	var iids []string
	for _, c := range cands {
		iid := strings.TrimPrefix(c.chave, "wf:")
		// sem detalhe ou detalhe velho: checa o registro do detalhe
		var visto string
		_ = s.db.QueryRow(`SELECT COALESCE(visto_ultimo,'') FROM registro WHERE fonte='workflow' AND lista='chamado_detalhe' AND chave = ?`, iid).Scan(&visto)
		if visto == "" || visto < limite {
			iids = append(iids, iid)
		}
		if len(iids) >= 10 {
			break
		}
	}
	if iids == nil {
		iids = []string{}
	}
	if len(iids) > 10 {
		iids = iids[:10]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"iids": iids})
}

var _ = dados.Agora
