package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/fonte/imap"
	"tars/internal/ia"
	"tars/internal/memoria"
)

type linhaLixeira struct {
	ItemID  int64
	Titulo  string
	De      string
	Data    string
	Motivo  string
	NaCaixa int
}

func (s *Servidor) lixeiraAtiva() bool {
	cfg, _ := dados.ObterConfig(s.db)
	return imap.Ativa(cfg)
}

// As duas telas usam o mesmo conjunto. Um hábito e a IA podem indicar a mesma conversa.
func consultaLixeira(db *sql.DB) (string, []any, map[int64]string) {
	regras := memoria.Lixeira(db)
	motivos := make(map[int64]string, len(regras))
	var marcas []string
	var args []any
	for _, h := range regras {
		motivos[h.ItemID] = h.Motivo
		marcas = append(marcas, "(?)")
		args = append(args, h.ItemID)
	}
	habitos := "SELECT NULL AS column1 WHERE 0"
	if len(marcas) > 0 {
		habitos = "VALUES " + strings.Join(marcas, ",")
	}
	args = append(args, memoria.LimiarDescartavel(db))
	return ` FROM caixa_lixeira c LEFT JOIN (` + habitos + `) h ON h.column1=c.item_id
		WHERE c.descartavel >= ? OR h.column1 IS NOT NULL`, args, motivos
}

func (s *Servidor) candidatosLixeira() ([]linhaLixeira, error) {
	consulta, args, motivos := consultaLixeira(s.db)
	args = append(args, 200+len(motivos))
	rows, err := s.db.Query(`SELECT c.item_id,c.titulo,c.descartavel,c.quantidade,
		(SELECT e.de FROM email e JOIN email_caixa_lixeira ie ON ie.email_id=e.id WHERE ie.item_id=c.item_id ORDER BY e.data DESC,e.id DESC LIMIT 1),
		(SELECT e.data FROM email e JOIN email_caixa_lixeira ie ON ie.email_id=e.id WHERE ie.item_id=c.item_id ORDER BY e.data DESC,e.id DESC LIMIT 1)`+
		consulta+` ORDER BY h.column1 IS NOT NULL DESC, c.descartavel DESC, c.item_id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var linhas []linhaLixeira
	for rows.Next() {
		var l linhaLixeira
		var d float64
		var data string
		if err := rows.Scan(&l.ItemID, &l.Titulo, &d, &l.NaCaixa, &l.De, &data); err != nil {
			return nil, err
		}
		if t, err := time.Parse(time.RFC3339, data); err == nil {
			l.Data = t.In(dados.Local()).Format("02/01/2006")
		}
		l.Motivo = motivos[l.ItemID]
		if l.Motivo == "" {
			l.Motivo = "IA: " + strconv.Itoa(int(d*100+0.5)) + "% de chance de ser descartável"
		}
		linhas = append(linhas, l)
	}
	return linhas, rows.Err()
}

func contaLixeira(db *sql.DB) int {
	consulta, args, _ := consultaLixeira(db)
	var n int
	_ = db.QueryRow("SELECT COUNT(*)"+consulta, args...).Scan(&n)
	return n
}

func (s *Servidor) lixeiraTela(w http.ResponseWriter, r *http.Request) {
	var pendentes int
	err := imap.ReconciliarLixeira(s.db)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM lixeira_operacao WHERE estado IN ('preparada','movida')`).Scan(&pendentes)
	aviso := ""
	if pendentes > 0 {
		aviso = "Há operação incompleta na lixeira. Confira as mensagens no Expresso; o TARS não repete MOVE de resultado incerto."
	}
	if err != nil {
		aviso = "Servidor alterado; registro local incompleto: " + err.Error()
	}
	operacoes, opErr := imap.OperacoesLixeira(s.db)
	if opErr != nil {
		s.erro(w, opErr)
		return
	}
	linhas, err := s.candidatosLixeira()
	if err != nil {
		s.erro(w, err)
		return
	}
	estado := s.analiseLixeira.estadoAtual()
	acompanhando := estado.Rodando && r.URL.Query().Get("acompanhar") == "1"
	ativa := s.lixeiraAtiva()
	s.render(w, "lixeira.html", base{Titulo: "Lixeira recomendada"}, map[string]any{
		"Abas":    s.abasEntrada("lixeira", ""),
		"Analise": estado, "Acompanhando": acompanhando, "LoteAnalise": ia.LoteAnaliseLixeira,
		"Operacoes": operacoes, "Aviso": aviso, "Linhas": linhas, "Ativa": ativa, "PodeMarcar": ativa && !acompanhando, "Max": imap.MaxLote,
	})
}

func idsDoForm(r *http.Request) []int64 {
	var ids []int64
	vistos := map[int64]bool{}
	for _, v := range r.Form["id"] {
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && !vistos[n] {
			vistos[n] = true
			ids = append(ids, n)
		}
	}
	return ids
}

// lixeiraConfirmar prepara o lote assinado para a confirmação curta na própria lista.
func (s *Servidor) lixeiraConfirmar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if !s.lixeiraAtiva() {
		s.falhaLixeira(w, r, http.StatusBadRequest, "Mover para a lixeira está desligado", "Ligue em Configuração → E-mail, depois de testar a lixeira do servidor.")
		return
	}
	ids := idsDoForm(r)
	if len(ids) == 0 {
		s.falhaLixeira(w, r, http.StatusBadRequest, "Nada marcado", "Marque os e-mails que vão para a lixeira.")
		return
	}
	lote, err := imap.PrepararLote(s.db, ids)
	if err != nil {
		s.falhaLixeira(w, r, http.StatusBadRequest, "Não foi possível conferir o lote", err.Error())
		return
	}
	quantidades := map[int64]int{}
	for _, alvo := range lote.Alvos {
		quantidades[alvo.ItemID]++
	}
	var confirmados []int64
	msgs := 0
	for _, id := range ids {
		if n := quantidades[id]; n > 0 {
			confirmados = append(confirmados, id)
			msgs += n
		}
	}
	if len(confirmados) == 0 {
		s.falhaLixeira(w, r, http.StatusBadRequest, "Nenhum e-mail na caixa", "Os itens marcados não têm mensagem na caixa do Expresso (já saíram de lá, ou não são e-mails).")
		return
	}

	if msgs > imap.MaxLote {
		s.falhaLixeira(w, r, http.StatusBadRequest, "Mensagens demais", "São "+itoa(msgs)+" mensagens; o máximo por vez é "+itoa(imap.MaxLote)+". Marque menos itens.")
		return
	}
	respostaLixeiraJSON(w, http.StatusOK, previaLixeira{
		IDs: confirmados, Itens: len(confirmados), Mensagens: msgs,
		Lote: lote.Assinatura() + "." + s.assinarLote(confirmados, lote.Assinatura()),
	})
}

// lixeiraMover executa o lote: só com a confirmação da contagem, uma conexão própria.
func (s *Servidor) lixeiraMover(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	ids := idsDoForm(r)
	if r.FormValue("confirmo") != strconv.Itoa(len(ids)) || len(ids) == 0 {
		s.falhaLixeira(w, r, http.StatusBadRequest, "Confirmação inválida", "Selecione os e-mails e confirme novamente.")
		return
	}
	if !s.lixeiraAtiva() {
		s.falhaLixeira(w, r, http.StatusBadGateway, "Não foi possível mover", "Mover para a lixeira está desligado.")
		return
	}
	partes := strings.Split(r.FormValue("lote"), ".")
	if len(partes) != 2 || !hmac.Equal([]byte(partes[1]), []byte(s.assinarLote(ids, partes[0]))) {
		s.falhaLixeira(w, r, http.StatusBadRequest, "Confirmação inválida", "Volte e revise os e-mails antes de confirmar.")
		return
	}
	atual, err := imap.PrepararLote(s.db, ids)
	if err != nil {
		s.falhaLixeira(w, r, http.StatusConflict, "O lote não pode ser movido", err.Error())
		return
	}
	if !hmac.Equal([]byte(partes[0]), []byte(atual.Assinatura())) {
		s.falhaLixeira(w, r, http.StatusConflict, "O lote mudou", "Chegaram ou saíram mensagens. Revise os e-mails e confirme de novo.")
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancelar()
	res, err := s.moverLixeira(ctx, ids, partes[0])
	if err != nil {
		msg := err.Error()
		if res != nil && len(res.Falhas) > 0 {
			msg = strings.Join(res.Falhas, " ") + " " + msg
		}
		s.falhaLixeira(w, r, http.StatusBadGateway, "Não foi possível mover", msg)
		return
	}
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		respostaLixeiraJSON(w, http.StatusOK, map[string]any{"movidos": res.Movidos, "itens": res.Itens, "ignorados": res.Ignorados, "falhas": res.Falhas})
		return
	}
	s.render(w, "lixeira_resultado.html", base{Titulo: "Lixeira"}, map[string]any{
		"Res": res, "Abas": s.abasEntrada("lixeira", ""),
	})
}

func (s *Servidor) moverLixeiraReal(ctx context.Context, ids []int64, assinatura string) (*imap.Resultado, error) {
	return imap.MoverItens(ctx, s.db, s.log, ids, assinatura)
}

// configLixeira salva a liberação e o nome da pasta de lixeira.
func (s *Servidor) configLixeira(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	nome := strings.TrimSpace(r.FormValue("pasta"))
	if len(nome) > 120 || strings.ContainsAny(nome, "\r\n\x00") {
		s.status(w, "erro", "Nome de pasta inválido.")
		return
	}
	ativa := r.FormValue("ativa") == "true"
	if ativa {
		cfg, _ := dados.ObterConfig(s.db)
		if cfg["imap.lixeira_testada_em"] == "" {
			s.status(w, "erro", "Teste a lixeira do servidor antes de liberar.")
			return
		}
	}
	valores := map[string]string{"imap.lixeira_ativa": strconv.FormatBool(ativa), "imap.lixeira": nome}
	for campo, chave := range map[string]string{"arquivo": "imap.arquivo", "spam": "imap.spam"} {
		if !r.Form.Has(campo) {
			continue
		}
		v := strings.TrimSpace(r.FormValue(campo))
		if len(v) > 120 || strings.ContainsAny(v, "\r\n\x00") {
			s.status(w, "erro", "Nome de pasta inválido.")
			return
		}
		valores[chave] = v
	}
	if err := dados.GravarConfig(s.db, valores); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Salvo.")
}

// configLixeiraTestar confere MOVE e a pasta de lixeira no servidor, sem mover nada.
func (s *Servidor) configLixeiraTestar(w http.ResponseWriter, r *http.Request) {
	destino, err := s.testarLixeira()
	if err != nil {
		s.status(w, "erro", "O teste da lixeira falhou: "+err.Error())
		return
	}
	_ = dados.GravarConfig(s.db, map[string]string{"imap.lixeira_testada_em": dados.Agora()})
	s.status(w, "ok", "O servidor aceita MOVE e a lixeira é “"+destino+"”. Nada foi movido. Agora você pode liberar.")
}

func (s *Servidor) assinarLote(ids []int64, assinatura string) string {
	m := hmac.New(sha256.New, s.lixeiraChave)
	b, _ := json.Marshal(ids)
	m.Write(b)
	m.Write([]byte(assinatura))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Servidor) lixeiraConferir(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.FormValue("operacao"), 10, 64)
	if err != nil {
		http.Error(w, "Operação não reconhecida. Recarregue a página e tente de novo.", 400)
		return
	}
	n, err := strconv.Atoi(r.FormValue("confirmo"))
	if err != nil {
		http.Error(w, "Marque que você conferiu as mensagens no Expresso.", 400)
		return
	}
	resultado := r.FormValue("resultado")
	if resultado != "movida" && resultado != "nao_movida" {
		http.Error(w, "Escolha o resultado que você conferiu.", 400)
		return
	}
	if err := imap.ConfirmarResultadoLixeira(s.db, id, resultado == "movida", n); err != nil {
		s.paginaErro(w, 400, "Conferência não registrada", err.Error())
		return
	}
	http.Redirect(w, r, "/triagem/lixeira", 303)
}

// A confirmação transporta identidades fixas; nenhum MOVE acontece nesta etapa.
type previaLixeira struct {
	IDs       []int64 `json:"ids"`
	Itens     int     `json:"itens"`
	Mensagens int     `json:"mensagens"`
	Lote      string  `json:"lote"`
}

func respostaLixeiraJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Servidor) falhaLixeira(w http.ResponseWriter, r *http.Request, status int, titulo, texto string) {
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		respostaLixeiraJSON(w, status, map[string]string{"erro": titulo + ". " + texto})
		return
	}
	s.paginaErro(w, status, titulo, texto)
}
