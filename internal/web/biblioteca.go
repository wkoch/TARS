package web

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"tars/internal/biblioteca"
	"tars/internal/conversor"
	"tars/internal/dados"
	"tars/internal/ia"
	"tars/internal/projetos"
)

func (s *Servidor) UsarBiblioteca(dir string) {
	s.biblioteca = biblioteca.Novo(s.db, dir)
	s.dirDados = dir
	s.benchmark.DirDados = dir
	s.ia.UsarBiblioteca(dir)
	s.agente.UsarBiblioteca(s.biblioteca)
}
func (s *Servidor) bib(w http.ResponseWriter) *biblioteca.Repositorio {
	if s.biblioteca == nil {
		http.Error(w, "A biblioteca não está disponível. Reinicie o TARS.", 503)
	}
	return s.biblioteca
}
func idBiblioteca(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		return 0, fmt.Errorf("documento inválido")
	}
	return id, err
}
func (s *Servidor) bibliotecaLista(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	projeto, err := s.escopoBiblioteca(r)
	if err != nil {
		s.paginaErro(w, 400, "Biblioteca indisponível", err.Error())
		return
	}
	q, tag, cor := r.URL.Query().Get("q"), r.URL.Query().Get("tag"), r.URL.Query().Get("cor")
	pasta := r.URL.Query().Get("pasta")
	arquivados := r.URL.Query().Get("arquivados") == "1"
	ds, err := repo.ListarProjeto(projeto, tag, cor, arquivados)
	if err != nil {
		s.erro(w, err)
		return
	}
	var documentos []biblioteca.Documento
	for _, d := range ds {
		if d.Pasta == pasta {
			documentos = append(documentos, d)
		}
	}
	tags, err := repo.Tags()
	if err != nil {
		s.erro(w, err)
		return
	}
	ts, err := biblioteca.BuscarProjeto(s.db, q, tag, 30, projeto)
	if err != nil {
		s.erro(w, err)
		return
	}
	type grupo struct {
		ID      int64
		Titulo  string
		Trechos []biblioteca.Trecho
	}
	var grupos []grupo
	porID := map[int64]int{}
	for _, t := range ts {
		d, err := repo.Obter(t.DocumentoID)
		if err != nil {
			s.erro(w, err)
			return
		}
		if cor != "" && d.Cor != cor {
			continue
		}
		i, ok := porID[t.DocumentoID]
		if !ok {
			i = len(grupos)
			porID[t.DocumentoID] = i
			grupos = append(grupos, grupo{ID: t.DocumentoID, Titulo: t.Titulo})
		}
		grupos[i].Trechos = append(grupos[i].Trechos, t)
	}
	pastas, err := repo.Pastas(projeto)
	if err != nil {
		s.erro(w, err)
		return
	}
	projetosLista, err := s.projetosBiblioteca()
	if err != nil {
		s.erro(w, err)
		return
	}
	origem, err := repo.OrigemProjeto(projeto)
	if err != nil {
		s.erro(w, err)
		return
	}
	nome := "Biblioteca principal"
	for _, p := range projetosLista {
		if p.ID == projeto {
			nome = p.Nome
		}
	}
	extra := map[string]any{"Documentos": documentos, "Resultados": grupos, "Tags": tags, "Cores": projetos.Cores, "Busca": q, "Tag": tag, "Cor": cor, "Arquivados": arquivados, "Escopo": projeto, "NomeEscopo": nome, "Pastas": pastas, "PastaAtual": pasta, "ProjetosBiblioteca": projetosLista, "OrigemProjeto": origem,
		// A biblioteca de um projeto pertence à navegação do projeto (15/11/2026).
		"NavProjeto": projeto}
	titulo := "Biblioteca"
	if projeto > 0 {
		extra["Nav"] = "projetos"
		titulo = "Biblioteca do projeto " + nome
	}
	s.render(w, "biblioteca.html", base{Titulo: titulo}, extra)
}
func metadadosBiblioteca(r *http.Request) biblioteca.Metadados {
	id, _ := strconv.ParseInt(r.FormValue("projeto"), 10, 64)
	return biblioteca.Metadados{ProjetoID: id, Pasta: r.FormValue("pasta"), Titulo: r.FormValue("titulo"), Descricao: r.FormValue("descricao"), Cor: r.FormValue("cor"), Tags: strings.Split(r.FormValue("tags"), ",")}
}
func arquivoBiblioteca(r *http.Request) (string, []byte, error) {
	f, h, err := r.FormFile("arquivo")
	if err == http.ErrMissingFile || err == http.ErrNotMultipart {
		txt := r.FormValue("texto")
		if strings.TrimSpace(txt) == "" {
			return "", nil, fmt.Errorf("escolha um arquivo ou cole o texto")
		}
		if len(txt) > conversor.MaxTamanho {
			return "", nil, fmt.Errorf("texto maior que 50 MB")
		}
		return "texto.txt", []byte(txt), nil
	}
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, conversor.MaxTamanho+1))
	if err != nil {
		return "", nil, err
	}
	if len(b) > conversor.MaxTamanho {
		return "", nil, fmt.Errorf("arquivo maior que 50 MB")
	}
	return h.Filename, b, nil
}
func (s *Servidor) bibliotecaEnviar(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id := int64(0)
	if r.PathValue("id") != "" {
		var err error
		id, err = idBiblioteca(r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
	}
	nome, b, err := arquivoBiblioteca(r)
	if err != nil {
		s.paginaErro(w, 400, "O documento não foi salvo", err.Error())
		return
	}
	if _, err = s.escopoBiblioteca(r); err != nil {
		s.paginaErro(w, 400, "Projeto inválido", err.Error())
		return
	}
	if id > 0 {
		d, e := repo.Obter(id)
		if e != nil || d.Origem != "" {
			s.paginaErro(w, 400, "Documento monitorado", "Envie alterações na pasta de origem.")
			return
		}
	}
	if id == 0 && r.FormValue("destino") == "origem" {
		m := metadadosBiblioteca(r)
		if h := strings.TrimSpace(r.FormValue("nome_arquivo")); h != "" {
			nome = h
		}
		id, err = repo.CriarArquivoOrigem(r.Context(), m.ProjetoID, m.Pasta, nome, m, b)
	} else {
		id, err = repo.Enviar(r.Context(), id, metadadosBiblioteca(r), nome, r.FormValue("nota"), b)
	}
	if err != nil {
		s.paginaErro(w, 400, "O documento não foi salvo", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca/%d", id), 303)
}
func (s *Servidor) bibliotecaDocumento(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	d, err := repo.Obter(id)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	vs, err := repo.Versoes(id)
	if err != nil {
		s.erro(w, err)
		return
	}
	n := d.Numero
	if v := r.URL.Query().Get("versao"); v != "" {
		n, err = strconv.Atoi(v)
		if err != nil {
			s.naoEncontrado(w, r)
			return
		}
	}
	md, err := repo.Conteudo(id, n)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	tags := []string{}
	for _, t := range d.Tags {
		tags = append(tags, t.Nome)
	}
	view := map[string]any{"Documento": d, "Versoes": vs, "Conteudo": md, "Numero": n, "Cores": projetos.Cores, "TagsTexto": strings.Join(tags, ", "), "CSRF": s.csrf}
	if r.URL.Query().Get("overlay") == "1" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		s.tpls.ExecuteTemplate(w, "documento-painel", view)
		return
	}
	s.render(w, "documento.html", base{Titulo: d.Titulo}, view)
}
func (s *Servidor) bibliotecaEditar(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	if err == nil {
		err = repo.Editar(id, metadadosBiblioteca(r))
	}
	if err != nil {
		s.paginaErro(w, 400, "Documento não alterado", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca/%d", id), 303)
}
func (s *Servidor) bibliotecaArquivar(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	if err == nil {
		err = repo.Arquivar(id, r.FormValue("arquivar") == "1")
	}
	if err != nil {
		s.paginaErro(w, 400, "Documento não alterado", err.Error())
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/biblioteca/%d", id), 303)
}
func (s *Servidor) bibliotecaApagar(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	if err == nil && r.FormValue("confirmo") != strconv.FormatInt(id, 10) {
		err = fmt.Errorf("confirme o documento a apagar")
	}
	if err == nil {
		err = repo.Apagar(id)
	}
	if err != nil {
		s.paginaErro(w, 400, "Documento não apagado", err.Error())
		return
	}
	http.Redirect(w, r, "/biblioteca?arquivados=1", 303)
}
func (s *Servidor) bibliotecaOriginal(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := idBiblioteca(r)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	p, nome, err := repo.Original(id, n)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(nome)}))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, p)
}
func (s *Servidor) bibliotecaPerguntar(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	cfg, err := dados.ObterConfig(s.db)
	if err != nil {
		s.erro(w, err)
		return
	}
	tags, err := repo.Tags()
	if err != nil {
		s.erro(w, err)
		return
	}
	projeto, err := s.escopoBiblioteca(r)
	if err != nil {
		s.paginaErro(w, 400, "Projeto inválido", err.Error())
		return
	}
	d := map[string]any{"Escopo": projeto, "IALigada": cfg["ia.ativa"] == "true", "Tags": tags}
	if r.Method == "POST" {
		q := strings.TrimSpace(r.FormValue("pergunta"))
		if q == "" || len([]rune(q)) > 4000 {
			http.Error(w, "Escreva uma pergunta de até 4000 caracteres.", 400)
			return
		}
		out, err := s.ia.PerguntarBibliotecaProjeto(r.Context(), q, r.FormValue("tag"), projeto)
		if err != nil {
			s.paginaErro(w, 400, "Não foi possível responder", err.Error())
			return
		}
		d["Resposta"] = out
	}
	d["CSRF"] = s.csrf
	if r.URL.Query().Get("overlay") == "1" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		s.tpls.ExecuteTemplate(w, "biblioteca-pergunta-painel", d)
		return
	}
	s.render(w, "biblioteca_pergunta.html", base{Titulo: "Perguntar à biblioteca"}, d)
}
func (s *Servidor) bibliotecaSalvarNota(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.FormValue("chamada"), 10, 64)
	if err != nil {
		http.Error(w, "Resposta não reconhecida. Recarregue a página e tente de novo.", 400)
		return
	}
	item, err := ia.SalvarPergunta(s.db, id)
	if err != nil {
		s.erro(w, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/item/%d", item), 303)
}
func (s *Servidor) bibliotecaTag(w http.ResponseWriter, r *http.Request) {
	repo := s.bib(w)
	if repo == nil {
		return
	}
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 64)
	if err == nil {
		if r.FormValue("acao") == "apagar" {
			err = repo.ApagarTag(id)
		} else {
			err = repo.EditarTag(id, r.FormValue("nome"), r.FormValue("cor"))
		}
	}
	if err != nil {
		s.paginaErro(w, 400, "Tag não alterada", err.Error())
		return
	}
	http.Redirect(w, r, "/config?aba=biblioteca", 303)
}
func (s *Servidor) configBiblioteca(w http.ResponseWriter, r *http.Request) {
	if err := dados.GravarConfig(s.db, map[string]string{"biblioteca.pdftotext": strings.TrimSpace(r.FormValue("pdftotext"))}); err != nil {
		s.erro(w, err)
		return
	}
	http.Redirect(w, r, "/config?aba=biblioteca", 303)
}

type parteSnippet struct {
	Texto string
	Marca bool
}

func destacarBiblioteca(s string) []parteSnippet {
	var out []parteSnippet
	for s != "" {
		i := strings.Index(s, "[[")
		if i < 0 {
			out = append(out, parteSnippet{Texto: s})
			break
		}
		if i > 0 {
			out = append(out, parteSnippet{Texto: s[:i]})
		}
		s = s[i+2:]
		j := strings.Index(s, "]]")
		if j < 0 {
			out = append(out, parteSnippet{Texto: "[[" + s})
			break
		}
		out = append(out, parteSnippet{Texto: s[:j], Marca: true})
		s = s[j+2:]
	}
	return out
}
