package memoria

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/mail"
	"sort"
	"strings"
	"time"
	"unicode"
)

// MinAparicoes: só vira ficha quem aparece pelo menos isto (spec 3.3: "com frequência").
const MinAparicoes = 3

// FichaPessoa é calculada do banco, sem IA (spec 3.3).
type FichaPessoa struct {
	Nome          string   `json:"nome"`
	Pedidos       int      `json:"pedidos"`
	Tipos         []string `json:"tipos,omitempty"`
	DiasResposta  float64  `json:"dias_ate_concluir,omitempty"`
	Delegados     int      `json:"delegados_a_ela"`
	DiasRetorno   float64  `json:"dias_ate_voltar,omitempty"`
	EmAberto      int      `json:"delegados_em_aberto"`
	Projetos      []string `json:"projetos,omitempty"`
	Anotacao      string   `json:"anotacao,omitempty"`
	ultimaVez     string
	tiposContagem map[string]int
}

// chavePessoa normaliza o nome para juntar "Ana Lima" e "ana lima".
func chavePessoa(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// nomeDoRemetente tira o nome de "Nome <a@b>"; sem nome, o endereço.
func nomeDoRemetente(de string) string {
	if a, err := mail.ParseAddress(strings.TrimSpace(de)); err == nil {
		if strings.TrimSpace(a.Name) != "" {
			return strings.TrimSpace(a.Name)
		}
		return strings.ToLower(a.Address)
	}
	return strings.TrimSpace(de)
}

func diasEntre(a, b string) (float64, bool) {
	ta, e1 := time.Parse(time.RFC3339, a)
	tb, e2 := time.Parse(time.RFC3339, b)
	if e1 != nil || e2 != nil || tb.Before(ta) {
		return 0, false
	}
	return tb.Sub(ta).Hours() / 24, true
}

// Pessoas calcula as fichas de quem aparece com frequência, das mais
// presentes para as menos.
func Pessoas(db *sql.DB) ([]FichaPessoa, error) {
	fs := map[string]*FichaPessoa{}
	pegar := func(nome string) *FichaPessoa {
		k := chavePessoa(nome)
		if len([]rune(k)) < 3 {
			return nil
		}
		f := fs[k]
		if f == nil {
			f = &FichaPessoa{Nome: strings.TrimSpace(nome), tiposContagem: map[string]int{}}
			fs[k] = f
		}
		return f
	}
	projetos := map[string]map[string]int{}
	somaResp := map[string][2]float64{}
	// Pedidos: o solicitante do item, ou o remetente do primeiro e-mail.
	rows, err := db.Query(`SELECT i.id, i.tipo, i.solicitante, i.estado, i.entrou_em, COALESCE(p.nome,''),
			COALESCE((SELECT e.de FROM email e JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = i.id ORDER BY e.data LIMIT 1),''),
			COALESCE((SELECT em FROM evento ev WHERE ev.item_id = i.id AND ev.tipo = 'estado' AND ev.para = 'concluido' ORDER BY ev.id LIMIT 1),'')
		FROM item i LEFT JOIN projeto p ON p.id = i.projeto_id`)
	if err != nil {
		return nil, err
	}
	type pedido struct {
		tipo, sol, estado, entrou, projeto, de, concluiu string
	}
	var ps []pedido
	for rows.Next() {
		var id int64
		var p pedido
		if rows.Scan(&id, &p.tipo, &p.sol, &p.estado, &p.entrou, &p.projeto, &p.de, &p.concluiu) == nil {
			ps = append(ps, p)
		}
	}
	rows.Close()
	for _, p := range ps {
		quem := p.sol
		if strings.TrimSpace(quem) == "" && p.de != "" {
			quem = nomeDoRemetente(p.de)
		}
		f := pegar(quem)
		if f == nil {
			continue
		}
		f.Pedidos++
		f.tiposContagem[p.tipo]++
		k := chavePessoa(quem)
		if p.projeto != "" {
			if projetos[k] == nil {
				projetos[k] = map[string]int{}
			}
			projetos[k][p.projeto]++
		}
		if d, ok := diasEntre(p.entrou, p.concluiu); ok {
			s := somaResp[k]
			somaResp[k] = [2]float64{s[0] + d, s[1] + 1}
		}
		if p.entrou > f.ultimaVez {
			f.ultimaVez = p.entrou
		}
	}
	// Delegações: o evento de delegar e quando o item saiu de "aguardando".
	drows, err := db.Query(`SELECT e.id, e.item_id, e.em, e.dados, COALESCE(p.nome,''), i.estado, COALESCE(i.aguardando_quem,'') FROM evento e
		JOIN item i ON i.id = e.item_id LEFT JOIN projeto p ON p.id = i.projeto_id
		WHERE e.tipo = 'estado' AND json_extract(e.dados, '$.delegado') = 1`)
	if err != nil {
		return nil, err
	}
	type deleg struct {
		id, item               int64
		em, dadosJSON, projeto string
		estado, comQuem        string
	}
	var ds []deleg
	for drows.Next() {
		var d deleg
		if drows.Scan(&d.id, &d.item, &d.em, &d.dadosJSON, &d.projeto, &d.estado, &d.comQuem) == nil {
			ds = append(ds, d)
		}
	}
	drows.Close()
	somaRet := map[string][2]float64{}
	for _, d := range ds {
		var info map[string]any
		_ = json.Unmarshal([]byte(d.dadosJSON), &info)
		quem, _ := info["quem"].(string)
		if antes, _ := info["quem_antes"].(string); strings.EqualFold(antes, quem) {
			continue // só mudou a data de cobrar
		}
		f := pegar(quem)
		if f == nil {
			continue
		}
		f.Delegados++
		k := chavePessoa(quem)
		if d.projeto != "" {
			if projetos[k] == nil {
				projetos[k] = map[string]int{}
			}
			projetos[k][d.projeto]++
		}
		if d.estado == "aguardando" && chavePessoa(d.comQuem) == k {
			f.EmAberto++
		}
		var volta string
		_ = db.QueryRow(`SELECT em FROM evento WHERE item_id = ? AND tipo = 'estado' AND id > ? AND de = 'aguardando' ORDER BY id LIMIT 1`, d.item, d.id).Scan(&volta)
		if dias, ok := diasEntre(d.em, volta); ok {
			s := somaRet[k]
			somaRet[k] = [2]float64{s[0] + dias, s[1] + 1}
		}
		if d.em > f.ultimaVez {
			f.ultimaVez = d.em
		}
	}
	var out []FichaPessoa
	for k, f := range fs {
		if f.Pedidos+f.Delegados < MinAparicoes {
			continue
		}
		if s := somaResp[k]; s[1] > 0 {
			f.DiasResposta = arredonda(s[0] / s[1])
		}
		if s := somaRet[k]; s[1] > 0 {
			f.DiasRetorno = arredonda(s[0] / s[1])
		}
		f.Tipos = topo(f.tiposContagem, 3, func(t string, n int) string { return fmt.Sprintf("%s (%d)", nomeTipo(t), n) })
		f.Projetos = topo(projetos[k], 3, func(p string, n int) string { return p })
		_ = db.QueryRow(`SELECT texto FROM lembranca WHERE lower(escopo) = ? AND estado IN ('quente','morna') ORDER BY calor DESC, id DESC LIMIT 1`, "pessoa:"+k).Scan(&f.Anotacao)
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Pedidos+out[i].Delegados, out[j].Pedidos+out[j].Delegados
		if a != b {
			return a > b
		}
		return out[i].Nome < out[j].Nome
	})
	return out, nil
}

func arredonda(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

func topo(m map[string]int, n int, fmtr func(string, int) string) []string {
	type kv struct {
		k string
		v int
	}
	var l []kv
	for k, v := range m {
		l = append(l, kv{k, v})
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].v != l[j].v {
			return l[i].v > l[j].v
		}
		return l[i].k < l[j].k
	})
	var out []string
	for i, x := range l {
		if i == n {
			break
		}
		out = append(out, fmtr(x.k, x.v))
	}
	return out
}

// FichaPessoaJSON é a ferramenta ficha_pessoa do agente.
func (m *Motor) FichaPessoa(nome string) string {
	fs, err := Pessoas(m.db)
	if err != nil {
		return `{"erro":"falhou"}`
	}
	k := chavePessoa(nome)
	for _, f := range fs {
		if chavePessoa(f.Nome) == k {
			return jsonTxt(f)
		}
	}
	for _, f := range fs {
		if k != "" && strings.Contains(chavePessoa(f.Nome), k) {
			return jsonTxt(f)
		}
	}
	return jsonTxt(map[string]string{"nada": "o TARS não conhece essa pessoa (aparece menos de 3 vezes)"})
}

// Sugestao é uma pessoa provável para receber um item delegado.
type Sugestao struct {
	Nome, Motivo string
	pontos       int
}

func palavrasTitulo(t string) map[string]bool {
	out := map[string]bool{}
	for _, p := range strings.FieldsFunc(strings.ToLower(t), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(p)) >= 4 && !stop[p] {
			out[p] = true
		}
	}
	return out
}

// SugerirDelegacao ordena quem já recebeu itens parecidos: mesmo tipo, mesmo
// projeto, palavras do título em comum. Só muda a ordem das sugestões (spec
// 4.2: interno e de baixo impacto, sem aprovação). No máximo 3.
func SugerirDelegacao(db *sql.DB, itemID int64) []Sugestao {
	if Pausada(db) {
		return nil
	}
	var tipo, titulo string
	var projeto sql.NullInt64
	if db.QueryRow(`SELECT tipo, titulo, projeto_id FROM item WHERE id = ?`, itemID).Scan(&tipo, &titulo, &projeto) != nil {
		return nil
	}
	alvo := palavrasTitulo(titulo)
	rows, err := db.Query(`SELECT e.dados, i.tipo, i.titulo, COALESCE(i.projeto_id,0) FROM evento e JOIN item i ON i.id = e.item_id
		WHERE e.tipo = 'estado' AND json_extract(e.dados, '$.delegado') = 1 AND e.item_id <> ? ORDER BY e.id DESC LIMIT 500`, itemID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	type acum struct {
		nome                 string
		tipo, proj, palavras int
	}
	por := map[string]*acum{}
	for rows.Next() {
		var dj, t, tit string
		var p int64
		if rows.Scan(&dj, &t, &tit, &p) != nil {
			continue
		}
		var info map[string]any
		_ = json.Unmarshal([]byte(dj), &info)
		quem, _ := info["quem"].(string)
		k := chavePessoa(quem)
		if k == "" {
			continue
		}
		a := por[k]
		if a == nil {
			a = &acum{nome: strings.TrimSpace(quem)}
			por[k] = a
		}
		if t == tipo {
			a.tipo++
		}
		if projeto.Valid && p == projeto.Int64 {
			a.proj++
		}
		for w := range palavrasTitulo(tit) {
			if alvo[w] {
				a.palavras++
				break
			}
		}
	}
	var nomeProj string
	if projeto.Valid {
		_ = db.QueryRow(`SELECT nome FROM projeto WHERE id = ?`, projeto.Int64).Scan(&nomeProj)
	}
	var out []Sugestao
	for _, a := range por {
		pts := 3*a.palavras + 2*a.proj + a.tipo
		if pts == 0 {
			continue
		}
		var motivos []string
		if a.palavras > 0 {
			motivos = append(motivos, fmt.Sprintf("%d %s", a.palavras, plural(a.palavras, "item parecido", "itens parecidos")))
		}
		if a.proj > 0 {
			motivos = append(motivos, fmt.Sprintf("%d em %s", a.proj, nomeProj))
		}
		if a.tipo > 0 && len(motivos) == 0 {
			motivos = append(motivos, fmt.Sprintf("%d %s", a.tipo, plural(a.tipo, nomeTipo(tipo), nomeTipoPlural(tipo))))
		}
		out = append(out, Sugestao{Nome: a.nome, Motivo: "já recebeu " + strings.Join(motivos, ", "), pontos: pts})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].pontos != out[j].pontos {
			return out[i].pontos > out[j].pontos
		}
		return out[i].Nome < out[j].Nome
	})
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

func nomeTipoPlural(t string) string {
	m := map[string]string{"email": "e-mails", "reuniao": "reuniões", "protocolo": "protocolos", "chamado": "chamados", "tarefa": "tarefas", "nota": "notas", "assinatura": "assinaturas"}
	if v, ok := m[t]; ok {
		return v
	}
	return t
}
