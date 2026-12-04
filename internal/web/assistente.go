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
	"unicode/utf8"

	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/ia"
)

const (
	// Janela literal da conversa; o que sai dela entra no resumo rolante.
	janelaAssistente = 6
	// Se o resumo atrasar (IA fora, teto da memória), ainda vão no máximo
	// estas mensagens literais, como antes.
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
		http.Error(w, "A biblioteca não está disponível. Reinicie o TARS.", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 30<<20)
	f, cab, err := r.FormFile("arquivo")
	if err != nil {
		http.Error(w, "Não foi possível receber o arquivo. Confira o formato e o tamanho.", http.StatusBadRequest)
		return
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "Não foi possível ler o arquivo.", http.StatusBadRequest)
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancelar()
	id, err := s.biblioteca.Enviar(ctx, 0, biblioteca.Metadados{}, cab.Filename, "entregue ao assistente", b)
	if err != nil {
		s.fragmentoAssistente(w, "Não foi possível guardar "+cab.Filename+": "+err.Error()+".")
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
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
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
	if limite := ia.LimiteMensagemAssistente(cfg); utf8.RuneCountInString(texto) > limite {
		http.Error(w, fmt.Sprintf("A mensagem passa de %d caracteres. Divida a lista ou envie-a como arquivo.", limite), http.StatusRequestEntityTooLarge)
		return
	}
	if caracteres > limiteCaracteresDocumento && r.FormValue("confirmar") != "1" {
		w.Header().Set("X-Confirmar", s.estimativaDocumento(r.Context(), cfg["ia.modelo_forte"], caracteres))
		w.WriteHeader(http.StatusConflict)
		return
	}
	// Roteador (spec-memoria-aprendizado.md 16): consulta direta aos dados e
	// "lembre que…" não precisam do modelo forte. Na dúvida, segue ao agente.
	if len(ids) == 0 && s.ia != nil {
		var anterior string
		_ = s.db.QueryRow(`SELECT texto FROM conversa_msg WHERE conversa_id = ? AND autor = 'tars' ORDER BY id DESC LIMIT 1`, conv).Scan(&anterior)
		rota := s.ia.Rotear(r.Context(), texto, anterior)
		var resposta string
		ok := false
		switch rota.Tipo {
		case "consulta":
			resposta, ok = s.respostaDireta(rota.Consulta)
		case "memorizar":
			resposta, ok = s.memorizarDireto(rota.Nota, rota.TipoLembranca)
		}
		if ok {
			s.gravarRespostaDireta(conv, texto, resposta, rota)
			s.fragmentoAssistente(w, "")
			s.resumos.Add(1)
			go func() {
				defer s.resumos.Done()
				s.atualizarResumo(conv)
			}()
			return
		}
	}
	// O histórico vai sem a mensagem nova; documentos e tela vão no contexto.
	resumo, historico := s.janelaConversa(conv)
	_, _ = s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto) VALUES (?,?,?,?)`, conv, dados.Agora(), "dono", texto)
	ctxTela := s.contextoTela(r.FormValue("rota"), r.FormValue("item"))
	for i, id := range ids {
		ctxTela += fmt.Sprintf("; documento entregue #%d “%s”", id, titulos[i])
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancelar()
	plano, err := s.agente.Conversar(ctx, resumo, historico, texto, strings.TrimPrefix(ctxTela, "; "))
	if err != nil {
		_, _ = s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto) VALUES (?,?,?,?)`, conv, dados.Agora(), "tars", "Não consegui responder: "+err.Error()+".")
		s.fragmentoAssistente(w, "")
		return
	}
	var resposta string
	_ = s.db.QueryRow(`SELECT COALESCE(resposta,'') FROM plano WHERE id = ?`, plano).Scan(&resposta)
	_, _ = s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto, plano_id) VALUES (?,?,?,?,?)`, conv, dados.Agora(), "tars", resposta, plano)
	s.fragmentoAssistente(w, "")
	s.resumos.Add(1)
	go func() {
		defer s.resumos.Done()
		s.atualizarResumo(conv)
	}()
}

type linhaConversa struct {
	id  int64
	msg ia.Mensagem
}

// linhasConversa são as mensagens com texto, na ordem.
func (s *Servidor) linhasConversa(conv int64) []linhaConversa {
	var out []linhaConversa
	for _, m := range s.mensagensAssistente(conv) {
		if strings.TrimSpace(m.Texto) == "" {
			continue
		}
		papel := "user"
		if m.Autor == "tars" {
			papel = "assistant"
		}
		out = append(out, linhaConversa{m.ID, ia.Mensagem{"role": papel, "content": m.Texto}})
	}
	return out
}

// janelaConversa devolve o resumo rolante e as mensagens literais: as
// últimas 6 e, se o resumo estiver atrasado, as que ele ainda não cobre
// (até 12 no total).
func (s *Servidor) janelaConversa(conv int64) (string, []ia.Mensagem) {
	var resumo string
	var ate int64
	_ = s.db.QueryRow(`SELECT resumo, resumido_ate FROM conversa WHERE id = ?`, conv).Scan(&resumo, &ate)
	linhas := s.linhasConversa(conv)
	ini := len(linhas) - janelaAssistente
	if ini < 0 {
		ini = 0
	}
	for ini > 0 && linhas[ini-1].id > ate && len(linhas)-ini < maxHistoricoAssistente {
		ini--
	}
	var hist []ia.Mensagem
	for _, l := range linhas[ini:] {
		hist = append(hist, l.msg)
	}
	return resumo, hist
}

// atualizarResumo dobra no resumo as mensagens que saíram da janela. Roda
// depois da resposta; se falhar (IA desligada, teto), a próxima tentativa
// leva o delta inteiro e, enquanto isso, a janela literal cresce até 12.
func (s *Servidor) atualizarResumo(conv int64) {
	if s.ia == nil || !s.ia.Ativa() {
		return
	}
	if !s.muResumo.TryLock() {
		return
	}
	defer s.muResumo.Unlock()
	var resumo string
	var ate int64
	if s.db.QueryRow(`SELECT resumo, resumido_ate FROM conversa WHERE id = ?`, conv).Scan(&resumo, &ate) != nil {
		return
	}
	linhas := s.linhasConversa(conv)
	if len(linhas) <= janelaAssistente {
		return
	}
	var saindo []ia.Mensagem
	var ultimo int64
	for _, l := range linhas[:len(linhas)-janelaAssistente] {
		if l.id > ate {
			saindo = append(saindo, l.msg)
			ultimo = l.id
		}
	}
	if len(saindo) == 0 {
		return
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	novo, err := s.ia.ResumirConversa(ctx, resumo, saindo)
	if err != nil {
		s.log.Warn("resumo da conversa", "erro", err)
		return
	}
	_, _ = s.db.Exec(`UPDATE conversa SET resumo = ?, resumido_ate = ? WHERE id = ? AND resumido_ate = ?`, novo, ultimo, conv, ate)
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
