package biblioteca

import (
	"database/sql"
	"fmt"
	"path"
	"strings"
)

func validarEscopo(db *sql.DB, projeto int64, pasta string) error {
	if projeto < 0 {
		return fmt.Errorf("projeto inválido")
	}
	if projeto > 0 {
		var n int
		if err := db.QueryRow(`SELECT id FROM projeto WHERE id=?`, projeto).Scan(&n); err != nil {
			return fmt.Errorf("projeto não encontrado")
		}
	}
	if pasta != "" && (path.IsAbs(pasta) || path.Clean(pasta) != pasta || strings.ContainsAny(pasta, "\\:\x00\r\n") || pasta == ".." || strings.HasPrefix(pasta, "../") || len(pasta) > 512) {
		return fmt.Errorf("pasta inválida")
	}
	return nil
}
func (r *Repositorio) Pastas(projeto int64) ([]string, error) {
	rows, err := r.DB.Query(`SELECT caminho FROM biblioteca_pasta WHERE COALESCE(projeto_id,0)=? UNION SELECT pasta FROM documento WHERE COALESCE(projeto_id,0)=? AND pasta<>'' ORDER BY 1`, projeto, projeto)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (r *Repositorio) CriarPasta(projeto int64, pai, nome string) error {
	nome = strings.TrimSpace(nome)
	if nome == "" || strings.ContainsAny(nome, "/\\") || nome == "." || nome == ".." {
		return fmt.Errorf("informe um nome de pasta válido")
	}
	p := path.Join(pai, nome)
	if err := validarEscopo(r.DB, projeto, p); err != nil {
		return err
	}
	_, err := r.DB.Exec(`INSERT INTO biblioteca_pasta(projeto_id,caminho) VALUES(NULLIF(?,0),?)`, projeto, p)
	if err != nil {
		return fmt.Errorf("a pasta não pôde ser criada; confira se já existe")
	}
	return nil
}
func (r *Repositorio) MoverDocumento(id, projeto int64, pasta string) error {
	if err := validarEscopo(r.DB, projeto, pasta); err != nil {
		return err
	}
	var origem string
	if err := r.DB.QueryRow(`SELECT origem FROM documento WHERE id=? AND COALESCE(projeto_id,0)=?`, id, projeto).Scan(&origem); err != nil {
		return fmt.Errorf("documento não encontrado")
	}
	if origem != "" {
		return fmt.Errorf("a pasta deste arquivo acompanha a origem monitorada")
	}
	_, err := r.DB.Exec(`UPDATE documento SET pasta=? WHERE id=?`, pasta, id)
	return err
}
func (r *Repositorio) RenomearPasta(projeto int64, anterior, nome string) error {
	if anterior == "" {
		return fmt.Errorf("não é possível renomear a raiz")
	}
	if err := validarEscopo(r.DB, projeto, anterior); err != nil {
		return err
	}
	nome = strings.TrimSpace(nome)
	if nome == "" || strings.ContainsAny(nome, "/\\") || nome == "." || nome == ".." {
		return fmt.Errorf("nome inválido")
	}
	pai := path.Dir(anterior)
	if pai == "." {
		pai = ""
	}
	novo := path.Join(pai, nome)
	if err := validarEscopo(r.DB, projeto, novo); err != nil {
		return err
	}
	if novo == anterior {
		return nil
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM documento WHERE COALESCE(projeto_id,0)=? AND origem<>'' AND (pasta=? OR substr(pasta,1,length(?)+1)=?||'/')`, projeto, anterior, anterior, anterior).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("pastas monitoradas acompanham os nomes na origem")
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM biblioteca_pasta WHERE COALESCE(projeto_id,0)=? AND caminho=?`, projeto, novo).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("já existe uma pasta com esse nome")
	}
	res, err := tx.Exec(`UPDATE biblioteca_pasta SET caminho=?||substr(caminho,length(?)+1) WHERE COALESCE(projeto_id,0)=? AND (caminho=? OR substr(caminho,1,length(?)+1)=?||'/')`, novo, anterior, projeto, anterior, anterior, anterior)
	if err != nil {
		return err
	}
	n64, _ := res.RowsAffected()
	if n64 == 0 {
		return fmt.Errorf("pasta não encontrada")
	}
	_, err = tx.Exec(`UPDATE documento SET pasta=?||substr(pasta,length(?)+1) WHERE COALESCE(projeto_id,0)=? AND (pasta=? OR substr(pasta,1,length(?)+1)=?||'/')`, novo, anterior, projeto, anterior, anterior, anterior)
	if err != nil {
		return err
	}
	return tx.Commit()
}
