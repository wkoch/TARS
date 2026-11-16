package web

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"tars/internal/dados"
	"time"

	"tars/internal/itens"
	"tars/internal/memoria"
	"tars/internal/projetos"
)

func (s *Servidor) projetosLista(w http.ResponseWriter, r *http.Request) {
	rep := projetos.Novo(s.db)
	lista, err := rep.Listar()
	if err != nil {
		s.erro(w, err)
		return
	}
	cfg, _ := dados.ObterConfig(s.db)
	lim := limitesEnvelhecer(cfg)
	rep.Envelhecer(lista, lim, time.Now())
	// Um aviso só, no topo, para os que passaram do último limite: nas capas o
	// selo fica no máximo ocre, para o vermelho não virar papel de parede.
	nParados := 0
	for _, p := range lista {
		if p.Estado == "ativo" && p.Nivel == 3 {
			nParados++
		}
	}
	// Em andamento (ativos e pausados) e Concluídos ficam em abas separadas.
	var andamento, concluidos []projetos.Projeto
	for _, p := range lista {
		if p.Estado == "concluido" {
			concluidos = append(concluidos, p)
		} else {
			andamento = append(andamento, p)
		}
	}
	vista := r.URL.Query().Get("vista")
	d := map[string]any{"Projetos": andamento, "CSRF": s.csrf, "Cores": projetos.Cores, "Vista": "capas",
		"NConcluidos": len(concluidos), "NAndamento": len(andamento), "NParados": nParados, "LimiteParado": lim[2]}
	switch vista {
	case "concluidos":
		d["Vista"], d["Projetos"] = "concluidos", concluidos
	case "mapa":
		nos, err := memoria.Mapa(s.db)
		if err != nil {
			s.erro(w, err)
			return
		}
		// O grafo vai como JSON num atributo do SVG: a interface não usa
		// <script> embutido (TestSemEstiloInline).
		g, _ := json.Marshal(memoria.Grafo(nos))
		d["Vista"], d["Mapa"], d["Grafo"] = "mapa", nos, string(g)
	}
	s.render(w, "projetos.html", base{Titulo: "Projetos"}, d)
}

// limitesEnvelhecer lê os três limites em dias, crescentes (padrão 3, 14 e 30).
func limitesEnvelhecer(cfg map[string]string) [3]int {
	l := [3]int{3, 14, 30}
	for i, k := range []string{"projeto.envelhece_1", "projeto.envelhece_2", "projeto.envelhece_3"} {
		if v, err := strconv.Atoi(strings.TrimSpace(cfg[k])); err == nil && v > 0 {
			l[i] = v
		}
	}
	return l
}

func (s *Servidor) projetoCriar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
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
			s.paginaErro(w, http.StatusBadRequest, "Não foi possível criar o projeto", err.Error()+".")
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
		"NavProjeto": id, "Aba": r.URL.Query().Get("aba"),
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
		http.Error(w, "Projeto não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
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
			s.paginaErro(w, http.StatusBadRequest, "Não foi possível concluir o projeto", err.Error()+".")
			return
		}
		http.Redirect(w, r, "/projetos/"+itoa(int(id)), http.StatusSeeOther)
		return
	}
	if err := rep.Atualizar(id, nome, desc, cor, estado, prazo); err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Não foi possível salvar o projeto", err.Error()+".")
		return
	}
	http.Redirect(w, r, "/projetos/"+itoa(int(id)), http.StatusSeeOther)
}

func (s *Servidor) tarefaCriar(w http.ResponseWriter, r *http.Request) {
	projetoID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Projeto não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if projetoID == 0 {
		// O diálogo Novo escolhe o projeto num campo do formulário.
		if projetoID, err = strconv.ParseInt(r.FormValue("projeto_id"), 10, 64); err != nil || projetoID <= 0 {
			http.Error(w, "Escolha um projeto.", http.StatusBadRequest)
			return
		}
	}
	rep := itens.Novo(s.db)
	if _, err := rep.CriarTarefa(projetoID, r.FormValue("titulo"), r.FormValue("prazo"), r.FormValue("pronto_quando")); err != nil {
		if !HX(r) {
			s.paginaErro(w, http.StatusBadRequest, "Não foi possível criar a tarefa", err.Error()+".")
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
		http.Error(w, "Tarefa não encontrada. Recarregue a página e tente de novo.", http.StatusBadRequest)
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

func (s *Servidor) projetoFormulario(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	p, err := projetos.Novo(s.db).Obter(id)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	d := map[string]any{"Projeto": p, "Cores": projetos.Cores, "CSRF": s.csrf}
	if r.URL.Query().Get("overlay") == "1" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		s.tpls.ExecuteTemplate(w, "projeto-editar-painel", d)
		return
	}
	s.render(w, "projeto_editar.html", base{Titulo: "Editar projeto"}, d)
}
