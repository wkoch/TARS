package web

import (
	"net/http"
	"strconv"
	"strings"

	"tars/internal/itens"
	"tars/internal/projetos"
)

// opcaoMenu é um projeto no menu "Projeto" de cada item.
type opcaoMenu struct {
	ID        int64
	Nome, Cor string
}

// menuProj é o que o menu de um item precisa para se desenhar.
type menuProj struct {
	ItemID      int64
	ProjetoID   int64
	ProjetoNome string
	ProjetoCor  string
	Projetos    []opcaoMenu
	Oob         bool // resposta fora de banda: troca o menu de outro ponto da página
	// Projeto sugerido pela IA, quando o item ainda não tem projeto (Entrada).
	SugID           int64
	SugNome, SugCor string
}

// projetosAtivos lista os projetos ativos para o menu (a lista rola).
func (s *Servidor) projetosAtivos() []opcaoMenu {
	rows, err := s.db.Query(`SELECT id, nome, cor FROM projeto WHERE estado = 'ativo' ORDER BY nome LIMIT 60`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []opcaoMenu
	for rows.Next() {
		var o opcaoMenu
		if rows.Scan(&o.ID, &o.Nome, &o.Cor) == nil {
			out = append(out, o)
		}
	}
	return out
}

func (s *Servidor) menuDoItem(itemID int64) menuProj {
	m := menuProj{ItemID: itemID, Projetos: s.projetosAtivos()}
	var pid *int64
	_ = s.db.QueryRow(`SELECT projeto_id FROM item WHERE id = ?`, itemID).Scan(&pid)
	if pid != nil {
		m.ProjetoID = *pid
		_ = s.db.QueryRow(`SELECT nome, cor FROM projeto WHERE id = ?`, *pid).Scan(&m.ProjetoNome, &m.ProjetoCor)
	}
	return m
}

// menuComSugestao é o menu do item com o projeto que a IA sugeriu, se ele
// ainda não tem projeto e a sugestão está pendente.
func (s *Servidor) menuComSugestao(itemID int64) menuProj {
	m := s.menuDoItem(itemID)
	if m.ProjetoID != 0 {
		return m
	}
	if v := s.sugestaoDoItem(itemID); v != nil && v.ProjetoID != 0 && v.PodeProjeto {
		m.SugID, m.SugNome = v.ProjetoID, v.ProjetoNome
		_ = s.db.QueryRow(`SELECT cor FROM projeto WHERE id = ?`, v.ProjetoID).Scan(&m.SugCor)
	}
	return m
}

// itemProjetoNovo cria um projeto com o título do item e já liga o item a ele.
func (s *Servidor) itemProjetoNovo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	it, err := itens.Novo(s.db).Obter(id)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	nome := strings.TrimSpace(r.FormValue("nome"))
	if nome == "" {
		nome = it.Titulo
		if i := strings.Index(nome, " · "); i >= 0 && len(nome) > i+3 {
			nome = nome[i+3:]
		}
	}
	if len([]rune(nome)) > 80 {
		nome = string([]rune(nome)[:80])
	}
	pid, err := projetos.Novo(s.db).Criar(nome, "", "", "")
	if err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Não foi possível criar o projeto", err.Error()+".")
		return
	}
	if err := itens.Novo(s.db).EditarProjeto(id, &pid); err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Não foi possível ligar o item", err.Error()+".")
		return
	}
	destino := "/projetos/" + itoa(int(pid))
	if HX(r) {
		w.Header().Set("HX-Redirect", destino)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, destino, http.StatusSeeOther)
}

// itensProjetoLote liga vários itens marcados na Triagem a um projeto (ou tira, com projeto vazio).
func (s *Servidor) itensProjetoLote(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	var pid *int64
	if raw := strings.TrimSpace(r.FormValue("projeto_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			s.paginaErro(w, http.StatusBadRequest, "Projeto inválido", "Escolha um projeto da lista.")
			return
		}
		pid = &v
	}
	rep := itens.Novo(s.db)
	feitos := 0
	for _, sid := range r.Form["id"] {
		id, err := strconv.ParseInt(sid, 10, 64)
		if err != nil {
			continue
		}
		if rep.EditarProjeto(id, pid) == nil {
			feitos++
		}
	}
	if feitos == 0 {
		s.paginaErro(w, http.StatusBadRequest, "Nada foi marcado", "Marque os itens da lista e escolha o projeto.")
		return
	}
	volta := r.FormValue("volta")
	if !strings.HasPrefix(volta, "/triagem") {
		volta = "/triagem"
	}
	http.Redirect(w, r, volta, http.StatusSeeOther)
}

// itensLigados são os itens que não são tarefa e pertencem ao projeto (abertos primeiro).
func (s *Servidor) itensLigados(projetoID int64) []linhaFilaVisao {
	rows, err := s.db.Query(`SELECT `+itens.Colunas()+` FROM item WHERE projeto_id = ? AND tipo <> 'tarefa'
		ORDER BY CASE WHEN estado IN ('novo','triado','no_foco','aguardando') THEN 0 ELSE 1 END, score DESC LIMIT 60`, projetoID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var lista []itens.LinhaFila
	for rows.Next() {
		l, err := itens.Escanear(rows)
		if err != nil {
			break
		}
		lista = append(lista, l)
	}
	return visaoLinhas(s.db, lista)
}
