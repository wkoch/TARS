package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"tars/internal/paineltrabalho"
)

type registroEquipe struct {
	paineltrabalho.Registro
	Usuario string `json:"usuario"`
	Pessoa  string `json:"pessoa"`
}

type participante struct {
	Usuario string `json:"usuario"`
	Nome    string `json:"nome"`
}

type rascunhoEquipe struct {
	ID               string           `json:"id"`
	Tipo             string           `json:"tipo"`
	Usuario          string           `json:"usuario,omitempty"`
	Itens            []registroEquipe `json:"itens,omitempty"`
	Pessoas          []participante   `json:"pessoas,omitempty"`
	Titulo           string           `json:"titulo,omitempty"`
	Inicio           string           `json:"inicio,omitempty"`
	Motivo           string           `json:"motivo,omitempty"`
	dono             string
	expira           time.Time
	executando       bool
	contaAlvo        string
	contasConvidadas map[string]string
}

func (e *Equipe) chefia(w http.ResponseWriter, r *http.Request, c Conta) {
	switch r.Method + " " + r.URL.Path {
	case "GET /api/chefia/painel":
		outro, err := e.conta(r.Context(), r.URL.Query().Get("usuario"))
		if err != nil {
			responder(w, err)
			return
		}
		p, err := e.painel(outro)
		if err != nil {
			responder(w, err)
			return
		}
		p.app.painel(w, r)
	case "GET /api/chefia/agenda", "GET /api/chefia/detalhes":
		outro, err := e.conta(r.Context(), r.URL.Query().Get("usuario"))
		if err != nil {
			responder(w, err)
			return
		}
		p, err := e.painel(outro)
		if err != nil {
			responder(w, err)
			return
		}
		if r.URL.Path == "/api/chefia/detalhes" {
			r.SetPathValue("id", r.URL.Query().Get("item"))
			p.app.detalhesAtividade(w, r)
		} else {
			p.app.agenda(w, r)
		}
	case "GET /api/chefia/relatorio":
		e.relatorio(w, r)
	case "POST /api/chefia/prioridade":
		e.prepararPrioridade(w, r, c)
	case "POST /api/chefia/chat":
		e.chat(w, r, c)
	case "POST /api/chefia/aplicar":
		e.aplicar(w, r, c)
	default:
		falha(w, 404, "Operação da chefia desconhecida.")
	}
}

func (e *Equipe) registros(ctx context.Context, contas []Conta) ([]registroEquipe, error) {
	out := []registroEquipe{}
	for _, c := range contas {
		p, err := e.painel(c)
		if err != nil {
			return nil, err
		}
		dados, err := p.app.Dados.Relatorio(ctx)
		if err != nil {
			return nil, err
		}
		for _, i := range dados {
			out = append(out, registroEquipe{i, c.Usuario, c.Nome})
		}
	}
	slices.SortStableFunc(out, func(a, b registroEquipe) int {
		if a.Ocorrido > b.Ocorrido {
			return -1
		}
		if a.Ocorrido < b.Ocorrido {
			return 1
		}
		return 0
	})
	return out, nil
}

func (e *Equipe) relatorio(w http.ResponseWriter, r *http.Request) {
	contas, err := e.contas(r.Context(), false)
	if err != nil {
		responder(w, err)
		return
	}
	nomes := make([]participante, 0, len(contas))
	for _, c := range contas {
		nomes = append(nomes, participante{c.Usuario, c.Nome})
	}
	q := r.URL.Query()
	usuario, estado, projeto := q.Get("usuario"), q.Get("estado"), q.Get("projeto")
	consulta := normalizar(strings.TrimSpace(q.Get("atividade")))
	sinal := q.Get("sinal")
	contaSelecionada := ""
	for _, c := range contas {
		if c.Usuario == usuario {
			contaSelecionada = c.ID
			break
		}
	}
	regs, err := e.registros(r.Context(), contas)
	if err != nil {
		responder(w, err)
		return
	}
	projetos := []string{}
	contagem := map[string]int{"fila": 0, "foco": 0, "urgente": 0, "delegada": 0, "concluida": 0, "fora": 0, "arquivada": 0}
	historico := []registroEquipe{}
	alertas := []alertaChefia{}
	porPessoa := map[string]*pessoaChefia{}
	porID := map[string]*pessoaChefia{}
	for _, c := range contas {
		porPessoa[c.Usuario] = &pessoaChefia{participante: participante{Usuario: c.Usuario, Nome: c.Nome}}
		porID[c.ID] = porPessoa[c.Usuario]
	}
	hoje := paineltrabalho.Hoje()
	inicio := inicioChefia(hoje)
	resumo := indicadoresChefia{}
	datas := map[string]string{}
	for _, v := range regs {
		if usuario != "" && usuario != v.Usuario && (contaSelecionada == "" || contaSelecionada != v.DestinoID) {
			continue
		}
		if v.NomeProjeto != "" && !slices.Contains(projetos, v.NomeProjeto) {
			projetos = append(projetos, v.NomeProjeto)
		}
		if (projeto != "" && projeto != v.NomeProjeto) || (consulta != "" && !strings.Contains(normalizar(v.Titulo+" "+v.Referencia), consulta)) {
			continue
		}
		contagem[v.Estado]++
		v.Detalhe = ""
		v.Link = ""
		medirChefia(&porPessoa[v.Usuario].Indicadores, v, hoje, inicio)
		if destino := porID[v.DestinoID]; destino != nil {
			destino.Indicadores.Recebidas++
		}
		sinais := medirChefia(&resumo, v, hoje, inicio)
		tipo, data := sinais.principal(v)
		if tipo != "" {
			alertas = append(alertas, alertaChefia{registroEquipe: v, Tipo: tipo, Data: data})
			if sinal == "atencao" {
				datas[v.Usuario+"/"+strconv.FormatInt(v.ID, 10)] = data
			}
		}
		if (estado != "" && estado != v.Estado) || (estado == "" && (v.Estado == "fora" || v.Estado == "arquivada")) {
			continue
		}
		switch sinal {
		case "atencao":
			if tipo == "" {
				continue
			}
		case "urgente":
			if !sinais.urgente {
				continue
			}
		case "concluida":
			if v.Estado != "concluida" || v.Conclusao < inicio {
				continue
			}
		case "prazo":
			if !sinais.prazo {
				continue
			}
		case "retorno":
			if !sinais.retorno {
				continue
			}
		}
		historico = append(historico, v)
	}
	equipe := make([]pessoaChefia, 0, len(contas))
	for _, c := range contas {
		if usuario == "" || usuario == c.Usuario {
			equipe = append(equipe, *porPessoa[c.Usuario])
		}
	}
	slices.SortStableFunc(alertas, ordenarAlertas)
	slices.Sort(projetos)
	ordenarRelatorio(sinal, datas, historico)
	escrever(w, 200, map[string]any{"pessoas": nomes, "projetos": projetos, "atividades": historico[:min(300, len(historico))],
		"contagem": contagem, "resumo": resumo, "equipe": equipe, "alertas": alertas[:min(16, len(alertas))], "hoje": hoje, "total": len(historico)})
}

var mencao = regexp.MustCompile(`(?:^|\s)@([a-zA-Z][a-zA-Z0-9_-]{1,31})\b`)
var horaPedido = regexp.MustCompile(`\b([01]?\d|2[0-3])(?:[:h]([0-5]\d)|h)\b`)
var dataPedido = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
var palavras = regexp.MustCompile(`[a-z0-9]+`)

func normalizar(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(s))
}

func termos(s string) []string {
	menos := " a o e as os de da do das dos em no na nos nas com um uma como estao esta status me mostre sobre projeto projetos atividade atividades qualquer qual quais quem trabalhando pendencias pendencia resolva priorize resolver quero que para vao vai situe conte tarefa tarefas todos todas hoje amanha "
	var result []string
	for _, p := range palavras.FindAllString(normalizar(mencao.ReplaceAllString(s, " ")), -1) {
		if len(p) < 2 || strings.Contains(menos, " "+p+" ") || slices.Contains(result, p) {
			continue
		}
		result = append(result, p)
	}
	return result
}

func buscar(regs []registroEquipe, pergunta string, aplicar bool) []registroEquipe {
	type ponto struct {
		r     registroEquipe
		score int
	}
	ts := termos(pergunta)
	var candidatos []ponto
	for _, r := range regs {
		if aplicar && r.Estado != "fila" && r.Estado != "urgente" && r.Estado != "foco" {
			continue
		}
		titulo := normalizar(r.Titulo + " " + r.NomeProjeto)
		corpo := normalizar(r.Detalhe)
		s := 0
		for _, t := range ts {
			switch {
			case strings.Contains(titulo, t):
				s += 4
			case strings.Contains(corpo, t):
				s++
			}
		}
		if len(ts) == 0 || s > 0 {
			candidatos = append(candidatos, ponto{r, s})
		}
	}
	slices.SortStableFunc(candidatos, func(a, b ponto) int { return b.score - a.score })
	result := []registroEquipe{}
	for _, c := range candidatos[:min(20, len(candidatos))] {
		if len(ts) > 0 && c.score*3 < candidatos[0].score {
			break
		}
		result = append(result, c.r)
	}
	return result
}

func (e *Equipe) salvarRascunho(c Conta, d rascunhoEquipe) rascunhoEquipe {
	d.ID = rand.Text()
	d.dono = c.ID
	d.expira = time.Now().Add(15 * time.Minute)
	e.mu.Lock()
	defer e.mu.Unlock()
	for k, v := range e.drafts {
		if !v.executando && time.Now().After(v.expira) {
			delete(e.drafts, k)
		}
	}
	e.drafts[d.ID] = d
	return d
}

func (e *Equipe) chat(w http.ResponseWriter, r *http.Request, c Conta) {
	var f struct{ Pergunta string }
	if !lerJSON(w, r, &f, 4096) {
		return
	}
	f.Pergunta = strings.TrimSpace(f.Pergunta)
	if f.Pergunta == "" || len([]rune(f.Pergunta)) > 1000 {
		falha(w, 422, "Escreva uma pergunta de até mil caracteres.")
		return
	}
	p := normalizar(f.Pergunta)
	ctx := r.Context()
	contas, err := e.contas(ctx, false)
	if err != nil {
		responder(w, err)
		return
	}
	alvos := mencao.FindAllStringSubmatch(f.Pergunta, -1)
	if len(alvos) > 0 {
		var filtradas []Conta
		for _, alvo := range alvos {
			u := strings.ToLower(alvo[1])
			i := slices.IndexFunc(contas, func(c Conta) bool { return c.Usuario == u })
			if i < 0 {
				falha(w, 422, "Essa conta não está ativa no TARS.")
				return
			}
			if !slices.Contains(filtradas, contas[i]) {
				filtradas = append(filtradas, contas[i])
			}
		}
		contas = filtradas
	}
	pedido := strings.HasPrefix(p, "priorize") || strings.HasPrefix(p, "quero que ") || strings.HasPrefix(p, "coloque ")
	pedidoReuniao := (strings.HasPrefix(p, "quero ") || strings.HasPrefix(p, "marque") || strings.HasPrefix(p, "agende")) &&
		(strings.Contains(p, "reuniao") || strings.Contains(p, "reunir"))
	if pedidoReuniao {
		loc, _ := time.LoadLocation(paineltrabalho.Fuso)
		dia := time.Now().In(loc)
		if strings.Contains(p, "amanha") {
			dia = dia.AddDate(0, 0, 1)
		}
		if exata := dataPedido.FindString(p); exata != "" {
			lida, err := time.ParseInLocation(time.DateOnly, exata, loc)
			if err != nil {
				falha(w, 422, "Informe uma data válida.")
				return
			}
			dia = lida
		}
		d := rascunhoEquipe{Tipo: "reuniao", Titulo: "Reunião da equipe", contasConvidadas: map[string]string{}}
		if h := horaPedido.FindStringSubmatch(p); len(h) > 0 {
			hr, _ := strconv.Atoi(h[1])
			m, _ := strconv.Atoi(h[2])
			d.Inicio = fmt.Sprintf("%sT%02d:%02d", dia.Format(time.DateOnly), hr, m)
		}
		for _, v := range contas {
			if v.ID != c.ID {
				d.Pessoas = append(d.Pessoas, participante{v.Usuario, v.Nome})
				d.contasConvidadas[v.Usuario] = v.ID
			}
		}
		if len(d.Pessoas) == 0 {
			falha(w, 422, "Selecione uma pessoa com conta ativa para convidar.")
			return
		}
		d = e.salvarRascunho(c, d)
		escrever(w, 200, map[string]any{"resposta": "Revise o horário e as pessoas antes de criar o evento no Conecta.", "rascunho": d})
		return
	}
	if pedido && len(contas) != 1 {
		falha(w, 422, "Mencione um @usuário para preparar a prioridade.")
		return
	}
	if pedido && len(termos(f.Pergunta)) == 0 {
		falha(w, 422, "Informe as atividades ou o projeto que devem passar à frente.")
		return
	}
	todas, err := e.registros(ctx, contas)
	if err != nil {
		responder(w, err)
		return
	}
	result := buscar(todas, f.Pergunta, pedido)
	if len(result) == 0 {
		escrever(w, 200, map[string]string{"resposta": "Não encontrei atividades que correspondam ao pedido nesse escopo."})
		return
	}
	if pedido {
		d := e.salvarRascunho(c, rascunhoEquipe{Tipo: "prioridade", Usuario: contas[0].Usuario, Itens: result, contaAlvo: contas[0].ID,
			Motivo: string([]rune(f.Pergunta)[:min(150, len([]rune(f.Pergunta)))])})
		escrever(w, 200, map[string]any{"resposta": "Selecione as atividades que devem entrar em Fazer agora.", "rascunho": d})
		return
	}
	resposta := fmt.Sprintf("Encontrei %d atividades correspondentes. Confira a pessoa, o projeto e o estado nos registros abaixo.", len(result))
	gerada, modo, avisoIA := e.respostaIA(ctx, c, f.Pergunta, result)
	if gerada != "" {
		resposta = gerada
	}
	for i := range result {
		result[i].Detalhe = ""
	}
	escrever(w, 200, map[string]any{"resposta": resposta, "itens": result, "modo": modo, "avisoIA": avisoIA})
}

func (e *Equipe) aplicar(w http.ResponseWriter, r *http.Request, c Conta) {
	var f struct {
		ID, Titulo, Inicio, Motivo string
		Minutos                    int
		Itens                      []int64
		Pessoas                    []string
	}
	if !lerJSON(w, r, &f, 16384) {
		return
	}
	e.mu.Lock()
	d, ok := e.drafts[f.ID]
	ok = ok && d.dono == c.ID && !d.executando && time.Now().Before(d.expira)
	if ok {
		d.executando = true
		e.drafts[f.ID] = d
	}
	e.mu.Unlock()
	if !ok {
		falha(w, 422, "O rascunho expirou ou já foi aplicado.")
		return
	}
	sucesso := false
	defer func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if sucesso {
			delete(e.drafts, f.ID)
		} else {
			d.executando = false
			e.drafts[f.ID] = d
		}
	}()
	ctx := r.Context()
	if d.Tipo == "prioridade" {
		for _, id := range f.Itens {
			if !slices.ContainsFunc(d.Itens, func(i registroEquipe) bool { return i.ID == id }) {
				falha(w, 422, "Escolha atividades contidas no rascunho.")
				return
			}
		}
		outro, err := e.conta(ctx, d.Usuario)
		if err != nil {
			responder(w, err)
			return
		}
		if outro.ID != d.contaAlvo {
			falha(w, 422, "A conta mudou. Abra uma nova proposta.")
			return
		}
		p, err := e.painel(outro)
		if err != nil {
			responder(w, err)
			return
		}
		motivo := "Pedido de " + c.Nome + " (@" + c.Usuario + ") · " + strings.TrimSpace(f.Motivo)
		if err = p.app.Dados.PriorizarEmLote(ctx, f.Itens, motivo); err != nil {
			responder(w, err)
			return
		}
	} else {
		loc, _ := time.LoadLocation(paineltrabalho.Fuso)
		horario, err := time.ParseInLocation("2006-01-02T15:04", f.Inicio, loc)
		titulo := strings.TrimSpace(f.Titulo)
		if err != nil || !horario.After(time.Now()) || titulo == "" || len([]rune(titulo)) > 150 || f.Minutos < 15 || f.Minutos > 480 || len(f.Pessoas) == 0 || len(f.Pessoas) > 200 {
			falha(w, 422, "Confira o título, a duração, um horário futuro e os participantes.")
			return
		}
		var emails []string
		for _, u := range f.Pessoas {
			if !slices.ContainsFunc(d.Pessoas, func(p participante) bool { return p.Usuario == u }) {
				falha(w, 422, "Selecione pessoas apresentadas no rascunho.")
				return
			}
			p, err := e.conta(ctx, u)
			if err != nil {
				responder(w, err)
				return
			}
			if p.ID != d.contasConvidadas[u] {
				falha(w, 422, "Uma conta mudou. Abra uma nova proposta.")
				return
			}
			if !slices.Contains(emails, p.Email) {
				emails = append(emails, p.Email)
			}
		}
		p, err := e.painel(c)
		if err != nil {
			responder(w, err)
			return
		}
		calde, err := p.app.caldav(ctx)
		if err != nil {
			responder(w, err)
			return
		}
		if err = calde.Criar(ctx, d.ID, titulo, c.Email, horario, horario.Add(time.Duration(f.Minutos)*time.Minute), emails); err != nil {
			falha(w, 422, "O Conecta não confirmou a reunião. Confira se o calendário permite convites e revise a agenda antes de tentar novamente.")
			return
		}
	}
	sucesso = true
	responder(w, nil)
}
