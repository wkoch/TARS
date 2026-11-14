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

	"tars/internal/dados"
	"tars/internal/ia"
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
	s.Mux.HandleFunc("POST /item/{id}/projeto/novo", s.itemProjetoNovo)
	s.Mux.HandleFunc("POST /itens/projeto", s.itensProjetoLote)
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
	s.Mux.HandleFunc("GET /trabalho", s.trabalhoTela)
	s.Mux.HandleFunc("POST /trabalho/{id}/feito", s.trabalhoFeito)
	s.Mux.HandleFunc("GET /entrar", s.entrarTela)
	s.Mux.HandleFunc("POST /entrar", s.entrarEnviar)
	s.Mux.HandleFunc("POST /sair", s.sair)
	s.Mux.HandleFunc("POST /config/senha", s.configSenha)
	s.Mux.HandleFunc("POST /item/{id}/sugestao/projeto", s.itemSugestaoProjeto)
	s.Mux.HandleFunc("POST /item/{id}/sugestao/ignorar", s.itemSugestaoIgnorar)
	s.Mux.HandleFunc("POST /item/{id}/sugestao/pedir", s.itemSugestaoPedir)
	s.Mux.HandleFunc("GET /triagem/lixeira", s.lixeiraTela)
	s.Mux.HandleFunc("POST /triagem/lixeira/confirmar", s.lixeiraConfirmar)
	s.Mux.HandleFunc("POST /triagem/lixeira/mover", s.lixeiraMover)
	s.Mux.HandleFunc("POST /config/imap/lixeira", s.configLixeira)
	s.Mux.HandleFunc("POST /config/imap/lixeira/testar", s.configLixeiraTestar)
	s.Mux.HandleFunc("GET /ia/prompts", s.promptsTela)
	s.Mux.HandleFunc("POST /ia/prompts", s.promptSalvar)
	s.Mux.HandleFunc("POST /ia/prompts/previa", s.promptPrevia)
	s.Mux.HandleFunc("POST /ia/prompts/{id}/rodar", s.promptRodar)
	s.Mux.HandleFunc("POST /ia/prompts/{id}/ativo", s.promptAtivo)
	s.Mux.HandleFunc("POST /ia/prompts/{id}/apagar", s.promptApagar)
	s.Mux.HandleFunc("GET /ia/benchmark", s.benchmarkTela)
	s.Mux.HandleFunc("POST /ia/benchmark", s.benchmarkIniciar)
	s.Mux.HandleFunc("GET /ia", s.iaTela)
	s.Mux.HandleFunc("GET /ia/plano", s.planosTela)
	s.Mux.HandleFunc("POST /ia/plano", s.planoPedir)
	s.Mux.HandleFunc("GET /ia/plano/{id}", s.planoTela)
	s.Mux.HandleFunc("POST /ia/plano/{id}/aprovar", s.planoAprovar)
	s.Mux.HandleFunc("POST /ia/plano/{id}/descartar", s.planoDescartar)
	s.Mux.HandleFunc("POST /config/ia", s.configIA)
	s.Mux.HandleFunc("POST /config/ia/testar", s.configIATestar)
	s.Mux.HandleFunc("POST /config/painel", s.configPainel)
	s.Mux.HandleFunc("POST /config/atualizacao", s.configAtualizacao)
	s.Mux.HandleFunc("POST /config/atualizacao/verificar", s.atualizacaoVerificar)
	s.Mux.HandleFunc("POST /config/atualizacao/instalar", s.atualizacaoInstalar)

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
		aba = "fila"
	}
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
		s.paginaErro(w, http.StatusBadRequest, "Filtro inválido", "Essa aba ou esse filtro não existe na Triagem.")
		return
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
	if HX(r) && q.Get("de") != "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := s.tpls.ExecuteTemplate(w, "tri-pagina", extra); err != nil {
			s.erro(w, err)
		}
		return
	}
	s.render(w, "triagem.html", base{Titulo: "Triagem"}, extra)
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
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não deu para mudar o estado", err.Error()+".")
			return
		}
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
		http.Error(w, "item inválido", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := itens.Novo(s.db)
	prazo := strings.TrimSpace(r.FormValue("prazo"))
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
	ia.RegistrarEscolhaProjeto(s.db, id, pid, false)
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
	s.render(w, "item.html", base{Titulo: it.Titulo}, map[string]any{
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
	})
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
		{"triado", "Triar", true}, {"concluido", "Concluir", true}, {"descartado", "Descartar", false},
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
		{"Prazo", d.Prazo}, {"Solicitante", d.Solicitante}, {"Parado", d.Parado}, {"Tipo", d.Tipo}, {"IA", d.SinalIA},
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
	id, err := rep.CriarManual(tipo, r.FormValue("titulo"), nil)
	if err != nil {
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não deu para criar o item", err.Error()+".")
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !HX(r) {
		http.Redirect(w, r, "/item/"+itoa(int(id)), http.StatusSeeOther)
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
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não deu para guardar a nota", err.Error()+".")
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

func (s *Servidor) projetosLista(w http.ResponseWriter, r *http.Request) {
	rep := projetos.Novo(s.db)
	lista, err := rep.Listar()
	if err != nil {
		s.erro(w, err)
		return
	}
	s.render(w, "projetos.html", base{Titulo: "Projetos"}, map[string]any{
		"Projetos": lista, "CSRF": s.csrf, "Cores": projetos.Cores,
	})
}

func (s *Servidor) projetoCriar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	rep := projetos.Novo(s.db)
	if pz := strings.TrimSpace(r.FormValue("prazo")); pz != "" {
		if _, err := time.Parse("2006-01-02", pz); err != nil {
			s.paginaErro(w, http.StatusBadRequest, "Prazo inválido", "Use uma data válida, ou deixe o prazo vazio.")
			return
		}
	}
	id, err := rep.Criar(r.FormValue("nome"), r.FormValue("descricao"), strings.TrimSpace(r.FormValue("cor")), strings.TrimSpace(r.FormValue("prazo")))
	if err != nil {
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não deu para criar o projeto", err.Error()+".")
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !HX(r) {
		http.Redirect(w, r, "/projetos/"+itoa(int(id)), http.StatusSeeOther)
		return
	}
	w.Header().Set("HX-Redirect", "/projetos/"+itoa(int(id)))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Servidor) projetoDetalhe(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Endereço inválido", "O número do projeto não é válido.")
		return
	}
	rep := projetos.Novo(s.db)
	p, err := rep.Obter(id)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	tarefas := s.tarefasVisao(id)
	feitas := 0
	for _, t := range tarefas {
		if t.Feito {
			feitas++
		}
	}
	pct := 0
	if len(tarefas) > 0 {
		pct = feitas * 100 / len(tarefas)
	}
	prazoTexto, prazoClasse := "", ""
	if p.Prazo != "" {
		feriados, _ := dados.CarregarFeriados(s.db)
		prazoTexto, prazoClasse = prazoFolha(p.Prazo, dados.Hoje(), feriados)
	}
	s.render(w, "projeto.html", base{Titulo: p.Nome}, map[string]any{
		"Projeto": p, "Tarefas": tarefas, "Cores": projetos.Cores, "CSRF": s.csrf,
		"Feitas": feitas, "Total": len(tarefas), "Pct": pct,
		"PrazoTexto": prazoTexto, "PrazoClasse": prazoClasse,
		"Volta": "/projetos/" + itoa(int(id)), "Ligados": s.itensLigados(id),
	})
}

// tarefaVisao é uma linha de tarefa na tela do projeto, pronta para o template.
type tarefaVisao struct {
	ID                 int64
	Titulo, Estado     string
	Feito, Aberta      bool
	Prazo, PrazoClasse string
	ProntoQuando       string
	Aguardando         bool
}

func (s *Servidor) tarefasVisao(projetoID int64) []tarefaVisao {
	feriados, _ := dados.CarregarFeriados(s.db)
	hoje := dados.Hoje()
	var out []tarefaVisao
	for _, l := range s.tarefasDoProjeto(projetoID) {
		if l.Estado == "descartado" {
			continue
		}
		t := tarefaVisao{ID: l.ID, Titulo: l.Titulo, Estado: l.Estado, ProntoQuando: l.ProntoQuando,
			Feito: l.Estado == "concluido", Aberta: itens.Aberto(l.Estado), Aguardando: l.Estado == "aguardando"}
		if t.Aberta {
			t.Prazo, t.PrazoClasse = prazoFolha(l.Prazo, hoje, feriados)
		}
		out = append(out, t)
	}
	return out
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
		s.naoEncontrado(w, r)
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
			s.paginaErro(w, http.StatusBadRequest, "Não deu para concluir o projeto", err.Error()+".")
			return
		}
		http.Redirect(w, r, "/projetos/"+itoa(int(id)), http.StatusSeeOther)
		return
	}
	if err := rep.Atualizar(id, nome, desc, cor, estado, prazo); err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Não deu para salvar o projeto", err.Error()+".")
		return
	}
	http.Redirect(w, r, "/projetos/"+itoa(int(id)), http.StatusSeeOther)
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
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não deu para criar a tarefa", err.Error()+".")
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !HX(r) {
		http.Redirect(w, r, "/projetos/"+itoa(int(projetoID)), http.StatusSeeOther)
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
	var pid int64
	_ = s.db.QueryRow(`SELECT COALESCE(projeto_id,0) FROM item WHERE id = ?`, id).Scan(&pid)
	if pid > 0 {
		http.Redirect(w, r, "/projetos/"+itoa(int(pid)), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/projetos", http.StatusSeeOther)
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
