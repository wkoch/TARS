package painel

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// O fuso do painel é o de São Paulo, sem horário de verão (igual ao resto do TARS).
var fuso = func() *time.Location {
	if l, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return l
	}
	return time.FixedZone("BRT", -3*3600)
}()

var nomesTipo = map[string]string{
	"email": "E-mails", "chamado": "Chamados", "protocolo": "Protocolos",
	"assinatura": "Assinaturas", "reuniao": "Reuniões", "tarefa": "Tarefas", "nota": "Notas",
}

var ordemTipos = []string{"protocolo", "chamado", "assinatura", "tarefa", "reuniao", "email", "nota"}

const abertos = `('novo','triado','no_foco','aguardando')`

func (p *Painel) hoje() time.Time {
	n := p.agora().In(fuso)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, fuso)
}

func data(t time.Time) string { return t.Format("2006-01-02") }

func inicioSemana(t time.Time) time.Time {
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
}

// base monta o que toda página do painel usa: nome, hora e frescor das fontes.
func (p *Painel) base(titulo string) map[string]any {
	cfg := p.config()
	return map[string]any{
		"Titulo":       titulo,
		"Nome":         strings.TrimSpace(cfg["usuario.nome"]),
		"MostraTitulo": cfg["painel.mostrar_titulos"] == "true",
		"Agora":        p.agora().In(fuso).Format("02/01 15:04"),
		"Frescor":      p.frescor(),
	}
}

type FonteFrescor struct{ Rotulo, Quando string }

// frescor diz de quando são os dados de cada fonte, para a chefe saber o quanto confiar.
func (p *Painel) frescor() []FonteFrescor {
	var out []FonteFrescor
	for _, f := range [][2]string{{"imap", "e-mail"}, {"eprotocolo", "eProtocolo"}, {"workflow", "Workflow"}} {
		var recebida, sync string
		_ = p.db.QueryRow(`SELECT COALESCE(MAX(recebida_em),'') FROM captura WHERE fonte = ?`, f[0]).Scan(&recebida)
		_ = p.db.QueryRow(`SELECT COALESCE(ultima_sync,'') FROM fonte WHERE id = ?`, f[0]).Scan(&sync)
		quando := recebida
		if sync > quando {
			quando = sync
		}
		texto := "sem dados"
		if t, err := time.Parse(time.RFC3339, quando); err == nil {
			texto = t.In(fuso).Format("02/01 15:04")
		}
		out = append(out, FonteFrescor{Rotulo: f[1], Quando: texto})
	}
	return out
}

// LinhaTipo é uma linha da tabela por tipo (só números).
type LinhaTipo struct {
	Tipo, Nome                                 string
	Abertos, Atrasados, Encalhados, Concluidos int
}

func (p *Painel) porTipo(hoje, semanaUTC string) ([]LinhaTipo, LinhaTipo) {
	m := map[string]*LinhaTipo{}
	for _, t := range ordemTipos {
		m[t] = &LinhaTipo{Tipo: t, Nome: nomesTipo[t]}
	}
	rows, err := p.db.Query(`SELECT tipo, COUNT(*),
			SUM(CASE WHEN prazo IS NOT NULL AND prazo <> '' AND prazo < ? THEN 1 ELSE 0 END),
			SUM(CASE WHEN encalhado = 1 THEN 1 ELSE 0 END)
		FROM item WHERE estado IN `+abertos+` GROUP BY tipo`, hoje)
	if err == nil {
		for rows.Next() {
			var t string
			var a, at, en int
			if rows.Scan(&t, &a, &at, &en) == nil && m[t] != nil {
				m[t].Abertos, m[t].Atrasados, m[t].Encalhados = a, at, en
			}
		}
		rows.Close()
	}
	rows, err = p.db.Query(`SELECT i.tipo, COUNT(DISTINCT e.item_id) FROM evento e JOIN item i ON i.id = e.item_id
		WHERE e.tipo = 'estado' AND e.para = 'concluido' AND e.em >= ? GROUP BY i.tipo`, semanaUTC)
	if err == nil {
		for rows.Next() {
			var t string
			var n int
			if rows.Scan(&t, &n) == nil && m[t] != nil {
				m[t].Concluidos = n
			}
		}
		rows.Close()
	}
	var linhas []LinhaTipo
	var total LinhaTipo
	for _, t := range ordemTipos {
		l := *m[t]
		total.Abertos += l.Abertos
		total.Atrasados += l.Atrasados
		total.Encalhados += l.Encalhados
		total.Concluidos += l.Concluidos
		if l.Abertos+l.Concluidos > 0 {
			linhas = append(linhas, l)
		}
	}
	return linhas, total
}

// DiaFoco resume um dia da folha: só contagens.
type DiaFoco struct {
	Data                                    string
	Rotulo                                  string // "seg 10"
	Escolhidos, Feitos, NaoFeitos, Trocados int
	Delegados                               int
	Fechado                                 bool
	// Para o gráfico em SVG.
	X, YTotal, HTotal, YFeitos, HFeitos int
	// Para o gráfico: centro do rótulo, texto curto e se o dia ainda não chegou.
	XRotulo int
	Curto   string
	Futuro  bool
}

type ResumoFoco struct {
	Dias         []DiaFoco
	Escolhidos   int
	Feitos       int
	NaoFeitos    int
	Trocados     int
	Delegados    int
	TaxaTexto    string
	TemDados     bool
	Justificadas []Categoria
	// Geometria do gráfico em pixels de verdade (o SVG não estica).
	Passo, Larg int
}

type Categoria struct {
	Nome string
	N    int
}

// O gráfico do Foco é desenhado no tamanho real (sem esticar o viewBox), para o texto
// ficar em 12px. Na semana, as colunas mostram o dia da semana. No mês,
// mostram só o número. margemGrafico deixa os rótulos das pontas inteiros.
const (
	alturaBarra   = 96
	margemGrafico = 8
)

func geometriaFoco(dias int) (passo, larg int) {
	if dias <= 7 {
		return 45, 30
	}
	return 24, 16
}

func (p *Painel) resumoFoco(de, ate time.Time) ResumoFoco {
	var r ResumoFoco
	por := map[string]*DiaFoco{}
	rows, err := p.db.Query(`SELECT e.data,
			SUM(CASE WHEN COALESCE(e.resultado,'') NOT IN ('trocado','delegado') THEN 1 ELSE 0 END),
			SUM(CASE WHEN e.resultado = 'feito' THEN 1 ELSE 0 END),
			SUM(CASE WHEN e.resultado = 'nao_feito' THEN 1 ELSE 0 END),
			SUM(CASE WHEN e.resultado = 'trocado' THEN 1 ELSE 0 END),
			SUM(CASE WHEN e.resultado = 'delegado' THEN 1 ELSE 0 END),
			COALESCE(d.fechado_em,'') <> ''
		FROM escolha e LEFT JOIN dia d ON d.data = e.data
		WHERE e.data BETWEEN ? AND ? GROUP BY e.data`, data(de), data(ate))
	if err == nil {
		for rows.Next() {
			var d DiaFoco
			if rows.Scan(&d.Data, &d.Escolhidos, &d.Feitos, &d.NaoFeitos, &d.Trocados, &d.Delegados, &d.Fechado) == nil {
				x := d
				por[d.Data] = &x
			}
		}
		rows.Close()
	}
	dias := []string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}
	// A folha é rolante (até 6 abertas por vez), então um dia pode passar de 6 linhas.
	escala := 6
	for _, x := range por {
		if x.Escolhidos > escala {
			escala = x.Escolhidos
		}
	}
	r.Passo, r.Larg = geometriaFoco(int(ate.Sub(de).Hours()/24) + 1)
	hoje := p.hoje()
	i := 0
	for d := de; !d.After(ate); d = d.AddDate(0, 0, 1) {
		dia := DiaFoco{Data: data(d)}
		if x := por[dia.Data]; x != nil {
			dia = *x
		}
		dia.Rotulo = dias[d.Weekday()] + " " + strconv.Itoa(d.Day())
		dia.X = margemGrafico + i*r.Passo
		dia.XRotulo = dia.X + r.Larg/2
		dia.Curto = strconv.Itoa(d.Day())
		if dias := int(ate.Sub(de).Hours()/24) + 1; dias <= 7 {
			dia.Curto = dia.Rotulo
		}
		dia.Futuro = d.After(hoje)
		dia.HTotal = dia.Escolhidos * alturaBarra / escala
		dia.YTotal = alturaBarra - dia.HTotal
		dia.HFeitos = dia.Feitos * alturaBarra / escala
		dia.YFeitos = alturaBarra - dia.HFeitos
		r.Escolhidos += dia.Escolhidos
		r.Feitos += dia.Feitos
		r.NaoFeitos += dia.NaoFeitos
		r.Trocados += dia.Trocados
		r.Delegados += dia.Delegados
		r.Dias = append(r.Dias, dia)
		i++
	}
	r.TemDados = r.Escolhidos > 0
	if r.TemDados {
		r.TaxaTexto = strconv.Itoa(r.Feitos*100/r.Escolhidos) + "%"
	} else {
		r.TaxaTexto = "—"
	}
	// Só o nome da categoria e a contagem: o texto da justificativa nunca é lido.
	rows, err = p.db.Query(`SELECT c.nome, COUNT(*) FROM escolha e JOIN categoria_justificativa c ON c.id = e.categoria_id
		WHERE e.data BETWEEN ? AND ? AND e.resultado = 'nao_feito' GROUP BY c.nome ORDER BY 2 DESC, 1`, data(de), data(ate))
	if err == nil {
		for rows.Next() {
			var c Categoria
			if rows.Scan(&c.Nome, &c.N) == nil {
				r.Justificadas = append(r.Justificadas, c)
			}
		}
		rows.Close()
	}
	return r
}

// ProjetoResumo é a visão de um projeto para a chefe.
type ProjetoResumo struct {
	ID                                     int64
	Nome, Cor, Estado, Prazo               string
	Total, Concluidas, Atrasadas, NaSemana int
	Pct                                    int
	Proximas                               []TarefaResumo
}

func (p *Painel) projetosResumo(hoje time.Time, soAtivos bool) ([]ProjetoResumo, error) {
	q := `SELECT p.id, p.nome, p.cor, p.estado, COALESCE(p.prazo,''),
		(SELECT COUNT(*) FROM item i WHERE i.projeto_id = p.id AND i.tipo = 'tarefa' AND i.estado <> 'descartado'),
		(SELECT COUNT(*) FROM item i WHERE i.projeto_id = p.id AND i.tipo = 'tarefa' AND i.estado = 'concluido'),
		(SELECT COUNT(*) FROM item i WHERE i.projeto_id = p.id AND i.tipo = 'tarefa' AND i.estado IN ` + abertos + ` AND COALESCE(i.prazo,'') <> '' AND i.prazo < ?),
		(SELECT COUNT(*) FROM item i WHERE i.projeto_id = p.id AND i.tipo = 'tarefa' AND i.estado = 'concluido'
			AND EXISTS (SELECT 1 FROM evento e WHERE e.item_id = i.id AND e.tipo = 'estado' AND e.para = 'concluido'
				AND e.em >= ? AND e.em < ?))
		FROM projeto p`
	if soAtivos {
		q += ` WHERE p.estado = 'ativo'`
	}
	q += ` ORDER BY CASE p.estado WHEN 'ativo' THEN 0 WHEN 'pausado' THEN 1 ELSE 2 END, p.nome, p.id`
	rows, err := p.db.Query(q, data(hoje), inicioSemana(hoje).UTC().Format(time.RFC3339), hoje.AddDate(0, 0, 1).UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjetoResumo
	ativos := make(map[int64]int)
	for rows.Next() {
		var r ProjetoResumo
		if err := rows.Scan(&r.ID, &r.Nome, &r.Cor, &r.Estado, &r.Prazo, &r.Total, &r.Concluidas, &r.Atrasadas, &r.NaSemana); err != nil {
			return nil, err
		}
		if r.Estado == "ativo" {
			ativos[r.ID] = len(out)
		}
		if r.Total > 0 {
			r.Pct = r.Concluidas * 100 / r.Total
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ativos) == 0 {
		return out, nil
	}

	tarefas, err := p.db.Query(`WITH por_projeto AS (
		SELECT i.projeto_id, i.titulo, i.estado, COALESCE(i.prazo,'') AS prazo,
			ROW_NUMBER() OVER (PARTITION BY i.projeto_id ORDER BY i.score DESC, i.ordem, i.id) AS prioridade
		FROM item i JOIN projeto p ON p.id = i.projeto_id
		WHERE p.estado = 'ativo' AND i.tipo = 'tarefa' AND i.estado IN ` + abertos + `
	)
	SELECT projeto_id, titulo, estado, prazo FROM por_projeto WHERE prioridade <= 3 ORDER BY projeto_id, prioridade`)
	if err != nil {
		return nil, err
	}
	defer tarefas.Close()
	for tarefas.Next() {
		var id int64
		var t TarefaResumo
		if err := tarefas.Scan(&id, &t.Titulo, &t.Estado, &t.Prazo); err != nil {
			return nil, err
		}
		if pos, ok := ativos[id]; ok {
			t.Atrasada = t.Prazo != "" && t.Prazo < data(hoje)
			out[pos].Proximas = append(out[pos].Proximas, t)
		}
	}
	return out, tarefas.Err()
}

type PrazoProjeto struct {
	ProjetoID              int64
	Projeto, Tarefa, Prazo string
}

func (p *Painel) prazosProximos(de, ate time.Time) ([]PrazoProjeto, error) {
	rows, err := p.db.Query(`SELECT id AS projeto_id, nome AS projeto, '' AS tarefa, prazo FROM projeto
		WHERE estado = 'ativo' AND prazo BETWEEN ?1 AND ?2
		UNION ALL
		SELECT p.id, p.nome, i.titulo, i.prazo FROM item i JOIN projeto p ON p.id = i.projeto_id
		WHERE p.estado = 'ativo' AND i.tipo = 'tarefa' AND i.estado IN `+abertos+` AND i.prazo BETWEEN ?1 AND ?2
		ORDER BY prazo, projeto, tarefa, projeto_id`, data(de), data(ate))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var prazos []PrazoProjeto
	for rows.Next() {
		var prazo PrazoProjeto
		if err := rows.Scan(&prazo.ProjetoID, &prazo.Projeto, &prazo.Tarefa, &prazo.Prazo); err != nil {
			return nil, err
		}
		prazos = append(prazos, prazo)
	}
	return prazos, rows.Err()
}

func (p *Painel) visaoGeral(w http.ResponseWriter, r *http.Request) {
	hoje := p.hoje()
	ini := inicioSemana(hoje)
	tipos, total := p.porTipo(data(hoje), ini.UTC().Format(time.RFC3339))
	d := p.base("Visão geral")
	d["Nav"] = "geral"
	d["Tipos"] = tipos
	d["Total"] = total
	d["Foco"] = p.resumoFoco(ini, ini.AddDate(0, 0, 6))
	projetos, errProjetos := p.projetosResumo(hoje, true)
	ate := hoje.AddDate(0, 0, 6)
	prazos, errPrazos := p.prazosProximos(hoje, ate)
	d["Projetos"] = projetos
	d["ErroProjetos"] = errProjetos != nil
	d["Prazos"] = prazos
	d["ErroPrazos"] = errPrazos != nil
	d["PeriodoPrazos"] = hoje.Format("02/01") + " a " + ate.Format("02/01")
	d["SemanaRotulo"] = ini.Format("02/01") + " a " + ini.AddDate(0, 0, 6).Format("02/01")
	p.render(w, http.StatusOK, "painel-geral.html", d)
}

func (p *Painel) projetos(w http.ResponseWriter, r *http.Request) {
	d := p.base("Projetos")
	d["Nav"] = "projetos"
	projetos, err := p.projetosResumo(p.hoje(), false)
	d["Projetos"] = projetos
	d["ErroProjetos"] = err != nil
	p.render(w, http.StatusOK, "painel-projetos.html", d)
}

// TarefaResumo é uma tarefa de projeto na visão da chefe.
type TarefaResumo struct {
	Titulo, Estado, Prazo, ProntoQuando, ConcluidaEm string
	Atrasada, Concluida                              bool
}

func (p *Painel) projeto(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		p.naoEncontrado(w)
		return
	}
	hoje := data(p.hoje())
	var pr ProjetoResumo
	var desc string
	err = p.db.QueryRow(`SELECT id, nome, cor, estado, COALESCE(prazo,''), descricao FROM projeto WHERE id = ?`, id).
		Scan(&pr.ID, &pr.Nome, &pr.Cor, &pr.Estado, &pr.Prazo, &desc)
	if err != nil {
		p.naoEncontrado(w)
		return
	}
	rows, err := p.db.Query(`SELECT i.titulo, i.estado, COALESCE(i.prazo,''), i.pronto_quando,
			COALESCE((SELECT MAX(e.em) FROM evento e WHERE e.item_id = i.id AND e.tipo = 'estado' AND e.para = 'concluido'),'')
		FROM item i WHERE i.projeto_id = ? AND i.tipo = 'tarefa' AND i.estado <> 'descartado' ORDER BY i.ordem`, id)
	var tarefas []TarefaResumo
	if err == nil {
		for rows.Next() {
			var t TarefaResumo
			var em string
			if rows.Scan(&t.Titulo, &t.Estado, &t.Prazo, &t.ProntoQuando, &em) != nil {
				continue
			}
			t.Concluida = t.Estado == "concluido"
			t.Atrasada = !t.Concluida && t.Prazo != "" && t.Prazo < hoje
			if tm, err := time.Parse(time.RFC3339, em); err == nil && t.Concluida {
				t.ConcluidaEm = tm.In(fuso).Format("02/01/2006")
			}
			tarefas = append(tarefas, t)
		}
		rows.Close()
	}
	feitas := 0
	for _, t := range tarefas {
		if t.Concluida {
			feitas++
		}
	}
	d := p.base(pr.Nome)
	d["Nav"] = "projetos"
	d["Projeto"] = pr
	d["Descricao"] = desc
	d["Tarefas"] = tarefas
	d["Feitas"] = feitas
	d["Total"] = len(tarefas)
	p.render(w, http.StatusOK, "painel-projeto.html", d)
}

// Pendencia é um protocolo ou chamado aberto; só aparece com painel.mostrar_titulos ligado.
type Pendencia struct {
	Tipo, Referencia, Titulo, Prazo string
	Atrasada, DoSetor               bool
	DiasParado                      int
}

func (p *Painel) pendencias(w http.ResponseWriter, r *http.Request) {
	d := p.base("Pendências")
	d["Nav"] = "pendencias"
	if d["MostraTitulo"] != true {
		p.render(w, http.StatusOK, "painel-pendencias.html", d)
		return
	}
	hoje := data(p.hoje())
	tipo := r.URL.Query().Get("tipo")
	soAtrasados := r.URL.Query().Get("atrasados") == "1"
	q := `SELECT tipo, COALESCE(referencia,''), titulo, COALESCE(prazo,''), COALESCE(do_setor,0), ultimo_movimento
		FROM item WHERE tipo IN ('protocolo','chamado') AND estado IN ` + abertos
	args := []any{}
	if tipo == "protocolo" || tipo == "chamado" {
		q += ` AND tipo = ?`
		args = append(args, tipo)
	}
	rows, err := p.db.Query(q, args...)
	var lista []Pendencia
	if err == nil {
		for rows.Next() {
			var x Pendencia
			var setor int
			var mov string
			if rows.Scan(&x.Tipo, &x.Referencia, &x.Titulo, &x.Prazo, &setor, &mov) != nil {
				continue
			}
			// O título vem sem a referência (o texto depois de " · ").
			if i := strings.Index(x.Titulo, " · "); i >= 0 {
				x.Titulo = x.Titulo[i+len(" · "):]
			}
			x.DoSetor = setor == 1
			x.Atrasada = x.Prazo != "" && x.Prazo < hoje
			if t, err := time.Parse(time.RFC3339, mov); err == nil {
				x.DiasParado = int(p.agora().Sub(t).Hours() / 24)
			}
			if soAtrasados && !x.Atrasada {
				continue
			}
			lista = append(lista, x)
		}
		rows.Close()
	}
	sort.SliceStable(lista, func(i, j int) bool {
		if lista[i].Atrasada != lista[j].Atrasada {
			return lista[i].Atrasada
		}
		return lista[i].DiasParado > lista[j].DiasParado
	})
	d["Pendencias"] = lista
	d["Tipo"] = tipo
	d["SoAtrasados"] = soAtrasados
	p.render(w, http.StatusOK, "painel-pendencias.html", d)
}

func (p *Painel) focoPagina(w http.ResponseWriter, r *http.Request) {
	periodo := r.URL.Query().Get("periodo")
	if periodo != "mes" {
		periodo = "semana"
	}
	ref := p.hoje()
	if v := r.URL.Query().Get("ref"); v != "" {
		if t, err := time.ParseInLocation("2006-01-02", v, fuso); err == nil {
			ref = t
		}
	}
	var de, ate, ant, prox time.Time
	var rotulo string
	if periodo == "mes" {
		de = time.Date(ref.Year(), ref.Month(), 1, 0, 0, 0, 0, fuso)
		ate = de.AddDate(0, 1, -1)
		ant, prox = de.AddDate(0, -1, 0), de.AddDate(0, 1, 0)
		rotulo = mesesPt[de.Month()] + " de " + strconv.Itoa(de.Year())
	} else {
		de = inicioSemana(ref)
		ate = de.AddDate(0, 0, 6)
		ant, prox = de.AddDate(0, 0, -7), de.AddDate(0, 0, 7)
		rotulo = de.Format("02/01") + " a " + ate.Format("02/01/2006")
	}
	f := p.resumoFoco(de, ate)
	d := p.base("Foco")
	d["Nav"] = "foco"
	d["Periodo"] = periodo
	d["Rotulo"] = rotulo
	d["Foco"] = f
	d["LarguraGrafico"] = (len(f.Dias)-1)*f.Passo + f.Larg + 2*margemGrafico
	d["AlturaGrafico"] = alturaBarra + 22
	d["Anterior"] = fmt.Sprintf("/foco?periodo=%s&ref=%s", periodo, data(ant))
	d["Proximo"] = ""
	if !prox.After(p.hoje()) {
		d["Proximo"] = fmt.Sprintf("/foco?periodo=%s&ref=%s", periodo, data(prox))
	}
	d["LinkSemana"] = "/foco?periodo=semana"
	d["LinkMes"] = "/foco?periodo=mes"
	p.render(w, http.StatusOK, "painel-foco.html", d)
}

var mesesPt = map[time.Month]string{
	time.January: "janeiro", time.February: "fevereiro", time.March: "março", time.April: "abril",
	time.May: "maio", time.June: "junho", time.July: "julho", time.August: "agosto",
	time.September: "setembro", time.October: "outubro", time.November: "novembro", time.December: "dezembro",
}
