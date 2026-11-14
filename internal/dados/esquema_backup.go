package dados

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// ValidarEsquemaBackup compara o banco recebido com SQL embutido e confiável.
// SQL de tabelas, views, índices ou triggers do arquivo nunca é executado.
func ValidarEsquemaBackup(db *sql.DB) error {
	const controle = `CREATE TABLE schema_migracao(versao INTEGER PRIMARY KEY, aplicada_em TEXT NOT NULL)`
	var tipo, def string
	if err := db.QueryRow(`SELECT type,sql FROM sqlite_schema WHERE name='schema_migracao'`).Scan(&tipo, &def); err != nil {
		return fmt.Errorf("backup sem controle de versão: %w", err)
	}
	normal := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	if tipo != "table" || normal(def) != controle {
		return fmt.Errorf("controle de versão do backup inválido")
	}
	rows, err := db.Query(`SELECT versao FROM schema_migracao ORDER BY versao LIMIT 1000`)
	if err != nil {
		return err
	}
	var versoes []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		versoes = append(versoes, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(versoes) == 0 {
		return fmt.Errorf("backup sem migrações")
	}
	arquivos, err := migracoesFS.ReadDir("migracoes")
	if err != nil {
		return err
	}
	var nomes []string
	for _, a := range arquivos {
		if strings.HasSuffix(a.Name(), ".sql") {
			nomes = append(nomes, a.Name())
		}
	}
	sort.Strings(nomes)
	ref, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer ref.Close()
	ref.SetMaxOpenConns(1)
	if _, err := ref.Exec(controle); err != nil {
		return err
	}
	ultimo := versoes[len(versoes)-1]
	n := 0
	for _, nome := range nomes {
		var v int
		if _, err := fmt.Sscanf(nome, "%4d_", &v); err != nil {
			return err
		}
		if v > ultimo {
			break
		}
		if n >= len(versoes) || versoes[n] != v {
			return fmt.Errorf("migrações do backup incompletas ou incompatíveis")
		}
		b, err := migracoesFS.ReadFile("migracoes/" + nome)
		if err != nil {
			return err
		}
		if _, err := ref.Exec(string(b)); err != nil {
			return fmt.Errorf("validar esquema de referência: %w", err)
		}
		n++
	}
	if n != len(versoes) {
		return fmt.Errorf("backup de uma versão mais nova; atualize o TARS")
	}
	ler := func(b *sql.DB) (map[string]string, error) {
		rs, err := b.Query(`SELECT type,name,COALESCE(sql,'') FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*' ORDER BY type,name`)
		if err != nil {
			return nil, err
		}
		defer rs.Close()
		m := map[string]string{}
		for rs.Next() {
			var t, n, s string
			if err := rs.Scan(&t, &n, &s); err != nil {
				return nil, err
			}
			m[t+":"+n] = normal(s)
		}
		return m, rs.Err()
	}
	esperado, err := ler(ref)
	if err != nil {
		return err
	}
	recebido, err := ler(db)
	if err != nil {
		return err
	}
	if len(esperado) != len(recebido) {
		return fmt.Errorf("o esquema do backup não corresponde ao TARS")
	}
	for nome, s := range esperado {
		if recebido[nome] != s {
			return fmt.Errorf("esquema incompatível no backup: %s", nome)
		}
	}
	var integridade string
	if err := db.QueryRow(`PRAGMA quick_check`).Scan(&integridade); err != nil || integridade != "ok" {
		return fmt.Errorf("banco do backup não passou na verificação de integridade")
	}
	rs, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rs.Close()
	if rs.Next() {
		return fmt.Errorf("o backup contém referências inválidas")
	}
	return rs.Err()
}
