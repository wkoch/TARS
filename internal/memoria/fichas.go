package memoria

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
)

const (
	TetoFicha         = 250 // tokens da ficha no bloco
	EventosParaFicha  = 5
	DiasParaFicha     = 7
	EmailsPorFicha    = 8
	CharsEmail        = 800
	EventosNaEntrada  = 60
	PalavrasResumoFic = 80
)

// Ficha é a ficha de um projeto: só o significado, nunca prazos ou estados.
type Ficha struct {
	Resumo      string        `json:"resumo"`
	Decisoes    []string      `json:"decisoes"`
	Riscos      []string      `json:"riscos"`
	Pessoas     []PessoaPapel `json:"pessoas"`
	Vocabulario []string      `json:"vocabulario"`
}

type PessoaPapel struct {
	Nome  string `json:"nome"`
	Papel string `json:"papel"`
}

// VersaoFicha é uma linha de ficha_projeto.
type VersaoFicha struct {
	ID, ProjetoID int64
	Versao        int
	Ficha         Ficha
	CriadaEm      string
	Origem        string
	EventosAte    int64
}

const sistemaFicha = `Você mantém a ficha de um projeto de trabalho do dono do TARS.
Recebe a ficha anterior (pode estar vazia) e o que aconteceu de novo no projeto: eventos, conversas, documentos e trechos de e-mails.
Devolva a ficha nova, em português, atualizando a anterior só com o que mudou. Guarde o significado: o que é o projeto, as decisões, os riscos e bloqueios, quem são as pessoas e o papel de cada uma, e o vocabulário (siglas e nomes próprios).
Não escreva tarefas, prazos, datas nem estados: isso o banco já sabe. Não invente nada.
Responda só com JSON: {"resumo":"até 80 palavras","decisoes":["até 5"],"riscos":["até 3"],"pessoas":[{"nome":"…","papel":"…"}],"vocabulario":["siglas e nomes"]}`

func (f *Ficha) limitar() {
	f.Resumo = CortarPalavrasTxt(limparTexto0(f.Resumo), PalavrasResumoFic)
	f.Decisoes = cortarLista(f.Decisoes, 5, 160)
	f.Riscos = cortarLista(f.Riscos, 3, 160)
	if len(f.Pessoas) > 8 {
		f.Pessoas = f.Pessoas[:8]
	}
	var ps []PessoaPapel
	for _, p := range f.Pessoas {
		p.Nome, p.Papel = cortar(limparTexto0(p.Nome), 60), cortar(limparTexto0(p.Papel), 80)
		if p.Nome != "" {
			ps = append(ps, p)
		}
	}
	f.Pessoas = ps
	f.Vocabulario = cortarLista(f.Vocabulario, 15, 40)
}

func limparTexto0(s string) string { return ia.Mascarar(strings.Join(strings.Fields(s), " ")) }

// CortarPalavrasTxt limita a n palavras.
func CortarPalavrasTxt(s string, n int) string { return ia.CortarPalavras(s, n) }

func cortarLista(l []string, n, chars int) []string {
	var out []string
	for _, s := range l {
		if s = cortar(limparTexto0(s), chars); s != "" {
			out = append(out, s)
		}
		if len(out) == n {
			break
		}
	}
	return out
}

func (f Ficha) vazia() bool {
	return f.Resumo == "" && len(f.Decisoes) == 0 && len(f.Riscos) == 0 && len(f.Pessoas) == 0
}

// Texto é a ficha em poucas linhas, para o bloco de memória e a tela.
func (f Ficha) Texto() string {
	var b []string
	if f.Resumo != "" {
		b = append(b, f.Resumo)
	}
	if len(f.Decisoes) > 0 {
		b = append(b, "Decisões: "+strings.Join(f.Decisoes, "; ")+".")
	}
	if len(f.Riscos) > 0 {
		b = append(b, "Riscos: "+strings.Join(f.Riscos, "; ")+".")
	}
	if len(f.Pessoas) > 0 {
		var ps []string
		for _, p := range f.Pessoas {
			if p.Papel != "" {
				ps = append(ps, p.Nome+" ("+p.Papel+")")
			} else {
				ps = append(ps, p.Nome)
			}
		}
		b = append(b, "Pessoas: "+strings.Join(ps, ", ")+".")
	}
	if len(f.Vocabulario) > 0 {
		b = append(b, "Vocabulário: "+strings.Join(f.Vocabulario, ", ")+".")
	}
	return strings.Join(b, "\n")
}

// PrimeiraFrase do resumo, para o mapa.
func (f Ficha) PrimeiraFrase() string {
	r := f.Resumo
	if i := strings.IndexAny(r, ".!?"); i > 0 {
		r = r[:i+1]
	}
	return cortar(r, 160)
}

func lerFicha(txt string) (Ficha, error) {
	i, j := strings.Index(txt, "{"), strings.LastIndex(txt, "}")
	if i < 0 || j < i {
		return Ficha{}, fmt.Errorf("sem JSON")
	}
	var f Ficha
	if err := json.Unmarshal([]byte(txt[i:j+1]), &f); err != nil {
		return Ficha{}, err
	}
	f.limitar()
	if f.vazia() {
		return Ficha{}, fmt.Errorf("ficha vazia")
	}
	return f, nil
}

func escanearVersoes(rows *sql.Rows) ([]VersaoFicha, error) {
	defer rows.Close()
	var out []VersaoFicha
	for rows.Next() {
		var v VersaoFicha
		var txt string
		if err := rows.Scan(&v.ID, &v.ProjetoID, &v.Versao, &txt, &v.CriadaEm, &v.Origem, &v.EventosAte); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(txt), &v.Ficha)
		out = append(out, v)
	}
	return out, rows.Err()
}

const colunasFicha = `id, projeto_id, versao, texto_json, criada_em, origem, eventos_ate`

// FichaAtual é a última versão da ficha do projeto, ou nil.
func FichaAtual(q consulta, projetoID int64) *VersaoFicha {
	rows, err := q.Query(`SELECT `+colunasFicha+` FROM ficha_projeto WHERE projeto_id = ? ORDER BY versao DESC LIMIT 1`, projetoID)
	if err != nil {
		return nil
	}
	vs, err := escanearVersoes(rows)
	if err != nil || len(vs) == 0 {
		return nil
	}
	return &vs[0]
}

// Versoes devolve todas as versões, da mais nova para a mais antiga.
func Versoes(db *sql.DB, projetoID int64) ([]VersaoFicha, error) {
	rows, err := db.Query(`SELECT `+colunasFicha+` FROM ficha_projeto WHERE projeto_id = ? ORDER BY versao DESC`, projetoID)
	if err != nil {
		return nil, err
	}
	return escanearVersoes(rows)
}

func gravarVersao(db *sql.DB, projetoID int64, f Ficha, eventosAte int64, origem string) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var versao int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(versao),0) + 1 FROM ficha_projeto WHERE projeto_id = ?`, projetoID).Scan(&versao); err != nil {
		return 0, err
	}
	b, _ := json.Marshal(f)
	if _, err := tx.Exec(`INSERT INTO ficha_projeto(projeto_id, versao, texto_json, criada_em, eventos_ate, origem) VALUES (?, ?, ?, ?, ?, ?)`,
		projetoID, versao, string(b), dados.Agora(), eventosAte, origem); err != nil {
		return 0, err
	}
	pid := projetoID
	if err := dados.RegistrarEvento(tx, "memoria_ficha", nil, &pid, "", strconv.Itoa(versao), "sistema", jsonTxt(map[string]any{"origem": origem})); err != nil {
		return 0, err
	}
	return versao, tx.Commit()
}

// VoltarVersao cria uma versão nova igual a uma antiga (nada é apagado).
func VoltarVersao(db *sql.DB, projetoID int64, versao int) (int, error) {
	rows, err := db.Query(`SELECT `+colunasFicha+` FROM ficha_projeto WHERE projeto_id = ? AND versao = ?`, projetoID, versao)
	if err != nil {
		return 0, err
	}
	vs, err := escanearVersoes(rows)
	if err != nil || len(vs) == 0 {
		return 0, fmt.Errorf("versão não encontrada")
	}
	atual := FichaAtual(db, projetoID)
	ate := vs[0].EventosAte
	if atual != nil && atual.EventosAte > ate {
		ate = atual.EventosAte // os eventos já lidos não voltam a ser lidos
	}
	return gravarVersao(db, projetoID, vs[0].Ficha, ate, "volta")
}

func (m *Motor) cursorFicha(projetoID int64) int64 {
	var c int64
	_ = m.db.QueryRow(`SELECT ultimo_id FROM memoria_cursor WHERE job = ?`, "ficha:"+strconv.FormatInt(projetoID, 10)).Scan(&c)
	if f := FichaAtual(m.db, projetoID); f != nil && f.EventosAte > c {
		c = f.EventosAte
	}
	return c
}

func (m *Motor) marcarCursorFicha(projetoID, ate int64) {
	_, _ = m.db.Exec(`INSERT INTO memoria_cursor(job, ultimo_id, rodou_em) VALUES (?, ?, ?)
		ON CONFLICT(job) DO UPDATE SET ultimo_id = MAX(ultimo_id, excluded.ultimo_id), rodou_em = excluded.rodou_em`,
		"ficha:"+strconv.FormatInt(projetoID, 10), ate, dados.Agora())
}

type eventoProjeto struct {
	id                       int64
	em, tipo, de, para, item string
	dadosJSON                string
}

func (m *Motor) eventosProjeto(projetoID, desde int64) ([]eventoProjeto, error) {
	rows, err := m.db.Query(`SELECT e.id, e.em, e.tipo, COALESCE(e.de,''), COALESCE(e.para,''), COALESCE(i.titulo,''), e.dados
		FROM evento e LEFT JOIN item i ON i.id = e.item_id
		WHERE e.id > ? AND (e.projeto_id = ? OR i.projeto_id = ?) AND e.tipo NOT IN ('memoria_ficha','sync_ok','campo_fonte')
		ORDER BY e.id LIMIT ?`, desde, projetoID, projetoID, EventosNaEntrada)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []eventoProjeto
	for rows.Next() {
		var e eventoProjeto
		if rows.Scan(&e.id, &e.em, &e.tipo, &e.de, &e.para, &e.item, &e.dadosJSON) == nil {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

func descreverEvento(e eventoProjeto) string {
	alvo := e.item
	if alvo == "" {
		alvo = "projeto"
	}
	var info map[string]any
	_ = json.Unmarshal([]byte(e.dadosJSON), &info)
	switch e.tipo {
	case "item_criado":
		return "novo: " + alvo
	case "estado":
		if _, ok := info["delegado"]; ok {
			s := "delegado: " + alvo
			if q, _ := info["quem"].(string); q != "" {
				s += " a " + q
			}
			if n, _ := info["nota"].(string); n != "" {
				s += " (" + cortar(n, 120) + ")"
			}
			return s
		}
		return alvo + ": " + rotuloEstado(e.de) + " → " + rotuloEstado(e.para)
	case "projeto":
		return "ligado ao projeto: " + alvo
	case "projeto_criado":
		return "projeto criado"
	case "projeto_estado":
		return "projeto: " + e.de + " → " + e.para
	case "escolha_resultado":
		return "na folha: " + alvo + " (" + e.para + ")"
	}
	return e.tipo + ": " + alvo
}

func rotuloEstado(e string) string {
	return map[string]string{"novo": "novo", "triado": "na fila", "no_foco": "na folha", "aguardando": "aguardando", "concluido": "concluído", "descartado": "descartado"}[e]
}

var reCitacao = regexp.MustCompile(`(?i)^(em .+ escreveu:|on .+ wrote:|de: |from: |enviado do meu|-- ?$|_{5,})`)

// LimparEmail tira citação e assinatura e corta em 800 caracteres.
func LimparEmail(corpo string) string {
	var out []string
	for _, l := range strings.Split(corpo, "\n") {
		t := strings.TrimSpace(l)
		if reCitacao.MatchString(t) {
			break
		}
		if strings.HasPrefix(t, ">") || t == "" {
			continue
		}
		out = append(out, t)
	}
	return cortar(strings.Join(out, " "), CharsEmail)
}

// precisaFicha diz se o projeto acumulou o bastante para reescrever a ficha.
func precisaFicha(atual *VersaoFicha, novos int, agora time.Time) bool {
	if novos >= EventosParaFicha {
		return true
	}
	if novos == 0 || atual == nil {
		return false
	}
	t, err := time.Parse(time.RFC3339, atual.CriadaEm)
	return err == nil && agora.Sub(t) >= DiasParaFicha*24*time.Hour
}

// AtualizarFichas é a parte de projetos do ciclo diário. Devolve quantas
// fichas ganharam versão nova.
func (m *Motor) AtualizarFichas(ctx context.Context, agora time.Time) (int, error) {
	if Pausada(m.db) || m.cli == nil || !m.cli.Ativa() {
		return 0, nil
	}
	rows, err := m.db.Query(`SELECT id, nome FROM projeto WHERE estado = 'ativo' ORDER BY atualizado_em DESC`)
	if err != nil {
		return 0, err
	}
	type proj struct {
		id   int64
		nome string
	}
	var ps []proj
	for rows.Next() {
		var p proj
		if rows.Scan(&p.id, &p.nome) == nil {
			ps = append(ps, p)
		}
	}
	rows.Close()
	n := 0
	for _, p := range ps {
		if !m.cli.DentroDoTetoMemoria() {
			break // o resto fica para amanhã
		}
		ok, err := m.atualizarFicha(ctx, p.id, p.nome, agora)
		if err != nil {
			m.log.Warn("ficha de projeto", "projeto", p.id, "erro", err)
			continue
		}
		if ok {
			n++
		}
	}
	return n, nil
}

func (m *Motor) atualizarFicha(ctx context.Context, projetoID int64, nome string, agora time.Time) (bool, error) {
	atual := FichaAtual(m.db, projetoID)
	desde := m.cursorFicha(projetoID)
	evs, err := m.eventosProjeto(projetoID, desde)
	if err != nil {
		return false, err
	}
	if !precisaFicha(atual, len(evs), agora) {
		return false, nil
	}
	ate := evs[len(evs)-1].id
	var linhas []string
	for _, e := range evs {
		linhas = append(linhas, "- "+cortar(descreverEvento(e), 200))
	}
	desdeData := ""
	if atual != nil {
		desdeData = atual.CriadaEm
	}
	// Decisões das conversas sobre este projeto, que viraram lembranças.
	escopo := "projeto:" + strconv.FormatInt(projetoID, 10)
	if r, err := m.db.Query(`SELECT texto FROM lembranca WHERE escopo = ? AND estado IN ('quente','morna') AND criada_em > ? ORDER BY id LIMIT 10`, escopo, desdeData); err == nil {
		for r.Next() {
			var t string
			if r.Scan(&t) == nil {
				linhas = append(linhas, "- conversa: "+t)
			}
		}
		r.Close()
	}
	if r, err := m.db.Query(`SELECT titulo FROM documento WHERE projeto_id = ? AND criado_em > ? ORDER BY id LIMIT 10`, projetoID, desdeData); err == nil {
		for r.Next() {
			var t string
			if r.Scan(&t) == nil {
				linhas = append(linhas, "- documento novo: "+cortar(t, 120))
			}
		}
		r.Close()
	}
	var emails []string
	if r, err := m.db.Query(`SELECT e.de, e.assunto, e.corpo_texto FROM email e JOIN item_email ie ON ie.email_id = e.id JOIN item i ON i.id = ie.item_id
		WHERE i.projeto_id = ? AND e.sincronizado_em > ? ORDER BY e.data DESC LIMIT ?`, projetoID, desdeData, EmailsPorFicha); err == nil {
		for r.Next() {
			var de, assunto, corpo string
			if r.Scan(&de, &assunto, &corpo) == nil {
				emails = append(emails, "- de "+Endereco(de)+", “"+cortar(assunto, 100)+"”: "+LimparEmail(corpo))
			}
		}
		r.Close()
	}
	novidades := strings.Join(linhas, "\n")
	if len(emails) > 0 {
		novidades += "\nE-mails:\n" + strings.Join(emails, "\n")
	}
	// O Jev decide se vale reescrever; com "não", só avança o cursor.
	if atual != nil {
		if modelo := m.modeloJev(); modelo != "" {
			c, cancelar := context.WithTimeout(ctx, 15*time.Second)
			r, err := m.cli.Decidir(c, "memoria", modelo, []string{"Ficha atual do projeto " + nome + ":\n" + atual.Ficha.Texto(), "Novidades:\n" + cortar(novidades, 4000)},
				map[string]ia.Pergunta{"muda": {Tipo: "noul", Instrucoes: "As novidades mudam algo importante no projeto: uma decisão, um risco ou bloqueio, uma pessoa nova ou o rumo? Tarefas andando como o previsto não contam.",
					Criterios: map[string]string{"true": "muda algo importante", "false": "só andamento normal"}}}, nil)
			cancelar()
			if err == nil && r != nil {
				if x, ok := r.Respostas["muda"]; ok && x.Noul != nil && *x.Noul < 0.5 {
					m.marcarCursorFicha(projetoID, ate)
					return false, nil
				}
			}
		}
	}
	anterior := "(vazia)"
	if atual != nil {
		b, _ := json.Marshal(atual.Ficha)
		anterior = string(b)
	}
	usuario := "Projeto: " + nome + "\n\nFicha anterior:\n" + anterior + "\n\nNovidades:\n" + novidades
	resp, err := m.cli.Chat(ctx, ia.Pedido{Finalidade: "memoria", Modelo: m.cli.ModeloMemoria(ctx), Sistema: sistemaFicha, Usuario: usuario, MaxTokens: 700, SemRaciocinio: true})
	if err != nil {
		return false, err
	}
	f, err := lerFicha(resp.Texto)
	if err != nil {
		_, _ = m.db.Exec(`UPDATE chamada_ia SET status = 'json_invalido', erro = ? WHERE id = ?`, "ficha de projeto: "+err.Error(), resp.ChamadaID)
		m.marcarCursorFicha(projetoID, ate)
		return false, nil
	}
	if _, err := gravarVersao(m.db, projetoID, f, ate, "ciclo"); err != nil {
		return false, err
	}
	m.marcarCursorFicha(projetoID, ate)
	return true, nil
}

var reTelaProjeto = regexp.MustCompile(`tela /projetos/(\d+)`)
var reItemAberto = regexp.MustCompile(`item aberto #(\d+)`)

// projetoEmFoco tira do contexto da tela o projeto que importa: o da página
// do projeto ou o do item aberto.
func (m *Motor) projetoEmFoco(contexto string) int64 {
	if s := reTelaProjeto.FindStringSubmatch(contexto); s != nil {
		id, _ := strconv.ParseInt(s[1], 10, 64)
		return id
	}
	if s := reItemAberto.FindStringSubmatch(contexto); s != nil {
		var p sql.NullInt64
		_ = m.db.QueryRow(`SELECT projeto_id FROM item WHERE id = ?`, s[1]).Scan(&p)
		return p.Int64
	}
	return 0
}

// FichaProjeto é a ferramenta ficha_projeto do agente.
func (m *Motor) FichaProjeto(id int64) string {
	var nome string
	if m.db.QueryRow(`SELECT nome FROM projeto WHERE id = ?`, id).Scan(&nome) != nil {
		return `{"erro":"projeto não encontrado"}`
	}
	f := FichaAtual(m.db, id)
	if f == nil {
		return jsonTxt(map[string]any{"projeto": nome, "ficha": nil, "aviso": "ainda sem ficha; use obter_item e buscar_itens"})
	}
	return jsonTxt(map[string]any{"projeto": nome, "versao": f.Versao, "desde": f.CriadaEm[:10], "ficha": f.Ficha})
}
