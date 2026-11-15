package biblioteca

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"tars/internal/conversor"
	"tars/internal/dados"
	"unicode/utf8"
)

type ArquivoOrigem struct {
	DocumentoID, ProjetoID                   int64
	Diretorio, Relativo, SHA256, Texto, Nome string
	Editavel                                 bool
	Tamanho                                  int64
}
type ConfirmacaoOrigem struct {
	Diretorio, SHA256 string
	Autorizada        bool
}

func (r *Repositorio) abrirOrigem(projeto int64) (*os.Root, OrigemProjeto, error) {
	o, err := r.OrigemProjeto(projeto)
	if err != nil {
		return nil, o, err
	}
	if o.Diretorio == "" || !o.Ativa {
		return nil, o, fmt.Errorf("ative e confirme a pasta deste projeto antes de alterar arquivos")
	}
	info, err := os.Lstat(o.Diretorio)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, o, fmt.Errorf("pasta de origem indisponível")
	}
	root, err := os.OpenRoot(o.Diretorio)
	return root, o, err
}
func semLinks(root *os.Root, rel string) error {
	if rel == "" || rel == "." || filepath.IsAbs(rel) || filepath.Clean(rel) != rel || strings.ContainsAny(rel, "\x00:\r\n") || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("caminho inválido")
	}
	partes := strings.Split(filepath.ToSlash(rel), "/")
	p := ""
	for _, parte := range partes {
		p = filepath.Join(p, parte)
		i, err := root.Lstat(p)
		if err != nil {
			return err
		}
		if i.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("links simbólicos não podem ser alterados")
		}
	}
	return nil
}
func lerOrigem(root *os.Root, rel string) ([]byte, os.FileInfo, error) {
	if err := semLinks(root, rel); err != nil {
		return nil, nil, err
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > conversor.MaxTamanho {
		return nil, nil, fmt.Errorf("o arquivo deve ser regular e ter até 50 MB")
	}
	b, err := io.ReadAll(io.LimitReader(f, conversor.MaxTamanho+1))
	if err != nil {
		return nil, nil, err
	}
	atual, err := root.Lstat(rel)
	if err != nil {
		return nil, nil, err
	}
	if len(b) > conversor.MaxTamanho || !os.SameFile(info, atual) || info.Size() != atual.Size() || !info.ModTime().Equal(atual.ModTime()) {
		return nil, nil, fmt.Errorf("o arquivo mudou durante a leitura; abra novamente")
	}
	return b, info, nil
}
func shaArquivo(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func editavelOrigem(nome string, b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	switch strings.ToLower(filepath.Ext(nome)) {
	case ".md", ".markdown", ".txt", ".html", ".htm", ".csv":
		return true
	}
	return false
}
func (r *Repositorio) arquivoOrigem(id int64) (ArquivoOrigem, *os.Root, []byte, error) {
	d, err := r.Obter(id)
	if err != nil {
		return ArquivoOrigem{}, nil, nil, err
	}
	if d.Origem == "" {
		return ArquivoOrigem{}, nil, nil, fmt.Errorf("este documento não está ligado a uma pasta externa")
	}
	root, o, err := r.abrirOrigem(d.ProjetoID)
	if err != nil {
		return ArquivoOrigem{}, nil, nil, err
	}
	rel, err := filepath.Rel(o.Diretorio, d.Origem)
	if err != nil {
		root.Close()
		return ArquivoOrigem{}, nil, nil, err
	}
	b, _, err := lerOrigem(root, rel)
	if err != nil {
		root.Close()
		return ArquivoOrigem{}, nil, nil, err
	}
	a := ArquivoOrigem{DocumentoID: id, ProjetoID: d.ProjetoID, Diretorio: o.Diretorio, Relativo: filepath.ToSlash(rel), Nome: filepath.Base(rel), SHA256: shaArquivo(b), Tamanho: int64(len(b)), Editavel: editavelOrigem(rel, b)}
	if a.Editavel {
		a.Texto = string(b)
	}
	return a, root, b, nil
}
func (r *Repositorio) PrepararArquivoOrigem(id int64) (ArquivoOrigem, error) {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	a, root, _, err := r.arquivoOrigem(id)
	if root != nil {
		root.Close()
	}
	return a, err
}
func confereOrigem(a ArquivoOrigem, c ConfirmacaoOrigem) error {
	if !c.Autorizada {
		return fmt.Errorf("autorize expressamente esta operação")
	}
	if a.Diretorio != c.Diretorio || a.SHA256 != c.SHA256 {
		return fmt.Errorf("o arquivo ou a pasta mudou; abra novamente antes de confirmar")
	}
	return nil
}

// guardarOrigem preserva o conteúdo concreto em versões, inclusive antes de uma escrita.
func (r *Repositorio) guardarOrigem(ctx context.Context, id, projeto int64, pasta, origem, nome string, b []byte) (int64, error) {
	if id > 0 {
		var n int
		err := r.DB.QueryRow(`SELECT numero FROM versao WHERE documento_id=? AND sha256=?`, id, shaArquivo(b)).Scan(&n)
		if err == nil {
			return id, r.restaurarVersaoMonitorada(id, n)
		}
		if err != sql.ErrNoRows {
			return 0, err
		}
	}
	return r.Enviar(ctx, id, Metadados{ProjetoID: projeto, Pasta: pasta, Origem: origem}, nome, "Alteração aprovada na pasta do projeto", b)
}
func (r *Repositorio) eventoOrigem(tipo string, projeto int64, antes, depois string) error {
	b, _ := json.Marshal(map[string]string{"pasta": "projeto"})
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = dados.RegistrarEvento(tx, tipo, nil, &projeto, antes, depois, "usuario", string(b)); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repositorio) AlterarArquivoOrigem(ctx context.Context, id int64, c ConfirmacaoOrigem, b []byte) error {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	a, root, original, err := r.arquivoOrigem(id)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = confereOrigem(a, c); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	cfg, err := dados.ObterConfig(r.DB)
	if err != nil {
		return err
	}
	if _, _, err = conversor.Converter(ctx, a.Nome, b, cfg["biblioteca.pdftotext"]); err != nil {
		return err
	}
	pastaOriginal := path.Dir(a.Relativo)
	if pastaOriginal == "." {
		pastaOriginal = ""
	}
	if _, err = r.guardarOrigem(ctx, id, a.ProjetoID, pastaOriginal, filepath.Join(a.Diretorio, filepath.FromSlash(a.Relativo)), a.Nome, original); err != nil {
		return fmt.Errorf("preservar original: %w", err)
	}
	var aleatorio [12]byte
	if _, err = rand.Read(aleatorio[:]); err != nil {
		return err
	}
	temp := filepath.Join(filepath.Dir(filepath.FromSlash(a.Relativo)), ".tars-"+hex.EncodeToString(aleatorio[:])+".tmp")
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	defer f.Close()
	_, err = f.Write(b)
	if err != nil {
		return err
	}
	atual, info, err := lerOrigem(root, filepath.FromSlash(a.Relativo))
	if err != nil {
		return err
	}
	if shaArquivo(atual) != a.SHA256 {
		return fmt.Errorf("o arquivo mudou antes de salvar; abra novamente")
	}
	if err = f.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = root.Rename(temp, filepath.FromSlash(a.Relativo)); err != nil {
		return err
	}
	pasta := path.Dir(a.Relativo)
	if pasta == "." {
		pasta = ""
	}
	if _, err = r.guardarOrigem(ctx, id, a.ProjetoID, pasta, filepath.Join(a.Diretorio, filepath.FromSlash(a.Relativo)), a.Nome, b); err != nil {
		return fmt.Errorf("arquivo alterado; atualize o RAG para completar o índice: %w", err)
	}
	if err = r.eventoOrigem("biblioteca_arquivo_editado", a.ProjetoID, a.Relativo, a.Relativo); err != nil {
		return fmt.Errorf("arquivo alterado; registro local incompleto: %w", err)
	}
	return nil
}
func (r *Repositorio) ApagarArquivoOrigem(ctx context.Context, id int64, c ConfirmacaoOrigem) error {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	a, root, b, err := r.arquivoOrigem(id)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = confereOrigem(a, c); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	pasta := path.Dir(a.Relativo)
	if pasta == "." {
		pasta = ""
	}
	if _, err = r.guardarOrigem(ctx, id, a.ProjetoID, pasta, filepath.Join(a.Diretorio, filepath.FromSlash(a.Relativo)), a.Nome, b); err != nil {
		return err
	}
	atual, _, err := lerOrigem(root, filepath.FromSlash(a.Relativo))
	if err != nil {
		return err
	}
	if shaArquivo(atual) != a.SHA256 {
		return fmt.Errorf("o arquivo mudou antes de apagar; abra novamente")
	}
	if err = root.Remove(filepath.FromSlash(a.Relativo)); err != nil {
		return err
	}
	if _, err = r.DB.Exec(`UPDATE documento SET ausente=1 WHERE id=?`, id); err != nil {
		return fmt.Errorf("arquivo apagado; atualize o RAG para completar o índice: %w", err)
	}
	return r.eventoOrigem("biblioteca_arquivo_apagado", a.ProjetoID, a.Relativo, "")
}
func (r *Repositorio) CriarArquivoOrigem(ctx context.Context, projeto int64, pasta, nome string, m Metadados, b []byte) (int64, error) {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	if err := validarEscopo(r.DB, projeto, pasta); err != nil {
		return 0, err
	}
	if nome == "" || filepath.Base(nome) != nome || strings.ContainsAny(nome, "/\\:\x00\r\n") {
		return 0, fmt.Errorf("nome de arquivo inválido")
	}
	root, o, err := r.abrirOrigem(projeto)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	if pasta != "" {
		if err = semLinks(root, filepath.FromSlash(pasta)); err != nil {
			return 0, err
		}
	}
	cfg, err := dados.ObterConfig(r.DB)
	if err != nil {
		return 0, err
	}
	if _, _, err = conversor.Converter(ctx, nome, b, cfg["biblioteca.pdftotext"]); err != nil {
		return 0, err
	}
	rel := filepath.Join(filepath.FromSlash(pasta), nome)
	f, err := root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return 0, fmt.Errorf("arquivo não criado; confira se já existe: %w", err)
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	fe := f.Close()
	if err == nil {
		err = fe
	}
	if err != nil {
		return 0, fmt.Errorf("arquivo criado parcialmente; confira a origem: %w", err)
	}
	m.ProjetoID = projeto
	m.Pasta = pasta
	m.Origem = filepath.Join(o.Diretorio, rel)
	id, err := r.Enviar(ctx, 0, m, nome, "Criado pelo dono na pasta do projeto", b)
	if err != nil {
		return 0, fmt.Errorf("arquivo criado; use Atualizar RAG para indexá-lo: %w", err)
	}
	return id, r.eventoOrigem("biblioteca_arquivo_criado", projeto, "", filepath.ToSlash(rel))
}

func (r *Repositorio) CriarPastaOrigem(projeto int64, pai, nome string) error {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	if nome == "" || strings.TrimSpace(nome) != nome || strings.ContainsAny(nome, "/\\") || nome == "." || nome == ".." {
		return fmt.Errorf("nome inválido")
	}
	p := path.Join(pai, nome)
	if err := validarEscopo(r.DB, projeto, p); err != nil {
		return err
	}
	root, _, err := r.abrirOrigem(projeto)
	if err != nil {
		return err
	}
	defer root.Close()
	if pai != "" {
		if err = semLinks(root, filepath.FromSlash(pai)); err != nil {
			return err
		}
	}
	if err = root.Mkdir(filepath.FromSlash(p), 0700); err != nil {
		return err
	}
	if _, err = r.DB.Exec(`INSERT OR IGNORE INTO biblioteca_pasta(projeto_id,caminho,monitorada) VALUES(?,?,1)`, projeto, p); err != nil {
		return fmt.Errorf("pasta criada; atualize o RAG para completar a lista: %w", err)
	}
	return r.eventoOrigem("biblioteca_pasta_criada", projeto, "", p)
}
