package memoria

import "strings"

// TetoPerfil é o teto, em tokens, das linhas do dono que vão no estado da
// triagem do Jev (spec-memoria-aprendizado.md 16, "Triagem personalizada").
const TetoPerfil = 250

// chaveHabito é o texto que liga um hábito a um pedido ou item: o nome do
// solicitante como aparece nos itens, o projeto ou o valor da regra.
func chaveHabito(h Habito) string {
	chave := strings.ToLower(h.Valor)
	if h.Nome != "" {
		chave = strings.ToLower(strings.TrimSpace(h.Nome))
	}
	if h.ProjetoNome != "" {
		chave = strings.ToLower(h.ProjetoNome)
	}
	return chave
}

// Perfil são as linhas que a triagem leva antes do item: os hábitos ativos
// ligados a ele (remetente, domínio, solicitante, projeto) e as lembranças
// quentes de escopo global. Sem IA e sem marcar uso: a triagem roda em todo
// item novo e não deve esquentar lembranças sozinha. Vazio quando a memória
// está pausada ou não há nada.
func (m *Motor) Perfil(alvo string) string {
	if Pausada(m.db) {
		return ""
	}
	alvo = strings.ToLower(alvo)
	var linhas []string
	usado := 0
	cabe := func(l string) {
		if t := tokens(l); usado+t <= TetoPerfil {
			usado += t
			linhas = append(linhas, l)
		}
	}
	if hs, err := ativosTodos(m.db); err == nil {
		for _, h := range hs {
			// Os de identidade (remetente, domínio, solicitante) só quando são
			// deste item; os de significado (descartável, ação, tipo) valem para
			// qualquer item. Os de projeto ficam de fora: a triagem ainda não
			// sabe o projeto do item.
			ligado := false
			switch h.Campo {
			case "remetente", "dominio", "solicitante":
				for _, c := range []string{strings.ToLower(h.Valor), strings.ToLower(strings.TrimSpace(h.Nome))} {
					if len(c) >= 3 && strings.Contains(alvo, c) {
						ligado = true
					}
				}
			case "descartavel", "acao", "tipo":
				ligado = true
			}
			if ligado {
				cabe("- Hábito do dono: " + strings.TrimSuffix(h.Texto, ".") + " (" + h.Evidencia + ").")
			}
		}
	}
	if rows, err := m.db.Query(`SELECT `+colunasLembranca+` FROM lembranca l WHERE l.estado = 'quente' AND l.escopo = 'global' ORDER BY l.calor DESC LIMIT ?`, Quentes); err == nil {
		ls, _ := escanearLembrancas(rows)
		for _, l := range ls {
			cabe("- " + l.Texto)
		}
	}
	if len(linhas) == 0 {
		return ""
	}
	return strings.Join(linhas, "\n")
}
