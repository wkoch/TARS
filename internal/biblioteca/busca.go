package biblioteca

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type Trecho struct {
	DocumentoID, VersaoID         int64
	Ordem                         int
	Titulo, Secao, Texto, Snippet string
}

func Numero(cfg map[string]string, k string, padrao int) int {
	v, err := strconv.Atoi(cfg[k])
	if err != nil || v < 0 {
		return padrao
	}
	return v
}
func Dividir(md string, max, sobre int) []Trecho {
	if max < 1 {
		max = 1200
	}
	if sobre >= max || sobre < 0 {
		sobre = 0
	}
	var out []Trecho
	var secoes [3]string
	var texto strings.Builder
	flush := func() {
		r := []rune(strings.TrimSpace(texto.String()))
		texto.Reset()
		caminho := []string{}
		for _, s := range secoes {
			if s != "" {
				caminho = append(caminho, s)
			}
		}
		for len(r) > 0 {
			fim := len(r)
			if fim > max {
				fim = max
				min := max / 2
				if i := strings.LastIndex(string(r[:fim]), "\n\n"); i >= 0 {
					p := len([]rune(string(r[:fim])[:i]))
					if p >= min {
						fim = p
					}
				}
			}
			out = append(out, Trecho{Secao: strings.Join(caminho, " > "), Texto: string(r[:fim]), Ordem: len(out) + 1})
			if fim == len(r) {
				break
			}
			passo := fim - sobre
			if passo < 1 {
				passo = fim
			}
			r = r[passo:]
		}
	}
	for _, linha := range strings.Split(md, "\n") {
		n := 0
		for n < len(linha) && linha[n] == '#' {
			n++
		}
		if n >= 1 && n <= 3 && len(linha) > n && linha[n] == ' ' {
			flush()
			secoes[n-1] = strings.TrimSpace(linha[n+1:])
			for i := n; i < 3; i++ {
				secoes[i] = ""
			}
		} else {
			texto.WriteString(linha)
			texto.WriteByte('\n')
		}
	}
	flush()
	return out
}
func indexar(tx *sql.Tx, id, vid int64, titulo, md string, cfg map[string]string) error {
	if _, err := tx.Exec(`DELETE FROM trecho WHERE documento_id=?`, id); err != nil {
		return err
	}
	for _, t := range Dividir(md, Numero(cfg, "biblioteca.trecho_max", 1200), Numero(cfg, "biblioteca.sobreposicao", 150)) {
		if _, err := tx.Exec(`INSERT INTO trecho(titulo,secao,texto,documento_id,versao_id,ordem) VALUES (?,?,?,?,?,?)`, titulo, t.Secao, t.Texto, id, vid, t.Ordem); err != nil {
			return err
		}
	}
	return nil
}
func Consulta(s string) string {
	var termos []string
	var b strings.Builder
	frase := false
	flush := func() {
		t := strings.TrimSpace(b.String())
		b.Reset()
		if t != "" {
			termos = append(termos, `"`+strings.ReplaceAll(t, `"`, `""`)+`"`)
		}
	}
	for _, r := range s {
		if r == '"' {
			flush()
			frase = !frase
			continue
		}
		if unicode.IsSpace(r) && !frase {
			flush()
		} else {
			b.WriteRune(r)
		}
	}
	flush()
	return strings.Join(termos, " OR ")
}
func Buscar(db *sql.DB, q, tag string, limite int) ([]Trecho, error) {
	return BuscarProjeto(db, q, tag, limite, 0)
}
func BuscarProjeto(db *sql.DB, q, tag string, limite int, projeto int64) ([]Trecho, error) {
	q = Consulta(q)
	if q == "" {
		return nil, nil
	}
	if limite < 1 || limite > 30 {
		limite = 30
	}
	rows, err := db.Query(`SELECT t.documento_id,t.versao_id,t.ordem,t.titulo,t.secao,t.texto,snippet(trecho,2,'[[',']]',' … ',24) FROM trecho t JOIN documento d ON d.id=t.documento_id WHERE trecho MATCH ? AND d.arquivado=0 AND d.ausente=0 AND COALESCE(d.projeto_id,0)=? AND (?='' OR EXISTS(SELECT 1 FROM documento_tag dt JOIN tag g ON g.id=dt.tag_id WHERE dt.documento_id=d.id AND g.nome=?)) ORDER BY bm25(trecho) LIMIT ?`, q, projeto, tag, tag, limite)
	if err != nil {
		return nil, fmt.Errorf("buscar biblioteca: %w", err)
	}
	defer rows.Close()
	var ts []Trecho
	for rows.Next() {
		var t Trecho
		if err := rows.Scan(&t.DocumentoID, &t.VersaoID, &t.Ordem, &t.Titulo, &t.Secao, &t.Texto, &t.Snippet); err != nil {
			return nil, err
		}
		ts = append(ts, t)
	}
	return ts, rows.Err()
}
func Contexto(db *sql.DB, q, tag string) (string, []Trecho, error) {
	return ContextoProjeto(db, q, tag, 0)
}
func ContextoProjeto(db *sql.DB, q, tag string, projeto int64) (string, []Trecho, error) {
	ts, err := BuscarProjeto(db, q, tag, 8, projeto)
	if err != nil {
		return "", nil, err
	}
	return Formatar(ts), ts, nil
}

// Formatar numera os trechos como o modelo forte os cita ([n]).
func Formatar(ts []Trecho) string {
	var b strings.Builder
	for i, t := range ts {
		fmt.Fprintf(&b, "[%d] %s — %s\n%s\n\n", i+1, t.Titulo, t.Secao, t.Texto)
	}
	return b.String()
}
