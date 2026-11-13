package web

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
	"tars/internal/projetos"
)

func (s *Servidor) rotas() {
	s.Mux.HandleFunc("GET /static/", s.servirEstatico)
	s.Mux.HandleFunc("POST /captura", s.capturaReceber)
	s.Mux.HandleFunc("GET /captura/pendentes", s.capturaPendentes)
	s.Mux.HandleFunc("GET /faxina", s.faxinaTela)
	s.Mux.HandleFunc("POST /faxina/foco", s.faxinaFoco)
	s.Mux.HandleFunc("POST /faxina/descartar", s.faxinaDescartar)
	s.Mux.HandleFunc("POST /config/extensao", s.configExtensao)
	s.Mux.HandleFunc("POST /config/extensao/token", s.configExtensaoToken)
	s.Mux.HandleFunc("GET /", s.hoje)
	s.Mux.HandleFunc("GET /frescor", s.frescorDetalhe)
	s.Mux.HandleFunc("GET /triagem", s.triagem)
	s.Mux.HandleFunc("POST /item/{id}/estado", s.itemEstado)
	s.Mux.HandleFunc("POST /itens/estado", s.itensEstadoLote)
	s.Mux.HandleFunc("POST /item/{id}/prazo", s.itemPrazo)
	s.Mux.HandleFunc("POST /item/{id}/projeto", s.itemProjeto)
	s.Mux.HandleFunc("POST /item/{id}/pronto", s.itemPronto)
	s.Mux.HandleFunc("GET /item/{id}", s.itemDetalhe)
	s.Mux.HandleFunc("POST /item/novo", s.itemNovo)
	s.Mux.HandleFunc("POST /nota", s.notaColada)
	s.Mux.HandleFunc("GET /busca", s.busca)
	s.Mux.HandleFunc("GET /projetos", s.projetosLista)
	s.Mux.HandleFunc("POST /projetos", s.projetoCriar)
	s.Mux.HandleFunc("GET /projetos/{id}", s.projetoDetalhe)
	s.Mux.HandleFunc("POST /projetos/{id}", s.projetoEditar)
	s.Mux.HandleFunc("POST /projetos/{id}/tarefas", s.tarefaCriar)
	s.Mux.HandleFunc("POST /tarefas/{id}/subir", s.tarefaSubir)
	s.Mux.HandleFunc("POST /tarefas/{id}/descer", s.tarefaDescer)
	s.Mux.HandleFunc("GET /config", s.configTela)
	s.Mux.HandleFunc("GET /fechamento", s.fechamentoTela)

	s.Mux.HandleFunc("POST /dia/abrir", s.diaAbrir)
	s.Mux.HandleFunc("POST /escolha/{id}/feito", s.escolhaFeito)
	s.Mux.HandleFunc("POST /escolha/{id}/trocar", s.escolhaTrocar)
	s.Mux.HandleFunc("POST /dia/adicionar", s.diaAdicionar)
	s.Mux.HandleFunc("POST /fechamento/{id}", s.fechamentoResolver)
	s.Mux.HandleFunc("POST /dia/fechar", s.diaFechar)
	s.Mux.HandleFunc("POST /config/imap", s.configImap)
	s.Mux.HandleFunc("POST /config/imap/testar", s.configImapTestar)
	s.Mux.HandleFunc("POST /config/notas", s.configNotas)
	s.Mux.HandleFunc("POST /config/geral", s.configGeral)
	s.Mux.HandleFunc("POST /config/feriados", s.configFeriado)
	s.Mux.HandleFunc("POST /config/pesos", s.configPesos)
	s.Mux.HandleFunc("POST /config/foco", s.configFoco)
	s.Mux.HandleFunc("POST /config/silencio", s.configSilencio)
	s.Mux.HandleFunc("POST /config/solicitantes", s.configSolicitantes)
	s.Mux.HandleFunc("POST /config/ignorar", s.configIgnorar)
	s.Mux.HandleFunc("POST /config/categorias", s.configCategorias)
	s.Mux.HandleFunc("POST /sync", s.syncAgora)
}

func (s *Servidor) triagem(w http.ResponseWriter, r *http.Request) {
	aba := r.URL.Query().Get("aba")
	if aba == "" {
		aba = "fila"
	}
	dono := r.URL.Query().Get("dono")
	if dono == "" {
		dono = "todos"
	}
	rep := itens.Novo(s.db)
	lista, err := rep.ListarAbaDono(aba, dono)
	if err != nil {
		s.erro(w, err)
		return
	}
	novos, fila, aguardando, encalhados := rep.ContarAbas()
	sairam := rep.ContarSairam()
	abasVisao := abasContagem(novos, fila, aguardando, encalhados, sairam, aba, dono)
	extra := map[string]any{
		"Aba": aba, "Dono": dono, "Itens": visaoLinhas(s.db, lista),
		"Novos": novos, "Fila": fila, "Aguardando": aguardando, "Encalhados": encalhados,
		"Sairam": sairam, "CSRF": s.csrf, "Abas": abasVisao,
		"Resumo": resumoAba(aba, len(lista)),
	}
	if HX(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<div class="abas" id="abas" hx-swap-oob="outerHTML">`))
		if err := s.tpls.ExecuteTemplate(w, "abas", extra); err != nil {
			s.erro(w, err)
			return
		}
		w.Write([]byte(`</div>`))
		return
	}
	s.render(w, "triagem.html", base{Titulo: "Triagem"}, extra)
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

// frescorDetalhe devolve o detalhe por lista (para o title do indicador).
func (s *Servidor) frescorDetalhe(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(s.detalheFrescor()))
}

func (s *Servidor) itemEstado(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "item inválido", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	estado := r.FormValue("estado")
	ate := r.FormValue("aguardando_ate")
	quem := r.FormValue("aguardando_quem")
	if err := rep.MudarEstado(id, estado, "usuario", "{}", ate, quem); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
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
		extra := map[string]any{"Abas": abasContagem(novos, fila, aguardando, encalhados, sairam, aba, dono)}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<div class="abas" id="abas" hx-swap-oob="outerHTML">`))
		if err := s.tpls.ExecuteTemplate(w, "abas", extra); err != nil {
			s.erro(w, err)
			return
		}
		w.Write([]byte(`</div>`))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<div>Estado atualizado.</div>"))
}

func (s *Servidor) itensEstadoLote(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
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
		http.Error(w, "item inválido", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	if err := rep.EditarPrazo(id, strings.TrimSpace(r.FormValue("prazo"))); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Prazo atualizado.</span>"))
}

func (s *Servidor) itemProjeto(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "item inválido", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	raw := strings.TrimSpace(r.FormValue("projeto_id"))
	var pid *int64
	if raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			http.Error(w, "projeto inválido", http.StatusBadRequest)
			return
		}
		pid = &v
	}
	rep := itens.Novo(s.db)
	if err := rep.EditarProjeto(id, pid); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Projeto atualizado.</span>"))
}

func (s *Servidor) itemPronto(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "item inválido", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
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
		http.Error(w, "item inválido", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	it, err := rep.Obter(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	hist := s.historico(id)
	emails := s.emailsDoItem(id)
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
	s.render(w, "item.html", base{Titulo: it.Titulo}, map[string]any{
		"Item": it, "Historico": hist, "Emails": emails,
		"Detalhe": detalheDe(it.ScoreDetalhe), "Resumo": it.Resumo,
		"NaFonte": rotulosExtra(it.Extra), "AbrirSistema": linkSistema(it),
		"SaiuEm":  saiuEm(it.SaiuDaFonte),
		"Fatores": fatores, "MaxPts": maxPts,
		"PrazoTexto": prazoTexto, "PrazoClasse": prazoClasse, "NaFolha": naFolha,
		"TipoNome": nomeTipoItem(it.Tipo),
	})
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
		{"Prazo", d.Prazo}, {"Solicitante", d.Solicitante}, {"Parado", d.Parado}, {"Tipo", d.Tipo},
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
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	tipo := r.FormValue("tipo")
	if tipo == "" {
		tipo = "reuniao"
	}
	if _, err := rep.CriarManual(tipo, r.FormValue("titulo"), nil); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("HX-Redirect", "/triagem")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Servidor) notaColada(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	id, err := rep.ColarNota(r.FormValue("texto"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>Nota guardada (<a href=\"/item/" + itoa(int(id)) + "\">abrir</a>).</p>"))
}

func (s *Servidor) busca(w http.ResponseWriter, r *http.Request) {
	rep := itens.Novo(s.db)
	lista, err := rep.Buscar(r.URL.Query().Get("q"), 20)
	if err != nil {
		s.erro(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for _, it := range lista {
		w.Write([]byte("<div><a href=\"/item/" + itoa(int(it.ID)) + "\">" + templateEscape(it.Titulo) + "</a></div>"))
	}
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

func (s *Servidor) emailsDoItem(itemID int64) []emailLinha {
	rows, err := s.db.Query(`SELECT e.assunto, e.de, e.data, e.corpo_texto FROM email e
		JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = ? ORDER BY e.data`, itemID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []emailLinha
	for rows.Next() {
		var e emailLinha
		rows.Scan(&e.Assunto, &e.De, &e.Data, &e.Corpo)
		out = append(out, e)
	}
	return out
}

func (s *Servidor) projetosLista(w http.ResponseWriter, r *http.Request) {
	rep := projetos.Novo(s.db)
	lista, err := rep.Listar()
	if err != nil {
		s.erro(w, err)
		return
	}
	s.render(w, "projetos.html", base{Titulo: "Projetos"}, map[string]any{
		"Projetos": lista, "CSRF": s.csrf,
	})
}

func (s *Servidor) projetoCriar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := projetos.Novo(s.db)
	id, err := rep.Criar(r.FormValue("nome"), r.FormValue("descricao"), "", "")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("HX-Redirect", "/projetos/"+itoa(int(id)))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Servidor) projetoDetalhe(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "projeto inválido", http.StatusBadRequest)
		return
	}
	rep := projetos.Novo(s.db)
	p, err := rep.Obter(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	tarefas := s.tarefasDoProjeto(id)
	s.render(w, "projeto.html", base{Titulo: p.Nome}, map[string]any{
		"Mensagem": p.Descricao, "Projeto": p, "Tarefas": tarefas, "Cores": projetos.Cores, "CSRF": s.csrf,
	})
}

func (s *Servidor) tarefasDoProjeto(projetoID int64) []itens.LinhaFila {
	rows, err := s.db.Query(`SELECT `+itens.Colunas()+` FROM item WHERE projeto_id = ? AND tipo = 'tarefa' ORDER BY ordem`, projetoID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []itens.LinhaFila
	for rows.Next() {
		l, err := itens.Escanear(rows)
		if err != nil {
			return out
		}
		out = append(out, l)
	}
	return out
}

func (s *Servidor) projetoEditar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "projeto inválido", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := projetos.Novo(s.db)
	p, err := rep.Obter(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	nome := r.FormValue("nome")
	if nome == "" {
		nome = p.Nome
	}
	desc := r.FormValue("descricao")
	if desc == "" && p.Descricao != "" {
		desc = p.Descricao
	}
	cor := r.FormValue("cor")
	if cor == "" {
		cor = p.Cor
	}
	estado := r.FormValue("estado")
	if estado == "" {
		estado = p.Estado
	}
	prazo := r.FormValue("prazo")
	if prazo == "" {
		prazo = p.Prazo
	}
	if estado == "concluido" && p.Estado != "concluido" {
		if err := rep.ConcluirComDescarte(id, r.FormValue("descartar") == "1"); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<span>Projeto concluído.</span>"))
		return
	}
	if err := rep.Atualizar(id, nome, desc, cor, estado, prazo); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Projeto atualizado.</span>"))
}

func (s *Servidor) tarefaCriar(w http.ResponseWriter, r *http.Request) {
	projetoID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "projeto inválido", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	if _, err := rep.CriarTarefa(projetoID, r.FormValue("titulo"), r.FormValue("prazo"), r.FormValue("pronto_quando")); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Tarefa criada.</span>"))
}

func (s *Servidor) tarefaSubir(w http.ResponseWriter, r *http.Request) {
	s.tarefaMover(w, r, -1)
}

func (s *Servidor) tarefaDescer(w http.ResponseWriter, r *http.Request) {
	s.tarefaMover(w, r, 1)
}

func (s *Servidor) tarefaMover(w http.ResponseWriter, r *http.Request, dir int) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "tarefa inválida", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	if err := rep.TrocarOrdem(id, dir); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<span>Ordem atualizada.</span>"))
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
