package itens

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/fonte/eprotocolo"
)

// DiasDiretos é a janela padrão, em dias, em que um e-mail direto passa à
// frente de tudo na Entrada e no Abrir o dia (config prioridade.direta_dias).
const DiasDiretos = 5

// Identidade é como o dono aparece nos e-mails: endereços (cabeçalho Para)
// e nomes (menção no assunto ou no corpo).
type Identidade struct {
	Enderecos []string // minúsculos
	Nomes     []string // normalizados (sem acento, minúsculos)
}

var separadores = regexp.MustCompile(`[,;\s]+`)

// IdentidadeDe lê a identidade da configuração: imap.usuario (quando é um
// endereço), usuario.enderecos, notas.remetente e usuario.nome (nome inteiro
// e primeiro nome, este só com 3 letras ou mais).
func IdentidadeDe(cfg map[string]string) Identidade {
	var id Identidade
	vistos := map[string]bool{}
	for _, bruto := range []string{cfg["imap.usuario"], cfg["usuario.enderecos"], cfg["notas.remetente"]} {
		for _, e := range separadores.Split(strings.ToLower(bruto), -1) {
			e = strings.Trim(e, "<>\"' ")
			if strings.Contains(e, "@") && !vistos[e] {
				vistos[e] = true
				id.Enderecos = append(id.Enderecos, e)
			}
		}
	}
	nome := eprotocolo.NormalizarNome(cfg["usuario.nome"])
	if nome != "" {
		id.Nomes = append(id.Nomes, nome)
		if p := strings.Fields(nome)[0]; p != nome && len([]rune(p)) >= 3 {
			id.Nomes = append(id.Nomes, p)
		}
	}
	return id
}

func (id Identidade) vazia() bool { return len(id.Enderecos) == 0 && len(id.Nomes) == 0 }

func (id Identidade) souEu(endereco string) bool {
	endereco = strings.ToLower(strings.TrimSpace(endereco))
	for _, e := range id.Enderecos {
		if e == endereco {
			return true
		}
	}
	return false
}

// noPara diz se um dos endereços do dono está no cabeçalho Para (não no Cc).
func (id Identidade) noPara(para string) bool {
	para = strings.ToLower(para)
	for _, e := range id.Enderecos {
		if strings.Contains(para, e) {
			return true
		}
	}
	return false
}

// cita diz se algum nome do dono aparece como palavra inteira no texto.
func (id Identidade) cita(texto string) bool {
	if len(id.Nomes) == 0 {
		return false
	}
	t := " " + palavras(eprotocolo.NormalizarNome(texto)) + " "
	for _, n := range id.Nomes {
		if strings.Contains(t, " "+n+" ") {
			return true
		}
	}
	return false
}

// palavras troca tudo que não é letra ou dígito por espaço.
func palavras(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

type consultaSQL interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// DiretoDia devolve o dia local do e-mail direto mais recente da conversa do
// item, ou "" se não houver. Direto = não é meu e (estou no Para, ou cita meu
// nome, ou responde a um e-mail da pasta de enviados). Só a pasta Enviados
// configurada em imap.enviados prova que a mensagem original foi minha.
func DiretoDia(q consultaSQL, itemID int64, id Identidade, enviados string) (string, error) {
	if id.vazia() && enviados == "" {
		return "", nil
	}
	rows, err := q.Query(`SELECT e.data, e.de_endereco, e.para, e.assunto, e.corpo_texto, e.in_reply_to
		FROM email e JOIN item_email ie ON ie.email_id = e.id
		WHERE ie.item_id = ? AND e.removido = 0 AND e.pasta <> ?
		ORDER BY e.data DESC`, itemID, enviados)
	if err != nil {
		return "", fmt.Errorf("e-mails diretos: %w", err)
	}
	type msg struct{ data, de, para, assunto, corpo, resp string }
	var msgs []msg
	for rows.Next() {
		var m msg
		if err := rows.Scan(&m.data, &m.de, &m.para, &m.assunto, &m.corpo, &m.resp); err != nil {
			rows.Close()
			return "", err
		}
		msgs = append(msgs, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	for _, m := range msgs {
		if id.souEu(m.de) {
			continue
		}
		direto := id.noPara(m.para) || id.cita(m.assunto+" "+m.corpo)
		if !direto && enviados != "" && m.resp != "" {
			var n int
			if err := q.QueryRow(`SELECT COUNT(*) FROM email WHERE pasta = ? AND message_id = ?`, enviados, m.resp).Scan(&n); err != nil {
				return "", err
			}
			direto = n > 0
		}
		if direto {
			t, err := time.Parse(time.RFC3339, m.data)
			if err != nil {
				continue
			}
			return t.In(dados.Local()).Format("2006-01-02"), nil
		}
	}
	return "", nil
}

// configDireta lê, na mesma transação ou conexão, o que a prioridade direta usa.
func configDireta(q consultaSQL) (Identidade, string, error) {
	rows, err := q.Query(`SELECT chave, valor FROM config WHERE chave IN
		('imap.usuario','usuario.enderecos','notas.remetente','usuario.nome','imap.enviados')`)
	if err != nil {
		return Identidade{}, "", fmt.Errorf("config direta: %w", err)
	}
	defer rows.Close()
	cfg := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return Identidade{}, "", err
		}
		cfg[k] = v
	}
	return IdentidadeDe(cfg), strings.TrimSpace(cfg["imap.enviados"]), rows.Err()
}

// atualizarDiretoTx grava item.direto_dia (só e-mails; os demais tipos ficam NULL).
func atualizarDiretoTx(tx *sql.Tx, itemID int64, tipo string) error {
	var dia any
	if tipo == "email" {
		id, env, err := configDireta(tx)
		if err != nil {
			return err
		}
		d, err := DiretoDia(tx, itemID, id, env)
		if err != nil {
			return err
		}
		if d != "" {
			dia = d
		}
	}
	_, err := tx.Exec(`UPDATE item SET direto_dia = ? WHERE id = ?`, dia, itemID)
	return err
}

// DiasDiretosCfg lê prioridade.direta_dias (1 a 30), padrão 5.
func DiasDiretosCfg(db *sql.DB) int {
	var v string
	_ = db.QueryRow(`SELECT valor FROM config WHERE chave = 'prioridade.direta_dias'`).Scan(&v)
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < 1 || n > 30 {
		return DiasDiretos
	}
	return n
}

// CorteDireto é o primeiro dia (inclusive) em que um e-mail direto ainda conta.
func CorteDireto(db *sql.DB, hoje string) string {
	t, err := time.Parse("2006-01-02", hoje)
	if err != nil {
		return "9999-12-31"
	}
	return t.AddDate(0, 0, -DiasDiretosCfg(db)).Format("2006-01-02")
}
