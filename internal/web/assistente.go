package web

// O assistente (spec-delegacao-assistente.md 3): um painel flutuante, em
// qualquer tela, que conversa, recebe arquivos e mostra os planos da IA para
// o dono aprovar ali mesmo. A aprovação passa pelo mesmo planoAprovar de sempre.

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/ia"
)

const (
	maxHistoricoAssistente = 12
	// Acima disto, o envio pede confirmação com o custo estimado (3.3).
	limiteCaracteresDocumento = 16000
)

type msgAssistente struct {
	ID          int64
	Autor       string
	Texto       string
	DocumentoID int64
	DocTitulo   string
	Plano       *planoVisao
	Erro        bool
}

func (s *Servidor) conversaAtiva(criar bool) int64 {
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM conversa WHERE arquivada = 0 ORDER BY id DESC LIMIT 1`).Scan(&id); err == nil {
		return id
	}
	if !criar {
		return 0
	}
	r, err := s.db.Exec(`INSERT INTO conversa(criada_em) VALUES (?)`, dados.Agora())
	if err != nil {
		return 0
	}
	id, _ = r.LastInsertId()
	return id
}

func (s *Servidor) mensagensAssistente(conversa int64) []msgAssistente {
	if conversa == 0 {
		return nil
	}
	rows, err := s.db.Query(`SELECT m.id, m.autor, m.texto, COALESCE(m.documento_id,0), COALESCE(d.titulo,''), COALESCE(m.plano_id,0)
		FROM conversa_msg m LEFT JOIN documento d ON d.id = m.documento_id WHERE m.conversa_id = ? ORDER BY m.id`, conversa)
	if err != nil {
		return nil
	}
	var out []msgAssistente
	var planos []int64
	for rows.Next() {
		var m msgAssistente
		var plano int64
		if rows.Scan(&m.ID, &m.Autor, &m.Texto, &m.DocumentoID, &m.DocTitulo, &plano) == nil {
			out = append(out, m)
			planos = append(planos, plano)
		}
	}
	rows.Close()
	// Os planos vêm depois de fechar a consulta: o banco tem uma conexão só.
	for i, p := range planos {
		if p > 0 {
			if pv, err := s.carregarPlano(p); err == nil {
				out[i].Plano = pv
			}
		}
	}
	return out
}

func (s *Servidor) fragmentoAssistente(w http.ResponseWriter, aviso string) {
	cfg, _ := dados.ObterConfig(s.db)
	d := map[string]any{
		"Mensagens": s.mensagensAssistente(s.conversaAtiva(false)),
		"IALigada":  cfg["ia.ativa"] == "true" && cfg["ia.modelo_forte"] != "",
		"CSRF":      s.csrf, "Aviso": aviso,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "assistente-msgs", d); err != nil {
		s.erro(w, err)
	}
}

// assistenteTela devolve a conversa ativa (fragmento do painel).
func (s *Servidor) assistenteTela(w http.ResponseWriter, r *http.Request) {
	s.fragmentoAssistente(w, "")
}

// assistenteNova arquiva a conversa atual.
func (s *Servidor) assistenteNova(w http.ResponseWriter, r *http.Request) {
	_, _ = s.db.Exec(`UPDATE conversa SET arquivada = 1 WHERE arquivada = 0`)
	s.fragmentoAssistente(w, "")
}

// assistenteArquivo guarda o arquivo na Biblioteca principal, sem IA.
func (s *Servidor) assistenteArquivo(w http.ResponseWriter, r *http.Request) {
	if s.biblioteca == nil {
		http.Error(w, "biblioteca indisponível", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 30<<20)
	f, cab, err := r.FormFile("arquivo")
	if err != nil {
		http.Error(w, "arquivo inválido ou grande demais", http.StatusBadRequest)
		return
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "não deu para ler o arquivo", http.StatusBadRequest)
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancelar()
	id, err := s.biblioteca.Enviar(ctx, 0, biblioteca.Metadados{}, cab.Filename, "entregue ao assistente", b)
	if err != nil {
		s.fragmentoAssistente(w, "Não deu para guardar "+cab.Filename+": "+err.Error()+".")
		return
	}
	conv := s.conversaAtiva(true)
	_, _ = s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto, documento_id) VALUES (?,?,?,?,?)`, conv, dados.Agora(), "dono", "", id)
	s.fragmentoAssistente(w, "")
}

// documentosPendentes são os arquivos entregues depois da última resposta do TARS.
func (s *Servidor) documentosPendentes(conv int64) (ids []int64, titulos []string, caracteres int) {
	rows, err := s.db.Query(`SELECT m.documento_id, d.titulo FROM conversa_msg m JOIN documento d ON d.id = m.documento_id
		WHERE m.conversa_id = ? AND m.id > COALESCE((SELECT MAX(id) FROM conversa_msg WHERE conversa_id = ? AND autor = 'tars'), 0)`, conv, conv)
	if err != nil {
		return
	}
	for rows.Next() {
		var id int64
		var t string
		if rows.Scan(&id, &t) == nil {
			ids = append(ids, id)
			titulos = append(titulos, t)
		}
	}
	rows.Close()
	for _, id := range ids {
		var n int
		if s.db.QueryRow(`SELECT v.numero FROM documento d JOIN versao v ON v.id = d.versao_atual WHERE d.id = ?`, id).Scan(&n) == nil {
			if txt, err := s.biblioteca.Conteudo(id, n); err == nil {
				caracteres += len([]rune(txt))
			}
		}
	}
	return
}

// assistenteEnviar manda a mensagem do dono à IA e guarda a resposta com o plano.
func (s *Servidor) assistenteEnviar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	texto := strings.TrimSpace(r.FormValue("texto"))
	conv := s.conversaAtiva(true)
	ids, titulos, caracteres := s.documentosPendentes(conv)
	if texto == "" && len(ids) == 0 {
		s.fragmentoAssistente(w, "Escreva o que você quer.")
		return
	}
	if texto == "" {
		texto = "Veja o que entreguei e me diga o que propõe."
	}
	cfg, _ := dados.ObterConfig(s.db)
	if cfg["ia.ativa"] != "true" {
		s.fragmentoAssistente(w, "A IA está desligada. Ligue em Configuração → IA.")
		return
	}
	if caracteres > limiteCaracteresDocumento && r.FormValue("confirmar") != "1" {
		w.Header().Set("X-Confirmar", s.estimativaDocumento(r.Context(), cfg["ia.modelo_forte"], caracteres))
		w.WriteHeader(http.StatusConflict)
		return
	}
	// O histórico vai sem a mensagem nova; documentos e tela vão no contexto.
	var historico []ia.Mensagem
	msgs := s.mensagensAssistente(conv)
	if len(msgs) > maxHistoricoAssistente {
		msgs = msgs[len(msgs)-maxHistoricoAssistente:]
	}
	for _, m := range msgs {
		if m.Texto == "" {
			continue
		}
		papel := "user"
		if m.Autor == "tars" {
			papel = "assistant"
		}
		historico = append(historico, ia.Mensagem{"role": papel, "content": m.Texto})
	}
	_, _ = s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto) VALUES (?,?,?,?)`, conv, dados.Agora(), "dono", texto)
	ctxTela := s.contextoTela(r.FormValue("rota"), r.FormValue("item"))
	for i, id := range ids {
		ctxTela += fmt.Sprintf("; documento entregue #%d “%s”", id, titulos[i])
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancelar()
	plano, err := s.agente.Conversar(ctx, historico, texto, strings.TrimPrefix(ctxTela, "; "))
	if err != nil {
		_, _ = s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto) VALUES (?,?,?,?)`, conv, dados.Agora(), "tars", "Não consegui responder: "+err.Error()+".")
		s.fragmentoAssistente(w, "")
		return
	}
	var resposta string
	_ = s.db.QueryRow(`SELECT COALESCE(resposta,'') FROM plano WHERE id = ?`, plano).Scan(&resposta)
	_, _ = s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto, plano_id) VALUES (?,?,?,?,?)`, conv, dados.Agora(), "tars", resposta, plano)
	s.fragmentoAssistente(w, "")
}

// contextoTela descreve onde o dono está, para "delegue isto" funcionar.
func (s *Servidor) contextoTela(rota, item string) string {
	var partes []string
	if rota = strings.TrimSpace(rota); rota != "" && len(rota) < 200 && strings.HasPrefix(rota, "/") {
		partes = append(partes, "tela "+rota)
	}
	if id, err := strconv.ParseInt(item, 10, 64); err == nil && id > 0 {
		var t string
		if s.db.QueryRow(`SELECT titulo FROM item WHERE id = ?`, id).Scan(&t) == nil {
			partes = append(partes, fmt.Sprintf("item aberto #%d “%s”", id, t))
		}
	}
	return strings.Join(partes, "; ")
}

func (s *Servidor) estimativaDocumento(ctx context.Context, modelo string, caracteres int) string {
	tokens := caracteres / 4
	txt := fmt.Sprintf("Os documentos têm cerca de %d mil tokens.", (tokens+500)/1000)
	c, cancelar := context.WithTimeout(ctx, 5*time.Second)
	defer cancelar()
	if precos, err := s.ia.Precos(c); err == nil {
		if p, ok := precos[modelo]; ok && p.Entrada > 0 {
			txt = fmt.Sprintf("Os documentos têm cerca de %d mil tokens; ler tudo custa por volta de US$ %s.", (tokens+500)/1000,
				strings.Replace(fmt.Sprintf("%.2f", float64(tokens)*p.Entrada), ".", ",", 1))
		}
	}
	return txt
}

var _ = sql.ErrNoRows
