package web

import (
	"crypto/hmac"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"tars/internal/biblioteca"
)

func (s *Servidor) bibliotecaOrigem(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := s.escopoBiblioteca(r)
	if err == nil {
		err = repo.ConfigurarOrigem(id, r.FormValue("diretorio"), r.FormValue("ativa") == "1")
	}
	if err != nil {
		s.paginaErro(w, 400, "Pasta não conectada", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca?projeto=%d", id), 303)
}
func (s *Servidor) bibliotecaAtualizar(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := s.escopoBiblioteca(r)
	if err == nil {
		err = repo.AtualizarProjeto(r.Context(), id, true)
	}
	if err != nil {
		s.paginaErro(w, 400, "RAG não atualizado", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca?projeto=%d", id), 303)
}
func (s *Servidor) tokenArquivoOrigem(a biblioteca.ArquivoOrigem, acao string) string {
	b, _ := json.Marshal([]string{"arquivo-origem", acao, a.Diretorio, a.Relativo, a.SHA256})
	return a.SHA256 + "." + s.assinarLote([]int64{a.DocumentoID, a.ProjetoID}, string(b))
}
func (s *Servidor) bibliotecaArquivoOrigem(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	if err != nil {
		http.Error(w, "Documento não encontrado. Recarregue a página e tente de novo.", 400)
		return
	}
	a, err := repo.PrepararArquivoOrigem(id)
	if err != nil {
		s.paginaErro(w, 400, "Origem indisponível", err.Error())
		return
	}
	d := map[string]any{"ArquivoOrigem": a, "CSRF": s.csrf, "TokenEditar": s.tokenArquivoOrigem(a, "editar"), "TokenApagar": s.tokenArquivoOrigem(a, "apagar")}
	if r.URL.Query().Get("overlay") == "1" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		s.tpls.ExecuteTemplate(w, "arquivo-origem-painel", d)
		return
	}
	s.render(w, "arquivo_origem.html", base{Titulo: a.Nome}, d)
}
func (s *Servidor) bibliotecaAlterarOrigem(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	if err != nil {
		http.Error(w, "Documento não encontrado. Recarregue a página e tente de novo.", 400)
		return
	}
	// FormFile lê multipart antes de verificar o snapshot e a autorização expressa.
	var nome string
	var b []byte
	acao := r.PathValue("acao")
	if acao != "editar" && acao != "apagar" {
		http.Error(w, "Ação não reconhecida. Recarregue a página e tente de novo.", 400)
		return
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		err = r.ParseMultipartForm(1 << 20)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else {
		err = r.ParseForm()
	}
	if err == nil && acao == "editar" {
		if r.MultipartForm != nil && len(r.MultipartForm.File["arquivo"]) > 0 {
			nome, b, err = arquivoBiblioteca(r)
		} else {
			b = []byte(r.FormValue("texto"))
		}
	}
	if err != nil {
		s.paginaErro(w, 400, "Arquivo não alterado", err.Error())
		return
	}
	a, err := repo.PrepararArquivoOrigem(id)
	if err != nil {
		s.paginaErro(w, 400, "Origem indisponível", err.Error())
		return
	}
	token := r.FormValue("lote")
	if r.FormValue("confirmo") != "1" || !hmac.Equal([]byte(token), []byte(s.tokenArquivoOrigem(a, acao))) {
		s.paginaErro(w, 409, "Confirmação necessária", "O arquivo mudou ou a operação não foi autorizada. Abra novamente e confirme.")
		return
	}
	if acao == "editar" {
		if nome != "" && strings.ToLower(filepath.Ext(nome)) != strings.ToLower(filepath.Ext(a.Nome)) {
			s.paginaErro(w, 400, "Formato diferente", "Escolha um arquivo com a mesma extensão da origem.")
			return
		}
		if nome == "" && !a.Editavel {
			s.paginaErro(w, 400, "Texto não editável", "Use um arquivo do mesmo formato para substituir a origem.")
			return
		}
	}
	c := biblioteca.ConfirmacaoOrigem{Diretorio: a.Diretorio, SHA256: a.SHA256, Autorizada: true}
	if acao == "editar" {
		err = repo.AlterarArquivoOrigem(r.Context(), id, c, b)
	} else {
		err = repo.ApagarArquivoOrigem(r.Context(), id, c)
	}
	if err != nil {
		s.paginaErro(w, 409, "Confira o resultado na origem", err.Error())
		return
	}
	http.Redirect(w, r, "/biblioteca/"+strconv.FormatInt(id, 10), 303)
}

func (s *Servidor) tokenPastaOrigem(a biblioteca.PastaOrigem, acao string) string {
	b, _ := json.Marshal([]string{"pasta-origem", acao, a.Diretorio, a.Caminho, a.SHA256})
	return a.SHA256 + "." + s.assinarLote([]int64{a.ProjetoID}, string(b))
}
func (s *Servidor) bibliotecaPastaOrigem(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := s.escopoBiblioteca(r)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	acao := strings.TrimPrefix(r.URL.Path, "/biblioteca/origem-pasta/")
	if acao != "renomear" && acao != "apagar" {
		http.Error(w, "Ação não reconhecida. Recarregue a página e tente de novo.", 400)
		return
	}
	a, err := repo.PrepararPastaOrigem(r.Context(), id, r.FormValue("pasta"))
	if err != nil {
		s.paginaErro(w, 400, "Pasta indisponível", err.Error())
		return
	}
	if r.FormValue("confirmo") != "1" || !hmac.Equal([]byte(r.FormValue("lote")), []byte(s.tokenPastaOrigem(a, acao))) {
		s.paginaErro(w, 409, "Confirmação necessária", "A pasta mudou ou não foi autorizada. Abra novamente.")
		return
	}
	err = repo.AlterarPastaOrigem(r.Context(), id, a.Caminho, r.FormValue("nome"), acao, biblioteca.ConfirmacaoOrigem{Diretorio: a.Diretorio, SHA256: a.SHA256, Autorizada: true})
	if err != nil {
		s.paginaErro(w, 409, "Confira o resultado na origem", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca?projeto=%d", id), 303)
}
