package web

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/foco"
	"tars/internal/itens"
	"tars/internal/memoria"
	"tars/internal/projetos"
)

// paginaTriagem é quantos itens a Triagem mostra por vez: os mais importantes
// primeiro, o resto sob demanda. Sem isso, centenas de e-mails viram uma lista sem fim.
const paginaTriagem = 25

func triagemURL(aba, dono, tipo, busca, projeto string, de int) string {
	v := url.Values{}
	v.Set("aba", aba)
	v.Set("dono", dono)
	if tipo != "" {
		v.Set("tipo", tipo)
	}
	if busca != "" {
		v.Set("q", busca)
	}
	if projeto != "" {
		v.Set("projeto", projeto)
	}
	if de > 0 {
		v.Set("de", strconv.Itoa(de))
	}
	return "/triagem?" + v.Encode()
}

func (s *Servidor) triagem(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	aba := q.Get("aba")
	if aba == "" {
		aba = "novos"
	}
	extra, ok := s.dadosTriagem(w, r, aba)
	if !ok {
		return
	}
	if HX(r) && q.Get("de") != "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := s.tpls.ExecuteTemplate(w, "tri-pagina", extra); err != nil {
			s.erro(w, err)
		}
		return
	}
	s.render(w, "triagem.html", base{Titulo: "Entrada"}, extra)
}

// fila mostra os itens triados em ordem de score, prontos para pôr no dia.
func (s *Servidor) fila(w http.ResponseWriter, r *http.Request) {
	extra, ok := s.dadosTriagem(w, r, "fila")
	if !ok {
		return
	}
	hoje := hojeLocal()
	rep := foco.Novo(s.db)
	livre := rep.DiaAberto(hoje) && !rep.DiaFechado(hoje)
	if livre {
		if es, err := rep.EscolhasDoDia(hoje); err == nil {
			abertas := 0
			for _, e := range es {
				if e.Resultado == "" {
					abertas++
				}
			}
			livre = abertas < 6
		}
	}
	extra["Livre"] = livre
	extra["DiaAberto"] = rep.DiaAberto(hoje)
	if HX(r) && r.URL.Query().Get("de") != "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := s.tpls.ExecuteTemplate(w, "fila-pagina", extra); err != nil {
			s.erro(w, err)
		}
		return
	}
	s.render(w, "fila.html", base{Titulo: "Fila"}, extra)
}

// dadosTriagem monta a lista filtrada de uma aba para a Entrada e para a Fila.
// Devolve false quando já respondeu com erro.
func (s *Servidor) dadosTriagem(w http.ResponseWriter, r *http.Request, aba string) (map[string]any, bool) {
	q := r.URL.Query()
	dono := q.Get("dono")
	if dono == "" {
		dono = "todos"
	}
	tipo := q.Get("tipo")
	projeto := q.Get("projeto")
	busca := strings.TrimSpace(q.Get("q"))
	if len(busca) > 80 {
		busca = busca[:80]
	}
	de, _ := strconv.Atoi(q.Get("de"))
	if de < 0 {
		de = 0
	}
	rep := itens.Novo(s.db)
	lista, total, err := rep.ListarFiltrado(itens.Filtro{Aba: aba, Dono: dono, Tipo: tipo, Projeto: projeto, Busca: busca, Limite: paginaTriagem, Deslocamento: de})
	if err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Filtro inválido", "Essa aba ou esse filtro não existe na Entrada.")
		return nil, false
	}
	novos, fila, aguardando, encalhados := rep.ContarAbas()
	sairam := rep.ContarSairam()
	restam := total - (de + len(lista))
	if restam < 0 {
		restam = 0
	}
	proximo := restam
	if proximo > paginaTriagem {
		proximo = paginaTriagem
	}
	var tipos []tipoOpcao
	for _, t := range itens.TiposFiltraveis {
		tipos = append(tipos, tipoOpcao{Chave: t, Nome: nomeTipoItem(t), Ativo: t == tipo})
	}
	extra := map[string]any{
		"Aba": aba, "Dono": dono, "Tipo": tipo, "Busca": busca, "Tipos": tipos,
		"Projeto": projeto, "Projetos": s.projetosAtivos(),
		"Itens": visaoLinhas(s.db, lista),
		"Novos": novos, "Fila": fila, "Aguardando": aguardando, "Encalhados": encalhados,
		"Sairam": sairam, "CSRF": s.csrf,
		"Abas":   abasContagem(novos, fila, aguardando, encalhados, sairam, aba, dono),
		"Resumo": resumoTriagem(len(lista), de, total),
		"Total":  total, "Restam": restam, "Proximo": proximo,
		"MaisURL":      triagemURL(aba, dono, tipo, busca, projeto, de+len(lista)),
		"VoltaURL":     triagemURL(aba, dono, tipo, busca, projeto, 0),
		"Filtrando":    tipo != "" || busca != "" || projeto != "",
		"LixeiraAtiva": s.lixeiraAtiva(), "LixeiraN": contaLixeira(s.db),
	}
	if len(lista) > 0 && (!HX(r) || q.Get("de") == "") {
		extra["PrimeiroID"] = lista[0].ID
		if revisao, err := s.dadosRevisaoTriagem(lista[0].ID, extra["VoltaURL"].(string)); err == nil {
			extra["PrimeiraRevisao"] = revisao
		}
	}
	if aba == "fila" {
		extra["MaisURL"] = strings.Replace(extra["MaisURL"].(string), "/triagem?", "/fila?", 1)
	}
	return extra, true
}

type tipoOpcao struct {
	Chave, Nome string
	Ativo       bool
}

func resumoTriagem(mostrados, de, total int) string {
	if total == 0 {
		return ""
	}
	if de+mostrados >= total && de == 0 {
		un := "itens"
		if total == 1 {
			un = "item"
		}
		return itoa(total) + " " + un + " · mais importantes primeiro"
	}
	return "Mostrando " + itoa(de+mostrados) + " de " + itoa(total) + " · mais importantes primeiro"
}

// abaLinha é uma aba com contagem para o template.
type abaLinha struct {
	Chave, Rotulo string
	Contagem      int
	Ativa         bool
	Dono          string
}

func abasContagem(novos, fila, aguardando, encalhados, sairam int, aba, dono string) []abaLinha {
	cont := map[string]int{"novos": novos, "fila": fila, "aguardando": aguardando, "encalhados": encalhados, "sairam": sairam}
	nomes := [][2]string{{"novos", "Novos"}, {"fila", "Fila"}, {"aguardando", "Aguardando"}, {"encalhados", "Encalhados"}, {"sairam", "Saíram"}}
	out := make([]abaLinha, 0, len(nomes))
	for _, n := range nomes {
		out = append(out, abaLinha{Chave: n[0], Rotulo: n[1], Contagem: cont[n[0]], Ativa: n[0] == aba, Dono: dono})
	}
	return out
}

func resumoAba(aba string, n int) string {
	if n == 0 {
		return ""
	}
	un := "itens"
	if n == 1 {
		un = "item"
	}
	_ = aba
	return itoa(n) + " " + un + " · ordem por score"
}

// frescorDetalhe mostra as últimas capturas por fonte e lista.
// O indicador no topo continua usando o resumo no title.
func (s *Servidor) frescorDetalhe(w http.ResponseWriter, r *http.Request) {
	s.render(w, "frescor.html", base{Titulo: "Frescor"}, map[string]any{
		"Selos":    s.selosFrescor(),
		"Capturas": s.ultimasCapturas(),
	})
}

func (s *Servidor) itemEstado(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	estado := r.FormValue("estado")
	ate := r.FormValue("aguardando_ate")
	quem := r.FormValue("aguardando_quem")
	if err := rep.MudarEstado(id, estado, "usuario", "{}", ate, quem); err != nil {
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não foi possível mudar o estado", err.Error()+".")
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.respostaEstado(w, r, rep, id)
}

// respostaEstado é a resposta comum a mudar estado e delegar: o endereço de
// desfazer e, em HTMX, as abas da Entrada atualizadas; sem JS, volta.
func (s *Servidor) respostaEstado(w http.ResponseWriter, r *http.Request, rep *itens.Repositorio, id int64) {
	if ev := rep.UltimaMudanca(id); ev != 0 {
		w.Header().Set("X-Desfazer", fmt.Sprintf("/item/%d/desfazer?evento=%d", id, ev))
	}
	if HX(r) {
		aba := r.URL.Query().Get("aba")
		dono := r.URL.Query().Get("dono")
		if aba == "" {
			aba = "fila"
		}
		if dono == "" {
			dono = "todos"
		}
		novos, fila, aguardando, encalhados := rep.ContarAbas()
		sairam := rep.ContarSairam()
		extra := map[string]any{"Abas": abasContagem(novos, fila, aguardando, encalhados, sairam, aba, dono), "LixeiraN": contaLixeira(s.db)}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<nav class="seg-v2" id="abas" aria-label="O que mostrar" hx-swap-oob="outerHTML">`))
		if err := s.tpls.ExecuteTemplate(w, "abas-triagem", extra); err != nil {
			s.erro(w, err)
			return
		}
		w.Write([]byte(`</nav>`))
		return
	}
	http.Redirect(w, r, voltaSegura(r, "/item/"+itoa(int(id))), http.StatusSeeOther)
}

// voltaSegura devolve o campo "volta" do formulário se for um caminho local
// (começa com uma barra só); senão, o padrão. Evita redirecionar para fora.
func voltaSegura(r *http.Request, padrao string) string {
	v := r.FormValue("volta")
	if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") && !strings.ContainsAny(v, "\\\r\n") {
		return v
	}
	return padrao
}

func (s *Servidor) itensEstadoLote(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	estado := r.FormValue("estado")
	var falhas int
	for _, sid := range r.Form["id"] {
		id, err := strconv.ParseInt(sid, 10, 64)
		if err != nil {
			falhas++
			continue
		}
		if err := rep.MudarEstado(id, estado, "usuario", "{}", "", ""); err != nil {
			falhas++
		}
	}
	if !HX(r) {
		volta := r.FormValue("volta")
		if !strings.HasPrefix(volta, "/triagem") {
			volta = "/triagem"
		}
		http.Redirect(w, r, volta, http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if falhas > 0 {
		w.Write([]byte("Alguns itens não mudaram (" + itoa(falhas) + "). Recarregue a página."))
		return
	}
	w.Write([]byte("Estados atualizados."))
}

func (s *Servidor) itemPrazo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	// Os atalhos (Hoje, Amanhã…, Tirar o prazo) vêm em "atalho" e valem
	// sobre o campo de data, que segue no mesmo formulário com o valor antigo.
	prazo := strings.TrimSpace(r.PostFormValue("prazo"))
	if v, ok := r.PostForm["atalho"]; ok && len(v) > 0 {
		prazo = strings.TrimSpace(v[0])
	}
	if prazo != "" {
		if _, err := time.Parse("2006-01-02", prazo); err != nil {
			s.paginaErro(w, http.StatusBadRequest, "Prazo inválido", "Use a data no formato AAAA-MM-DD, ou deixe vazio para tirar o prazo.")
			return
		}
	}
	if err := rep.EditarPrazo(id, prazo); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !HX(r) {
		http.Redirect(w, r, "/item/"+itoa(int(id)), http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Prazo atualizado.</span>"))
}

func (s *Servidor) itemProjeto(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	raw := strings.TrimSpace(r.FormValue("projeto_id"))
	var pid *int64
	if raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			http.Error(w, "Projeto não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
			return
		}
		pid = &v
	}
	rep := itens.Novo(s.db)
	if err := rep.EditarProjeto(id, pid); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !HX(r) {
		http.Redirect(w, r, voltaSegura(r, "/item/"+itoa(int(id))), http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "menu-proj", s.menuDoItem(id)); err != nil {
		s.erro(w, err)
	}
}

func (s *Servidor) itemPronto(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	if err := rep.EditarProntoQuando(id, strings.TrimSpace(r.FormValue("pronto_quando"))); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if HX(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<form class="secao" hx-post="/item/` + itoa(int(id)) + `/pronto" hx-target="this" hx-swap="outerHTML"><h2>Pronto quando</h2><input class="largo" name="pronto_quando" value="` + templateEscape(strings.TrimSpace(r.FormValue("pronto_quando"))) + `" maxlength="200"><div class="form-linha"><button class="btn" type="submit">Salvar</button><span class="confirma mostra">Salvo.</span></div></form>`))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Salvo.</span>"))
}

func (s *Servidor) itemDetalhe(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Endereço inválido", "O número do item não é válido.")
		return
	}
	rep := itens.Novo(s.db)
	it, err := rep.Obter(id)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	hist := s.historico(id)
	emails, emailsTotal := s.emailsDoItem(id)
	feriados, _ := dados.CarregarFeriados(s.db)
	prazoTexto, prazoClasse := prazoFolha(it.Prazo, dados.Hoje(), feriados)
	fatores := fatoresDe(it.ScoreDetalhe)
	maxPts := 1.0
	for _, f := range fatores {
		if f.Pts > maxPts {
			maxPts = f.Pts
		}
	}
	var naFolha bool
	_ = s.db.QueryRow(`SELECT COUNT(*) > 0 FROM escolha WHERE item_id = ? AND data = ? AND resultado IS NULL`, id, dados.Hoje()).Scan(&naFolha)
	d := map[string]any{
		"Item": it, "Historico": hist, "Emails": emails,
		"Detalhe": detalheDe(it.ScoreDetalhe), "Resumo": it.Resumo,
		"NaFonte": rotulosExtra(it.Extra), "AbrirSistema": linkSistema(it),
		"SaiuEm":  saiuEm(it.SaiuDaFonte),
		"Fatores": fatores, "MaxPts": maxPts,
		"PrazoTexto": prazoTexto, "PrazoClasse": prazoClasse, "NaFolha": naFolha,
		"TipoNome": nomeTipoItem(it.Tipo), "CSRF": s.csrf,
		"Acoes": acoesEstado(it.Estado), "PodeAguardar": itens.PodeIr(it.Estado, "aguardando"),
		"Projetos": s.opcoesProjeto(it.ProjetoID), "PrazoValor": it.Prazo,
		"EmailsOcultos": emailsTotal - len(emails), "EmailsTotal": emailsTotal,
		"Aberto": itens.Aberto(it.Estado), "Hoje": dados.Hoje(), "MenuProj": s.menuDoItem(id), "Sug": s.sugestaoDoItem(id), "IALigada": s.ia.Ativa(),
		"PorHabito":    it.ProjetoID != nil && memoria.LigadoPorHabito(s.db, id),
		"AtalhosPrazo": atalhosPrazo(dados.Hoje(), feriados),
	}
	switch r.URL.Query().Get("fora_do_dia") {
	case "fechado":
		d["ForaDoDia"] = "Item criado, mas não entrou no dia: o dia de hoje já foi fechado. Ele ficou na fila."
	case "sem_dia":
		d["ForaDoDia"] = "Item criado, mas não entrou no dia: o dia de hoje ainda não foi aberto. Abra o dia no Hoje e marque este item; até lá ele fica na fila."
	case "cheio":
		d["ForaDoDia"] = "Item criado, mas não entrou no dia: a folha já tem 6 linhas em aberto. Conclua ou troque uma para pô-lo no dia."
	case "erro":
		d["ForaDoDia"] = "Item criado, mas não foi possível pô-lo no dia. Tente de novo pela folha do Hoje."
	}
	if r.URL.Query().Get("painel") == "1" {
		// Painel lateral: o mesmo conteúdo, sem a moldura.
		d["Painel"] = true
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := s.tpls.ExecuteTemplate(w, "item-corpo", d); err != nil {
			s.erro(w, err)
		}
		return
	}
	s.render(w, "item.html", base{Titulo: it.Titulo}, d)
}

// atalhoPrazo é um botão de data pronta no popover de prazo.
type atalhoPrazo struct{ Rotulo, Data string }

// atalhosPrazo calcula as datas dos atalhos: hoje, amanhã, próxima sexta e +5 dias úteis.
func atalhosPrazo(hoje string, feriados map[string]bool) []atalhoPrazo {
	t, err := time.Parse("2006-01-02", hoje)
	if err != nil {
		return nil
	}
	sexta := t.AddDate(0, 0, (int(time.Friday)-int(t.Weekday())+7)%7)
	if !sexta.After(t) {
		sexta = sexta.AddDate(0, 0, 7)
	}
	return []atalhoPrazo{
		{"Hoje", hoje},
		{"Amanhã", t.AddDate(0, 0, 1).Format("2006-01-02")},
		{"Sexta", sexta.Format("2006-01-02")},
		{"+5 dias úteis", dados.SomarDiasUteis(hoje, 5, feriados)},
	}
}

type acaoEstado struct {
	Estado, Rotulo string
	Principal      bool
}

// acoesEstado lista os botões de estado que a máquina de estados aceita agora.
// "no_foco" fica de fora: quem põe e tira do foco é a folha do dia.
func acoesEstado(estado string) []acaoEstado {
	var out []acaoEstado
	rotulos := []acaoEstado{
		{"triado", "Pôr na fila", true}, {"concluido", "Concluir", true}, {"descartado", "Descartar", false},
	}
	for _, a := range rotulos {
		if !itens.PodeIr(estado, a.Estado) {
			continue
		}
		if a.Estado == "triado" && estado != "novo" {
			a.Rotulo, a.Principal = "Reabrir na fila", false
			if estado == "aguardando" {
				a.Rotulo = "Voltar para a fila"
			}
			if estado == "no_foco" {
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

type opcaoProjeto struct {
	ID    int64
	Nome  string
	Atual bool
}

func (s *Servidor) opcoesProjeto(atual *int64) []opcaoProjeto {
	lista, err := projetos.Novo(s.db).Listar()
	if err != nil {
		return nil
	}
	var out []opcaoProjeto
	for _, p := range lista {
		out = append(out, opcaoProjeto{ID: p.ID, Nome: p.Nome, Atual: atual != nil && *atual == p.ID})
	}
	return out
}

// fatorLinha é um fator do score para a tela do item.
type fatorLinha struct {
	Rotulo string
	Pts    float64
	Txt    string
}

// fatoresDe extrai prazo, solicitante, parado e tipo do detalhe, só com Txt.
func fatoresDe(raw string) []fatorLinha {
	var d itens.Detalhe
	if raw != "" {
		_ = jsonUnmarshal(raw, &d)
	}
	comps := []struct {
		rotulo string
		c      itens.DetalheComp
	}{
		{"Prazo", d.Prazo}, {"Solicitante", d.Solicitante}, {"Parado", d.Parado}, {"Tipo", d.Tipo}, {"IA", d.SinalIA}, {"Hábito", d.Habito},
	}
	var out []fatorLinha
	for _, c := range comps {
		if c.c.Txt == "" {
			continue
		}
		out = append(out, fatorLinha{Rotulo: c.rotulo, Pts: c.c.Pts, Txt: c.c.Txt})
	}
	return out
}

// rotulosExtra traduz as chaves do extra (10.x) para rótulos em português,
// pulando prazo_manual (10.6).
func rotulosExtra(raw string) []extraLinha {
	if strings.TrimSpace(raw) == "" || strings.TrimSpace(raw) == "{}" {
		return nil
	}
	var m map[string]any
	if err := jsonUnmarshal(raw, &m); err != nil {
		return nil
	}
	rotulos := map[string]string{
		"cod_pendencia": "cód. pendência", "local": "local",
		"finalidade": "finalidade", "situacao": "situação",
		"dias_no_local": "dias no local", "iid": "iid",
		"processo": "processo", "categoria": "categoria",
		"atividade": "atividade", "prioridade_icone": "prioridade (ícone)",
		"area": "área", "email": "e-mail", "telefone": "telefone",
		"sistemas": "sistemas", "prioridade": "prioridade",
		"servico": "serviço", "detalhe_em": "detalhe em",
		"prazo_origem": "prazo (origem)",
	}
	ordem := []string{"cod_pendencia", "local", "finalidade", "situacao", "dias_no_local",
		"iid", "processo", "categoria", "atividade", "prioridade_icone",
		"prioridade", "servico", "solicitante", "area", "email", "telefone",
		"sistemas", "detalhe_em", "prazo_origem"}
	var out []extraLinha
	for _, k := range ordem {
		v, ok := m[k]
		if !ok {
			continue
		}
		texto := textoExtra(v)
		if texto == "" {
			continue
		}
		out = append(out, extraLinha{Rotulo: rotulos[k], Valor: texto})
	}
	for k, v := range m {
		if _, conhecido := rotulos[k]; conhecido {
			continue
		}
		if k == "prazo_manual" {
			continue
		}
		if texto := textoExtra(v); texto != "" {
			out = append(out, extraLinha{Rotulo: k, Valor: texto})
		}
	}
	return out
}

type extraLinha struct {
	Rotulo, Valor string
}

func textoExtra(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var partes []string
		for _, p := range t {
			if s, ok := p.(string); ok && s != "" {
				partes = append(partes, s)
			}
		}
		return strings.Join(partes, ", ")
	case float64:
		return itoa(int(t))
	case bool:
		if t {
			return "sim"
		}
		return "não"
	default:
		return ""
	}
}

// linkSistema monta o "Abrir no sistema" (12): protocolo no eProtocolo,
// chamado na URL de detalhe (6.5). Vazio quando não se aplica.
func linkSistema(it *itens.Item) string {
	extras := map[string]any{}
	_ = jsonUnmarshal(it.Extra, &extras)
	switch it.Tipo {
	case "protocolo":
		num := textoExtra(extras["numero"])
		if num == "" {
			num = it.Referencia
		}
		digitos := ""
		for _, r := range num {
			if r >= '0' && r <= '9' {
				digitos += string(r)
			}
		}
		if digitos == "" {
			digitos = it.Referencia
		}
		if digitos == "" {
			return ""
		}
		return "https://www.eprotocolo.pr.gov.br/spiweb/consultarProtocoloDigital.do?action=pesquisar&numeroProtocolo=" + digitos
	case "chamado":
		iid := textoExtra(extras["iid"])
		if iid == "" {
			return ""
		}
		return "https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=" + iid + "&activity_id=984"
	}
	return ""
}

// saiuEm formata saiu_da_fonte (RFC 3339) como dd/mm.
func saiuEm(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if t, err := timeParse(raw); err == nil {
		return t.Format("02/01")
	}
	if len(raw) >= 10 {
		return raw[8:10] + "/" + raw[5:7]
	}
	return raw
}

func (s *Servidor) itemNovo(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	tipo := r.FormValue("tipo")
	if tipo == "" {
		tipo = "reuniao"
	}
	id, err := rep.CriarManual(tipo, r.FormValue("titulo"), nil)
	if err != nil {
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não foi possível criar o item", err.Error()+".")
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	foraDoDia := ""
	if r.FormValue("por_no_dia") == "1" {
		// "Já pôr no dia" no diálogo Novo: a regra da folha decide se cabe.
		// Se não couber, o item fica criado e a página dele diz por quê.
		fr := foco.Novo(s.db)
		err := fr.Adicionar(hojeLocal(), id)
		if err == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		switch {
		case fr.DiaFechado(hojeLocal()):
			foraDoDia = "fechado"
		case !fr.DiaAberto(hojeLocal()):
			foraDoDia = "sem_dia"
		case strings.Contains(err.Error(), "6 linhas"):
			foraDoDia = "cheio"
		default:
			foraDoDia = "erro"
		}
	}
	if !HX(r) {
		destino := "/item/" + itoa(int(id))
		if foraDoDia != "" {
			destino += "?fora_do_dia=" + foraDoDia
		}
		http.Redirect(w, r, destino, http.StatusSeeOther)
		return
	}
	w.Header().Set("HX-Redirect", "/triagem")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Servidor) notaColada(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	id, err := rep.ColarNota(r.FormValue("texto"))
	if err != nil {
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não foi possível guardar a nota", err.Error()+".")
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !HX(r) {
		http.Redirect(w, r, "/item/"+itoa(int(id)), http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>Nota guardada (<a href=\"/item/" + itoa(int(id)) + "\">abrir</a>).</p>"))
}

func (s *Servidor) busca(w http.ResponseWriter, r *http.Request) {
	termo := strings.TrimSpace(r.URL.Query().Get("q"))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if termo == "" {
		return
	}
	if r.URL.Query().Get("formato") == "paleta" {
		s.buscaPaleta(w, termo)
		return
	}
	rep := itens.Novo(s.db)
	lista, err := rep.Buscar(termo, 20)
	if err != nil {
		s.erro(w, err)
		return
	}
	if len(lista) == 0 {
		w.Write([]byte(`<p class="mudo">Nenhum item aberto com “` + templateEscape(termo) + `”.</p>`))
		return
	}
	abrir := r.URL.Query().Get("para") == "abrir"
	var b strings.Builder
	b.WriteString(`<ul class="lista sug">`)
	for _, it := range lista {
		id := itoa(int(it.ID))
		if abrir {
			// Na tela de abrir o dia o resultado é uma linha marcável como as sugestões.
			b.WriteString(`<li class="item"><label class="linha"><input type="checkbox" name="id" value="` + id + `" data-titulo="` + templateEscape(it.Titulo) + `" data-tipo="` + templateEscape(nomeTipoItem(it.Tipo)) + `"><span class="mag m0"></span><span class="t">` + templateEscape(it.Titulo) + `</span><div class="sob"><span class="tipo">` + templateEscape(nomeTipoItem(it.Tipo)) + `</span></div></label></li>`)
			continue
		}
		b.WriteString(`<li class="item"><div class="in"><div class="linha"><span></span><span class="t"><a href="/item/` + id + `">` + templateEscape(it.Titulo) + `</a></span><div class="sob"><span class="tipo">` + templateEscape(nomeTipoItem(it.Tipo)) + `</span></div></div></div></li>`)
	}
	b.WriteString(`</ul>`)
	w.Write([]byte(b.String()))
}

func (s *Servidor) historico(itemID int64) []eventoLinha {
	rows, err := s.db.Query(`SELECT em, tipo, COALESCE(de,''), COALESCE(para,''), origem FROM evento WHERE item_id = ? ORDER BY id`, itemID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []eventoLinha
	for rows.Next() {
		var e eventoLinha
		rows.Scan(&e.Em, &e.Tipo, &e.De, &e.Para, &e.Origem)
		out = append(out, e)
	}
	return out
}

type eventoLinha struct {
	Em, Tipo, De, Para, Origem string
}

type emailLinha struct {
	Assunto, De, Data, Corpo string
}

// emailsRecentes é quantos e-mails de uma conversa a tela do item mostra.
const emailsRecentes = 5

// emailsDoItem devolve os e-mails mais recentes da conversa (em ordem de data)
// e o total, para a tela avisar quando esconde os mais antigos.
func (s *Servidor) emailsDoItem(itemID int64) ([]emailLinha, int) {
	var total int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM item_email WHERE item_id = ?`, itemID).Scan(&total)
	rows, err := s.db.Query(`SELECT e.assunto, e.de, e.data, e.corpo_texto FROM email e
		JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = ? ORDER BY e.data DESC LIMIT ?`, itemID, emailsRecentes)
	if err != nil {
		return nil, 0
	}
	defer rows.Close()
	var out []emailLinha
	for rows.Next() {
		var e emailLinha
		rows.Scan(&e.Assunto, &e.De, &e.Data, &e.Corpo)
		out = append(out, e)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, total
}

func templateEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;")
	return r.Replace(s)
}

func jsonUnmarshal(raw string, v any) error {
	return json.Unmarshal([]byte(raw), v)
}

func timeParse(raw string) (time.Time, error) {
	return time.Parse(time.RFC3339, raw)
}

func detalheDe(raw string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, comp := range []string{"prazo", "solicitante", "parado", "tipo"} {
		marca := `"` + comp + `":{"v":`
		i := strings.Index(raw, marca)
		if i < 0 {
			continue
		}
		resto := raw[i+len(marca):]
		var v, pts float64
		fmt.Sscanf(resto, "%f", &v)
		if j := strings.Index(resto, `"pts":`); j >= 0 {
			fmt.Sscanf(resto[j+6:], "%f", &pts)
		}
		txt := ""
		if j := strings.Index(resto, `"txt":"`); j >= 0 {
			if fim := strings.Index(resto[j+7:], `"`); fim >= 0 {
				txt = resto[j+7 : j+7+fim]
			}
		}
		out[comp] = map[string]string{"Txt": txt, "Pts": fmt.Sprintf("%.0f", pts)}
	}
	return out
}

var _ = sql.ErrNoRows

// opPaleta é um resultado da paleta Ctrl K.
type opPaleta struct {
	Href, Titulo, Lado, Icone, Cor string
	Painel                         bool
}

// buscaPaleta devolve os grupos Itens, Projetos e Documentos da paleta, até 6 de cada.
func (s *Servidor) buscaPaleta(w http.ResponseWriter, termo string) {
	var itensP, projetosP, docsP []opPaleta
	if lista, err := itens.Novo(s.db).Buscar(termo, 6); err == nil {
		for _, it := range lista {
			icone := map[string]string{"email": "email", "protocolo": "protocolo", "chamado": "workflow"}[it.Tipo]
			if icone == "" {
				icone = "documento"
			}
			lado := it.Referencia
			if lado == "" {
				lado = nomeTipoItem(it.Tipo)
			}
			itensP = append(itensP, opPaleta{Href: "/item/" + itoa(int(it.ID)), Titulo: it.Titulo, Lado: lado, Icone: icone, Painel: true})
		}
	}
	if rows, err := s.db.Query(`SELECT id, nome, cor, estado FROM projeto WHERE nome LIKE '%' || ? || '%' ESCAPE '\' ORDER BY estado = 'ativo' DESC, atualizado_em DESC LIMIT 6`, escaparLike(termo)); err == nil {
		for rows.Next() {
			var id int64
			var nome, cor, estado string
			if rows.Scan(&id, &nome, &cor, &estado) == nil {
				projetosP = append(projetosP, opPaleta{Href: "/projetos/" + itoa(int(id)), Titulo: nome, Lado: estado, Cor: cor})
			}
		}
		rows.Close()
	}
	if trechos, err := biblioteca.Buscar(s.db, termo, "", 12); err == nil {
		vistos := map[int64]bool{}
		for _, t := range trechos {
			if vistos[t.DocumentoID] || len(docsP) == 6 {
				continue
			}
			vistos[t.DocumentoID] = true
			docsP = append(docsP, opPaleta{Href: "/biblioteca/" + itoa(int(t.DocumentoID)), Titulo: t.Titulo, Lado: t.Secao, Icone: "documento"})
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "paleta-resultados", map[string]any{"Itens": itensP, "Projetos": projetosP, "Documentos": docsP, "Termo": termo}); err != nil {
		s.erro(w, err)
	}
}

// escaparLike protege % e _ de um termo usado em LIKE com ESCAPE '\'.
func escaparLike(t string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(t)
}

// itemDesfazer volta a última mudança de estado do item (aviso "Desfazer").
func (s *Servidor) itemDesfazer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	ev, err := strconv.ParseInt(r.URL.Query().Get("evento"), 10, 64)
	if err != nil {
		http.Error(w, "Mudança não reconhecida. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := itens.Novo(s.db).Desfazer(id, ev); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// itemDelegar passa o item para outra pessoa (spec-delegacao-assistente.md 2.2).
func (s *Servidor) itemDelegar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	cobrar := r.FormValue("cobrar_em")
	if cobrar == "outra" {
		cobrar = r.FormValue("cobrar_data")
	}
	rep := itens.Novo(s.db)
	if err := rep.Delegar(id, r.FormValue("quem"), cobrar, r.FormValue("nota")); err != nil {
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não foi possível delegar", err.Error()+".")
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.respostaEstado(w, r, rep, id)
}
