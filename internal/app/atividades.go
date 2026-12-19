package app

import (
	"net/http"
	"slices"
	"strings"
	"unicode"
)

func contemEndereco(destinos []string, identidades ...string) bool {
	for _, id := range identidades {
		id = strings.ToLower(strings.TrimSpace(id))
		if id == "" {
			continue
		}
		for _, destino := range destinos {
			destino = strings.ToLower(destino)
			local, _, _ := strings.Cut(destino, "@")
			if destino == id || (!strings.Contains(id, "@") && local == id) {
				return true
			}
		}
	}
	return false
}

func mencionaPessoa(texto, nome string, enderecos ...string) bool {
	base := normalizar(texto)
	if slices.ContainsFunc(enderecos, func(e string) bool {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			return false
		}
		return strings.Contains(base, "@"+e) || (strings.Contains(e, "@") && strings.Contains(base, e))
	}) {
		return true
	}
	palavras := func(s string) []string {
		return strings.FieldsFunc(normalizar(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	n := palavras(nome)
	if len(n) == 0 {
		return false
	}
	base = " " + strings.Join(palavras(base), " ") + " "
	if len(n) > 1 && strings.Contains(base, " "+strings.Join(n, " ")+" ") {
		return true
	}
	for _, saudacao := range []string{"ola", "oi", "prezado", "prezada", "caro", "cara", "bom dia", "boa tarde"} {
		if strings.Contains(base, " "+saudacao+" "+n[0]+" ") {
			return true
		}
	}
	return false
}

func (a *App) detalhesAtividade(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	item, err := a.Dados.Item(ctx, idRota(r))
	if err != nil {
		responder(w, err)
		return
	}
	notas, err := a.Dados.Notas(ctx, item.ID)
	if err != nil {
		responder(w, err)
		return
	}
	out := map[string]any{"notas": notas, "item": item}
	if item.Fonte == "conecta" {
		c, err := a.Dados.Correio(ctx, item.ID)
		if err != nil {
			responder(w, err)
			return
		}
		out["correio"] = c
	}
	escrever(w, 200, out)
}

func (a *App) registrarNota(w http.ResponseWriter, r *http.Request) {
	var f struct {
		Tipo, Texto string
		Finalizar   bool
	}
	if lerJSON(w, r, &f, 32768) {
		responder(w, a.Dados.RegistrarNota(r.Context(), idRota(r), f.Tipo, f.Texto, f.Finalizar))
	}
}

func (a *App) classificarCorreio(w http.ResponseWriter, r *http.Request) {
	var f struct{ Classe string }
	if lerJSON(w, r, &f, 4096) {
		responder(w, a.Dados.ClassificarCorreio(r.Context(), idRota(r), f.Classe))
	}
}
