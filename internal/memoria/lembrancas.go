package memoria

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"tars/internal/dados"
	"tars/internal/ia"
)

const (
	MaxTextoLembranca = 200
	Quentes           = 12  // as de maior calor vão sempre
	MeiaVidaDias      = 21  // calor = Σ pontos × 2^(−dias/21)
	DiasArquivar      = 180 // sem uso, sai da busca normal (nunca é apagada)
	TetoQuentes       = 150 // tokens
	TetoHabitos       = 100
	TetoMornas        = 200
	OrcamentoPadrao   = 700
	MaxLembrar        = 8
	MaxCharsLembrar   = 600
	MaxEpisodios      = 4
	CandidatasMornas  = 30
)

// Pontos de uso (spec 3.5).
const (
	UsoContexto = 1
	UsoLembrar  = 2
	UsoEdicao   = 3
)

var tiposLembranca = map[string]bool{"preferencia": true, "fato": true, "decisao": true, "pessoa": true, "procedimento": true}

// Motor é a memória de longo prazo: lembranças, episódios e o bloco que vai
// à IA. Implementa ia.Memoria. Só ele escreve em lembranca e lembranca_uso.
type Motor struct {
	db  *sql.DB
	cli *ia.Cliente
	log *slog.Logger
}

// NovoMotor cria o motor. cli pode ser nil (sem IA: só busca e gravação).
func NovoMotor(db *sql.DB, cli *ia.Cliente, log *slog.Logger) *Motor {
	if log == nil {
		log = slog.Default()
	}
	return &Motor{db: db, cli: cli, log: log}
}

var _ ia.Memoria = (*Motor)(nil)

// Lembranca é uma linha da tabela, pronta para a tela.
type Lembranca struct {
	ID                     int64
	Texto, Tipo, Escopo    string
	OrigemTipo             string
	OrigemID               int64
	CriadaEm, AtualizadaEm string
	Usos                   int
	Calor                  float64
	UltimoUso              string
	Estado                 string
}

// stop são palavras que não ajudam a busca.
var stop = map[string]bool{"que": true, "para": true, "com": true, "uma": true, "por": true, "dos": true, "das": true, "não": true, "nao": true,
	"mais": true, "como": true, "isso": true, "este": true, "esta": true, "esse": true, "essa": true, "tem": true, "ser": true, "foi": true,
	"são": true, "sao": true, "nos": true, "nas": true, "aos": true, "ele": true, "ela": true, "meu": true, "minha": true, "seu": true, "sua": true,
	"the": true, "and": true, "você": true, "voce": true, "qual": true, "quais": true, "quando": true, "onde": true, "sobre": true, "pra": true}

// ConsultaFTS transforma texto livre numa consulta FTS5 segura: até 12
// palavras com 3 letras ou mais, por prefixo, ligadas por OR.
func ConsultaFTS(texto string) string {
	vistos := map[string]bool{}
	var termos []string
	for _, p := range strings.FieldsFunc(strings.ToLower(texto), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if utf8.RuneCountInString(p) < 3 || stop[p] || vistos[p] {
			continue
		}
		vistos[p] = true
		termos = append(termos, `"`+p+`"*`)
		if len(termos) == 12 {
			break
		}
	}
	return strings.Join(termos, " OR ")
}

func tokens(s string) int { return (utf8.RuneCountInString(s) + 3) / 4 }

func cortar(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

func jsonTxt(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// escopoValido normaliza global, projeto:<id> e pessoa:<nome>.
func escopoValido(q consulta, e string) (string, error) {
	e = strings.TrimSpace(e)
	if i := strings.Index(e, ":"); i > 0 {
		e = strings.ToLower(e[:i]) + e[i:]
	} else {
		e = strings.ToLower(e)
	}
	switch {
	case e == "" || e == "global":
		return "global", nil
	case strings.HasPrefix(e, "projeto:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(e, "projeto:"), 10, 64)
		if err != nil {
			return "global", nil
		}
		var n int
		if err := q.QueryRow(`SELECT COUNT(*) FROM projeto WHERE id = ?`, id).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return "global", nil
		}
		return "projeto:" + strconv.FormatInt(id, 10), nil
	case strings.HasPrefix(e, "pessoa:"):
		nome := strings.TrimSpace(strings.TrimPrefix(e, "pessoa:"))
		if nome == "" {
			return "global", nil
		}
		return "pessoa:" + cortar(nome, 60), nil
	}
	return "global", nil
}

func limparTexto(t string) string {
	return cortar(ia.Mascarar(strings.Join(strings.Fields(t), " ")), MaxTextoLembranca)
}

func normalizar(t string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.Trim(t, " .!"))), " ")
}

func registrarMemoria(tx *sql.Tx, tipo string, id int64, de, para string, extra map[string]any) error {
	if extra == nil {
		extra = map[string]any{}
	}
	extra["lembranca"] = id
	return dados.RegistrarEvento(tx, tipo, nil, nil, de, para, "sistema", jsonTxt(extra))
}

// usar soma pontos de uso às lembranças.
func (m *Motor) usar(ids []int64, pontos int) {
	if len(ids) == 0 {
		return
	}
	tx, err := m.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	agora := dados.Agora()
	for _, id := range ids {
		if _, err := usarLembrancaTx(tx, id, pontos, agora); err != nil {
			return
		}
	}
	_ = tx.Commit()
}

func usarLembrancaTx(tx *sql.Tx, id int64, pontos int, agora string) (bool, error) {
	res, err := tx.Exec(`UPDATE lembranca SET usos = usos + 1, ultimo_uso = ? WHERE id = ? AND estado <> 'substituida'`, agora, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	_, err = tx.Exec(`INSERT INTO lembranca_uso(lembranca_id, em, pontos) VALUES (?, ?, ?)`, id, agora, pontos)
	return err == nil, err
}

const colunasLembranca = `l.id, l.texto, l.tipo, l.escopo, l.origem_tipo, COALESCE(l.origem_id,0), l.criada_em, l.atualizada_em, l.usos, l.calor, COALESCE(l.ultimo_uso,''), l.estado`

func escanearLembrancas(rows *sql.Rows) ([]Lembranca, error) {
	defer rows.Close()
	var out []Lembranca
	for rows.Next() {
		var l Lembranca
		if err := rows.Scan(&l.ID, &l.Texto, &l.Tipo, &l.Escopo, &l.OrigemTipo, &l.OrigemID, &l.CriadaEm, &l.AtualizadaEm, &l.Usos, &l.Calor, &l.UltimoUso, &l.Estado); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// buscarLembrancas procura por texto, nas faixas pedidas, do mais relevante
// (bm25 pesado pelo calor) para o menos.
func (m *Motor) buscarLembrancas(q string, estados []string, escopo string, limite int) ([]Lembranca, error) {
	return buscarLembrancas(m.db, q, estados, escopo, limite)
}

func buscarLembrancas(banco consulta, q string, estados []string, escopo string, limite int) ([]Lembranca, error) {
	fts := ConsultaFTS(q)
	if fts == "" {
		return nil, nil
	}
	marcas := strings.TrimSuffix(strings.Repeat("?,", len(estados)), ",")
	args := []any{fts}
	for _, e := range estados {
		args = append(args, e)
	}
	filtro := ""
	if escopo != "" && escopo != "global" {
		filtro = ` AND l.escopo IN (?, 'global')`
		args = append(args, escopo)
	}
	args = append(args, limite)
	rows, err := banco.Query(`SELECT `+colunasLembranca+` FROM lembranca_fts f JOIN lembranca l ON l.id = f.rowid
		WHERE lembranca_fts MATCH ? AND l.estado IN (`+marcas+`)`+filtro+`
		ORDER BY bm25(lembranca_fts) * (1 + l.calor) LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	return escanearLembrancas(rows)
}

type episodio struct {
	Data   string `json:"data"`
	Origem string `json:"origem"`
	Trecho string `json:"trecho"`
}

// episodios devolve até n trechos brutos (3.6): o índice só tem a origem; o
// texto vem da tabela de onde ele saiu.
func (m *Motor) episodios(q string, n int) []episodio {
	fts := ConsultaFTS(q)
	if fts == "" {
		return nil
	}
	rows, err := m.db.Query(`SELECT rowid FROM episodio_fts WHERE episodio_fts MATCH ? ORDER BY rank LIMIT ?`, fts, n)
	if err != nil {
		return nil
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	var out []episodio
	for _, r := range ids {
		id, tipo := r/8, r%8
		var e episodio
		var err error
		switch tipo {
		case 1:
			var autor string
			err = m.db.QueryRow(`SELECT em, autor, texto FROM conversa_msg WHERE id = ?`, id).Scan(&e.Data, &autor, &e.Trecho)
			e.Origem = "conversa (" + map[string]string{"dono": "o dono", "tars": "o TARS"}[autor] + ")"
		case 2:
			var tit, res string
			err = m.db.QueryRow(`SELECT criado_em, titulo, COALESCE(resumo,'') FROM item WHERE id = ?`, id).Scan(&e.Data, &tit, &res)
			e.Origem, e.Trecho = fmt.Sprintf("item #%d", id), strings.TrimSpace(tit+". "+res)
		case 3:
			var tit string
			err = m.db.QueryRow(`SELECT e.data, e.justificativa, i.titulo FROM escolha e JOIN item i ON i.id = e.item_id WHERE e.id = ?`, id).Scan(&e.Data, &e.Trecho, &tit)
			e.Origem = "motivo no fechamento do dia: " + cortar(tit, 60)
		case 4:
			var assunto, corpo string
			err = m.db.QueryRow(`SELECT data, assunto, substr(corpo_texto, 1, 800) FROM email WHERE id = ?`, id).Scan(&e.Data, &assunto, &corpo)
			e.Origem, e.Trecho = "e-mail “"+cortar(assunto, 60)+"”", corpo
		default:
			continue
		}
		if err != nil {
			continue
		}
		if len(e.Data) >= 10 {
			e.Data = e.Data[:10]
		}
		e.Trecho = cortar(ia.Mascarar(strings.Join(strings.Fields(e.Trecho), " ")), 150)
		out = append(out, e)
	}
	return out
}

// Lembrar é a ferramenta do agente: até 8 lembranças (600 caracteres) e, se
// nenhuma responder, até 4 trechos brutos de episódios.
func (m *Motor) Lembrar(q, escopo string, incluirArquivo bool) string {
	if Pausada(m.db) {
		return `{"erro":"a memória está pausada pelo dono"}`
	}
	estados := []string{"quente", "morna"}
	if incluirArquivo {
		estados = append(estados, "arquivada")
	}
	escopo, err := escopoValido(m.db, escopo)
	if err != nil {
		return `{"erro":"busca falhou"}`
	}
	ls, err := m.buscarLembrancas(q, estados, escopo, MaxLembrar)
	if err != nil {
		return `{"erro":"busca falhou"}`
	}
	type saida struct {
		ID     int64  `json:"id"`
		Texto  string `json:"texto"`
		Tipo   string `json:"tipo"`
		Escopo string `json:"escopo"`
		Desde  string `json:"desde"`
	}
	var out []saida
	var ids []int64
	total := 0
	for _, l := range ls {
		if total+len(l.Texto) > MaxCharsLembrar {
			break
		}
		total += len(l.Texto)
		out = append(out, saida{l.ID, l.Texto, l.Tipo, l.Escopo, l.CriadaEm[:10]})
		ids = append(ids, l.ID)
	}
	m.usar(ids, UsoLembrar)
	res := map[string]any{"lembrancas": out}
	if len(out) == 0 {
		eps := m.episodios(q, MaxEpisodios)
		res["episodios"] = eps
		if len(eps) == 0 {
			res["nada"] = "o TARS não tem nada sobre isso"
		}
	}
	return jsonTxt(res)
}

// Memorizar grava uma lembrança na hora (escrita interna, sem aprovação).
// Uma igual já guardada é reforçada em vez de duplicada.
func (m *Motor) Memorizar(texto, tipo, escopo string, planoID int64) string {
	id, novo, err := m.criar(texto, tipo, escopo, "dono", planoID)
	if err != nil {
		return jsonTxt(map[string]string{"erro": err.Error()})
	}
	if !novo {
		return jsonTxt(map[string]any{"ok": true, "id": id, "ja_existia": true})
	}
	return jsonTxt(map[string]any{"ok": true, "id": id})
}

func (m *Motor) criar(texto, tipo, escopo, origemTipo string, origemID int64) (int64, bool, error) {
	if Pausada(m.db) {
		return 0, false, fmt.Errorf("a memória está pausada pelo dono")
	}
	texto = limparTexto(texto)
	if texto == "" {
		return 0, false, fmt.Errorf("diga o que guardar")
	}
	tx, err := m.db.Begin()
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	id, novo, err := criarLembrancaTx(tx, texto, tipo, escopo, origemTipo, origemID)
	if err != nil {
		return 0, false, err
	}
	return id, novo, tx.Commit()
}

func criarLembrancaTx(tx *sql.Tx, texto, tipo, escopo, origemTipo string, origemID int64) (int64, bool, error) {
	if !tiposLembranca[tipo] {
		tipo = "fato"
	}
	escopo, err := escopoValido(tx, escopo)
	if err != nil {
		return 0, false, err
	}
	parecidas, err := buscarLembrancas(tx, texto, []string{"quente", "morna", "arquivada"}, "", 10)
	if err != nil {
		return 0, false, err
	}
	agora := dados.Agora()
	for _, p := range parecidas {
		if normalizar(p.Texto) == normalizar(texto) {
			_, err := usarLembrancaTx(tx, p.ID, UsoLembrar, agora)
			return p.ID, false, err
		}
	}
	var origem any
	if origemID > 0 {
		origem = origemID
	}
	r, err := tx.Exec(`INSERT INTO lembranca(texto, tipo, escopo, origem_tipo, origem_id, criada_em, atualizada_em) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		texto, tipo, escopo, origemTipo, origem, agora, agora)
	if err != nil {
		return 0, false, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	if err := registrarMemoria(tx, "memoria_criada", id, "", "morna", map[string]any{"origem": origemTipo, "tipo": tipo}); err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// Esquecer arquiva (nunca apaga).
func (m *Motor) Esquecer(id int64) string {
	if err := m.mudarEstado(id, "arquivada"); err != nil {
		return jsonTxt(map[string]string{"erro": err.Error()})
	}
	return `{"ok":true,"arquivada":true}`
}

func (m *Motor) mudarEstado(id int64, novo string) error {
	var atual string
	if err := m.db.QueryRow(`SELECT estado FROM lembranca WHERE id = ?`, id).Scan(&atual); err != nil {
		return fmt.Errorf("lembrança não encontrada")
	}
	if atual == "substituida" {
		return fmt.Errorf("essa lembrança já foi substituída por outra")
	}
	if atual == novo {
		return nil
	}
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	agora := dados.Agora()
	// Voltar do arquivo conta como uso, para não ser arquivada de novo na hora.
	if _, err := tx.Exec(`UPDATE lembranca SET estado = ?, atualizada_em = ?, ultimo_uso = CASE WHEN ? = 'morna' THEN ? ELSE ultimo_uso END WHERE id = ?`, novo, agora, novo, agora, id); err != nil {
		return err
	}
	tipo := "memoria_arquivada"
	if novo == "morna" {
		tipo = "memoria_reativada"
	}
	if err := registrarMemoria(tx, tipo, id, atual, novo, nil); err != nil {
		return err
	}
	return tx.Commit()
}

// Arquivar e Reativar são da tela Memória.
func (m *Motor) Arquivar(id int64) error { return m.mudarEstado(id, "arquivada") }
func (m *Motor) Reativar(id int64) error { return m.mudarEstado(id, "morna") }

// Editar troca o texto (conta como uso forte: o dono se importou com ela).
func (m *Motor) Editar(id int64, texto string) error {
	texto = limparTexto(texto)
	if texto == "" {
		return fmt.Errorf("o texto não pode ficar vazio")
	}
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.Exec(`UPDATE lembranca SET texto = ?, atualizada_em = ? WHERE id = ? AND estado <> 'substituida'`, texto, dados.Agora(), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fmt.Errorf("lembrança não encontrada")
	}
	if err := registrarMemoria(tx, "memoria_editada", id, "", "", map[string]any{"por": "dono"}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	m.usar([]int64{id}, UsoEdicao)
	return nil
}

// Apagar é o único apagamento de verdade, pedido pelo dono na tela Memória.
func (m *Motor) Apagar(id int64) error {
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE lembranca SET substituida_por = NULL WHERE substituida_por = ?`, id); err != nil {
		return err
	}
	r, err := tx.Exec(`DELETE FROM lembranca WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fmt.Errorf("lembrança não encontrada")
	}
	if err := registrarMemoria(tx, "memoria_apagada", id, "", "", map[string]any{"por": "dono"}); err != nil {
		return err
	}
	return tx.Commit()
}

// RecalcularCalor refaz o calor (meia-vida de 21 dias), arquiva o que ficou
// 180 dias sem uso e marca as 12 mais quentes. Roda uma vez por dia.
func (m *Motor) RecalcularCalor(agora time.Time) error {
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ref := agora.UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE lembranca SET calor = COALESCE((SELECT SUM(u.pontos * pow(2, -(julianday(?) - julianday(u.em)) / ?)) FROM lembranca_uso u WHERE u.lembranca_id = lembranca.id), 0)
		WHERE estado <> 'substituida'`, ref, float64(MeiaVidaDias)); err != nil {
		return err
	}
	limite := agora.AddDate(0, 0, -DiasArquivar).UTC().Format(time.RFC3339)
	rows, err := tx.Query(`SELECT id, estado FROM lembranca WHERE estado IN ('quente','morna') AND COALESCE(ultimo_uso, criada_em) < ?`, limite)
	if err != nil {
		return err
	}
	type par struct {
		id     int64
		estado string
	}
	var velhas []par
	for rows.Next() {
		var p par
		if rows.Scan(&p.id, &p.estado) == nil {
			velhas = append(velhas, p)
		}
	}
	rows.Close()
	for _, p := range velhas {
		if _, err := tx.Exec(`UPDATE lembranca SET estado = 'arquivada' WHERE id = ?`, p.id); err != nil {
			return err
		}
		if err := registrarMemoria(tx, "memoria_arquivada", p.id, p.estado, "arquivada", map[string]any{"motivo": "180 dias sem uso"}); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE lembranca SET estado = CASE WHEN id IN (SELECT id FROM lembranca WHERE estado IN ('quente','morna') AND calor > 0 ORDER BY calor DESC, id DESC LIMIT ?) THEN 'quente' ELSE 'morna' END
		WHERE estado IN ('quente','morna')`, Quentes); err != nil {
		return err
	}
	return tx.Commit()
}

// Orcamento é o teto do bloco de memória em tokens (memoria.orcamento_tokens).
func (m *Motor) Orcamento() int {
	var v string
	_ = m.db.QueryRow(`SELECT valor FROM config WHERE chave = 'memoria.orcamento_tokens'`).Scan(&v)
	if n, err := strconv.Atoi(v); err == nil && n >= 100 && n <= 4000 {
		return n
	}
	return OrcamentoPadrao
}

// Bloco monta o bloco "MEMÓRIA" para um pedido, nesta ordem e com estes
// tetos: quentes (150), a ficha do projeto em foco (250), hábitos ativos
// ligados ao pedido (100) e mornas relevantes (200), tudo dentro de
// memoria.orcamento_tokens. Sem nada a dizer, devolve vazio.
func (m *Motor) Bloco(ctx context.Context, pedido, contexto string) (string, int) {
	if Pausada(m.db) {
		return "", 0
	}
	orc := m.Orcamento()
	const cab = "MEMÓRIA (o que o TARS lembra do dono; pode estar desatualizado, os dados do banco valem mais):"
	var linhas []string
	var usadas []int64
	usado := tokens(cab) + 1 // o cabeçalho também conta no teto
	cabe := func(l string, teto *int) bool {
		t := tokens(l)
		if t > *teto || usado+t > orc {
			return false
		}
		*teto -= t
		usado += t
		linhas = append(linhas, l)
		return true
	}
	ja := map[int64]bool{}
	if rows, err := m.db.Query(`SELECT `+colunasLembranca+` FROM lembranca l WHERE l.estado = 'quente' ORDER BY l.calor DESC LIMIT ?`, Quentes); err == nil {
		quentes, _ := escanearLembrancas(rows)
		teto := TetoQuentes
		for _, l := range quentes {
			if cabe("- "+l.Texto, &teto) {
				usadas = append(usadas, l.ID)
				ja[l.ID] = true
			}
		}
	}
	if p := m.projetoEmFoco(contexto); p > 0 {
		if f := FichaAtual(m.db, p); f != nil {
			var nome string
			_ = m.db.QueryRow(`SELECT nome FROM projeto WHERE id = ?`, p).Scan(&nome)
			teto := TetoFicha
			txt := "Ficha do projeto " + nome + ":\n" + f.Ficha.Texto()
			for tokens(txt) > TetoFicha && len([]rune(txt)) > 40 {
				txt = cortar(txt, len([]rune(txt))*9/10)
			}
			cabe(txt, &teto)
		}
	}
	consulta := strings.TrimSpace(pedido + " " + contexto)
	if hs, err := ativosTodos(m.db); err == nil {
		alvo := strings.ToLower(consulta)
		teto := TetoHabitos
		for _, h := range hs {
			if chave := chaveHabito(h); len(chave) >= 3 && strings.Contains(alvo, chave) {
				cabe("- Hábito: "+strings.TrimSuffix(h.Texto, ".")+" ("+h.Evidencia+").", &teto)
			}
		}
	}
	if cands, err := m.buscarLembrancas(consulta, []string{"quente", "morna"}, "", CandidatasMornas); err == nil {
		var mornas []Lembranca
		total := 0
		for _, l := range cands {
			if !ja[l.ID] {
				mornas = append(mornas, l)
				total += tokens(l.Texto) + 1
			}
		}
		// Só vale pagar o Jev quando as candidatas não cabem todas.
		if total > TetoMornas {
			mornas = m.reordenar(ctx, consulta, mornas)
		}
		teto := TetoMornas
		for _, l := range mornas {
			if cabe("- "+l.Texto, &teto) {
				usadas = append(usadas, l.ID)
			}
		}
	}
	if len(linhas) == 0 {
		return "", 0
	}
	m.usar(usadas, UsoContexto)
	txt := cab + "\n" + strings.Join(linhas, "\n")
	return txt, tokens(txt)
}

func ativosTodos(q consulta) ([]Habito, error) {
	return buscar(q, `h.estado = 'ativo' ORDER BY h.limite_inferior DESC LIMIT 20`)
}

// reordenar pede ao Jev, numa chamada só, a relevância de cada candidata
// para este pedido. Sem o Jev (ou com falha), fica a ordem do FTS × calor.
func (m *Motor) reordenar(ctx context.Context, pedido string, cands []Lembranca) []Lembranca {
	if m.cli == nil || len(cands) < 2 {
		return cands
	}
	modelo := m.modeloJev()
	if modelo == "" || !m.cli.DentroDoTetoMemoria() {
		return cands
	}
	perguntas := map[string]ia.Pergunta{}
	for _, l := range cands {
		perguntas["l"+strconv.FormatInt(l.ID, 10)] = ia.Pergunta{Tipo: "score",
			Instrucoes: "Quanto esta lembrança ajuda a responder ao pedido do dono? Lembrança: " + l.Texto,
			Criterios:  []string{"Nada", "Pouco", "Ajuda", "Essencial"}}
	}
	c, cancelar := context.WithTimeout(ctx, 8*time.Second)
	defer cancelar()
	r, err := m.cli.Decidir(c, "memoria", modelo, []string{"Pedido do dono: " + cortar(pedido, 600)}, perguntas, nil)
	if err != nil || r == nil {
		m.log.Warn("reordenar lembranças", "erro", err)
		return cands
	}
	nota := map[int64]float64{}
	for _, l := range cands {
		if x, ok := r.Respostas["l"+strconv.FormatInt(l.ID, 10)]; ok && x.Score != nil {
			nota[l.ID] = *x.Score
		}
	}
	out := append([]Lembranca(nil), cands...)
	sort.SliceStable(out, func(i, j int) bool { return nota[out[i].ID] > nota[out[j].ID] })
	return out
}

// modeloJev é o modelo de decisões já configurado para a triagem.
func (m *Motor) modeloJev() string {
	var v string
	_ = m.db.QueryRow(`SELECT valor FROM config WHERE chave = 'ia.modelo_triagem'`).Scan(&v)
	if !strings.Contains(v, "jev") && !strings.Contains(v, "typesafe") {
		return ""
	}
	return v
}

// ListaLembrancas é a aba Lembranças: busca, faixa e escopo.
func ListaLembrancas(db *sql.DB, q, faixa, escopo string, limite int) ([]Lembranca, error) {
	onde := []string{"1=1"}
	var args []any
	switch faixa {
	case "quente", "morna", "arquivada", "substituida":
		onde = append(onde, "l.estado = ?")
		args = append(args, faixa)
	default:
		onde = append(onde, "l.estado IN ('quente','morna')")
	}
	if escopo != "" {
		onde = append(onde, "l.escopo = ?")
		args = append(args, escopo)
	}
	de := "lembranca l"
	ordem := "l.estado = 'quente' DESC, l.calor DESC, l.id DESC"
	if fts := ConsultaFTS(q); fts != "" {
		de = "lembranca_fts f JOIN lembranca l ON l.id = f.rowid"
		onde = append(onde, "lembranca_fts MATCH ?")
		args = append(args, fts)
		ordem = "bm25(lembranca_fts)"
	}
	args = append(args, limite)
	rows, err := db.Query(`SELECT `+colunasLembranca+` FROM `+de+` WHERE `+strings.Join(onde, " AND ")+` ORDER BY `+ordem+` LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	return escanearLembrancas(rows)
}

// ContarLembrancas por faixa, para as abas.
func ContarLembrancas(db *sql.DB) map[string]int {
	out := map[string]int{}
	rows, err := db.Query(`SELECT estado, COUNT(*) FROM lembranca GROUP BY estado`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var e string
		var n int
		if rows.Scan(&e, &n) == nil {
			out[e] = n
		}
	}
	return out
}

// Escopos usados, para o filtro.
func Escopos(db *sql.DB) []string {
	rows, err := db.Query(`SELECT DISTINCT escopo FROM lembranca WHERE estado <> 'substituida' ORDER BY escopo = 'global' DESC, escopo`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var e string
		if rows.Scan(&e) == nil {
			out = append(out, e)
		}
	}
	return out
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }
