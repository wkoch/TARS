package web

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"tars/internal/dados"
	"tars/internal/segredo"
)

// configExtensao salva usuario.nome (repetido aqui) + chaves de frescor/SLA/faxina.
func (s *Servidor) configExtensao(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	valores := map[string]string{}
	if r.Form.Has("nome") {
		valores["usuario.nome"] = strings.TrimSpace(r.FormValue("nome"))
	}
	for _, k := range []string{"frescor.verde_h", "frescor.ambar_h", "workflow.detalhe_ativo",
		"faxina.chamado_dias", "faxina.email_dias",
		"sla.urgencia", "sla.alta", "sla.media", "sla.baixa", "sla.emergencia"} {
		v := strings.TrimSpace(r.FormValue(strings.ReplaceAll(k, ".", "_")))
		valores[k] = v
	}
	valores["workflow.detalhe_ativo"] = strconv.FormatBool(r.FormValue("workflow_detalhe_ativo") == "true")
	if err := dados.GravarConfig(s.db, valores); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Salvo.")
}

// configExtensaoToken gera 32 bytes aleatórios em hex, grava no cofre e
// mostra uma vez para copiar (com botão copiar). Depois: "guardado no cofre".
func (s *Servidor) configExtensaoToken(w http.ResponseWriter, r *http.Request) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		http.Error(w, "Não foi possível gerar o token: "+err.Error(), http.StatusInternalServerError)
		return
	}
	hexToken := hex.EncodeToString(b[:])
	if err := segredo.GuardarExtensao(hexToken); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.tokenExt.trocar(hexToken)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>Copie agora (só aparece uma vez): <code id=\"token-novo\">" + hexToken + "</code> " +
		"<button class=\"btn\" type=\"button\" data-copiar=\"token-novo\">Copiar</button></p>"))
}

type capturaHistorico struct {
	Fonte, Lista, Escopo, Quando string
	Linhas                       int
	Completa, Divergente         bool
	Erro                         string
}

func (s *Servidor) ultimasCapturas() []capturaHistorico {
	rows, err := s.db.Query(`SELECT fonte, lista, escopo, recebida_em, linhas, completa, divergente, COALESCE(erro,'') FROM captura ORDER BY id DESC LIMIT 20`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []capturaHistorico
	for rows.Next() {
		var c capturaHistorico
		var comp, div int
		rows.Scan(&c.Fonte, &c.Lista, &c.Escopo, &c.Quando, &c.Linhas, &comp, &div, &c.Erro)
		c.Completa = comp == 1
		c.Divergente = div == 1
		out = append(out, c)
	}
	return out
}

// tokenEstado diz se há token guardado (sem exibir o valor).
func (s *Servidor) tokenEstado() string {
	if s.tokenExt.obter() != "" {
		return "guardado no cofre"
	}
	if tok, _ := segredo.LerExtensao(); tok != "" {
		s.tokenExt.trocar(tok)
		return "guardado no cofre"
	}
	return "nenhum token gerado"
}
