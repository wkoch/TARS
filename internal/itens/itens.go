package itens

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"tars/internal/dados"
)

type Item struct {
	ID              int64
	Tipo            string
	Fonte           string
	ChaveFonte      string
	Titulo          string
	Resumo          string
	Solicitante     string
	Estado          string
	Prazo           string
	AguardandoAte   string
	AguardandoQuem  string
	ProntoQuando    string
	ProjetoID       *int64
	Ordem           *int64
	EntrouEm        string
	UltimoMovimento string
	Score           float64
	ScoreDetalhe    string
	Encalhado       bool
	Referencia      string
	DoSetor         bool
	Extra           string
	SaiuDaFonte     string
}

var transicoes = map[string]map[string]bool{
	"novo":       {"triado": true, "aguardando": true, "descartado": true, "concluido": true},
	"triado":     {"no_foco": true, "aguardando": true, "descartado": true, "concluido": true},
	"no_foco":    {"triado": true, "concluido": true},
	"aguardando": {"triado": true, "concluido": true, "descartado": true},
	"concluido":  {"triado": true},
	"descartado": {"triado": true},
}

var tiposValidos = map[string]bool{
	"email": true, "chamado": true, "protocolo": true, "assinatura": true,
	"reuniao": true, "tarefa": true, "nota": true,
}

var abertos = map[string]bool{"novo": true, "triado": true, "no_foco": true, "aguardando": true}

func Aberto(estado string) bool { return abertos[estado] }

// PodeIr diz se a máquina de estados aceita a transição de -> para.
func PodeIr(de, para string) bool { return transicoes[de][para] }

type Repositorio struct {
	db *sql.DB
}

func Novo(db *sql.DB) *Repositorio { return &Repositorio{db: db} }

func (r *Repositorio) DB() *sql.DB { return r.db }

func (r *Repositorio) Obter(id int64) (*Item, error) {
	it := &Item{}
	var prazo, ate, proj, ordem sql.NullString
	var projID sql.NullInt64
	var ordemI sql.NullInt64
	var encalhado, doSetor int
	err := r.db.QueryRow(`SELECT id, tipo, fonte, chave_fonte, titulo, resumo, solicitante, estado,
		prazo, aguardando_ate, aguardando_quem, pronto_quando, projeto_id, ordem,
		entrou_em, ultimo_movimento, score, score_detalhe, encalhado,
		COALESCE(referencia,''), COALESCE(do_setor,0), COALESCE(extra,'{}'), COALESCE(saiu_da_fonte,'')
		FROM item WHERE id = ?`, id).Scan(
		&it.ID, &it.Tipo, &it.Fonte, &it.ChaveFonte, &it.Titulo, &it.Resumo, &it.Solicitante, &it.Estado,
		&prazo, &ate, &it.AguardandoQuem, &it.ProntoQuando, &projID, &ordemI,
		&it.EntrouEm, &it.UltimoMovimento, &it.Score, &it.ScoreDetalhe, &encalhado,
		&it.Referencia, &doSetor, &it.Extra, &it.SaiuDaFonte)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("item não encontrado")
	}
	if err != nil {
		return nil, fmt.Errorf("ler item: %w", err)
	}
	_ = proj
	_ = ordem
	if prazo.Valid {
		it.Prazo = prazo.String
	}
	if ate.Valid {
		it.AguardandoAte = ate.String
	}
	if projID.Valid {
		v := projID.Int64
		it.ProjetoID = &v
	}
	if ordemI.Valid {
		v := ordemI.Int64
		it.Ordem = &v
	}
	it.Encalhado = encalhado == 1
	it.DoSetor = doSetor == 1
	return it, nil
}

func MudarEstado_tx(tx *sql.Tx, db *sql.DB, itemID int64, novo, origem, dadosJSON string, aguardandoAte, aguardandoQuem string) error {
	var atual, tipo, movAntes string
	var ateAtual sql.NullString
	var quemAtual string
	var encAtual int
	err := tx.QueryRow(`SELECT estado, tipo, aguardando_ate, aguardando_quem, encalhado, ultimo_movimento FROM item WHERE id = ?`, itemID).
		Scan(&atual, &tipo, &ateAtual, &quemAtual, &encAtual, &movAntes)
	if err == sql.ErrNoRows {
		return fmt.Errorf("item não encontrado")
	}
	if err != nil {
		return fmt.Errorf("ler item: %w", err)
	}
	if !transicoes[atual][novo] {
		return fmt.Errorf("transição inválida: %s → %s", atual, novo)
	}
	sets := []string{"estado = ?", "ultimo_movimento = ?", "atualizado_em = ?"}
	args := []any{novo, dados.Agora(), dados.Agora()}
	if novo == "aguardando" {
		if strings.TrimSpace(aguardandoAte) == "" {
			return fmt.Errorf("informe a próxima checagem")
		}
		if aguardandoAte < dados.Hoje() {
			return fmt.Errorf("próxima checagem não pode estar no passado")
		}
		sets = append(sets, "aguardando_ate = ?", "aguardando_quem = ?")
		args = append(args, aguardandoAte, aguardandoQuem)
	}
	if atual == "aguardando" && novo != "aguardando" {
		if dadosJSON == "" || dadosJSON == "{}" {
			antigos := map[string]string{}
			if ateAtual.Valid {
				antigos["aguardando_ate"] = ateAtual.String
			}
			if quemAtual != "" {
				antigos["aguardando_quem"] = quemAtual
			}
			var deleg sql.NullString
			_ = tx.QueryRow(`SELECT delegado_em FROM item WHERE id = ?`, itemID).Scan(&deleg)
			if deleg.Valid && deleg.String != "" {
				antigos["delegado_em"] = deleg.String
			}
			if len(antigos) > 0 {
				b, _ := json.Marshal(antigos)
				dadosJSON = string(b)
			}
		}
		sets = append(sets, "aguardando_ate = NULL", "aguardando_quem = ''", "delegado_em = NULL")
	}
	if dadosJSON == "" {
		dadosJSON = "{}"
	}
	// Guarda o último movimento de antes, para o desfazer devolver o item
	// com o mesmo tempo parado (e o mesmo score).
	if origem == "usuario" {
		var info map[string]any
		if json.Unmarshal([]byte(dadosJSON), &info) == nil && info != nil {
			info["mov_antes"] = movAntes
			if b, err := json.Marshal(info); err == nil {
				dadosJSON = string(b)
			}
		}
	}
	q := `UPDATE item SET ` + strings.Join(sets, ", ") + ` WHERE id = ?`
	args = append(args, itemID)
	if _, err := tx.Exec(q, args...); err != nil {
		return fmt.Errorf("mudar estado: %w", err)
	}
	var ptr *int64 = &itemID
	if err := dados.RegistrarEvento(tx, "estado", ptr, nil, atual, novo, origem, dadosJSON); err != nil {
		return err
	}
	if encAtual == 1 {
		if _, err := tx.Exec(`UPDATE item SET encalhado = 0 WHERE id = ?`, itemID); err != nil {
			return fmt.Errorf("desencalhar: %w", err)
		}
		if err := dados.RegistrarEvento(tx, "desencalhou", ptr, nil, "", "", "sistema", "{}"); err != nil {
			return err
		}
	}
	if novo == "concluido" {
		res, err := tx.Exec(`UPDATE escolha SET resultado = 'feito', resolvido_em = ? WHERE item_id = ? AND resultado IS NULL`, dados.Agora(), itemID)
		if err != nil {
			return fmt.Errorf("resolver escolha: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		for i := int64(0); i < n; i++ {
			if err := dados.RegistrarEvento(tx, "escolha_resultado", &itemID, nil, "", "feito", origem, "{}"); err != nil {
				return err
			}
		}
	}
	return RecalcularTx(tx, itemID)
}

func (r *Repositorio) MudarEstado(itemID int64, novo, origem, dadosJSON, aguardandoAte, aguardandoQuem string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("mudar estado: %w", err)
	}
	if err := MudarEstado_tx(tx, r.db, itemID, novo, origem, dadosJSON, aguardandoAte, aguardandoQuem); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

type DetalheComp struct {
	V   float64 `json:"v"`
	Pts float64 `json:"pts"`
	Txt string  `json:"txt"`
}

type Detalhe struct {
	Prazo       DetalheComp `json:"prazo"`
	Solicitante DetalheComp `json:"solicitante"`
	Parado      DetalheComp `json:"parado"`
	Tipo        DetalheComp `json:"tipo"`
	SinalIA     DetalheComp `json:"sinal_ia"`
	Habito      DetalheComp `json:"habito"`
}

var nomesTipo = map[string]string{
	"email": "e-mail", "chamado": "chamado", "protocolo": "protocolo",
	"assinatura": "assinatura", "reuniao": "reunião", "tarefa": "tarefa", "nota": "nota",
}

func nomeTipo(tipo string) string {
	if n, ok := nomesTipo[tipo]; ok {
		return n
	}
	return tipo
}

// SinalIA é a urgência que a IA sugeriu para o item (0 a 1) e a confiança dela.
type SinalIA struct {
	Urgencia  float64
	Confianca float64
}

type ConfigScore struct {
	ConfiancaMin float64 // abaixo disto o sinal da IA não entra no score
	Pesos        map[string]float64
	Tipos        map[string]float64
	ParadoCheio  float64
	Solicitantes []SolicitantePeso
	Habitos      []HabitoScore // hábitos de prioridade aprovados pelo dono
}

// HabitoScore é um hábito de prioridade ativo: soma Pts quando o item tem a
// característica (campo = solicitante, tipo ou projeto).
type HabitoScore struct {
	Campo, Valor, Rotulo string
	Pts                  float64
}

// HabitoMax limita o fator "hábito" no score (spec de memória, 4.2).
const HabitoMax = 15.0

// FatorHabito soma os hábitos que casam com o item, com teto de ±HabitoMax.
func FatorHabito(hs []HabitoScore, solicitante, tipo string, projetoID int64) DetalheComp {
	sol := strings.ToLower(strings.TrimSpace(solicitante))
	var total, maior float64
	rot := ""
	for _, h := range hs {
		casa := false
		switch h.Campo {
		case "solicitante":
			casa = sol != "" && sol == h.Valor
		case "tipo":
			casa = tipo == h.Valor
		case "projeto":
			casa = projetoID > 0 && fmt.Sprintf("%d", projetoID) == h.Valor
		}
		if !casa {
			continue
		}
		total += h.Pts
		if math.Abs(h.Pts) > maior {
			maior, rot = math.Abs(h.Pts), h.Rotulo
		}
	}
	total = math.Max(-HabitoMax, math.Min(HabitoMax, total))
	if total == 0 {
		return DetalheComp{}
	}
	return DetalheComp{V: total / HabitoMax, Pts: arred(total), Txt: "hábito: " + rot}
}

type SolicitantePeso struct {
	Padrao string
	Peso   float64
}

func diasEntre(a, b string) int {
	ta, err1 := time.Parse("2006-01-02", a)
	tb, err2 := time.Parse("2006-01-02", b)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}

func Calcular(tipo, prazo, solicitante, ultimoMovimento string, cfg ConfigScore, hoje string) (float64, Detalhe) {
	return CalcularComIA(tipo, prazo, solicitante, ultimoMovimento, cfg, hoje, nil)
}

func nivelUrgencia(v float64) string {
	switch {
	case v >= 0.875:
		return "crítica"
	case v >= 0.625:
		return "alta"
	case v >= 0.375:
		return "média"
	}
	return "baixa"
}

// CalcularComIA é Calcular com o sinal de urgência da IA, quando houver e tiver confiança.
func CalcularComIA(tipo, prazo, solicitante, ultimoMovimento string, cfg ConfigScore, hoje string, sinal *SinalIA) (float64, Detalhe) {
	var d Detalhe

	if prazo == "" {
		d.Prazo = DetalheComp{V: 0, Pts: 0, Txt: ""}
	} else {
		dias := diasEntre(hoje, prazo)
		var v float64
		var txt string
		switch {
		case dias <= 0:
			v = 1.0
			if dias == 0 {
				txt = "vence hoje"
			} else if dias == -1 {
				txt = "venceu ontem"
			} else {
				txt = fmt.Sprintf("venceu há %d dias", -dias)
			}
		case dias == 1:
			v = 0.9
			txt = "vence amanhã"
		case dias <= 3:
			v = 0.7
			txt = fmt.Sprintf("vence em %d dias", dias)
		case dias <= 7:
			v = 0.4
			txt = fmt.Sprintf("vence em %d dias", dias)
		default:
			v = 0.1
			txt = fmt.Sprintf("vence em %d dias", dias)
		}
		d.Prazo = DetalheComp{V: v, Pts: arred(cfg.Pesos["prazo"] * v), Txt: txt}
	}

	var melhor float64
	var padraoAchado string
	solMin := strings.ToLower(solicitante)
	for _, sp := range cfg.Solicitantes {
		if sp.Padrao != "" && strings.Contains(solMin, strings.ToLower(sp.Padrao)) {
			if sp.Peso > melhor {
				melhor = sp.Peso
				padraoAchado = sp.Padrao
			}
		}
	}
	txt := ""
	if melhor > 0 {
		txt = "pedido de " + padraoAchado
	}
	d.Solicitante = DetalheComp{V: melhor, Pts: arred(cfg.Pesos["solicitante"] * melhor), Txt: txt}

	diasParado := 0
	if len(ultimoMovimento) >= 10 {
		diasParado = diasEntre(ultimoMovimento[:10], hoje)
		if diasParado < 0 {
			diasParado = 0
		}
	}
	cheio := cfg.ParadoCheio
	if cheio <= 0 {
		cheio = 30
	}
	vParado := math.Min(float64(diasParado)/cheio, 1)
	txtParado := ""
	if vParado > 0 {
		if diasParado == 1 {
			txtParado = "1 dia parado"
		} else {
			txtParado = fmt.Sprintf("%d dias parado", diasParado)
		}
	}
	d.Parado = DetalheComp{V: vParado, Pts: arred(cfg.Pesos["parado"] * vParado), Txt: txtParado}

	vTipo := cfg.Tipos[tipo]
	txtTipo := ""
	if vTipo > 0 {
		txtTipo = nomeTipo(tipo)
	}
	d.Tipo = DetalheComp{V: vTipo, Pts: arred(cfg.Pesos["tipo"] * vTipo), Txt: txtTipo}

	d.SinalIA = DetalheComp{V: 0, Pts: 0, Txt: ""}
	if sinal != nil && sinal.Urgencia > 0 && sinal.Confianca >= cfg.ConfiancaMin {
		d.SinalIA = DetalheComp{V: sinal.Urgencia, Pts: arred(cfg.Pesos["sinal_ia"] * sinal.Urgencia), Txt: "IA: urgência " + nivelUrgencia(sinal.Urgencia)}
	}

	score := d.Prazo.Pts + d.Solicitante.Pts + d.Parado.Pts + d.Tipo.Pts + d.SinalIA.Pts
	return arred(score), d
}

func arred(v float64) float64 {
	return math.Round(v*10) / 10
}

func carregarCfgScoreTx(tx *sql.Tx) (ConfigScore, error) {
	cfg := map[string]string{}
	rows, err := tx.Query(`SELECT chave, valor FROM config`)
	if err != nil {
		return ConfigScore{}, fmt.Errorf("ler config: %w", err)
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return ConfigScore{}, fmt.Errorf("ler config: %w", err)
		}
		cfg[k] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ConfigScore{}, fmt.Errorf("ler config: %w", err)
	}
	return montarCfgScore(cfg, tx)
}

func montarCfgScore(cfg map[string]string, tx *sql.Tx) (ConfigScore, error) {
	pf := func(chave string, padrao float64) float64 {
		var v float64
		if _, err := fmt.Sscanf(cfg[chave], "%f", &v); err != nil {
			return padrao
		}
		return v
	}
	c := ConfigScore{
		Pesos: map[string]float64{
			"prazo": pf("peso.prazo", 30), "solicitante": pf("peso.solicitante", 25),
			"parado": pf("peso.parado", 20), "tipo": pf("peso.tipo", 10), "sinal_ia": pf("peso.sinal_ia", 15),
		},
		Tipos:        map[string]float64{},
		ParadoCheio:  pf("parado.dias_cheio", 30),
		ConfiancaMin: pf("ia.confianca_min", 0.3),
	}
	for _, t := range []string{"assinatura", "reuniao", "chamado", "protocolo", "tarefa", "email", "nota"} {
		c.Tipos[t] = pf("tipo."+t, 0)
	}
	rows, err := tx.Query(`SELECT padrao, peso FROM solicitante_peso`)
	if err != nil {
		return ConfigScore{}, fmt.Errorf("pesos de solicitante: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sp SolicitantePeso
		if err := rows.Scan(&sp.Padrao, &sp.Peso); err != nil {
			return ConfigScore{}, fmt.Errorf("pesos de solicitante: %w", err)
		}
		c.Solicitantes = append(c.Solicitantes, sp)
	}
	if err := rows.Err(); err != nil {
		return ConfigScore{}, err
	}
	rows.Close()
	if cfg["memoria.pausada"] == "1" {
		return c, nil
	}
	hs, err := tx.Query(`SELECT h.campo, h.valor, h.efeito, COALESCE(p.nome,
			(SELECT trim(i.solicitante) FROM item i WHERE h.campo = 'solicitante' AND lower(trim(i.solicitante)) = h.valor ORDER BY i.id DESC LIMIT 1), h.valor) FROM habito h
		LEFT JOIN projeto p ON h.campo = 'projeto' AND p.id = CAST(h.valor AS INTEGER)
		WHERE h.sinal = 'prioridade' AND h.estado = 'ativo'`)
	if err != nil {
		return ConfigScore{}, fmt.Errorf("hábitos: %w", err)
	}
	defer hs.Close()
	for hs.Next() {
		var h HabitoScore
		if err := hs.Scan(&h.Campo, &h.Valor, &h.Pts, &h.Rotulo); err != nil {
			return ConfigScore{}, fmt.Errorf("hábitos: %w", err)
		}
		c.Habitos = append(c.Habitos, h)
	}
	return c, hs.Err()
}

func carregarCfgScore(db *sql.DB) (ConfigScore, error) {
	tx, err := db.Begin()
	if err != nil {
		return ConfigScore{}, err
	}
	defer tx.Rollback()
	return carregarCfgScoreTx(tx)
}

func RecalcularTx(tx *sql.Tx, itemID int64) error {
	cfg, err := carregarCfgScoreTx(tx)
	if err != nil {
		return err
	}
	var tipo, prazoN, solicitante, mov string
	var prazo sql.NullString
	var projeto sql.NullInt64
	err = tx.QueryRow(`SELECT tipo, prazo, solicitante, ultimo_movimento, projeto_id FROM item WHERE id = ?`, itemID).
		Scan(&tipo, &prazo, &solicitante, &mov, &projeto)
	if err != nil {
		return fmt.Errorf("recalcular score: %w", err)
	}
	prazoN = ""
	if prazo.Valid {
		prazoN = prazo.String
	}
	var sinal *SinalIA
	var urg, conf float64
	if tx.QueryRow(`SELECT urgencia, urgencia_conf FROM sugestao WHERE item_id = ? AND estado <> 'ignorada'`, itemID).Scan(&urg, &conf) == nil {
		sinal = &SinalIA{Urgencia: urg, Confianca: conf}
	}
	score, detalhe := CalcularComIA(tipo, prazoN, solicitante, mov, cfg, dados.Hoje(), sinal)
	detalhe.Habito = FatorHabito(cfg.Habitos, solicitante, tipo, projeto.Int64)
	score = arred(score + detalhe.Habito.Pts)
	b, _ := json.Marshal(detalhe)
	if _, err := tx.Exec(`UPDATE item SET score = ?, score_detalhe = ? WHERE id = ?`, score, string(b), itemID); err != nil {
		return fmt.Errorf("recalcular score: %w", err)
	}
	return atualizarDiretoTx(tx, itemID, tipo)
}

func (r *Repositorio) RecalcularTodos() error {
	cfg, err := carregarCfgScore(r.db)
	if err != nil {
		return err
	}
	rows, err := r.db.Query(`SELECT id, tipo, COALESCE(prazo,''), solicitante, ultimo_movimento, COALESCE(projeto_id,0) FROM item WHERE estado IN ('novo','triado','no_foco','aguardando')`)
	if err != nil {
		return fmt.Errorf("recalcular todos: %w", err)
	}
	defer rows.Close()
	type linha struct {
		id, projeto           int64
		tipo, prazo, sol, mov string
	}
	var linhas []linha
	for rows.Next() {
		var l linha
		if err := rows.Scan(&l.id, &l.tipo, &l.prazo, &l.sol, &l.mov, &l.projeto); err != nil {
			return fmt.Errorf("recalcular todos: %w", err)
		}
		linhas = append(linhas, l)
	}
	rows.Close()
	sinais := map[int64]*SinalIA{}
	if sr, err := r.db.Query(`SELECT item_id, urgencia, urgencia_conf FROM sugestao WHERE estado <> 'ignorada'`); err == nil {
		for sr.Next() {
			var id int64
			var u, c float64
			if sr.Scan(&id, &u, &c) == nil {
				sinais[id] = &SinalIA{Urgencia: u, Confianca: c}
			}
		}
		sr.Close()
	}
	hoje := dados.Hoje()
	var linhasEmail []int64
	for _, l := range linhas {
		if l.tipo == "email" {
			linhasEmail = append(linhasEmail, l.id)
		}
		score, detalhe := CalcularComIA(l.tipo, l.prazo, l.sol, l.mov, cfg, hoje, sinais[l.id])
		detalhe.Habito = FatorHabito(cfg.Habitos, l.sol, l.tipo, l.projeto)
		score = arred(score + detalhe.Habito.Pts)
		b, _ := json.Marshal(detalhe)
		if _, err := r.db.Exec(`UPDATE item SET score = ?, score_detalhe = ? WHERE id = ?`, score, string(b), l.id); err != nil {
			return fmt.Errorf("recalcular todos: %w", err)
		}
	}
	if err := r.atualizarDiretos(linhasEmail); err != nil {
		return err
	}
	return r.atualizarEncalhados(cfg)
}

// atualizarDiretos refaz direto_dia dos e-mails abertos (por exemplo depois
// de mudar o nome, os endereços ou a pasta de enviados na configuração).
func (r *Repositorio) atualizarDiretos(ids []int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if err := atualizarDiretoTx(tx, id, "email"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repositorio) atualizarEncalhados(cfg ConfigScore) error {
	limite := 90
	rows, err := r.db.Query(`SELECT chave, valor FROM config WHERE chave = 'encalhado.dias'`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var k, v string
			rows.Scan(&k, &v)
			var n int
			if _, err := fmt.Sscanf(v, "%d", &n); err == nil && n > 0 {
				limite = n
			}
		}
	}
	hoje := dados.Hoje()
	filas, err := r.db.Query(`SELECT id, ultimo_movimento, encalhado, estado FROM item WHERE estado IN ('novo','triado','aguardando')`)
	if err != nil {
		return fmt.Errorf("encalhados: %w", err)
	}
	defer filas.Close()
	type el struct {
		id          int64
		mov, estado string
		enc         int
	}
	var els []el
	for filas.Next() {
		var e el
		if err := filas.Scan(&e.id, &e.mov, &e.enc, &e.estado); err != nil {
			return fmt.Errorf("encalhados: %w", err)
		}
		els = append(els, e)
	}
	filas.Close()
	for _, e := range els {
		dias := 0
		if len(e.mov) >= 10 {
			dias = diasEntre(e.mov[:10], hoje)
		}
		if dias > limite && e.enc == 0 {
			tx, err := r.db.Begin()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE item SET encalhado = 1 WHERE id = ?`, e.id); err != nil {
				tx.Rollback()
				return err
			}
			if err := dados.RegistrarEvento(tx, "encalhou", &e.id, nil, "", "", "sistema", "{}"); err != nil {
				tx.Rollback()
				return err
			}
			tx.Commit()
		} else if dias <= limite && e.enc == 1 {
			tx, err := r.db.Begin()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE item SET encalhado = 0 WHERE id = ?`, e.id); err != nil {
				tx.Rollback()
				return err
			}
			if err := dados.RegistrarEvento(tx, "desencalhou", &e.id, nil, "", "", "sistema", "{}"); err != nil {
				tx.Rollback()
				return err
			}
			tx.Commit()
		}
	}
	return nil
}
