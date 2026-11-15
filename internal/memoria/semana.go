package memoria

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
)

// Limites dos limiares aprendidos (spec 16).
const (
	LimiarMin      = 0.5
	LimiarMaxJev   = 0.95
	PassoSemana    = 0.1
	DecisoesLimiar = 200
	MinDecisoes    = 30
	ParesRevisao   = 30
	DiasSemana     = 7
)

// LimiarDescartavel é o limiar da Lixeira proposta (ia.descartavel_min).
func LimiarDescartavel(q interface {
	QueryRow(string, ...any) *sql.Row
}) float64 {
	var v string
	_ = q.QueryRow(`SELECT valor FROM config WHERE chave = 'ia.descartavel_min'`).Scan(&v)
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0.3 || f > LimiarMaxJev {
		return 0.8
	}
	return f
}

// decisao é uma resposta do Jev com o que o dono acabou fazendo.
type decisao struct {
	nota  float64 // o número que o limiar corta
	certo func(passou bool) bool
}

// perguntasLimiar: as perguntas cujo limiar se aprende, com a configuração
// e o valor de partida.
var perguntasLimiar = []struct {
	Pergunta, Chave string
	Padrao          float64
}{
	{"projeto", "ia.projeto_cabe_min", 0.4},
	{"descartavel", "ia.descartavel_min", 0.8},
}

func lerConfig(db *sql.DB, chave string, padrao float64) float64 {
	var v string
	_ = db.QueryRow(`SELECT valor FROM config WHERE chave = ?`, chave).Scan(&v)
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		return f
	}
	return padrao
}

// decisoesDe junta as últimas 200 respostas do Jev a uma pergunta com o
// destino real do item.
func decisoesDe(db *sql.DB, pergunta string) ([]decisao, error) {
	var out []decisao
	switch pergunta {
	case "projeto":
		probMin := lerConfig(db, "ia.projeto_prob_min", 0.8)
		rows, err := db.Query(`SELECT g.projeto_bruto, g.projeto_prob, g.projeto_cabe, COALESCE(i.projeto_id, 0) FROM sugestao g JOIN item i ON i.id = g.item_id
			WHERE g.projeto_bruto <> '' AND (i.estado <> 'novo' OR EXISTS (SELECT 1 FROM evento e WHERE e.item_id = i.id AND e.tipo = 'projeto' AND e.origem = 'usuario'))
			ORDER BY g.id DESC LIMIT ?`, DecisoesLimiar)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var bruto string
			var prob, cabe float64
			var final int64
			if rows.Scan(&bruto, &prob, &cabe, &final) != nil {
				continue
			}
			id, _ := strconv.ParseInt(strings.TrimPrefix(bruto, "p"), 10, 64)
			acertou := id > 0 && id == final
			fraco := prob < probMin
			out = append(out, decisao{nota: cabe, certo: func(passou bool) bool {
				if passou && !fraco {
					return acertou
				}
				return !acertou
			}})
		}
		return out, rows.Err()
	case "descartavel":
		rows, err := db.Query(`SELECT g.descartavel, o.resultado FROM habito_obs o JOIN sugestao g ON g.item_id = o.item_id
			WHERE o.sinal = 'destino' ORDER BY o.em DESC LIMIT ?`, DecisoesLimiar)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var d float64
			var r string
			if rows.Scan(&d, &r) != nil {
				continue
			}
			jogou := r == "lixeira" || r == "spam" || r == "descartado"
			out = append(out, decisao{nota: d, certo: func(passou bool) bool { return passou == jogou }})
		}
		return out, rows.Err()
	}
	return nil, fmt.Errorf("pergunta desconhecida")
}

func acerto(ds []decisao, limiar float64) float64 {
	if len(ds) == 0 {
		return 0
	}
	ok := 0
	for _, d := range ds {
		if d.certo(d.nota >= limiar) {
			ok++
		}
	}
	return float64(ok) / float64(len(ds))
}

// AjusteLimiar é o resultado de uma pergunta na semana.
type AjusteLimiar struct {
	Pergunta     string  `json:"pergunta"`
	Antes        float64 `json:"antes"`
	Depois       float64 `json:"depois"`
	AcertoAntes  float64 `json:"acerto_antes"`
	AcertoDepois float64 `json:"acerto_depois"`
	N            int     `json:"n"`
}

// AprenderLimiares recalcula, por pergunta, o limiar que mais acerta nas
// últimas 200 decisões. Move no máximo 0,1 por semana e fica em [0,5; 0,95];
// um limiar que já está abaixo de 0,5 (o do projeto, medido em 14/11) pode
// ficar onde está, mas só sobe.
func AprenderLimiares(db *sql.DB) ([]AjusteLimiar, error) {
	var out []AjusteLimiar
	for _, p := range perguntasLimiar {
		ds, err := decisoesDe(db, p.Pergunta)
		if err != nil {
			return out, err
		}
		atual := lerConfig(db, p.Chave, p.Padrao)
		aj := AjusteLimiar{Pergunta: p.Pergunta, Antes: atual, Depois: atual, N: len(ds), AcertoAntes: acerto(ds, atual)}
		aj.AcertoDepois = aj.AcertoAntes
		if len(ds) < MinDecisoes {
			out = append(out, aj)
			continue
		}
		candidatos := []float64{atual}
		for v := LimiarMin; v <= LimiarMaxJev+1e-9; v += 0.05 {
			v = math.Round(v*100) / 100
			if math.Abs(v-atual) <= PassoSemana+1e-9 {
				candidatos = append(candidatos, v)
			}
		}
		melhor, melhorAc := atual, aj.AcertoAntes
		for _, c := range candidatos {
			if a := acerto(ds, c); a > melhorAc+1e-9 || (math.Abs(a-melhorAc) < 1e-9 && math.Abs(c-atual) < math.Abs(melhor-atual)) {
				melhor, melhorAc = c, a
			}
		}
		aj.Depois, aj.AcertoDepois = melhor, melhorAc
		if melhor != atual {
			tx, err := db.Begin()
			if err != nil {
				return out, err
			}
			if err := gravarConfig(tx, p.Chave, strconv.FormatFloat(melhor, 'f', 2, 64)); err != nil {
				tx.Rollback()
				return out, err
			}
			if _, err := tx.Exec(`INSERT INTO jev_limiar(pergunta, limiar, anterior, acerto, n, atualizado_em) VALUES (?, ?, ?, ?, ?, ?)`, p.Pergunta, melhor, atual, melhorAc, len(ds), dados.Agora()); err != nil {
				tx.Rollback()
				return out, err
			}
			if err := dados.RegistrarEvento(tx, "jev_limiar", nil, nil, strconv.FormatFloat(atual, 'f', 2, 64), strconv.FormatFloat(melhor, 'f', 2, 64), "sistema",
				jsonTxt(map[string]any{"pergunta": p.Pergunta, "acerto": melhorAc, "n": len(ds)})); err != nil {
				tx.Rollback()
				return out, err
			}
			if err := tx.Commit(); err != nil {
				return out, err
			}
		}
		out = append(out, aj)
	}
	return out, nil
}

const sistemaRevisao = `Você revisa a memória do TARS, o assistente de trabalho do dono.
Recebe pares de lembranças que dizem a mesma coisa ou que se contradizem. Para cada par, escreva uma lembrança única, em português, até 200 caracteres, em terceira pessoa.
Quando se contradizem, vale a mais nova (B). Não invente nada.
Responda só com JSON: {"notas":[{"par":<número>,"texto":"…"}]}.`

type par struct{ a, b Lembranca } // b é a mais nova

// Revisar é a revisão semanal: pares parecidos (FTS) classificados pelo Jev
// em igual, reforça, contradiz ou diferente; só "igual" e "contradiz" vão ao
// modelo de texto, que reescreve a nota (a mais nova vence e a outra fica
// guardada como substituída). Sem o Jev, só junta as idênticas.
func (m *Motor) Revisar(ctx context.Context, agora time.Time) (int, error) {
	if Pausada(m.db) {
		return 0, nil
	}
	desde := agora.AddDate(0, 0, -DiasSemana).UTC().Format(time.RFC3339)
	rows, err := m.db.Query(`SELECT `+colunasLembranca+` FROM lembranca l WHERE l.estado IN ('quente','morna') AND l.atualizada_em >= ? ORDER BY l.id DESC LIMIT 40`, desde)
	if err != nil {
		return 0, err
	}
	novas, err := escanearLembrancas(rows)
	if err != nil {
		return 0, err
	}
	vistos := map[[2]int64]bool{}
	var pares []par
	for _, l := range novas {
		parecidas, _ := m.buscarLembrancas(l.Texto, []string{"quente", "morna"}, "", 4)
		for _, o := range parecidas {
			if o.ID == l.ID {
				continue
			}
			a, b := o, l
			if a.ID > b.ID {
				a, b = b, a
			}
			k := [2]int64{a.ID, b.ID}
			if vistos[k] {
				continue
			}
			vistos[k] = true
			pares = append(pares, par{a, b})
			if len(pares) == ParesRevisao {
				break
			}
		}
		if len(pares) == ParesRevisao {
			break
		}
	}
	if len(pares) == 0 {
		return 0, nil
	}
	tipo := map[int]string{}
	modelo := m.modeloJev()
	if modelo != "" && m.cli != nil && m.cli.Ativa() && m.cli.DentroDoTetoMemoria() {
		var estado []string
		perguntas := map[string]ia.Pergunta{}
		for i, p := range pares {
			estado = append(estado, fmt.Sprintf("Par %d. A: %s | B: %s", i+1, p.a.Texto, p.b.Texto))
			perguntas["par"+strconv.Itoa(i+1)] = ia.Pergunta{Tipo: "choice", Instrucoes: fmt.Sprintf("Como as lembranças A e B do par %d se relacionam?", i+1),
				Criterios: map[string]string{"igual": "dizem a mesma coisa", "reforca": "uma confirma a outra, sem repetir", "contradiz": "dizem coisas incompatíveis", "diferente": "falam de coisas diferentes"}}
		}
		c, cancelar := context.WithTimeout(ctx, 20*time.Second)
		r, err := m.cli.Decidir(c, "memoria", modelo, estado, perguntas, nil)
		cancelar()
		if err == nil && r != nil {
			for i := range pares {
				tipo[i] = r.Respostas["par"+strconv.Itoa(i+1)].Choice
			}
		}
	}
	for i, p := range pares {
		if tipo[i] == "" && normalizar(p.a.Texto) == normalizar(p.b.Texto) {
			tipo[i] = "igual"
		}
	}
	feitos := 0
	substituidas := map[int64]bool{}
	var reescrever []int
	for i, p := range pares {
		switch tipo[i] {
		case "reforca":
			m.usar([]int64{p.a.ID, p.b.ID}, UsoLembrar)
			feitos++
		case "igual", "contradiz":
			if normalizar(p.a.Texto) == normalizar(p.b.Texto) || m.cli == nil || modelo == "" {
				if m.substituir(p.a.ID, p.b.ID, "") == nil {
					substituidas[p.a.ID] = true
					feitos++
				}
				continue
			}
			reescrever = append(reescrever, i)
		}
	}
	if len(reescrever) > 0 && m.cli.DentroDoTetoMemoria() {
		var b strings.Builder
		for _, i := range reescrever {
			fmt.Fprintf(&b, "Par %d (%s). A: %s\nB: %s\n\n", i+1, tipo[i], pares[i].a.Texto, pares[i].b.Texto)
		}
		resp, err := m.cli.Chat(ctx, ia.Pedido{Finalidade: "memoria", Modelo: m.cli.ModeloMemoria(ctx), Sistema: sistemaRevisao, Usuario: b.String(), MaxTokens: 600, SemRaciocinio: true})
		if err == nil {
			var out struct {
				Notas []struct {
					Par   int    `json:"par"`
					Texto string `json:"texto"`
				} `json:"notas"`
			}
			i, j := strings.Index(resp.Texto, "{"), strings.LastIndex(resp.Texto, "}")
			if i < 0 || j < i || json.Unmarshal([]byte(resp.Texto[i:j+1]), &out) != nil {
				_, _ = m.db.Exec(`UPDATE chamada_ia SET status = 'json_invalido', erro = 'revisão de lembranças' WHERE id = ?`, resp.ChamadaID)
			} else {
				pedidos := map[int]bool{}
				for _, i := range reescrever {
					pedidos[i+1] = true
				}
				for _, n := range out.Notas {
					if !pedidos[n.Par] {
						continue
					}
					p := pares[n.Par-1]
					if substituidas[p.a.ID] || substituidas[p.b.ID] {
						continue
					}
					if m.substituir(p.a.ID, p.b.ID, n.Texto) == nil {
						substituidas[p.a.ID] = true
						feitos++
					}
				}
			}
		}
	}
	return feitos, nil
}

// substituir marca a antiga como substituída pela nova e, se vier texto,
// reescreve a nova.
func (m *Motor) substituir(antiga, nova int64, texto string) error {
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	agora := dados.Agora()
	if t := limparTexto(texto); t != "" {
		if _, err := tx.Exec(`UPDATE lembranca SET texto = ?, atualizada_em = ? WHERE id = ? AND estado <> 'substituida'`, t, agora, nova); err != nil {
			return err
		}
	}
	r, err := tx.Exec(`UPDATE lembranca SET estado = 'substituida', substituida_por = ?, atualizada_em = ? WHERE id = ? AND estado <> 'substituida'`, nova, agora, antiga)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fmt.Errorf("já substituída")
	}
	if err := registrarMemoria(tx, "memoria_substituida", antiga, "", "substituida", map[string]any{"por": nova, "revisao": true}); err != nil {
		return err
	}
	return tx.Commit()
}

// Metricas da seção 9, num período.
type Metricas struct {
	De                 string  `json:"de"`
	Ate                string  `json:"ate"`
	HabitosAceitos     int     `json:"habitos_aceitos"`
	HabitosDecididos   int     `json:"habitos_decididos"`
	PlanosAprovados    int     `json:"planos_aprovados"`
	PlanosDecididos    int     `json:"planos_decididos"`
	TriagemAcertos     int     `json:"triagem_acertos"`
	Correcoes          int     `json:"correcoes"`
	EscolhasTop6       int     `json:"escolhas_top6"`
	Escolhas           int     `json:"escolhas"`
	TokensMemoriaMedia float64 `json:"tokens_memoria_media"`
	CustoMemoria       float64 `json:"custo_memoria"`
	CustoMemoriaDia    float64 `json:"custo_memoria_dia"`
	Criadas            int     `json:"lembrancas_criadas"`
	Substituidas       int     `json:"lembrancas_substituidas"`
	Arquivadas         int     `json:"lembrancas_arquivadas"`
	Fichas             int     `json:"fichas_novas"`
	HabitosPropostos   int     `json:"habitos_propostos"`
	HabitosPausados    int     `json:"habitos_pausados"`
	// Roteador do assistente (etapa 7): respostas sem o modelo forte e as
	// que o dono refez em até 2 minutos (sinal de que erraram o alvo).
	Diretas         int            `json:"diretas"`
	DiretasRefeitas int            `json:"diretas_refeitas"`
	Limiares        []AjusteLimiar `json:"limiares,omitempty"`
}

func pct(a, b int) int {
	if b == 0 {
		return -1
	}
	return int(math.Round(100 * float64(a) / float64(b)))
}

// Porcentagens para a tela (-1 quando não há dado).
func (x Metricas) AceiteHabitos() int { return pct(x.HabitosAceitos, x.HabitosDecididos) }
func (x Metricas) AceitePlanos() int  { return pct(x.PlanosAprovados, x.PlanosDecididos) }
func (x Metricas) AcertoTriagem() int { return pct(x.TriagemAcertos, x.TriagemAcertos+x.Correcoes) }

// AcertoDiretas é a parte das respostas diretas que o dono não refez.
func (x Metricas) AcertoDiretas() int   { return pct(x.Diretas-x.DiretasRefeitas, x.Diretas) }
func (x Metricas) PrioridadeCerta() int { return pct(x.EscolhasTop6, x.Escolhas) }

// CalcularMetricas soma o período [de, ate).
func CalcularMetricas(db *sql.DB, de, ate time.Time) Metricas {
	d, a := de.UTC().Format(time.RFC3339), ate.UTC().Format(time.RFC3339)
	x := Metricas{De: de.In(dados.Local()).Format("2006-01-02"), Ate: ate.Add(-time.Second).In(dados.Local()).Format("2006-01-02")}
	conta := func(q string, dest *int, args ...any) {
		_ = db.QueryRow(q, append(args, d, a)...).Scan(dest)
	}
	conta(`SELECT COUNT(*) FROM evento WHERE tipo = 'habito_aceito' AND em >= ? AND em < ?`, &x.HabitosAceitos)
	conta(`SELECT COUNT(*) FROM evento WHERE tipo IN ('habito_aceito','habito_recusado') AND em >= ? AND em < ?`, &x.HabitosDecididos)
	conta(`SELECT COUNT(*) FROM plano WHERE estado = 'aplicado' AND criado_em >= ? AND criado_em < ?`, &x.PlanosAprovados)
	conta(`SELECT COUNT(*) FROM plano WHERE estado <> 'pendente' AND criado_em >= ? AND criado_em < ?`, &x.PlanosDecididos)
	conta(`SELECT COUNT(*) FROM caso WHERE sugerido = escolhido AND criado_em >= ? AND criado_em < ?`, &x.TriagemAcertos)
	conta(`SELECT COUNT(*) FROM caso WHERE sugerido <> escolhido AND criado_em >= ? AND criado_em < ?`, &x.Correcoes)
	conta(`SELECT COUNT(*) FROM evento WHERE tipo = 'memoria_criada' AND em >= ? AND em < ?`, &x.Criadas)
	conta(`SELECT COUNT(*) FROM evento WHERE tipo = 'memoria_substituida' AND em >= ? AND em < ?`, &x.Substituidas)
	conta(`SELECT COUNT(*) FROM evento WHERE tipo = 'memoria_arquivada' AND em >= ? AND em < ?`, &x.Arquivadas)
	conta(`SELECT COUNT(*) FROM evento WHERE tipo = 'memoria_ficha' AND em >= ? AND em < ?`, &x.Fichas)
	conta(`SELECT COUNT(*) FROM evento WHERE tipo = 'habito_proposto' AND em >= ? AND em < ?`, &x.HabitosPropostos)
	conta(`SELECT COUNT(*) FROM evento WHERE tipo = 'habito_pausado' AND origem = 'sistema' AND em >= ? AND em < ?`, &x.HabitosPausados)
	_ = db.QueryRow(`SELECT COALESCE(AVG(memoria_tokens),0) FROM chamada_ia WHERE memoria_tokens > 0 AND em >= ? AND em < ?`, d, a).Scan(&x.TokensMemoriaMedia)
	_ = db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia WHERE finalidade = 'memoria' AND em >= ? AND em < ?`, d, a).Scan(&x.CustoMemoria)
	x.TokensMemoriaMedia = math.Round(x.TokensMemoriaMedia)
	x.Diretas, x.DiretasRefeitas = diretas(db, d, a)
	if dias := ate.Sub(de).Hours() / 24; dias > 0 {
		x.CustoMemoriaDia = x.CustoMemoria / dias
	}
	// Prioridade certa: a linha escolhida já estava entre as 6 primeiras
	// (menos de 6 itens com score maior ficaram de fora).
	if rows, err := db.Query(`SELECT dados FROM evento WHERE tipo = 'escolha_feita' AND origem = 'usuario' AND em >= ? AND em < ?`, d, a); err == nil {
		for rows.Next() {
			var dj string
			if rows.Scan(&dj) != nil {
				continue
			}
			var info struct {
				Acima *[]int64 `json:"acima"`
			}
			if json.Unmarshal([]byte(dj), &info) != nil || info.Acima == nil {
				continue
			}
			x.Escolhas++
			if len(*info.Acima) < 6 {
				x.EscolhasTop6++
			}
		}
		rows.Close()
	}
	return x
}

// JanelaRefeita é quanto tempo depois de uma resposta direta uma nova
// mensagem do dono conta como "refez a pergunta".
const JanelaRefeita = 2 * time.Minute

func diretas(db *sql.DB, d, a string) (total, refeitas int) {
	rows, err := db.Query(`SELECT dados FROM evento WHERE tipo = 'assistente_direto' AND em >= ? AND em < ?`, d, a)
	if err != nil {
		return 0, 0
	}
	type ref struct{ conversa, msg int64 }
	var refs []ref
	for rows.Next() {
		var dj string
		var info struct {
			Conversa int64 `json:"conversa"`
			Msg      int64 `json:"msg"`
		}
		if rows.Scan(&dj) == nil && json.Unmarshal([]byte(dj), &info) == nil {
			refs = append(refs, ref{info.Conversa, info.Msg})
		}
	}
	rows.Close()
	for _, r := range refs {
		total++
		var em string
		if db.QueryRow(`SELECT em FROM conversa_msg WHERE id = ?`, r.msg).Scan(&em) != nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, em)
		if err != nil {
			continue
		}
		var n int
		_ = db.QueryRow(`SELECT COUNT(*) FROM conversa_msg WHERE conversa_id = ? AND id > ? AND autor = 'dono' AND em <= ?`,
			r.conversa, r.msg, t.Add(JanelaRefeita).Format(time.RFC3339)).Scan(&n)
		if n > 0 {
			refeitas++
		}
	}
	return total, refeitas
}

// Semana é uma foto do Diário.
type Semana struct {
	Semana   string
	Metricas Metricas
}

// Semanas devolve as fotos guardadas, da mais nova para a mais antiga.
func Semanas(db *sql.DB, n int) []Semana {
	rows, err := db.Query(`SELECT semana, texto_json FROM diario_semana ORDER BY semana DESC LIMIT ?`, n)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Semana
	for rows.Next() {
		var s Semana
		var j string
		if rows.Scan(&s.Semana, &j) == nil && json.Unmarshal([]byte(j), &s.Metricas) == nil {
			out = append(out, s)
		}
	}
	return out
}

// Semanal roda uma vez por semana, depois do ciclo diário: revisão das
// lembranças, limiares do Jev e a foto do Diário.
func (m *Motor) Semanal(ctx context.Context, agora time.Time) bool {
	var ultimo string
	_ = m.db.QueryRow(`SELECT rodou_em FROM memoria_cursor WHERE job = 'semanal'`).Scan(&ultimo)
	if t, err := time.Parse(time.RFC3339, ultimo); err == nil && agora.Sub(t) < DiasSemana*24*time.Hour {
		return false
	}
	if Pausada(m.db) {
		return false
	}
	if _, err := m.Revisar(ctx, agora); err != nil {
		m.log.Warn("revisão semanal", "erro", err)
	}
	ajustes, err := AprenderLimiares(m.db)
	if err != nil {
		m.log.Warn("limiares do Jev", "erro", err)
	}
	x := CalcularMetricas(m.db, agora.AddDate(0, 0, -DiasSemana), agora)
	x.Limiares = ajustes
	b, _ := json.Marshal(x)
	semana := agora.In(dados.Local()).Format("2006-01-02")
	_, _ = m.db.Exec(`INSERT INTO diario_semana(semana, texto_json, criado_em) VALUES (?, ?, ?) ON CONFLICT(semana) DO UPDATE SET texto_json = excluded.texto_json`, semana, string(b), dados.Agora())
	_, _ = m.db.Exec(`INSERT INTO memoria_cursor(job, ultimo_id, rodou_em) VALUES ('semanal', 0, ?) ON CONFLICT(job) DO UPDATE SET rodou_em = excluded.rodou_em`, agora.UTC().Format(time.RFC3339))
	return true
}
