package web

import (
	"net/http"
	"strconv"
	"strings"

	"tars/internal/memoria"
)

// memoriaTela é IA → Memória: as abas Hábitos e Lembranças.
func (s *Servidor) memoriaTela(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("aba") {
	case "lembrancas":
		s.lembrancasTela(w, r)
		return
	case "projetos":
		s.fichasTela(w, r)
		return
	case "pessoas":
		ps, err := memoria.Pessoas(s.db)
		if err != nil {
			s.erro(w, err)
			return
		}
		s.render(w, "memoria.html", base{Titulo: "Memória"}, map[string]any{"Aba": "pessoas", "Pessoas": ps, "Pausada": memoria.Pausada(s.db), "EmUso": emUso(s)})
		return
	}
	hs, err := memoria.Lista(s.db)
	if err != nil {
		s.erro(w, err)
		return
	}
	grupos := map[string][]memoria.Habito{}
	for _, h := range hs {
		grupos[h.Estado] = append(grupos[h.Estado], h)
	}
	s.render(w, "memoria.html", base{Titulo: "Memória"}, map[string]any{
		"Propostos": grupos["proposto"], "Ativos": grupos["ativo"], "Pausados": grupos["pausado"], "Recusados": grupos["recusado"],
		"Observando": memoria.Observando(s.db), "Pausada": memoria.Pausada(s.db), "Aba": "habitos",
		"Contagem": memoria.ContarLembrancas(s.db), "EmUso": emUso(s),
	})
}

type lembrancaVisao struct {
	memoria.Lembranca
	Origem, OrigemLink, Faixa, EscopoTxt string
}

// escopoTxt diz o escopo em português: geral, projeto Fulano, sobre Ana.
func (s *Servidor) escopoTxt(e string) string {
	switch {
	case e == "global":
		return "geral"
	case strings.HasPrefix(e, "projeto:"):
		var nome string
		if s.db.QueryRow(`SELECT nome FROM projeto WHERE id = ?`, strings.TrimPrefix(e, "projeto:")).Scan(&nome) == nil {
			return "projeto " + nome
		}
	case strings.HasPrefix(e, "pessoa:"):
		return "sobre " + strings.TrimPrefix(e, "pessoa:")
	}
	return e
}

func (s *Servidor) lembrancasTela(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	faixa := r.URL.Query().Get("faixa")
	escopo := r.URL.Query().Get("escopo")
	ls, err := memoria.ListaLembrancas(s.db, q, faixa, escopo, 200)
	if err != nil {
		s.erro(w, err)
		return
	}
	var vis []lembrancaVisao
	for _, l := range ls {
		v := lembrancaVisao{Lembranca: l, Faixa: map[string]string{"quente": "quente", "morna": "morna", "arquivada": "arquivada", "substituida": "substituída"}[l.Estado]}
		v.EscopoTxt = s.escopoTxt(l.Escopo)
		data := dataLegivel(l.CriadaEm)
		switch l.OrigemTipo {
		case "conversa":
			v.Origem = "da conversa com o TARS, " + data
		case "dono":
			v.Origem = "você pediu para lembrar, " + data
			if l.OrigemID > 0 {
				v.OrigemLink = "/ia/plano/" + strconv.FormatInt(l.OrigemID, 10)
			}
		case "email":
			v.Origem = "de um e-mail, " + data
		default:
			v.Origem = data
		}
		vis = append(vis, v)
	}
	s.render(w, "memoria.html", base{Titulo: "Memória"}, map[string]any{
		"Aba": "lembrancas", "Lembrancas": vis, "Q": q, "Faixa": faixa, "Escopo": escopo,
		"Escopos": s.opcoesEscopo(), "Contagem": memoria.ContarLembrancas(s.db), "Pausada": memoria.Pausada(s.db), "EmUso": emUso(s),
	})
}

// memoriaLembranca edita, arquiva, reativa ou apaga (de verdade) uma lembrança.
func (s *Servidor) memoriaLembranca(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "lembrança inválida", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	switch r.PathValue("acao") {
	case "editar":
		err = s.mem.Editar(id, r.FormValue("texto"))
	case "arquivar":
		err = s.mem.Arquivar(id)
	case "reativar":
		err = s.mem.Reativar(id)
	case "apagar":
		if r.FormValue("confirmar") != "1" {
			http.Error(w, "confirme para apagar", http.StatusBadRequest)
			return
		}
		err = s.mem.Apagar(id)
	default:
		http.Error(w, "ação inválida", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Redirect(w, r, voltaSegura(r, "/memoria?aba=lembrancas"), http.StatusSeeOther)
}

var frasesDecisao = map[string]string{
	memoria.Aplicar:  "Combinado: passo a aplicar. Dá para desfazer em IA → Memória.",
	memoria.Recusar:  "Certo, não aplico. Só volto a propor com muito mais evidência.",
	memoria.Adiar:    "Pergunto de novo daqui a uma semana.",
	memoria.Pausar:   "Pausado. Continuo observando.",
	memoria.Desfazer: "Desfeito: não aplico mais.",
	memoria.Reativar: "Reativado.",
	memoria.Visto:    "",
}

// memoriaDecidir recebe Aplicar sempre, Não, Agora não, Pausar, Desfazer,
// Reativar e o "Entendi" do aviso de pausa. Com HTMX devolve só o recado que
// substitui a proposta; sem HTMX, volta para a tela de onde veio.
func (s *Servidor) memoriaDecidir(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "hábito inválido", http.StatusBadRequest)
		return
	}
	decisao := r.PathValue("decisao")
	frase, ok := frasesDecisao[decisao]
	if !ok {
		http.Error(w, "decisão inválida", http.StatusBadRequest)
		return
	}
	if _, err := memoria.Decidir(s.db, id, decisao); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if !HX(r) {
		http.Redirect(w, r, voltaSegura(r, "/memoria"), http.StatusSeeOther)
		return
	}
	if r.FormValue("volta") == "lista" {
		w.Header().Set("HX-Refresh", "true")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if frase == "" {
		return
	}
	_ = s.tpls.ExecuteTemplate(w, "habito-feito", frase)
}

// memoriaPausa é o interruptor geral: "Pausar memória e aprendizado".
func (s *Servidor) memoriaPausa(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	if err := memoria.DefinirPausa(s.db, r.FormValue("pausar") == "1"); err != nil {
		s.erro(w, err)
		return
	}
	http.Redirect(w, r, "/memoria", http.StatusSeeOther)
}

func emUso(s *Servidor) int {
	c := memoria.ContarLembrancas(s.db)
	return c["quente"] + c["morna"]
}

type opcaoEscopo struct{ Valor, Texto string }

func (s *Servidor) opcoesEscopo() []opcaoEscopo {
	var out []opcaoEscopo
	for _, e := range memoria.Escopos(s.db) {
		out = append(out, opcaoEscopo{e, s.escopoTxt(e)})
	}
	return out
}

type fichaVisao struct {
	ProjetoID int64
	Nome, Cor string
	Atual     *memoria.VersaoFicha
	Antigas   []memoria.VersaoFicha
	Ligacoes  []memoria.Ligacao
}

// fichasTela é a aba Projetos da Memória: a ficha de cada projeto aberto,
// as versões anteriores (com "voltar a esta") e as ligações do mapa.
func (s *Servidor) fichasTela(w http.ResponseWriter, r *http.Request) {
	nos, err := memoria.Mapa(s.db)
	if err != nil {
		s.erro(w, err)
		return
	}
	var fichas []fichaVisao
	for _, n := range nos {
		f := fichaVisao{ProjetoID: n.ProjetoID, Nome: n.Nome, Cor: n.Cor, Ligacoes: n.Ligacoes}
		if vs, err := memoria.Versoes(s.db, n.ProjetoID); err == nil && len(vs) > 0 {
			f.Atual, f.Antigas = &vs[0], vs[1:]
		}
		fichas = append(fichas, f)
	}
	s.render(w, "memoria.html", base{Titulo: "Memória"}, map[string]any{
		"Aba": "projetos", "Fichas": fichas, "Pausada": memoria.Pausada(s.db), "EmUso": emUso(s),
	})
}

// memoriaFichaVoltar cria uma versão nova igual a uma antiga.
func (s *Servidor) memoriaFichaVoltar(w http.ResponseWriter, r *http.Request) {
	p, err1 := strconv.ParseInt(r.PathValue("projeto"), 10, 64)
	v, err2 := strconv.Atoi(r.PathValue("versao"))
	if err1 != nil || err2 != nil {
		http.Error(w, "versão inválida", http.StatusBadRequest)
		return
	}
	if _, err := memoria.VoltarVersao(s.db, p, v); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Redirect(w, r, "/memoria?aba=projetos#ficha-"+strconv.FormatInt(p, 10), http.StatusSeeOther)
}

// delegarSugestoes devolve as pessoas prováveis para o popover Delegar.
func (s *Servidor) delegarSugestoes(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "item inválido", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.tpls.ExecuteTemplate(w, "delegar-sugestoes", memoria.SugerirDelegacao(s.db, id))
}
