package web

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/foco"
	"tars/internal/itens"
	"tars/internal/memoria"
)

const limiteSugestoesAbrir = 12

func hojeLocal() string {
	return dados.Hoje()
}

func (s *Servidor) hoje(w http.ResponseWriter, r *http.Request) {
	var troca int64
	if t := r.URL.Query().Get("trocar"); t != "" {
		if id, err := strconv.ParseInt(t, 10, 64); err == nil {
			troca = id
		}
	}
	rep := foco.Novo(s.db)
	hoje := hojeLocal()
	if s.exigirFechamento(w, r) {
		return
	}
	if !rep.DiaAberto(hoje) {
		s.abrirTela(w, r, hoje)
		return
	}
	d, err := s.dadosHoje(hoje, troca, r.URL.Query().Get("escolher") == "1")
	if err != nil {
		s.erro(w, err)
		return
	}
	if HX(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := s.tpls.ExecuteTemplate(w, "folha", d); err != nil {
			s.erro(w, err)
		}
		return
	}
	d["AbrirFechar"] = r.URL.Query().Get("fechar") == "1"
	if h := memoria.PropostaPrioridade(s.db); h != nil {
		d["HabitoProposta"] = h
	}
	s.render(w, "hoje.html", base{Titulo: "Hoje"}, d)
}

// prazoSemana é um item aberto com prazo até daqui a 7 dias, para a coluna de Hoje.
type prazoSemana struct {
	ID                 int64
	Titulo, Referencia string
	Texto, Classe      string
}

// prazosHoje separa, para a coluna de Hoje, o que vence nos próximos 7 dias
// (até 4) do que já venceu (até 5, com o total). Vencido é alarme; o resto é
// só agenda, para a coluna não virar uma parede vermelha.
type prazosHoje struct {
	Hoje      []prazoSemana // vence hoje: um grupo, sem repetir o aviso em cada linha
	Semana    []prazoSemana
	Vencidos  []prazoSemana
	NVencidos int
}

func (p prazosHoje) Vazio() bool { return len(p.Hoje) == 0 && len(p.Semana) == 0 && p.NVencidos == 0 }

func (s *Servidor) prazosSemana(hoje string) prazosHoje {
	var out prazosHoje
	t, err := time.Parse("2006-01-02", hoje)
	if err != nil {
		return out
	}
	limite := t.AddDate(0, 0, 7).Format("2006-01-02")
	const aberto = `prazo IS NOT NULL AND prazo <> '' AND estado NOT IN ('concluido','descartado')`
	s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE `+aberto+` AND substr(prazo,1,10) < ?`, hoje).Scan(&out.NVencidos)
	out.Vencidos = s.prazosDe(hoje, `SELECT id FROM item WHERE `+aberto+` AND substr(prazo,1,10) < ? ORDER BY score DESC, prazo LIMIT 5`, hoje)
	out.Hoje = s.prazosDe(hoje, `SELECT id FROM item WHERE `+aberto+` AND substr(prazo,1,10) = ? ORDER BY score DESC LIMIT 5`, hoje)
	out.Semana = s.prazosDe(hoje, `SELECT id FROM item WHERE `+aberto+` AND substr(prazo,1,10) > ? AND substr(prazo,1,10) <= ? ORDER BY prazo, score DESC LIMIT 4`, hoje, limite)
	return out
}

func (s *Servidor) prazosDe(hoje, consulta string, args ...any) []prazoSemana {
	rows, err := s.db.Query(consulta, args...)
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
	feriados, _ := dados.CarregarFeriados(s.db)
	rep := itens.Novo(s.db)
	var out []prazoSemana
	for _, id := range ids {
		it, err := rep.Obter(id)
		if err != nil {
			continue
		}
		p := prazoSemana{ID: id, Titulo: it.Titulo, Referencia: it.Referencia}
		p.Texto, p.Classe = prazoFolha(it.Prazo, hoje, feriados)
		out = append(out, p)
	}
	return out
}

// exigirFechamento manda para o fechamento da folha esquecida mais antiga, se houver.
// Só depois de fechá-la se chega à folha de hoje. Devolve true quando já respondeu.
func (s *Servidor) exigirFechamento(w http.ResponseWriter, r *http.Request) bool {
	pend := foco.Novo(s.db).FechamentoPendente(hojeLocal())
	if pend == "" {
		return false
	}
	destino := "/fechamento?data=" + pend
	if HX(r) {
		w.Header().Set("HX-Redirect", destino)
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	http.Redirect(w, r, destino, http.StatusSeeOther)
	return true
}

// HX diz se a requisição veio do HTMX.
func HX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

// dadosHoje monta os dados da Hoje (tela cheia e fragmentos).
func (s *Servidor) dadosHoje(hoje string, troca int64, escolhendo bool) (map[string]any, error) {
	escolhas, err := s.escolhasDaFolha(hoje)
	if err != nil {
		return nil, err
	}
	emFolha := map[int64]bool{}
	for _, e := range escolhas {
		emFolha[e.ItemID] = true
	}
	todas, err := itens.Novo(s.db).ListarAba("fila")
	if err != nil {
		return nil, err
	}
	var fila []itens.LinhaFila
	for _, l := range todas {
		if emFolha[l.ID] {
			continue
		}
		fila = append(fila, l)
	}
	mostradas := fila
	if len(mostradas) > 8 {
		mostradas = mostradas[:8]
	}
	filaMais := len(todas) - len(mostradas) - len(emFolha)
	fechado := foco.Novo(s.db).DiaFechado(hoje)
	fechadoEm := ""
	if fechado {
		var f string
		_ = s.db.QueryRow(`SELECT COALESCE(fechado_em,'') FROM dia WHERE data = ?`, hoje).Scan(&f)
		if t, err := timeParse(f); err == nil {
			fechadoEm = t.In(dados.Local()).Format("15:04")
		}
	}
	linhas := linhasFolha(s.db, escolhas)
	feitos, abertas := 0, 0
	for _, l := range linhas {
		if l.Feito {
			feitos++
		}
		if l.Resultado == "" {
			abertas++
		}
	}
	novos, contFila, aguardando, encalhados := itens.Novo(s.db).ContarAbas()
	sairam := itens.Novo(s.db).ContarSairam()
	d := map[string]any{
		"Data": hoje, "Folha": montarFolha(s.db, hoje), "FolhaExtra": "folha-entra",
		"Modo": "hoje", "Linhas": linhas, "Vazias": vazias(6 - abertas), "Abertas": abertas,
		"Feitos": feitos, "Total": len(linhas),
		"Fila": visaoLinhas(s.db, mostradas), "FilaMais": filaMais,
		"Livre":   abertas < 6 && !fechado,
		"Fechado": fechado, "FechadoEm": fechadoEm,
		"Novos":      novos,
		"Encalhados": encalhados, "Sairam": sairam,
		"Aguardando": aguardando, "ContFila": contFila,
		"Escolhendo": escolhendo,
	}
	if troca > 0 {
		var titulo string
		for _, e := range escolhas {
			if e.ID == troca && e.Resultado == "" {
				titulo = e.Titulo
			}
		}
		if titulo != "" {
			d["Troca"] = troca
			d["TrocaTitulo"] = titulo
		}
	}
	if fechado {
		// A folha de hoje foi destacada: por baixo fica a do próximo dia útil,
		// e ao lado o resumo com o motivo de cada linha que ficou.
		feriados, _ := dados.CarregarFeriados(s.db)
		d["Amanha"] = montarFolha(s.db, dados.SomarDiasUteis(hoje, 1, feriados))
		nomes := map[int64]string{}
		for _, c := range s.listaCategorias() {
			nomes[c.ID] = c.Nome
		}
		var ficaram []resumoFech
		for _, e := range escolhas {
			if e.Resultado == "nao_feito" {
				r := resumoFech{ItemID: e.ItemID, Titulo: e.Titulo}
				if e.CategoriaID != nil {
					r.Motivo = nomes[*e.CategoriaID]
				}
				ficaram = append(ficaram, r)
			}
		}
		d["Ficaram"] = ficaram
	}
	if !fechado {
		if f, err := s.dadosFechamento(hoje); err == nil {
			d["Fech"] = f
		}
	}
	d["Prazos"] = s.prazosSemana(hoje)
	if !fechado {
		var cobrar []linhaDelegada
		for _, l := range s.delegadosAbertos(hoje, 20) {
			if l.Classe == "vencido" {
				cobrar = append(cobrar, l)
			}
		}
		d["CobrarTotal"] = len(cobrar)
		if len(cobrar) > 4 {
			cobrar = cobrar[:4]
		}
		d["Cobrar"] = cobrar
	}
	if lf := cfgFocoLembrete(s.db, "foco.lembrete_abrir"); lf != "" && agoraHM() >= lf && len(escolhas) == 0 {
		d["AvisoAbrir"] = "Já passou da hora de abrir o dia."
	}
	if lf := cfgFocoLembrete(s.db, "foco.lembrete_fechar"); lf != "" && agoraHM() >= lf {
		d["AvisoFechar"] = "Já passou da hora de fechar o dia."
	}
	return d, nil
}

func agoraHM() string {
	return time.Now().In(dados.Local()).Format("15:04")
}

func cfgFocoLembrete(db *sql.DB, chave string) string {
	cfg, _ := dados.ObterConfig(db)
	return cfg[chave]
}

func (s *Servidor) abrirTela(w http.ResponseWriter, r *http.Request, hoje string) {
	rep := foco.Novo(s.db)
	sug, err := rep.Sugestao(hoje, limiteSugestoesAbrir)
	if err != nil {
		s.erro(w, err)
		return
	}
	sug, err = s.sugestoesAprovadas(hoje, sug)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.render(w, "abrir.html", base{Titulo: "Abrir o dia"}, map[string]any{
		"HabitoProposta": memoria.PropostaPrioridade(s.db),
		"Data":           hoje, "Folha": montarFolha(s.db, hoje), "FolhaExtra": "folha-entra",
		"Modo": "abrir", "Vazias": vazias(6),
		"Sugestao": visaoLinhas(s.db, sug), "CSRF": s.csrf,
	})
}

func (s *Servidor) sugestoesAprovadas(hoje string, automaticas []itens.LinhaFila) ([]itens.LinhaFila, error) {
	var raw string
	err := s.db.QueryRow(`SELECT dados FROM evento WHERE tipo = 'ia_acao' AND origem = 'ia' AND para = 'sugerir_foco'
		AND json_extract(dados, '$.data') = ? ORDER BY id DESC LIMIT 1`, hoje).Scan(&raw)
	if err == sql.ErrNoRows {
		return automaticas, nil
	}
	if err != nil {
		return nil, err
	}
	var proposta struct {
		IDs []int64 `json:"item_ids"`
	}
	if err := json.Unmarshal([]byte(raw), &proposta); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT `+itens.Colunas()+` FROM item WHERE id IN (SELECT value FROM json_each(?, '$.item_ids'))`, raw)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	porID := make(map[int64]itens.LinhaFila)
	for rows.Next() {
		linha, err := itens.Escanear(rows)
		if err != nil {
			return nil, err
		}
		if itens.Aberto(linha.Estado) {
			porID[linha.ID] = linha
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var sugestoes []itens.LinhaFila
	for _, id := range proposta.IDs {
		if linha, ok := porID[id]; ok {
			sugestoes = append(sugestoes, linha)
		}
	}
	for _, linha := range automaticas {
		if _, aprovada := porID[linha.ID]; !aprovada {
			sugestoes = append(sugestoes, linha)
		}
	}
	return sugestoes[:min(len(sugestoes), limiteSugestoesAbrir)], nil
}

func (s *Servidor) diaAbrir(w http.ResponseWriter, r *http.Request) {
	if s.exigirFechamento(w, r) {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	var ids []int64
	for _, v := range r.Form["id"] {
		id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
			return
		}
		ids = append(ids, id)
	}
	if len(ids) > 6 {
		http.Error(w, "Marque no máximo 6 itens.", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.AbrirDia(hojeLocal(), ids); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if HX(r) {
		w.Header().Set("HX-Redirect", "/")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Servidor) escolhaFeito(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Linha do dia não encontrada. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.MarcarFeito(id); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.FormValue("modo") == "fech" {
		d, err := s.dadosFechamento(hojeLocal())
		if err != nil {
			s.erro(w, err)
			return
		}
		s.fragmentoFolha(w, d)
		return
	}
	d, err := s.dadosHoje(hojeLocal(), 0, false)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.fragmentoFolha(w, d)
}

// escolhaDesmarcar reabre uma linha feita: a bolinha de Feito alterna enquanto o dia está aberto.
func (s *Servidor) escolhaDesmarcar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Linha do dia não encontrada. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.DesmarcarFeito(id); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if r.FormValue("modo") == "fech" {
		d, err := s.dadosFechamento(hojeLocal())
		if err != nil {
			s.erro(w, err)
			return
		}
		s.fragmentoFolha(w, d)
		return
	}
	d, err := s.dadosHoje(hojeLocal(), 0, false)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.fragmentoFolha(w, d)
}

func (s *Servidor) fragmentoFolha(w http.ResponseWriter, d map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "folha", d); err != nil {
		s.erro(w, err)
	}
}

func (s *Servidor) escolhaTrocar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Linha do dia não encontrada. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	novoID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("item_id")), 10, 64)
	if err != nil {
		http.Error(w, "Escolha o item que entra no lugar.", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.Trocar(id, novoID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	d, err := s.dadosHoje(hojeLocal(), 0, false)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.render(w, "hoje.html", base{Titulo: "Hoje"}, d)
}

func (s *Servidor) diaAdicionar(w http.ResponseWriter, r *http.Request) {
	if s.exigirFechamento(w, r) {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	itemID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("item_id")), 10, 64)
	if err != nil {
		http.Error(w, "Escolha um item.", http.StatusBadRequest)
		return
	}
	rep := foco.Novo(s.db)
	if err := rep.Adicionar(hojeLocal(), itemID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.FormValue("origem") == "item" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<button class="btn" disabled>Na folha</button>`))
		return
	}
	d, err := s.dadosHoje(hojeLocal(), 0, false)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.fragmentoFolhaMaisFila(w, d)
}

// fragmentoFolhaMaisFila responde a folha mais a lista da fila atualizada (oob).
func (s *Servidor) fragmentoFolhaMaisFila(w http.ResponseWriter, d map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "folha", d); err != nil {
		s.erro(w, err)
		return
	}
	var b strings.Builder
	b.WriteString(`<ul class="mini" id="fila-hoje" hx-swap-oob="outerHTML">`)
	troca, _ := d["Troca"].(int64)
	dLinha := map[string]any{"Fila": d["Fila"], "Livre": d["Livre"], "Troca": troca}
	if err := s.tpls.ExecuteTemplate(&b, "fila-linhas", dLinha); err != nil {
		s.erro(w, err)
		return
	}
	b.WriteString(`</ul>`)
	w.Write([]byte(b.String()))
}

func (s *Servidor) fechamentoTela(w http.ResponseWriter, r *http.Request) {
	data := r.URL.Query().Get("data")
	if data == "" {
		data = hojeLocal()
	}
	d, err := s.dadosFechamento(data)
	if err != nil {
		s.erro(w, err)
		return
	}
	if r.URL.Query().Get("formato") == "folha" && data == hojeLocal() {
		s.fragmentoFolha(w, d)
		return
	}
	if total, _ := d["Total"].(int); total == 0 {
		// Dia sem escolhas: não há o que fechar, e uma folha vazia só confunde.
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, "fechamento.html", base{Titulo: "Fechamento"}, d)
}

// linhaFech é uma linha da folha no modo fechamento.
type linhaFech struct {
	LinhaFolha
	CategoriaNome string
	ResolvidaNao  bool
}

// resumoFech é uma linha que ficou, com o motivo, no resumo do dia fechado.
type resumoFech struct {
	ItemID         int64
	Titulo, Motivo string
}

// dadosFechamento monta os dados da tela de fechamento.
func (s *Servidor) dadosFechamento(data string) (map[string]any, error) {
	escolhas, err := s.escolhasDaFolha(data)
	if err != nil {
		return nil, err
	}
	categorias := s.listaCategoriasAtivas()
	catNome := map[int64]string{}
	for _, c := range categorias {
		catNome[c.ID] = c.Nome
	}
	linhas := linhasFolha(s.db, escolhas)
	fech := make([]linhaFech, 0, len(linhas))
	feitos, justif, pend := 0, 0, 0
	for i, l := range linhas {
		f := linhaFech{LinhaFolha: l}
		e := escolhas[i]
		switch e.Resultado {
		case "":
			pend++
		case "feito":
			feitos++
		case "nao_feito":
			justif++
			f.ResolvidaNao = true
			if e.CategoriaID != nil {
				f.CategoriaNome = catNome[*e.CategoriaID]
			}
		}
		fech = append(fech, f)
	}
	return map[string]any{
		"Atrasada": data < hojeLocal(),
		"Data":     data, "Folha": montarFolha(s.db, data),
		"Modo": "fech", "Linhas": fech, "Feitos": feitos, "Total": len(fech),
		"Pendentes": pend, "Justificados": justif,
		"ResumoTexto": textoFechResumo(feitos, justif, pend),
		"Categorias":  categorias, "CSRF": s.csrf,
	}, nil
}

func textoFechResumo(feitos, justif, pend int) string {
	un := func(n int, um, varios string) string {
		if n == 1 {
			return "1 " + um
		}
		return itoa(n) + " " + varios
	}
	if pend > 0 {
		s := un(feitos, "feito", "feitos") + ". "
		if pend == 1 {
			return s + "Falta 1 para decidir na folha."
		}
		return s + "Faltam " + itoa(pend) + " para decidir na folha."
	}
	return un(feitos, "feito", "feitos") + ", " + un(justif, "justificado", "justificados") + ". Pode fechar."
}

func (s *Servidor) fechamentoResolver(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Linha do dia não encontrada. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	resultado := r.FormValue("resultado")
	var cat *int64
	if c := strings.TrimSpace(r.FormValue("categoria_id")); c != "" {
		v, err := strconv.ParseInt(c, 10, 64)
		if err != nil {
			http.Error(w, "Motivo não reconhecido. Recarregue a página e tente de novo.", http.StatusBadRequest)
			return
		}
		cat = &v
	}
	rep := foco.Novo(s.db)
	if err := rep.Resolver(id, resultado, cat, strings.TrimSpace(r.FormValue("justificativa"))); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data := hojeLocal()
	var dataEscolha string
	_ = s.db.QueryRow(`SELECT data FROM escolha WHERE id = ?`, id).Scan(&dataEscolha)
	if dataEscolha != "" {
		data = dataEscolha
	}
	painel := r.FormValue("painel")
	if !HX(r) {
		switch painel {
		case "folha":
			http.Redirect(w, r, "/?fechar=1", http.StatusSeeOther)
			return
		case "pagina":
			http.Redirect(w, r, "/fechamento?data="+data, http.StatusSeeOther)
			return
		}
	}
	d, err := s.dadosFechamento(data)
	if err != nil {
		s.erro(w, err)
		return
	}
	if painel == "folha" {
		// Fechar na própria folha de Hoje.
		s.fragmentoFolha(w, d)
		return
	}
	s.fragmentoFechamento(w, d)
}

// fechamentoReabrir é o "mudar" de um não feito na folha que está fechando.
func (s *Servidor) fechamentoReabrir(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Linha do dia não encontrada. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	var data string
	_ = s.db.QueryRow(`SELECT data FROM escolha WHERE id = ?`, id).Scan(&data)
	if err := foco.Novo(s.db).Reabrir(id); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	d, err := s.dadosFechamento(data)
	if err != nil {
		s.erro(w, err)
		return
	}
	s.fragmentoFolha(w, d)
}

// fragmentoFechamento responde a folha em modo fech mais o cartão "Como foi" (oob).
func (s *Servidor) fragmentoFechamento(w http.ResponseWriter, d map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "folha-fech", d); err != nil {
		s.erro(w, err)
		return
	}
	var b strings.Builder
	b.WriteString(`<div class="cartao" id="fech-resumo" hx-swap-oob="outerHTML">`)
	b.WriteString(`<h2>Como foi</h2><p class="mudo">` + templateEscape(d["ResumoTexto"].(string)) + `</p>`)
	b.WriteString(`<div class="form-linha">`)
	pend, _ := d["Pendentes"].(int)
	dataStr, _ := d["Data"].(string)
	atrasada, _ := d["Atrasada"].(bool)
	if pend > 0 {
		b.WriteString(`<button class="btn tinta" disabled>Fechar e destacar a folha</button>`)
	} else {
		b.WriteString(`<form action="/dia/fechar" method="post"><input type="hidden" name="csrf" value="` + s.csrf + `"><input type="hidden" name="data" value="` + templateEscape(dataStr) + `"><button class="btn tinta" type="submit">Fechar e destacar a folha</button></form>`)
	}
	if !atrasada {
		b.WriteString(`<a class="btn leve" href="/">Voltar ao dia</a>`)
	}
	b.WriteString(`</div></div>`)
	w.Write([]byte(b.String()))
}

func (s *Servidor) diaFechar(w http.ResponseWriter, r *http.Request) {
	rep := foco.Novo(s.db)
	data := hojeLocal()
	if p := rep.FechamentoPendente(data); p != "" {
		data = p
	}
	if d := strings.TrimSpace(r.FormValue("data")); d != "" {
		if _, err := time.Parse("2006-01-02", d); err == nil {
			data = d
		}
	}
	if err := rep.FecharDia(data); err != nil && err != foco.ErrDiaNaoAberto {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if HX(r) {
		w.Header().Set("HX-Redirect", "/")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

var _ = sql.ErrNoRows
