package web

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"tars/internal/projetos"
)

type projetoBiblioteca struct {
	ID   int64
	Nome string
}

func (s *Servidor) escopoBiblioteca(r *http.Request) (int64, error) {
	v := r.FormValue("projeto")
	if v == "" || v == "0" {
		return 0, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("projeto inválido")
	}
	var n int
	if err = s.db.QueryRow(`SELECT id FROM projeto WHERE id=?`, id).Scan(&n); err != nil {
		return 0, fmt.Errorf("projeto não encontrado")
	}
	return id, nil
}
func (s *Servidor) projetosBiblioteca() ([]projetoBiblioteca, error) {
	rows, err := s.db.Query(`SELECT id,nome FROM projeto ORDER BY nome`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []projetoBiblioteca
	for rows.Next() {
		var p projetoBiblioteca
		if err := rows.Scan(&p.ID, &p.Nome); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Servidor) bibliotecaFormulario(w http.ResponseWriter, r *http.Request) {
	if s.bib(w) == nil {
		return
	}
	id, err := s.escopoBiblioteca(r)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	tags, err := s.biblioteca.Tags()
	if err != nil {
		s.erro(w, err)
		return
	}
	d := map[string]any{"Escopo": id, "PastaAtual": r.FormValue("pasta"), "CSRF": s.csrf, "Tags": tags, "Cores": projetos.Cores, "TipoFormulario": r.PathValue("tipo"), "EditarPasta": r.FormValue("editar") == "1"}
	o, err := s.biblioteca.OrigemProjeto(id)
	if err != nil {
		s.erro(w, err)
		return
	}
	d["OrigemProjeto"] = o
	if r.FormValue("editar") == "1" && o.Ativa {
		if a, e := s.biblioteca.PrepararPastaOrigem(r.Context(), id, r.FormValue("pasta")); e == nil {
			d["PastaOrigem"] = a
			d["TokenRenomearPasta"] = s.tokenPastaOrigem(a, "renomear")
			d["TokenApagarPasta"] = s.tokenPastaOrigem(a, "apagar")
		}
	}
	if r.URL.Query().Get("overlay") == "1" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		s.tpls.ExecuteTemplate(w, "biblioteca-formulario", d)
		return
	}
	s.render(w, "biblioteca_formulario.html", base{Titulo: "Biblioteca"}, d)
}
func (s *Servidor) bibliotecaPasta(w http.ResponseWriter, r *http.Request) {
	if s.bib(w) == nil {
		return
	}
	id, err := s.escopoBiblioteca(r)
	if err == nil {
		if r.FormValue("editar") == "1" {
			err = s.biblioteca.RenomearPasta(id, r.FormValue("pasta"), r.FormValue("nome"))
		} else {
			if r.FormValue("destino") == "origem" {
				err = s.biblioteca.CriarPastaOrigem(id, r.FormValue("pasta"), r.FormValue("nome"))
			} else {
				err = s.biblioteca.CriarPasta(id, r.FormValue("pasta"), r.FormValue("nome"))
			}
		}
	}
	if err != nil {
		s.paginaErro(w, 400, "A pasta não foi salva", err.Error())
		return
	}
	pasta := r.FormValue("pasta")
	if r.FormValue("editar") == "1" {
		pai := path.Dir(pasta)
		if pai == "." {
			pai = ""
		}
		pasta = path.Join(pai, strings.TrimSpace(r.FormValue("nome")))
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca?projeto=%d&pasta=%s", id, url.QueryEscape(pasta)), 303)
}
func (s *Servidor) bibliotecaConteudo(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	if err != nil {
		http.Error(w, "Documento não encontrado. Recarregue a página e tente de novo.", 400)
		return
	}
	d, err := repo.Obter(id)
	if err == nil && d.Origem != "" {
		err = fmt.Errorf("edite este arquivo na pasta de origem; o TARS acompanha as alterações")
	}
	if err == nil && d.Arquivado {
		err = fmt.Errorf("desarquive antes de editar")
	}
	if err == nil && len(r.FormValue("texto")) > 50<<20 {
		err = fmt.Errorf("texto maior que 50 MB")
	}
	if err == nil {
		_, err = repo.Enviar(r.Context(), id, metadadosBiblioteca(r), "edicao.md", r.FormValue("nota"), []byte(r.FormValue("texto")))
	}
	if err != nil {
		s.paginaErro(w, 400, "Conteúdo não salvo", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca/%d", id), 303)
}
func (s *Servidor) bibliotecaMoverPasta(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	p, pe := s.escopoBiblioteca(r)
	if err == nil {
		err = pe
	}
	if err == nil {
		err = repo.MoverDocumento(id, p, strings.TrimSpace(r.FormValue("pasta")))
	}
	if err != nil {
		s.paginaErro(w, 400, "Pasta não alterada", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca/%d", id), 303)
}
