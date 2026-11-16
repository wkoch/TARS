// Package biblioteca guarda documentos e versões locais. Nenhum conteúdo vai ao painel.
package biblioteca

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"tars/internal/conversor"
	"tars/internal/dados"
	"tars/internal/projetos"
)

type Repositorio struct {
	DB  *sql.DB
	Dir string
}

func Novo(db *sql.DB, dir string) *Repositorio { return &Repositorio{db, dir} }

type Documento struct {
	ProjetoID                            int64
	Pasta, Origem                        string
	Ausente                              bool
	ID                                   int64
	Titulo, Descricao, Cor, AtualizadoEm string
	VersaoAtual                          int64
	Numero                               int
	Arquivado                            bool
	Aviso                                string
	Tags                                 []Tag
}
type Versao struct {
	ID, DocumentoID               int64
	Numero                        int
	NomeOriginal, Extensao        string
	Tamanho                       int64
	SHA256, Nota, Aviso, CriadoEm string
}
type Tag struct {
	ID        int64
	Nome, Cor string
}
type Metadados struct {
	ProjetoID              int64
	Pasta, Origem          string
	Titulo, Descricao, Cor string
	Tags                   []string
}

func corValida(c string) bool {
	for _, v := range projetos.Cores {
		if c == v {
			return true
		}
	}
	return false
}
func limpar(m Metadados) (Metadados, error) {
	m.Titulo = strings.TrimSpace(m.Titulo)
	if m.Titulo == "" {
		return m, fmt.Errorf("informe o título")
	}
	if m.Cor == "" {
		m.Cor = projetos.Cores[0]
	}
	m.Cor = projetos.NormalizarCor(m.Cor)
	if !corValida(m.Cor) {
		return m, fmt.Errorf("cor inválida")
	}
	return m, nil
}
func (r *Repositorio) pasta(id int64, n int) string {
	return filepath.Join(r.Dir, "biblioteca", strconv.FormatInt(id, 10), strconv.Itoa(n))
}
func (r *Repositorio) Enviar(ctx context.Context, id int64, m Metadados, nome, nota string, b []byte) (int64, error) {
	var err error
	if id == 0 {
		if m.Titulo == "" {
			m.Titulo = strings.TrimSuffix(filepath.Base(nome), filepath.Ext(nome))
		}
		if err = validarEscopo(r.DB, m.ProjetoID, m.Pasta); err != nil {
			return 0, err
		}
		m, err = limpar(m)
		if err != nil {
			return 0, err
		}
	}
	cfg, err := dados.ObterConfig(r.DB)
	if err != nil {
		return 0, err
	}
	md, aviso, err := conversor.Converter(ctx, nome, b, cfg["biblioteca.pdftotext"])
	if err != nil {
		return 0, err
	}
	hash := sha256.Sum256(b)
	sha := hex.EncodeToString(hash[:])
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(nome)), ".")
	dados.BibliotecaMu.Lock()
	defer dados.BibliotecaMu.Unlock()
	tx, err := r.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if id == 0 {
		res, err := tx.Exec(`INSERT INTO documento(titulo,descricao,cor,criado_em,atualizado_em,projeto_id,pasta,origem) VALUES (?,?,?,?,?,NULLIF(?,0),?,?)`, m.Titulo, m.Descricao, m.Cor, dados.Agora(), dados.Agora(), m.ProjetoID, m.Pasta, m.Origem)
		if err != nil {
			return 0, err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return 0, err
		}
	} else {
		var arquivado bool
		if err := tx.QueryRow(`SELECT titulo,arquivado FROM documento WHERE id=?`, id).Scan(&m.Titulo, &arquivado); err != nil {
			return 0, fmt.Errorf("documento não encontrado")
		}
		if arquivado {
			return 0, fmt.Errorf("desarquive antes de enviar nova versão")
		}
	}
	var repetida int
	err = tx.QueryRow(`SELECT numero FROM versao WHERE documento_id=? AND sha256=?`, id, sha).Scan(&repetida)
	if err == nil {
		return 0, fmt.Errorf("igual à versão %d", repetida)
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	var numero int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(numero),0)+1 FROM versao WHERE documento_id=?`, id).Scan(&numero); err != nil {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO versao(documento_id,numero,nome_original,extensao,tamanho,sha256,nota,aviso,criado_em) VALUES (?,?,?,?,?,?,?,?,?)`, id, numero, filepath.Base(nome), ext, len(b), sha, nota, aviso, dados.Agora())
	if err != nil {
		return 0, err
	}
	vid, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`UPDATE documento SET versao_atual=?,atualizado_em=? WHERE id=?`, vid, dados.Agora(), id); err != nil {
		return 0, err
	}
	if numero == 1 {
		if err := tagsTx(tx, id, m.Tags); err != nil {
			return 0, err
		}
	}
	if err := indexar(tx, id, vid, m.Titulo, md, cfg); err != nil {
		return 0, err
	}
	destino := r.pasta(id, numero)
	if err := dados.DiretorioPrivado(filepath.Dir(destino)); err != nil {
		return 0, err
	}
	// Diretório órfão de uma interrupção não é substituído silenciosamente.
	if _, err := os.Lstat(destino); err == nil {
		return 0, fmt.Errorf("versão incompleta em disco; confira o backup antes de tentar de novo")
	}
	if err := dados.DiretorioPrivado(destino); err != nil {
		return 0, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(destino)
		}
	}()
	for n, conteudo := range map[string][]byte{"original." + ext: b, "conteudo.md": []byte(md)} {
		p := filepath.Join(destino, n)
		if err := os.WriteFile(p, conteudo, 0600); err != nil {
			return 0, err
		}
		if err := dados.RestringirArquivo(p); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	ok = true
	return id, nil
}
func tagsTx(tx *sql.Tx, id int64, tags []string) error {
	if _, err := tx.Exec(`DELETE FROM documento_tag WHERE documento_id=?`, id); err != nil {
		return err
	}
	for _, nome := range tags {
		nome = strings.TrimSpace(nome)
		if nome == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO tag(nome, cor) VALUES (?, ?) ON CONFLICT(nome) DO NOTHING`, nome, projetos.Cores[5]); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO documento_tag(documento_id,tag_id) SELECT ?,id FROM tag WHERE nome=?`, id, nome); err != nil {
			return err
		}
	}
	return nil
}
func (r *Repositorio) Obter(id int64) (Documento, error) {
	var d Documento
	err := r.DB.QueryRow(`SELECT d.id,d.titulo,d.descricao,d.cor,COALESCE(d.versao_atual,0),d.arquivado,d.atualizado_em,COALESCE(v.numero,0),COALESCE(v.aviso,''),COALESCE(d.projeto_id,0),d.pasta,d.origem,d.ausente FROM documento d LEFT JOIN versao v ON v.id=d.versao_atual WHERE d.id=?`, id).Scan(&d.ID, &d.Titulo, &d.Descricao, &d.Cor, &d.VersaoAtual, &d.Arquivado, &d.AtualizadoEm, &d.Numero, &d.Aviso, &d.ProjetoID, &d.Pasta, &d.Origem, &d.Ausente)
	if err != nil {
		return d, err
	}
	d.Tags, err = r.tagsDo(id)
	return d, err
}
func (r *Repositorio) Listar(tag, cor string, arquivados bool) ([]Documento, error) {
	return r.ListarProjeto(0, tag, cor, arquivados)
}
func (r *Repositorio) ListarProjeto(projeto int64, tag, cor string, arquivados bool) ([]Documento, error) {
	rows, err := r.DB.Query(`SELECT id FROM documento WHERE COALESCE(projeto_id,0)=? AND arquivado=? AND (?='' OR cor=?) AND (?='' OR EXISTS(SELECT 1 FROM documento_tag dt JOIN tag t ON t.id=dt.tag_id WHERE dt.documento_id=documento.id AND t.nome=?)) ORDER BY atualizado_em DESC,id DESC`, projeto, arquivados, cor, cor, tag, tag)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var ds []Documento
	for _, id := range ids {
		d, err := r.Obter(id)
		if err != nil {
			return nil, err
		}
		ds = append(ds, d)
	}
	return ds, nil
}
func (r *Repositorio) Tags() ([]Tag, error) { return r.tagsDo(0) }
func (r *Repositorio) tagsDo(id int64) ([]Tag, error) {
	q := `SELECT id,nome,cor FROM tag`
	if id != 0 {
		q += ` WHERE id IN (SELECT tag_id FROM documento_tag WHERE documento_id=?)`
	}
	q += ` ORDER BY nome`
	args := []any{}
	if id != 0 {
		args = append(args, id)
	}
	rows, err := r.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Nome, &t.Cor); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}
func (r *Repositorio) Versoes(id int64) ([]Versao, error) {
	rows, err := r.DB.Query(`SELECT id,documento_id,numero,nome_original,extensao,tamanho,sha256,nota,aviso,criado_em FROM versao WHERE documento_id=? ORDER BY numero DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var vs []Versao
	for rows.Next() {
		var v Versao
		if err := rows.Scan(&v.ID, &v.DocumentoID, &v.Numero, &v.NomeOriginal, &v.Extensao, &v.Tamanho, &v.SHA256, &v.Nota, &v.Aviso, &v.CriadoEm); err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, rows.Err()
}
func (r *Repositorio) Conteudo(id int64, n int) (string, error) {
	if n < 1 || id < 1 {
		return "", fmt.Errorf("versão inválida")
	}
	var existe int
	if err := r.DB.QueryRow(`SELECT 1 FROM versao WHERE documento_id=? AND numero=?`, id, n).Scan(&existe); err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(r.pasta(id, n), "conteudo.md"))
	return string(b), err
}
func (r *Repositorio) Original(id int64, n int) (string, string, error) {
	var nome, ext string
	if err := r.DB.QueryRow(`SELECT nome_original,extensao FROM versao WHERE documento_id=? AND numero=?`, id, n).Scan(&nome, &ext); err != nil {
		return "", "", err
	}
	if strings.ContainsAny(ext, "/\\.") {
		return "", "", fmt.Errorf("extensão inválida")
	}
	return filepath.Join(r.pasta(id, n), "original."+ext), nome, nil
}
func (r *Repositorio) Editar(id int64, m Metadados) error {
	m, err := limpar(m)
	if err != nil {
		return err
	}
	dados.BibliotecaMu.Lock()
	defer dados.BibliotecaMu.Unlock()
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE documento SET titulo=?,descricao=?,cor=?,atualizado_em=? WHERE id=?`, m.Titulo, m.Descricao, m.Cor, dados.Agora(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return sql.ErrNoRows
	}
	if err := tagsTx(tx, id, m.Tags); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE trecho SET titulo=? WHERE documento_id=?`, m.Titulo, id); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repositorio) Arquivar(id int64, arquivar bool) error {
	dados.BibliotecaMu.Lock()
	defer dados.BibliotecaMu.Unlock()
	d, err := r.Obter(id)
	if err != nil {
		return err
	}
	md, err := r.Conteudo(id, d.Numero)
	if err != nil {
		return err
	}
	cfg, err := dados.ObterConfig(r.DB)
	if err != nil {
		return err
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE documento SET arquivado=?,atualizado_em=? WHERE id=?`, arquivar, dados.Agora(), id); err != nil {
		return err
	}
	if arquivar {
		_, err = tx.Exec(`DELETE FROM trecho WHERE documento_id=?`, id)
	} else {
		err = indexar(tx, id, d.VersaoAtual, d.Titulo, md, cfg)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repositorio) Apagar(id int64) error {
	dados.BibliotecaMu.Lock()
	defer dados.BibliotecaMu.Unlock()
	d, err := r.Obter(id)
	if err != nil {
		return err
	}
	if !d.Arquivado {
		return fmt.Errorf("arquive o documento antes de apagar")
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM trecho WHERE documento_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM documento WHERE id=? AND arquivado=1`, id); err != nil {
		return err
	}
	// Renomeia antes do commit: rollback restaura o diretório original.
	pasta := filepath.Dir(r.pasta(id, 1))
	removido := pasta + ".apagar"
	if err := os.Rename(pasta, removido); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		os.Rename(removido, pasta)
		return err
	}
	return os.RemoveAll(removido)
}
func (r *Repositorio) EditarTag(id int64, nome, cor string) error {
	if strings.TrimSpace(nome) == "" {
		return fmt.Errorf("informe o nome da tag")
	}
	cor = projetos.NormalizarCor(cor)
	if !corValida(cor) {
		return fmt.Errorf("cor inválida")
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var anterior string
	if err := tx.QueryRow(`SELECT nome FROM tag WHERE id=?`, id).Scan(&anterior); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE tag SET nome=?,cor=? WHERE id=?`, strings.TrimSpace(nome), cor, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE prompt SET contexto=?,atualizado_em=? WHERE contexto=?`, "biblioteca:"+strings.TrimSpace(nome), dados.Agora(), "biblioteca:"+anterior); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repositorio) ApagarTag(id int64) error {
	res, err := r.DB.Exec(`DELETE FROM tag WHERE id=? AND NOT EXISTS(SELECT 1 FROM documento_tag WHERE tag_id=?)`, id, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("tag usada por documentos ou não encontrada")
	}
	return nil
}
