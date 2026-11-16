package memoria

import (
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Ligacao é uma aresta do mapa, vista de um projeto.
type Ligacao struct {
	ProjetoID int64  `json:"projeto_id"`
	Nome      string `json:"nome"`
	Peso      int    `json:"peso"`
	Motivo    string `json:"motivo"`
	// Concluido: o outro lado é um projeto concluído (arquivado). Ele entra
	// nas ligações, mas não tem cartão próprio no mapa.
	Concluido bool `json:"concluido,omitempty"`
}

// NoMapa é um projeto no mapa: a primeira frase da ficha e as 3 ligações mais fortes.
type NoMapa struct {
	ProjetoID int64     `json:"projeto_id"`
	Nome      string    `json:"nome"`
	Cor       string    `json:"-"`
	Estado    string    `json:"estado"`
	Frase     string    `json:"ficha,omitempty"`
	Ligacoes  []Ligacao `json:"ligacoes"`
}

type aresta struct {
	peso    int
	motivos []string
}

var reSigla = regexp.MustCompile(`^[A-Z0-9]{2,8}$`)

// Mapa calcula o grafo dos projetos a partir do banco (sem IA). Os cartões
// são dos projetos abertos; os concluídos entram só como ligação, marcados.
func Mapa(db *sql.DB) ([]NoMapa, error) {
	rows, err := db.Query(`SELECT id, nome, cor, estado FROM projeto ORDER BY estado = 'ativo' DESC, estado = 'concluido', nome`)
	if err != nil {
		return nil, err
	}
	var nos []NoMapa
	idx := map[int64]int{}
	for rows.Next() {
		var n NoMapa
		if rows.Scan(&n.ProjetoID, &n.Nome, &n.Cor, &n.Estado) == nil {
			idx[n.ProjetoID] = len(nos)
			nos = append(nos, n)
		}
	}
	rows.Close()
	if len(nos) == 0 {
		return nil, nil
	}
	arestas := map[[2]int64]*aresta{}
	somar := func(a, b int64, peso int, motivo string) {
		if a == b || peso <= 0 {
			return
		}
		if a > b {
			a, b = b, a
		}
		k := [2]int64{a, b}
		if arestas[k] == nil {
			arestas[k] = &aresta{}
		}
		arestas[k].peso += peso
		arestas[k].motivos = append(arestas[k].motivos, motivo)
	}

	// Pessoas: solicitante, quem está com o item e remetente dos e-mails.
	pessoas := map[int64]map[string]int{}
	nomeDe := map[string]string{}
	contar := func(p int64, quem string) {
		k := strings.ToLower(strings.TrimSpace(quem))
		if k == "" || len(k) < 3 {
			return
		}
		if pessoas[p] == nil {
			pessoas[p] = map[string]int{}
		}
		pessoas[p][k]++
		if _, ok := nomeDe[k]; !ok {
			nomeDe[k] = strings.TrimSpace(quem)
		}
	}
	if r, err := db.Query(`SELECT projeto_id, solicitante, aguardando_quem FROM item WHERE projeto_id IS NOT NULL`); err == nil {
		for r.Next() {
			var p int64
			var s, a string
			if r.Scan(&p, &s, &a) == nil {
				contar(p, s)
				contar(p, a)
			}
		}
		r.Close()
	}
	if r, err := db.Query(`SELECT i.projeto_id, e.de FROM item i JOIN item_email ie ON ie.item_id = i.id JOIN email e ON e.id = ie.email_id WHERE i.projeto_id IS NOT NULL`); err == nil {
		for r.Next() {
			var p int64
			var de string
			if r.Scan(&p, &de) == nil {
				contar(p, Endereco(de))
			}
		}
		r.Close()
	}
	// Tags dos documentos de cada projeto.
	tags := map[int64]map[string]bool{}
	if r, err := db.Query(`SELECT DISTINCT d.projeto_id, t.nome FROM documento d JOIN documento_tag dt ON dt.documento_id = d.id JOIN tag t ON t.id = dt.tag_id WHERE d.projeto_id IS NOT NULL`); err == nil {
		for r.Next() {
			var p int64
			var t string
			if r.Scan(&p, &t) == nil {
				if tags[p] == nil {
					tags[p] = map[string]bool{}
				}
				tags[p][t] = true
			}
		}
		r.Close()
	}
	// Títulos dos itens de cada projeto, para achar citações.
	titulos := map[int64][]string{}
	if r, err := db.Query(`SELECT projeto_id, titulo FROM item WHERE projeto_id IS NOT NULL ORDER BY id DESC`); err == nil {
		for r.Next() {
			var p int64
			var t string
			if r.Scan(&p, &t) == nil && len(titulos[p]) < 500 {
				titulos[p] = append(titulos[p], " "+strings.ToLower(t)+" ")
			}
		}
		r.Close()
	}
	// Quem aparece em mais da metade dos projetos (o próprio dono, uma caixa
	// de equipe) não diz nada sobre a ligação entre dois deles.
	emQuantos := map[string]int{}
	for _, ps := range pessoas {
		for k := range ps {
			emQuantos[k]++
		}
	}
	comum := func(k string) bool { return len(nos) >= 4 && emQuantos[k]*2 > len(nos) }
	termos := map[int64][]string{}
	for i := range nos {
		if f := FichaAtual(db, nos[i].ProjetoID); f != nil {
			nos[i].Frase = f.Ficha.PrimeiraFrase()
		}
		termos[nos[i].ProjetoID] = termosDe(db, nos[i])
	}

	for i := range nos {
		for j := i + 1; j < len(nos); j++ {
			a, b := nos[i].ProjetoID, nos[j].ProjetoID
			// pessoas em comum
			var comuns []string
			peso := 0
			for k, ca := range pessoas[a] {
				if cb, ok := pessoas[b][k]; ok && !comum(k) {
					peso += min(ca, cb)
					comuns = append(comuns, k)
				}
			}
			if peso > 0 {
				sort.Slice(comuns, func(x, y int) bool {
					return pessoas[a][comuns[x]]+pessoas[b][comuns[x]] > pessoas[a][comuns[y]]+pessoas[b][comuns[y]]
				})
				top := comuns[0]
				m := fmt.Sprintf("%d itens de %s nos dois", pessoas[a][top]+pessoas[b][top], nomeDe[top])
				if len(comuns) > 1 {
					m += fmt.Sprintf(" e mais %d em comum", len(comuns)-1)
				}
				somar(a, b, peso, m)
			}
			// tags em comum
			var tg []string
			for t := range tags[a] {
				if tags[b][t] {
					tg = append(tg, t)
				}
			}
			if len(tg) > 0 {
				sort.Strings(tg)
				somar(a, b, len(tg), "documentos com a tag "+strings.Join(tg, ", "))
			}
			// um cita o outro
			for _, par := range [][2]int{{i, j}, {j, i}} {
				citado, citante := nos[par[0]], nos[par[1]]
				n := 0
				for _, t := range titulos[citante.ProjetoID] {
					for _, termo := range termos[citado.ProjetoID] {
						if strings.Contains(t, termo) {
							n++
							break
						}
					}
				}
				if n > 0 {
					somar(a, b, n, fmt.Sprintf("%s em %d %s de %s", aspas(citado.Nome), n, plural(n, "item", "itens"), citante.Nome))
				}
			}
		}
	}
	for k, ar := range arestas {
		for _, lado := range [][2]int64{{k[0], k[1]}, {k[1], k[0]}} {
			de, para := idx[lado[0]], idx[lado[1]]
			nos[de].Ligacoes = append(nos[de].Ligacoes, Ligacao{ProjetoID: lado[1], Nome: nos[para].Nome, Peso: ar.peso, Motivo: strings.Join(ar.motivos, "; "), Concluido: nos[para].Estado == "concluido"})
		}
	}
	for i := range nos {
		l := nos[i].Ligacoes
		sort.Slice(l, func(x, y int) bool {
			if l[x].Peso != l[y].Peso {
				return l[x].Peso > l[y].Peso
			}
			return l[x].Nome < l[y].Nome
		})
		if len(l) > 3 {
			l = l[:3]
		}
		nos[i].Ligacoes = l
	}
	abertos := nos[:0]
	for _, n := range nos {
		if n.Estado != "concluido" {
			abertos = append(abertos, n)
		}
	}
	if len(abertos) == 0 {
		return nil, nil
	}
	return abertos, nil
}

// termosDe são o nome do projeto e as siglas da ficha, em minúsculas e com
// espaço em volta, para casar palavra inteira nos títulos.
func termosDe(db *sql.DB, n NoMapa) []string {
	var out []string
	if nome := strings.ToLower(strings.TrimSpace(n.Nome)); len([]rune(nome)) >= 4 {
		out = append(out, nome)
	}
	if f := FichaAtual(db, n.ProjetoID); f != nil {
		for _, v := range f.Ficha.Vocabulario {
			if reSigla.MatchString(strings.TrimSpace(v)) {
				out = append(out, " "+strings.ToLower(strings.TrimSpace(v))+" ")
			}
		}
	}
	return out
}

func aspas(s string) string { return "“" + s + "”" }

func plural(n int, um, varios string) string {
	if n == 1 {
		return um
	}
	return varios
}

// MapaJSON é a ferramenta mapa_projetos do agente.
func (m *Motor) Mapa() string {
	nos, err := Mapa(m.db)
	if err != nil {
		return `{"erro":"mapa falhou"}`
	}
	return jsonTxt(map[string]any{"projetos": nos})
}
