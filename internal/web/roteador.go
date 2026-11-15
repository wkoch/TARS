package web

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
)

// rodapeDireta avisa que a resposta veio direto do banco, sem o modelo de texto.
const rodapeDireta = "\n\n(Resposta direta dos dados, sem o modelo de texto. Se queria outra coisa, diga com mais detalhe.)"

// respostaDireta responde as consultas que o roteador reconhece com SQL pronto
// (spec-memoria-aprendizado.md 16). ok=false quando a consulta não é conhecida.
func (s *Servidor) respostaDireta(consulta string) (string, bool) {
	hoje := dados.Hoje()
	switch consulta {
	case "vence":
		ate := diaMais(hoje, 7)
		rows, err := s.db.Query(`SELECT titulo, solicitante, prazo FROM item
			WHERE prazo IS NOT NULL AND prazo <> '' AND prazo <= ? AND estado NOT IN ('concluido','descartado')
			ORDER BY prazo, score DESC LIMIT 12`, ate)
		if err != nil {
			return "", false
		}
		defer rows.Close()
		var atrasados, proximos []string
		for rows.Next() {
			var titulo, sol, prazo string
			if rows.Scan(&titulo, &sol, &prazo) != nil {
				continue
			}
			l := "- " + dataCurta(prazo) + " · " + titulo + quemPediu(sol)
			if prazo < hoje {
				atrasados = append(atrasados, l)
			} else {
				proximos = append(proximos, l)
			}
		}
		if len(atrasados)+len(proximos) == 0 {
			return "Nada vence nos próximos 7 dias e não há prazo atrasado." + rodapeDireta, true
		}
		var b strings.Builder
		if len(atrasados) > 0 {
			b.WriteString("Atrasados:\n" + strings.Join(atrasados, "\n") + "\n\n")
		}
		if len(proximos) > 0 {
			b.WriteString("Vencem até " + dataCurta(ate) + ":\n" + strings.Join(proximos, "\n"))
		}
		return strings.TrimSpace(b.String()) + rodapeDireta, true
	case "falta":
		var aberto int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM dia WHERE data = ? AND fechado_em IS NULL`, hoje).Scan(&aberto)
		if aberto == 0 {
			var fechado int
			_ = s.db.QueryRow(`SELECT COUNT(*) FROM dia WHERE data = ?`, hoje).Scan(&fechado)
			if fechado > 0 {
				return "O dia de hoje já foi fechado." + rodapeDireta, true
			}
			return "O dia de hoje ainda não foi aberto. Abra em Hoje para escolher as 6 linhas." + rodapeDireta, true
		}
		rows, err := s.db.Query(`SELECT e.posicao, i.titulo, COALESCE(e.resultado,'') FROM escolha e JOIN item i ON i.id = e.item_id
			WHERE e.data = ? AND (e.resultado IS NULL OR e.resultado = 'feito') ORDER BY e.posicao`, hoje)
		if err != nil {
			return "", false
		}
		defer rows.Close()
		var falta []string
		feitas := 0
		for rows.Next() {
			var pos int
			var titulo, res string
			if rows.Scan(&pos, &titulo, &res) != nil {
				continue
			}
			if res == "feito" {
				feitas++
				continue
			}
			falta = append(falta, fmt.Sprintf("%d. %s", pos, titulo))
		}
		if len(falta) == 0 {
			return fmt.Sprintf("Nada falta na folha de hoje: %d %s feita%s.", feitas, pluralTxt(feitas, "linha", "linhas"), pluralTxt(feitas, "", "s")) + rodapeDireta, true
		}
		return fmt.Sprintf("Faltam %d na folha de hoje (%d feita%s):\n", len(falta), feitas, pluralTxt(feitas, "", "s")) + strings.Join(falta, "\n") + rodapeDireta, true
	case "quem":
		rows, err := s.db.Query(`SELECT aguardando_quem, titulo, COALESCE(aguardando_ate,'') FROM item
			WHERE estado = 'aguardando' AND aguardando_quem <> '' ORDER BY aguardando_quem COLLATE NOCASE, aguardando_ate LIMIT 30`)
		if err != nil {
			return "", false
		}
		defer rows.Close()
		var b strings.Builder
		ultimo := ""
		n := 0
		for rows.Next() {
			var quem, titulo, ate string
			if rows.Scan(&quem, &titulo, &ate) != nil {
				continue
			}
			if !strings.EqualFold(quem, ultimo) {
				if n > 0 {
					b.WriteString("\n")
				}
				b.WriteString(quem + ":\n")
				ultimo = quem
			}
			l := "- " + titulo
			if ate != "" {
				l += " (checar em " + dataCurta(ate) + ")"
			}
			b.WriteString(l + "\n")
			n++
		}
		if n == 0 {
			return "Nenhum item está com outra pessoa agora." + rodapeDireta, true
		}
		return strings.TrimSpace(b.String()) + rodapeDireta, true
	}
	return "", false
}

// memorizarDireto guarda a nota que o roteador tirou de "lembre que…".
func (s *Servidor) memorizarDireto(nota, tipo string) (string, bool) {
	if s.mem == nil {
		return "", false
	}
	var r struct {
		OK        bool   `json:"ok"`
		JaExistia bool   `json:"ja_existia"`
		Erro      string `json:"erro"`
	}
	if json.Unmarshal([]byte(s.mem.Memorizar(nota, tipo, "global", 0)), &r) != nil || !r.OK {
		return "", false
	}
	if r.JaExistia {
		return "Eu já sabia disso: “" + nota + "”. Reforcei a lembrança. Ela está em IA → Memória → Lembranças.", true
	}
	return "Guardei: “" + nota + "”. Para mudar ou esquecer, vá em IA → Memória → Lembranças.", true
}

func diaMais(data string, dias int) string {
	t, err := time.ParseInLocation("2006-01-02", data, dados.Local())
	if err != nil {
		return data
	}
	return t.AddDate(0, 0, dias).Format("2006-01-02")
}

var diasCurtos = [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}

func dataCurta(data string) string {
	t, err := time.ParseInLocation("2006-01-02", data, dados.Local())
	if err != nil {
		return data
	}
	return t.Format("02/01") + " (" + diasCurtos[t.Weekday()] + ")"
}

func quemPediu(sol string) string {
	if sol = strings.TrimSpace(sol); sol != "" {
		return " — " + sol
	}
	return ""
}

func pluralTxt(n int, um, varios string) string {
	if n == 1 {
		return um
	}
	return varios
}

// gravarRespostaDireta guarda a pergunta e a resposta na conversa e o evento
// "assistente_direto", que o Diário usa para medir o roteador (etapa 8).
func (s *Servidor) gravarRespostaDireta(conv int64, pedido, resposta string, rota ia.Rota) {
	agora := dados.Agora()
	_, _ = s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto) VALUES (?,?,?,?)`, conv, agora, "dono", pedido)
	res, err := s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto) VALUES (?,?,?,?)`, conv, agora, "tars", resposta)
	if err != nil {
		return
	}
	msg, _ := res.LastInsertId()
	info, _ := json.Marshal(map[string]any{"conversa": conv, "msg": msg, "consulta": rota.Consulta})
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	if dados.RegistrarEvento(tx, "assistente_direto", nil, nil, "", rota.Tipo, "sistema", string(info)) != nil {
		tx.Rollback()
		return
	}
	_ = tx.Commit()
}
