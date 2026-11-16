package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/cron"
	"tars/internal/dados"
	"tars/internal/ia"
	"tars/internal/prompts"
)

type linhaPrompt struct {
	ID           int64
	Nome         string
	Texto        string
	Recorrencia  string
	Descricao    string
	Contexto     string
	ContextoNome string
	Modelo       string
	Ativo        bool
	Proxima      string
	Ultima       string
	UltimaStatus string
	UltimaErro   string
	UltimoItem   int64
}

var nomesContexto = map[string]string{
	"nenhum": "Nenhum", "fila": "Os 30 itens de maior score", "novos_24h": "Itens novos das últimas 24 h", "foco_7d": "O foco dos últimos 7 dias",
}

func (s *Servidor) nomeContexto(c string) string {
	if n, ok := nomesContexto[c]; ok {
		return n
	}
	if strings.HasPrefix(c, "projeto:") {
		var nome string
		id, _ := strconv.ParseInt(strings.TrimPrefix(c, "projeto:"), 10, 64)
		if s.db.QueryRow(`SELECT nome FROM projeto WHERE id = ?`, id).Scan(&nome) == nil {
			return "Projeto " + nome
		}
	}
	return c
}

func fmtLocal(rfc string) string {
	if t, err := time.Parse(time.RFC3339, rfc); err == nil {
		return t.In(dados.Local()).Format("02/01 15:04")
	}
	return ""
}

// dataLegivel mostra uma data guardada em RFC 3339 ou AAAA-MM-DD como dd/mm/aaaa
// (com hora, quando houver). Texto que não for data volta como está.
func dataLegivel(v string) string {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.In(dados.Local()).Format("02/01/2006 15:04")
	}
	if t, err := time.Parse("2006-01-02 15:04:05", v); err == nil {
		return t.Format("02/01/2006 15:04")
	}
	if len(v) >= 10 {
		if t, err := time.Parse("2006-01-02", v[:10]); err == nil {
			return t.Format("02/01/2006")
		}
	}
	return v
}

func (s *Servidor) listaPrompts() []linhaPrompt {
	rows, err := s.db.Query(`SELECT id, nome, texto, recorrencia, contexto, modelo, ativo, COALESCE(proxima,'') FROM prompt ORDER BY nome`)
	if err != nil {
		return nil
	}
	var out []linhaPrompt
	for rows.Next() {
		var l linhaPrompt
		var ativo int
		var prox string
		if rows.Scan(&l.ID, &l.Nome, &l.Texto, &l.Recorrencia, &l.Contexto, &l.Modelo, &ativo, &prox) == nil {
			l.Ativo = ativo == 1
			l.Descricao = cron.Descrever(l.Recorrencia)
			l.Proxima = fmtLocal(prox)
			out = append(out, l)
		}
	}
	rows.Close()
	for i := range out {
		out[i].ContextoNome = s.nomeContexto(out[i].Contexto)
		var st, em, erro string
		var item *int64
		var ini *string
		if s.db.QueryRow(`SELECT status, COALESCE(concluida_em, iniciada_em, agendada_para), COALESCE(erro,''), item_id FROM execucao WHERE prompt_id = ? ORDER BY id DESC LIMIT 1`, out[i].ID).Scan(&st, &em, &erro, &item) == nil {
			out[i].UltimaStatus, out[i].Ultima, out[i].UltimaErro = st, fmtLocal(em), erro
			if item != nil {
				out[i].UltimoItem = *item
			}
		}
		_ = ini
	}
	return out
}

// montarRecorrencia traduz o montador da tela numa expressão do pacote cron.
func montarRecorrencia(r *http.Request) (string, error) {
	hora := strings.TrimSpace(r.FormValue("hora"))
	h, m := 8, 0
	if hora != "" {
		if t, err := time.Parse("15:04", hora); err == nil {
			h, m = t.Hour(), t.Minute()
		} else {
			return "", errStr("a hora precisa estar no formato hh:mm")
		}
	}
	switch r.FormValue("quando") {
	case "uma":
		d := strings.TrimSpace(r.FormValue("data"))
		return "@uma " + d + "T" + twoDigits(h) + ":" + twoDigits(m), nil
	case "dia":
		return itoa(m) + " " + itoa(h) + " * * *", nil
	case "uteis":
		return itoa(m) + " " + itoa(h) + " * * 1-5", nil
	case "semana":
		dias := r.Form["dia_semana"]
		if len(dias) == 0 {
			return "", errStr("marque pelo menos um dia da semana")
		}
		return itoa(m) + " " + itoa(h) + " * * " + strings.Join(dias, ","), nil
	case "mes":
		d, err := strconv.Atoi(strings.TrimSpace(r.FormValue("dia_mes")))
		if err != nil || d < 1 || d > 31 {
			return "", errStr("o dia do mês vai de 1 a 31")
		}
		return itoa(m) + " " + itoa(h) + " " + itoa(d) + " * *", nil
	case "avancado":
		return strings.TrimSpace(r.FormValue("cron")), nil
	}
	return "", errStr("escolha quando o prompt roda")
}

type errStr string

func (e errStr) Error() string { return string(e) }

func twoDigits(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

func (s *Servidor) promptsTela(w http.ResponseWriter, r *http.Request) {
	cfg, _ := dados.ObterConfig(s.db)
	var editar *linhaPrompt
	if id, err := strconv.ParseInt(r.URL.Query().Get("editar"), 10, 64); err == nil {
		for _, p := range s.listaPrompts() {
			if p.ID == id {
				x := p
				editar = &x
			}
		}
	}
	rows, _ := s.db.Query(`SELECT id, nome FROM projeto WHERE estado = 'ativo' OR id = ? ORDER BY nome`, contextoProjeto(editar))
	type proj struct {
		ID   int64
		Nome string
	}
	var projs []proj
	if rows != nil {
		for rows.Next() {
			var p proj
			if rows.Scan(&p.ID, &p.Nome) == nil {
				projs = append(projs, p)
			}
		}
		rows.Close()
	}
	var modelos []string
	for _, m := range ia.Aprovados(cfg) {
		if !ehJev(m) {
			modelos = append(modelos, m)
		}
	}
	var tags any
	if s.biblioteca != nil {
		ts, err := s.biblioteca.Tags()
		if err != nil {
			s.erro(w, err)
			return
		}
		tags = ts
	}
	s.render(w, "ia_prompts.html", base{Titulo: "Prompts agendados"}, map[string]any{
		"DiasSemana": []string{"domingo", "segunda", "terça", "quarta", "quinta", "sexta", "sábado"},
		"Prompts":    s.listaPrompts(), "Editar": editar, "Projetos": projs, "Modelos": modelos,
		"TagsBiblioteca": tags, "Agenda": agendaAtual(editar), "ContextoProjeto": contextoProjeto(editar),
		"IALigada": cfg["ia.ativa"] == "true", "ModeloForte": cfg["ia.modelo_forte"],
	})
}

// validarPrompt lê e confere o formulário; devolve a expressão pronta.
func (s *Servidor) validarPrompt(r *http.Request) (nome, texto, rec, contexto, modelo string, err error) {
	if err = r.ParseForm(); err != nil {
		return
	}
	nome, texto = strings.TrimSpace(r.FormValue("nome")), strings.TrimSpace(r.FormValue("texto"))
	if nome == "" || len([]rune(nome)) > 80 {
		err = errStr("o nome é obrigatório (até 80 caracteres)")
		return
	}
	if texto == "" || len([]rune(texto)) > prompts.LimiteTexto {
		err = errStr("o texto é obrigatório (até 4000 caracteres)")
		return
	}
	if rec, err = montarRecorrencia(r); err != nil {
		return
	}
	if err = cron.Validar(rec); err != nil {
		err = errStr("recorrência inválida: " + err.Error())
		return
	}
	contexto = r.FormValue("contexto")
	if contexto == "projeto" {
		contexto = "projeto:" + r.FormValue("contexto_projeto")
	}
	if err = prompts.ValidarContexto(s.db, contexto); err != nil {
		return
	}
	modelo = strings.TrimSpace(r.FormValue("modelo"))
	if modelo != "" {
		cfg, _ := dados.ObterConfig(s.db)
		ok := false
		for _, m := range ia.Aprovados(cfg) {
			if m == modelo && !ehJev(m) {
				ok = true
			}
		}
		if !ok {
			err = errStr("o modelo precisa estar na lista aprovada e ser de texto")
		}
	}
	return
}

func (s *Servidor) promptSalvar(w http.ResponseWriter, r *http.Request) {
	nome, texto, rec, contexto, modelo, err := s.validarPrompt(r)
	if err != nil {
		s.paginaErro(w, http.StatusBadRequest, "O prompt não foi salvo", err.Error()+".")
		return
	}
	prox, perr := cron.Proxima(rec, time.Now())
	ativo := 1
	if r.FormValue("ativo") != "true" {
		ativo = 0
	}
	var proxima any
	if perr == nil {
		proxima = prox.UTC().Format(time.RFC3339)
	} else if ativo == 1 {
		s.paginaErro(w, http.StatusBadRequest, "O prompt não foi salvo", perr.Error()+".")
		return
	}
	agora := dados.Agora()
	if id, e := strconv.ParseInt(r.FormValue("id"), 10, 64); e == nil && id > 0 {
		_, err = s.db.Exec(`UPDATE prompt SET nome=?, texto=?, recorrencia=?, contexto=?, modelo=?, ativo=?, proxima=?, atualizado_em=? WHERE id=?`,
			nome, texto, rec, contexto, modelo, ativo, proxima, agora, id)
	} else {
		_, err = s.db.Exec(`INSERT INTO prompt(nome, texto, recorrencia, contexto, modelo, ativo, proxima, criado_em, atualizado_em) VALUES (?,?,?,?,?,?,?,?,?)`,
			nome, texto, rec, contexto, modelo, ativo, proxima, agora, agora)
	}
	if err != nil {
		s.erro(w, err)
		return
	}
	http.Redirect(w, r, "/ia/prompts", http.StatusSeeOther)
}

// promptPrevia mostra a descrição e as 3 próximas execuções antes de salvar.
func (s *Servidor) promptPrevia(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rec, err := montarRecorrencia(r)
	if err != nil {
		s.status(w, "erro", err.Error()+".")
		return
	}
	if err := cron.Validar(rec); err != nil {
		s.status(w, "erro", err.Error()+".")
		return
	}
	var partes []string
	t := time.Now()
	for i := 0; i < 3; i++ {
		p, err := cron.Proxima(rec, t)
		if err != nil {
			if i == 0 {
				s.status(w, "erro", err.Error()+".")
				return
			}
			break
		}
		partes = append(partes, p.Format("02/01/2006 15:04"))
		t = p
	}
	s.status(w, "ok", cron.Descrever(rec)+". Próximas: "+strings.Join(partes, " · "))
}

func (s *Servidor) promptRodar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Prompt não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancelar()
	item, err := s.prompts.RodarAgora(ctx, id)
	if err != nil {
		s.paginaErro(w, http.StatusBadGateway, "O prompt não rodou", err.Error()+".")
		return
	}
	http.Redirect(w, r, "/item/"+strconv.FormatInt(item, 10), http.StatusSeeOther)
}

func (s *Servidor) promptAtivo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Prompt não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	var rec string
	var ativo int
	if s.db.QueryRow(`SELECT recorrencia, ativo FROM prompt WHERE id = ?`, id).Scan(&rec, &ativo) != nil {
		s.naoEncontrado(w, r)
		return
	}
	if ativo == 1 {
		_, _ = s.db.Exec(`UPDATE prompt SET ativo = 0, atualizado_em = ? WHERE id = ?`, dados.Agora(), id)
	} else if prox, err := cron.Proxima(rec, time.Now()); err == nil {
		_, _ = s.db.Exec(`UPDATE prompt SET ativo = 1, proxima = ?, atualizado_em = ? WHERE id = ?`, prox.UTC().Format(time.RFC3339), dados.Agora(), id)
	} else {
		s.paginaErro(w, http.StatusBadRequest, "Não dá para reativar", err.Error()+". Edite a recorrência.")
		return
	}
	http.Redirect(w, r, "/ia/prompts", http.StatusSeeOther)
}

func (s *Servidor) promptApagar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Prompt não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	_, _ = s.db.Exec(`DELETE FROM prompt WHERE id = ?`, id)
	http.Redirect(w, r, "/ia/prompts", http.StatusSeeOther)
}

// agendaForm é o que o editor mostra da recorrência salva.
type agendaForm struct {
	Quando, Hora, Data, DiaMes, Cron string
	Dias                             map[int]bool
}

// agendaAtual devolve a recorrência do prompt nos controles simples quando
// eles a remontam igual (mesmo texto de cron); senão, no modo avançado. O
// cron vai sempre no campo avançado, para o dono conferir.
func agendaAtual(p *linhaPrompt) agendaForm {
	a := agendaForm{Quando: "semana", Hora: "08:00", Dias: map[int]bool{1: true}}
	if p == nil {
		return a
	}
	a.Dias = map[int]bool{}
	a.Cron = p.Recorrencia
	if strings.HasPrefix(p.Recorrencia, "@uma ") {
		a.Quando = "uma"
		v := strings.TrimPrefix(p.Recorrencia, "@uma ")
		if len(v) >= 16 {
			a.Data = v[:10]
			a.Hora = v[11:16]
		}
		return a
	}
	a.Quando = "avancado"
	f := strings.Fields(p.Recorrencia)
	if len(f) != 5 || f[3] != "*" {
		return a
	}
	m, errM := strconv.Atoi(f[0])
	h, errH := strconv.Atoi(f[1])
	if errM != nil || errH != nil || itoa(m) != f[0] || itoa(h) != f[1] || m < 0 || m > 59 || h < 0 || h > 23 {
		return a
	}
	hora := twoDigits(h) + ":" + twoDigits(m)
	dom, dow := f[2], f[4]
	switch {
	case dom == "*" && dow == "*":
		a.Quando = "dia"
	case dom == "*" && dow == "1-5":
		a.Quando = "uteis"
	case dom == "*":
		// Lista de dias em ordem crescente, sem repetição: é o que as caixas
		// marcadas enviam de volta.
		ant := -1
		dias := map[int]bool{}
		for _, d := range strings.Split(dow, ",") {
			n, err := strconv.Atoi(d)
			if err != nil || itoa(n) != d || n <= ant || n > 6 {
				return a
			}
			dias[n] = true
			ant = n
		}
		a.Quando, a.Dias = "semana", dias
	case dow == "*":
		n, err := strconv.Atoi(dom)
		if err != nil || itoa(n) != dom || n < 1 || n > 31 {
			return a
		}
		a.Quando, a.DiaMes = "mes", dom
	default:
		return a
	}
	a.Hora = hora
	return a
}
func contextoProjeto(p *linhaPrompt) string {
	if p == nil || !strings.HasPrefix(p.Contexto, "projeto:") {
		return ""
	}
	return strings.TrimPrefix(p.Contexto, "projeto:")
}
