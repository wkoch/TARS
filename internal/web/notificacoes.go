package web

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/memoria"
)

// Notificacao é um aviso do sino. Os avisos são calculados na hora a partir do
// estado do TARS; só a dispensa é guardada (notificacao_dispensada).
type Notificacao struct {
	Chave, Nivel, Texto, Link, Rotulo string
}

// Níveis, do mais urgente ao comum. O número do sino fica com a cor do
// aviso mais urgente.
const (
	NivelGrave = "grave" // contabilização, teto, fonte com erro
	NivelIA    = "ia"    // falha de um modelo
	NivelComum = "comum" // atualização, hábitos, abrir e fechar o dia
)

var pesoNivel = map[string]int{NivelGrave: 0, NivelIA: 1, NivelComum: 2}

// Sino é o que a moldura mostra: os avisos não dispensados e a cor do número.
type Sino struct {
	Itens []Notificacao
	Nivel string
}

func (s *Servidor) notificacoes() []Notificacao {
	var out []Notificacao
	add := func(n Notificacao) { out = append(out, n) }
	hoje := dados.Hoje()

	if s.ia != nil {
		if a := s.ia.Aviso(); a != nil {
			n := Notificacao{Chave: a.Chave, Texto: a.Texto, Link: "/ia", Rotulo: "Ver em IA", Nivel: NivelIA}
			if a.Tipo == "teto" || a.Chave == "contabilizacao" {
				n.Nivel = NivelGrave
			}
			if n.Chave == "" {
				n.Chave = "ia:" + a.Texto
			}
			add(n)
		}
	}
	for _, f := range []struct{ nome, rotulo string }{{"imap", "E-mail"}, {"eprotocolo", "eProtocolo"}, {"workflow", "Workflow"}} {
		_, _, divergente, erro, tem := seloFonte(s.db, f.nome)
		if !tem || !(erro || divergente) {
			continue
		}
		txt := f.rotulo + ": a última captura falhou."
		if divergente && !erro {
			txt = f.rotulo + ": a última captura veio diferente do esperado."
		}
		add(Notificacao{Chave: "fonte:" + f.nome + ":" + hoje, Nivel: NivelGrave, Texto: txt, Link: "/frescor", Rotulo: "Ver capturas"})
	}
	if s.atualizador != nil {
		if e := s.atualizador.Estado(); e.Nova != "" {
			txt := "Nova versão " + e.Nova + " disponível."
			if e.Pronta {
				txt = "Nova versão " + e.Nova + " já baixada: reinicie o TARS para usar."
			}
			add(Notificacao{Chave: "versao:" + e.Nova, Nivel: NivelComum, Texto: txt, Link: "/config?aba=atualizacao", Rotulo: "Ver atualização"})
		}
	}
	if h := memoria.AvisoPausa(s.db); h != nil {
		add(Notificacao{Chave: "pausa:" + strconv.FormatInt(h.ID, 10), Nivel: NivelComum,
			Texto: fmt.Sprintf("Parei de aplicar um hábito: você fez diferente %d vezes. %s", h.Contrarias, h.Texto), Link: "/memoria", Rotulo: "Ver hábitos"})
	}
	if ps := memoria.Propostas(s.db); len(ps) > 0 {
		ids := make([]string, len(ps))
		for i, p := range ps {
			ids[i] = strconv.FormatInt(p.ID, 10)
		}
		txt := "1 proposta de hábito esperando você."
		if len(ps) > 1 {
			txt = fmt.Sprintf("%d propostas de hábito esperando você.", len(ps))
		}
		add(Notificacao{Chave: "propostas:" + strings.Join(ids, ","), Nivel: NivelComum, Texto: txt, Link: "/memoria", Rotulo: "Ver propostas"})
	}
	cfg, _ := dados.ObterConfig(s.db)
	agora := time.Now().In(dados.Local()).Format("15:04")
	var aberto, fechado, linhas int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM dia WHERE data = ? AND fechado_em IS NULL`, hoje).Scan(&aberto)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM dia WHERE data = ? AND fechado_em IS NOT NULL`, hoje).Scan(&fechado)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM escolha WHERE data = ?`, hoje).Scan(&linhas)
	if l := cfg["foco.lembrete_abrir"]; l != "" && agora >= l && linhas == 0 && fechado == 0 {
		add(Notificacao{Chave: "abrir:" + hoje, Nivel: NivelComum, Texto: "Já passou da hora de abrir o dia.", Link: "/", Rotulo: "Abrir o dia"})
	}
	if l := cfg["foco.lembrete_fechar"]; l != "" && agora >= l && aberto > 0 {
		add(Notificacao{Chave: "fechar:" + hoje, Nivel: NivelComum, Texto: "Já passou da hora de fechar o dia.", Link: "/", Rotulo: "Ir para Hoje"})
	}

	// Tira os dispensados.
	dispensadas := map[string]bool{}
	if rows, err := s.db.Query(`SELECT chave FROM notificacao_dispensada`); err == nil {
		for rows.Next() {
			var k string
			if rows.Scan(&k) == nil {
				dispensadas[k] = true
			}
		}
		rows.Close()
	}
	vivas := out[:0]
	for _, n := range out {
		if !dispensadas[n.Chave] {
			vivas = append(vivas, n)
		}
	}
	sort.SliceStable(vivas, func(i, j int) bool { return pesoNivel[vivas[i].Nivel] < pesoNivel[vivas[j].Nivel] })
	return vivas
}

func (s *Servidor) sino() Sino {
	itens := s.notificacoes()
	sn := Sino{Itens: itens}
	if len(itens) > 0 {
		sn.Nivel = itens[0].Nivel
	}
	return sn
}

// dispensar guarda a chave; o aviso de pausa de hábito também fica "visto".
func (s *Servidor) dispensar(chave string) {
	if chave == "" {
		return
	}
	_, _ = s.db.Exec(`INSERT INTO notificacao_dispensada(chave, em) VALUES (?, ?) ON CONFLICT(chave) DO NOTHING`, chave, dados.Agora())
	if id, ok := strings.CutPrefix(chave, "pausa:"); ok {
		if n, err := strconv.ParseInt(id, 10, 64); err == nil {
			_, _ = memoria.Decidir(s.db, n, memoria.Visto)
		}
	}
}

// POST /notificacoes/dispensar (chave) e /notificacoes/limpar devolvem a lista nova.
func (s *Servidor) notificacoesDispensar(w http.ResponseWriter, r *http.Request) {
	s.dispensar(strings.TrimSpace(r.FormValue("chave")))
	s.fragmentoSino(w, r)
}

func (s *Servidor) notificacoesLimpar(w http.ResponseWriter, r *http.Request) {
	for _, n := range s.notificacoes() {
		s.dispensar(n.Chave)
	}
	s.fragmentoSino(w, r)
}

func (s *Servidor) fragmentoSino(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, "sino-lista", map[string]any{"Sino": s.sino(), "CSRF": s.csrf}); err != nil {
		s.log.Error("sino", "erro", err)
	}
}
