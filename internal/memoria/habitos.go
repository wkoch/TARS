// Package memoria guarda o que o TARS aprende sozinho com o dono
// (docs/spec-memoria-aprendizado.md). Nesta etapa: os hábitos, sem IA.
//
// Só este pacote escreve em habito, habito_conta, habito_obs e memoria_cursor.
// Nada aqui move e-mail, grava flag ou fala com a rede: um hábito aprovado só
// prepara (põe na Lixeira proposta, sugere a ação, soma no score, liga ao
// projeto); quem age é o dono.
package memoria

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

const (
	NMin          = 6               // evidência mínima para propor
	LimiarPadrao  = 0.75            // limite inferior de Wilson (90%) para propor
	LimiarMax     = 0.9             // teto do ajuste automático do limiar
	Espera        = 3 * time.Minute // só conta o que já passou da janela de desfazer
	DiasRecusa    = 90              // recusado só volta depois disto e com o dobro da evidência
	DiasEvidencia = 60              // a última evidência precisa ser recente
	DiasAdiar     = 7               // "Agora não"
	JanelaPausa   = 10              // últimas observações de um hábito ativo
	ContrariasMax = 3               // contrárias nessa janela que pausam o hábito
	ZWilson       = 1.6448536269514722
)

// Os sinais e os resultados que viram proposta.
var proponiveis = map[string]map[string]bool{
	"destino":    {"lixeira": true, "spam": true, "arquivo": true, "descartado": true},
	"prioridade": {"mais": true, "menos": true},
}

// Chave é uma característica observável de um item.
type Chave struct{ Campo, Valor string }

// Wilson devolve o limite inferior do intervalo de Wilson para k de n.
func Wilson(k, n int) float64 {
	if n <= 0 {
		return 0
	}
	z2 := ZWilson * ZWilson
	nf := float64(n)
	p := float64(k) / nf
	centro := p + z2/(2*nf)
	margem := ZWilson * math.Sqrt(p*(1-p)/nf+z2/(4*nf*nf))
	return (centro - margem) / (1 + z2/nf)
}

// Pausada diz se o dono desligou a memória e o aprendizado.
func Pausada(db *sql.DB) bool {
	var v string
	_ = db.QueryRow(`SELECT valor FROM config WHERE chave = 'memoria.pausada'`).Scan(&v)
	return v == "1"
}

// Resultado do ciclo.
type Resultado struct {
	Observados      int
	MudouPrioridade bool // o agendador recalcula o score de todos
}

// Ciclo é o batimento: observa os eventos novos, reavalia as chaves e aplica
// as regras ativas que não dependem de clique. Roda a cada minuto, pelo
// agendador; sem evento novo, custa duas consultas.
func Ciclo(db *sql.DB, agora time.Time) (Resultado, error) {
	var res Resultado
	if Pausada(db) {
		return res, nil
	}
	tx, err := db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	n, prio, err := observar(tx, agora)
	if err != nil {
		return res, fmt.Errorf("observar: %w", err)
	}
	res.Observados = n
	if n > 0 {
		mudou, err := avaliar(tx, agora)
		if err != nil {
			return res, fmt.Errorf("avaliar: %w", err)
		}
		res.MudouPrioridade = prio || mudou
	}
	if err := aplicarProjetos(tx); err != nil {
		return res, fmt.Errorf("aplicar: %w", err)
	}
	return res, tx.Commit()
}

type eventoLido struct {
	id                 int64
	em, tipo, de, para string
	origem, dadosJSON  string
	item               int64
}

// observar lê os eventos depois do cursor que já passaram da janela de
// desfazer e alimenta os contadores. Cada item conta uma vez por sinal.
func observar(tx *sql.Tx, agora time.Time) (int, bool, error) {
	var cursor int64
	_ = tx.QueryRow(`SELECT ultimo_id FROM memoria_cursor WHERE job = 'habitos'`).Scan(&cursor)
	corte := agora.Add(-Espera)
	rows, err := tx.Query(`SELECT id, em, tipo, COALESCE(item_id,0), COALESCE(de,''), COALESCE(para,''), origem, dados FROM evento
		WHERE id > ? AND tipo IN ('estado','email_lixeira','email_arquivado','email_spam','projeto','escolha_feita')
		ORDER BY id LIMIT 2000`, cursor)
	if err != nil {
		return 0, false, err
	}
	var evs []eventoLido
	for rows.Next() {
		var e eventoLido
		if err := rows.Scan(&e.id, &e.em, &e.tipo, &e.item, &e.de, &e.para, &e.origem, &e.dadosJSON); err != nil {
			rows.Close()
			return 0, false, err
		}
		if quando, err := time.Parse(time.RFC3339, e.em); err == nil && quando.After(corte) {
			break // o resto ainda pode ser desfeito
		}
		evs = append(evs, e)
	}
	rows.Close()
	if len(evs) == 0 {
		return 0, false, nil
	}
	o := &observador{tx: tx, agora: agora}
	for _, e := range evs {
		if e.item > 0 {
			if err := o.evento(e); err != nil {
				return 0, false, err
			}
		}
	}
	ultimo := evs[len(evs)-1].id
	if _, err := tx.Exec(`INSERT INTO memoria_cursor(job, ultimo_id, rodou_em) VALUES ('habitos', ?, ?)
		ON CONFLICT(job) DO UPDATE SET ultimo_id = excluded.ultimo_id, rodou_em = excluded.rodou_em`, ultimo, dados.Agora()); err != nil {
		return 0, false, err
	}
	return len(evs), o.prioridade, nil
}

type observador struct {
	tx         *sql.Tx
	agora      time.Time
	prioridade bool
}

func (o *observador) evento(e eventoLido) error {
	var info map[string]any
	_ = json.Unmarshal([]byte(e.dadosJSON), &info)
	switch e.tipo {
	case "email_lixeira", "email_arquivado", "email_spam":
		var devolvido int
		if err := o.tx.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'email_devolvido' AND item_id = ? AND id > ?`, e.item, e.id).Scan(&devolvido); err != nil {
			return err
		}
		if devolvido > 0 {
			return nil
		}
		r := map[string]string{"email_lixeira": "lixeira", "email_arquivado": "arquivo", "email_spam": "spam"}[e.tipo]
		return o.destino(e, r)
	case "estado":
		if e.origem != "usuario" {
			return nil
		}
		if _, ok := info["desfaz"]; ok {
			return nil
		}
		switch info["motivo"] {
		case "lixeira", "arquivar", "spam":
			return nil // o evento do e-mail já contou
		}
		var desfeito int
		if err := o.tx.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'estado' AND item_id = ? AND id > ? AND json_extract(dados, '$.desfaz') = ?`, e.item, e.id, e.id).Scan(&desfeito); err != nil {
			return err
		}
		if desfeito > 0 {
			return nil
		}
		r := map[string]string{"descartado": "descartado", "concluido": "concluido", "triado": "tarefa", "no_foco": "tarefa", "aguardando": "tarefa"}[e.para]
		if r == "" {
			return nil
		}
		return o.destino(e, r)
	case "projeto":
		if e.origem != "usuario" {
			return nil
		}
		r := e.para
		if r == "" {
			r = "nenhum"
		}
		chaves, err := chavesRemetente(o.tx, e.item)
		if err != nil || len(chaves) == 0 {
			return err
		}
		return o.uma("projeto", e, r, chaves)
	case "escolha_feita":
		if e.origem != "usuario" {
			return nil
		}
		if err := o.destino(e, "tarefa"); err != nil {
			return err
		}
		return o.preferencia(e, info)
	}
	return nil
}

// destino conta a primeira decisão do dono sobre um item de e-mail.
func (o *observador) destino(e eventoLido, resultado string) error {
	chaves, err := ChavesEmail(o.tx, e.item)
	if err != nil || len(chaves) == 0 {
		return err
	}
	return o.uma("destino", e, resultado, chaves)
}

func (o *observador) uma(sinal string, e eventoLido, resultado string, chaves []Chave) error {
	res, err := o.tx.Exec(`INSERT OR IGNORE INTO habito_obs(sinal, item_id, resultado, em) VALUES (?, ?, ?, ?)`, sinal, e.item, resultado, e.em)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil // este item já contou
	}
	for _, c := range chaves {
		if err := o.contar(sinal, c, resultado, e.em); err != nil {
			return err
		}
	}
	return nil
}

// preferencia compara o item escolhido com os de score maior que ficaram de
// fora. Uma característica só do escolhido conta "mais"; uma só dos
// preteridos conta "menos". Cada escolha é uma observação por característica.
func (o *observador) preferencia(e eventoLido, info map[string]any) error {
	lista, _ := info["acima"].([]any)
	if len(lista) == 0 {
		return nil
	}
	escolhido, err := chavesPrioridade(o.tx, e.item)
	if err != nil {
		return err
	}
	deles := map[Chave]bool{}
	for _, v := range lista {
		id, ok := v.(float64)
		if !ok {
			continue
		}
		cs, err := chavesPrioridade(o.tx, int64(id))
		if err != nil {
			return err
		}
		for _, c := range cs {
			deles[c] = true
		}
	}
	meus := map[Chave]bool{}
	for _, c := range escolhido {
		meus[c] = true
		if !deles[c] {
			if err := o.contar("prioridade", c, "mais", e.em); err != nil {
				return err
			}
		}
	}
	for c := range deles {
		if !meus[c] {
			if err := o.contar("prioridade", c, "menos", e.em); err != nil {
				return err
			}
		}
	}
	return nil
}

// contar soma uma observação e confere se ela contraria um hábito ativo.
func (o *observador) contar(sinal string, c Chave, resultado, em string) error {
	if _, err := o.tx.Exec(`INSERT INTO habito_conta(sinal, campo, valor, resultado, k, ultima) VALUES (?, ?, ?, ?, 1, ?)
		ON CONFLICT(sinal, campo, valor, resultado) DO UPDATE SET k = k + 1, ultima = MAX(ultima, excluded.ultima)`, sinal, c.Campo, c.Valor, resultado, em); err != nil {
		return err
	}
	if sinal == "prioridade" {
		o.prioridade = true
	}
	var id int64
	var alvo, recentes string
	var n int
	err := o.tx.QueryRow(`SELECT id, resultado, recentes, n FROM habito WHERE sinal = ? AND campo = ? AND valor = ? AND estado = 'ativo'`, sinal, c.Campo, c.Valor).Scan(&id, &alvo, &recentes, &n)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	marca := "1"
	if resultado != alvo {
		marca = "0"
	}
	recentes += marca
	if len(recentes) > JanelaPausa {
		recentes = recentes[len(recentes)-JanelaPausa:]
	}
	contra := strings.Count(recentes, "0")
	if contra >= ContrariasMax {
		if _, err := o.tx.Exec(`UPDATE habito SET estado = 'pausado', recentes = '', contrarias = ?, aviso = 1, decidido_em = ?, n_decisao = ? WHERE id = ?`, contra, dados.Agora(), n, id); err != nil {
			return err
		}
		if sinal == "prioridade" {
			o.prioridade = true
		}
		return registrar(o.tx, "habito_pausado", id, "ativo", "pausado", map[string]any{"sinal": sinal, "contrarias": contra})
	}
	_, err = o.tx.Exec(`UPDATE habito SET recentes = ?, contrarias = ? WHERE id = ?`, recentes, contra, id)
	return err
}

func registrar(tx *sql.Tx, tipo string, id int64, de, para string, extra map[string]any) error {
	if extra == nil {
		extra = map[string]any{}
	}
	extra["habito"] = id
	b, _ := json.Marshal(extra)
	return dados.RegistrarEvento(tx, tipo, nil, nil, de, para, "sistema", string(b))
}

type agregado struct {
	n, k     int
	melhor   string
	ultima   string
	contagem map[string]int
}

// avaliar recalcula cada chave e move os hábitos entre observando, proposto,
// recusado e pausado. Só o dono põe um hábito em "ativo".
func avaliar(tx *sql.Tx, agora time.Time) (bool, error) {
	rows, err := tx.Query(`SELECT sinal, campo, valor, resultado, k, ultima FROM habito_conta`)
	if err != nil {
		return false, err
	}
	ag := map[[3]string]*agregado{}
	for rows.Next() {
		var sinal, campo, valor, r, ultima string
		var k int
		if err := rows.Scan(&sinal, &campo, &valor, &r, &k, &ultima); err != nil {
			rows.Close()
			return false, err
		}
		chave := [3]string{sinal, campo, valor}
		a := ag[chave]
		if a == nil {
			a = &agregado{contagem: map[string]int{}}
			ag[chave] = a
		}
		a.n += k
		a.contagem[r] = k
		if k > a.k || (k == a.k && r < a.melhor) {
			a.k, a.melhor = k, r
		}
		if ultima > a.ultima {
			a.ultima = ultima
		}
	}
	rows.Close()

	type linha struct {
		id                int64
		estado, resultado string
		decidido, adiado  string
		nDecisao          int
	}
	existentes := map[[3]string]linha{}
	hr, err := tx.Query(`SELECT id, sinal, campo, valor, estado, resultado, COALESCE(decidido_em,''), COALESCE(adiado_ate,''), n_decisao FROM habito`)
	if err != nil {
		return false, err
	}
	for hr.Next() {
		var l linha
		var sinal, campo, valor string
		if err := hr.Scan(&l.id, &sinal, &campo, &valor, &l.estado, &l.resultado, &l.decidido, &l.adiado, &l.nDecisao); err != nil {
			hr.Close()
			return false, err
		}
		existentes[[3]string{sinal, campo, valor}] = l
	}
	hr.Close()

	limiares := map[string]float64{}
	for s := range map[string]bool{"destino": true, "prioridade": true, "projeto": true} {
		limiares[s] = Limiar(tx, s)
	}
	projetosAtivos := map[string]bool{}
	pr, err := tx.Query(`SELECT id FROM projeto WHERE estado = 'ativo'`)
	if err != nil {
		return false, err
	}
	for pr.Next() {
		var id int64
		if pr.Scan(&id) == nil {
			projetosAtivos[strconv.FormatInt(id, 10)] = true
		}
	}
	pr.Close()

	mudouPrioridade := false
	agoraTxt := dados.Agora()
	for chave, a := range ag {
		sinal := chave[0]
		l, tem := existentes[chave]
		resultado := a.melhor
		k := a.k
		if tem && l.estado == "ativo" {
			resultado = l.resultado // o ativo mede a regra aprovada, não a moda
			k = a.contagem[resultado]
		}
		lim := Wilson(k, a.n)
		ok := proponivel(sinal, resultado, projetosAtivos)
		recente := false
		if t, err := time.Parse(time.RFC3339, a.ultima); err == nil {
			recente = agora.Sub(t) < DiasEvidencia*24*time.Hour
		}
		candidata := ok && a.n >= NMin && lim >= limiares[sinal] && recente
		efeito := 0.0
		if sinal == "prioridade" && a.n > 0 {
			efeito = pontos(k, a.n, resultado)
		}
		if !tem {
			if !candidata {
				continue
			}
			res, err := tx.Exec(`INSERT INTO habito(sinal, campo, valor, resultado, n, k, limite_inferior, efeito, estado, proposto_em, ultima_evidencia)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'proposto', ?, ?)`, sinal, chave[1], chave[2], resultado, a.n, k, lim, efeito, agoraTxt, a.ultima)
			if err != nil {
				return false, err
			}
			id, _ := res.LastInsertId()
			if err := registrar(tx, "habito_proposto", id, "", "proposto", map[string]any{"sinal": sinal}); err != nil {
				return false, err
			}
			continue
		}
		novo := l.estado
		switch l.estado {
		case "observando":
			if candidata {
				novo = "proposto"
			}
		case "proposto":
			if !candidata {
				novo = "observando"
			}
		case "recusado":
			if candidata && a.n >= 2*l.nDecisao && passou(l.decidido, agora, DiasRecusa) {
				novo = "proposto"
			}
		case "pausado":
			if candidata && a.n >= l.nDecisao+NMin {
				novo = "proposto"
			}
		}
		if _, err := tx.Exec(`UPDATE habito SET resultado = ?, n = ?, k = ?, limite_inferior = ?, efeito = ?, ultima_evidencia = ? WHERE id = ?`,
			resultado, a.n, k, lim, efeito, a.ultima, l.id); err != nil {
			return false, err
		}
		if l.estado == "ativo" && sinal == "prioridade" {
			mudouPrioridade = true
		}
		if novo != l.estado {
			if novo == "proposto" {
				if _, err := tx.Exec(`UPDATE habito SET estado = 'proposto', proposto_em = ?, adiado_ate = NULL, aviso = 0 WHERE id = ?`, agoraTxt, l.id); err != nil {
					return false, err
				}
			} else if _, err := tx.Exec(`UPDATE habito SET estado = ? WHERE id = ?`, novo, l.id); err != nil {
				return false, err
			}
			if err := registrar(tx, "habito_"+novo, l.id, l.estado, novo, map[string]any{"sinal": sinal}); err != nil {
				return false, err
			}
		}
	}
	return mudouPrioridade, nil
}

func proponivel(sinal, resultado string, projetosAtivos map[string]bool) bool {
	if sinal == "projeto" {
		return projetosAtivos[resultado]
	}
	return proponiveis[sinal][resultado]
}

// pontos converte a preferência em pontos de score: 75% dá 7,5; 100% dá 15.
func pontos(k, n int, resultado string) float64 {
	p := float64(k) / float64(n)
	v := math.Min(itens.HabitoMax, math.Max(0, 30*(p-0.5)))
	v = math.Round(v*10) / 10
	if resultado == "menos" {
		return -v
	}
	return v
}

func passou(quando string, agora time.Time, dias int) bool {
	t, err := time.Parse(time.RFC3339, quando)
	if err != nil {
		return true
	}
	return agora.Sub(t) >= time.Duration(dias)*24*time.Hour
}

// Limiar é o limite inferior que uma chave precisa passar para virar proposta.
// Sobe sozinho quando o dono recusa muito (ajustarLimiar).
func Limiar(q interface {
	QueryRow(string, ...any) *sql.Row
}, sinal string) float64 {
	var v string
	_ = q.QueryRow(`SELECT valor FROM config WHERE chave = ?`, "habito.limiar."+sinal).Scan(&v)
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < LimiarPadrao || f > LimiarMax {
		return LimiarPadrao
	}
	return f
}

// ajustarLimiar: com menos de 50% de aceite nas últimas 20 decisões de um
// sinal, o limiar dele sobe 0,05 (até 0,9). Registrado em evento.
func ajustarLimiar(tx *sql.Tx, sinal string) error {
	var total int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo IN ('habito_aceito','habito_recusado') AND json_extract(dados, '$.sinal') = ?`, sinal).Scan(&total); err != nil {
		return err
	}
	var marcaTxt string
	_ = tx.QueryRow(`SELECT valor FROM config WHERE chave = ?`, "habito.limiar_n."+sinal).Scan(&marcaTxt)
	marca, _ := strconv.Atoi(marcaTxt)
	if total-marca < 20 {
		return nil
	}
	var aceitos int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM (SELECT tipo FROM evento WHERE tipo IN ('habito_aceito','habito_recusado') AND json_extract(dados, '$.sinal') = ? ORDER BY id DESC LIMIT 20) WHERE tipo = 'habito_aceito'`, sinal).Scan(&aceitos); err != nil {
		return err
	}
	if err := gravarConfig(tx, "habito.limiar_n."+sinal, strconv.Itoa(total)); err != nil {
		return err
	}
	atual := Limiar(tx, sinal)
	if aceitos*2 >= 20 || atual >= LimiarMax {
		return nil
	}
	novo := math.Min(LimiarMax, math.Round((atual+0.05)*100)/100)
	if err := gravarConfig(tx, "habito.limiar."+sinal, strconv.FormatFloat(novo, 'f', 2, 64)); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]any{"sinal": sinal, "aceitos": aceitos, "de": 20})
	return dados.RegistrarEvento(tx, "habito_limiar", nil, nil, strconv.FormatFloat(atual, 'f', 2, 64), strconv.FormatFloat(novo, 'f', 2, 64), "sistema", string(b))
}

func gravarConfig(tx *sql.Tx, chave, valor string) error {
	_, err := tx.Exec(`INSERT INTO config(chave, valor) VALUES (?, ?) ON CONFLICT(chave) DO UPDATE SET valor = excluded.valor`, chave, valor)
	return err
}

// aplicarProjetos liga ao projeto aprendido os e-mails novos que chegaram
// depois da aprovação, ainda sem projeto e que ninguém tocou. Fica um evento
// com origem "habito", e o dono troca ou tira o projeto quando quiser.
func aplicarProjetos(tx *sql.Tx) error {
	regras, err := ativos(tx, "projeto")
	if err != nil || len(regras) == 0 {
		return err
	}
	desde := ""
	for _, h := range regras {
		if desde == "" || h.DecididoEm < desde {
			desde = h.DecididoEm
		}
	}
	rows, err := tx.Query(`SELECT i.id FROM item i WHERE i.tipo = 'email' AND i.estado = 'novo' AND i.projeto_id IS NULL AND i.criado_em >= ?
		AND NOT EXISTS (SELECT 1 FROM evento e WHERE e.item_id = i.id AND e.tipo = 'projeto') ORDER BY i.id LIMIT 200`, desde)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		chaves, err := chavesRemetente(tx, id)
		if err != nil {
			return err
		}
		h := casar(regras, chaves)
		if h == nil {
			continue
		}
		p, err := strconv.ParseInt(h.Resultado, 10, 64)
		if err != nil {
			continue
		}
		if err := itens.EditarProjetoTx(tx, id, &p, "habito"); err != nil {
			return err
		}
	}
	return nil
}

// casar devolve a regra mais específica que casa com as chaves: remetente
// antes de domínio, e os dois antes das chaves de significado.
func casar(regras []Habito, chaves []Chave) *Habito {
	tem := map[Chave]bool{}
	for _, c := range chaves {
		tem[c] = true
	}
	for _, campo := range []string{"remetente", "dominio", "descartavel", "acao"} {
		for i := range regras {
			h := &regras[i]
			if h.Campo == campo && tem[Chave{h.Campo, h.Valor}] {
				return h
			}
		}
	}
	return nil
}

type consulta interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

// Endereco tira o endereço do campo De ("Nome <a@b>") em minúsculas.
func Endereco(de string) string {
	de = strings.TrimSpace(de)
	if a, err := mail.ParseAddress(de); err == nil {
		return strings.ToLower(a.Address)
	}
	if i, j := strings.LastIndex(de, "<"), strings.LastIndex(de, ">"); i >= 0 && j > i {
		de = de[i+1 : j]
	}
	de = strings.ToLower(strings.TrimSpace(de))
	if !strings.Contains(de, "@") {
		return ""
	}
	return de
}

func chavesRemetente(q consulta, itemID int64) ([]Chave, error) {
	var de string
	err := q.QueryRow(`SELECT e.de FROM email e JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = ? ORDER BY e.data DESC LIMIT 1`, itemID).Scan(&de)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return chavesDe(de, 0, "", 0), nil
}

func chavesDe(de string, descartavel float64, acao string, acaoConf float64) []Chave {
	var out []Chave
	if end := Endereco(de); end != "" {
		out = append(out, Chave{"remetente", end})
		if i := strings.LastIndex(end, "@"); i >= 0 && i < len(end)-1 {
			out = append(out, Chave{"dominio", end[i+1:]})
		}
	}
	// Chaves de significado: as respostas que a triagem do Jev já deu.
	if descartavel >= 0.8 {
		out = append(out, Chave{"descartavel", "sim"})
	}
	if acao != "" && acaoConf >= 0.6 {
		out = append(out, Chave{"acao", acao})
	}
	return out
}

// ChavesEmail são as características de um item de e-mail para o sinal
// destino: remetente, domínio e o que a triagem achou dele.
func ChavesEmail(q consulta, itemID int64) ([]Chave, error) {
	var de string
	err := q.QueryRow(`SELECT e.de FROM email e JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = ? ORDER BY e.data DESC LIMIT 1`, itemID).Scan(&de)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var desc, conf float64
	var acao string
	_ = q.QueryRow(`SELECT descartavel, acao, acao_conf FROM sugestao WHERE item_id = ? AND estado <> 'ignorada'`, itemID).Scan(&desc, &acao, &conf)
	return chavesDe(de, desc, acao, conf), nil
}

func chavesPrioridade(q consulta, itemID int64) ([]Chave, error) {
	var sol, tipo string
	var proj sql.NullInt64
	err := q.QueryRow(`SELECT solicitante, tipo, projeto_id FROM item WHERE id = ?`, itemID).Scan(&sol, &tipo, &proj)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Chave{{"tipo", tipo}}
	if s := strings.ToLower(strings.TrimSpace(sol)); s != "" {
		out = append(out, Chave{"solicitante", s})
	}
	if proj.Valid {
		out = append(out, Chave{"projeto", strconv.FormatInt(proj.Int64, 10)})
	}
	return out, nil
}
