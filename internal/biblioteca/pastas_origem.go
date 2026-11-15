package biblioteca

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type PastaOrigem struct {
	ProjetoID                  int64
	Diretorio, Caminho, SHA256 string
	Arquivos                   int
}

func (r *Repositorio) pastaOrigem(ctx context.Context, projeto int64, caminho string) (PastaOrigem, *os.Root, error) {
	a := PastaOrigem{ProjetoID: projeto, Caminho: caminho}
	if caminho == "" {
		return a, nil, fmt.Errorf("a raiz não pode ser renomeada ou apagada")
	}
	if err := validarEscopo(r.DB, projeto, caminho); err != nil {
		return a, nil, err
	}
	root, o, err := r.abrirOrigem(projeto)
	if err != nil {
		return a, nil, err
	}
	a.Diretorio = o.Diretorio
	falha := func(err error) (PastaOrigem, *os.Root, error) { root.Close(); return a, nil, err }
	if err = semLinks(root, filepath.FromSlash(caminho)); err != nil {
		return falha(err)
	}
	info, err := root.Lstat(filepath.FromSlash(caminho))
	if err != nil || !info.IsDir() {
		return falha(fmt.Errorf("pasta não encontrada na origem"))
	}
	h := sha256.New()
	err = fs.WalkDir(root.FS(), caminho, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		i, e := d.Info()
		if e != nil {
			return e
		}
		fmt.Fprintf(h, "%q|%d|%d|%d\n", p, i.Size(), i.ModTime().UnixNano(), i.Mode())
		if !d.IsDir() {
			a.Arquivos++
		}
		return nil
	})
	if err != nil {
		return falha(err)
	}
	a.SHA256 = hex.EncodeToString(h.Sum(nil))
	return a, root, nil
}
func (r *Repositorio) PrepararPastaOrigem(ctx context.Context, projeto int64, caminho string) (PastaOrigem, error) {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	a, root, err := r.pastaOrigem(ctx, projeto, caminho)
	if root != nil {
		root.Close()
	}
	return a, err
}
func (r *Repositorio) AlterarPastaOrigem(ctx context.Context, projeto int64, caminho, nome, acao string, c ConfirmacaoOrigem) error {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	a, root, err := r.pastaOrigem(ctx, projeto, caminho)
	if err != nil {
		return err
	}
	defer root.Close()
	if !c.Autorizada || a.Diretorio != c.Diretorio || a.SHA256 != c.SHA256 {
		return fmt.Errorf("a pasta mudou ou a operação não foi autorizada; abra novamente")
	}
	if acao == "apagar" {
		f, err := root.Open(filepath.FromSlash(caminho))
		if err != nil {
			return err
		}
		nomes, err := f.Readdirnames(1)
		f.Close()
		if len(nomes) > 0 {
			return fmt.Errorf("só é possível apagar pastas vazias")
		}
		if err != nil && err != io.EOF {
			return err
		}
		if err = root.Remove(filepath.FromSlash(caminho)); err != nil {
			return err
		}
		if _, err = r.DB.Exec(`DELETE FROM biblioteca_pasta WHERE projeto_id=? AND caminho=? AND monitorada=1`, projeto, caminho); err != nil {
			return fmt.Errorf("pasta apagada; atualize o RAG: %w", err)
		}
		return r.eventoOrigem("biblioteca_pasta_apagada", projeto, caminho, "")
	}
	if acao != "renomear" {
		return fmt.Errorf("ação inválida")
	}
	nome = strings.TrimSpace(nome)
	if nome == "" || strings.ContainsAny(nome, "/\\:\x00\r\n") || nome == "." || nome == ".." {
		return fmt.Errorf("nome inválido")
	}
	pai := path.Dir(caminho)
	if pai == "." {
		pai = ""
	}
	novo := path.Join(pai, nome)
	if novo == caminho {
		return nil
	}
	if _, err = root.Lstat(filepath.FromSlash(novo)); !os.IsNotExist(err) {
		return fmt.Errorf("já existe uma entrada com esse nome na origem")
	}
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM biblioteca_pasta WHERE projeto_id=? AND caminho=?`, projeto, novo).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("já existe uma pasta com esse nome no TARS")
	}
	if err = root.Rename(filepath.FromSlash(caminho), filepath.FromSlash(novo)); err != nil {
		return err
	}
	antigoAbs := filepath.Join(a.Diretorio, filepath.FromSlash(caminho)) + string(filepath.Separator)
	novoAbs := filepath.Join(a.Diretorio, filepath.FromSlash(novo)) + string(filepath.Separator)
	if _, err = tx.Exec(`UPDATE documento SET origem=?||substr(origem,length(?)+1),pasta=?||substr(pasta,length(?)+1) WHERE projeto_id=? AND substr(origem,1,length(?))=?`, novoAbs, antigoAbs, novo, caminho, projeto, antigoAbs, antigoAbs); err != nil {
		return fmt.Errorf("pasta renomeada; atualize o RAG para conferir o índice: %w", err)
	}
	if _, err = tx.Exec(`UPDATE biblioteca_pasta SET caminho=?||substr(caminho,length(?)+1) WHERE projeto_id=? AND monitorada=1 AND (caminho=? OR substr(caminho,1,length(?)+1)=?||'/')`, novo, caminho, projeto, caminho, caminho, caminho); err != nil {
		return fmt.Errorf("pasta renomeada; atualize o RAG: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("pasta renomeada; registro local incompleto: %w", err)
	}
	return r.eventoOrigem("biblioteca_pasta_renomeada", projeto, caminho, novo)
}
