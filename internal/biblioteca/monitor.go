package biblioteca

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"tars/internal/dados"
	"time"
)

// A indexação importa cópias locais. Escritas na origem exigem operações próprias aprovadas.
var monitorMu sync.Mutex

type OrigemProjeto struct {
	ProjetoID                     int64
	Diretorio, VerificadoEm, Erro string
	Ativa                         bool
}

func (r *Repositorio) OrigemProjeto(id int64) (OrigemProjeto, error) {
	out := OrigemProjeto{ProjetoID: id}
	err := r.DB.QueryRow(`SELECT diretorio,ativa,verificado_em,erro FROM projeto_biblioteca WHERE projeto_id=?`, id).Scan(&out.Diretorio, &out.Ativa, &out.VerificadoEm, &out.Erro)
	if err != nil && err == sql.ErrNoRows {
		err = nil
	}
	return out, err
}
func dentro(raiz, p string) bool {
	rel, err := filepath.Rel(raiz, p)
	return err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// caminhoCanonico normaliza aliases do sistema também para um caminho ausente,
// resolvendo seu ancestral existente. No Windows, Temp pode usar o alias 8.3.
func caminhoCanonico(p string) (string, error) {
	base, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	var faltantes []string
	for {
		real, e := filepath.EvalSymlinks(base)
		if e == nil {
			for i := len(faltantes) - 1; i >= 0; i-- {
				real = filepath.Join(real, faltantes[i])
			}
			return filepath.Clean(real), nil
		}
		if !os.IsNotExist(e) || filepath.Dir(base) == base {
			return "", e
		}
		faltantes = append(faltantes, filepath.Base(base))
		base = filepath.Dir(base)
	}
}
func mesmoCaminho(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
func (r *Repositorio) ConfigurarOrigem(id int64, dir string, ativa bool) error {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	if id < 1 {
		return fmt.Errorf("escolha um projeto")
	}
	if err := validarEscopo(r.DB, id, ""); err != nil {
		return err
	}
	dir = strings.TrimSpace(dir)
	anterior, e := r.OrigemProjeto(id)
	if e != nil {
		return e
	}
	// Pausar também funciona com uma unidade desconectada ou após restauração.
	mesmaOrigem := dir != "" && anterior.Diretorio != "" && mesmoCaminho(dir, anterior.Diretorio)
	if !ativa && !mesmaOrigem && dir != "" && anterior.Diretorio != "" {
		if canonico, e := caminhoCanonico(dir); e == nil {
			mesmaOrigem = mesmoCaminho(canonico, anterior.Diretorio)
		}
	}
	if !ativa && mesmaOrigem {
		_, e = r.DB.Exec(`UPDATE projeto_biblioteca SET ativa=0 WHERE projeto_id=?`, id)
		return e
	}
	if dir == "" {
		_, err := r.DB.Exec(`DELETE FROM projeto_biblioteca WHERE projeto_id=?`, id)
		return err
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("informe o caminho completo da pasta neste PC")
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("pasta indisponível: %w", err)
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("o caminho precisa ser uma pasta")
	}
	dadosDir, err := caminhoCanonico(r.Dir)
	if err != nil {
		return err
	}
	if dentro(real, dadosDir) || dentro(dadosDir, real) {
		return fmt.Errorf("escolha uma pasta fora dos dados internos do TARS")
	}
	if anterior.Diretorio != "" && anterior.Diretorio != real {
		if _, e = r.DB.Exec(`UPDATE documento SET ausente=1 WHERE projeto_id=? AND origem<>''`, id); e != nil {
			return e
		}
	}
	_, err = r.DB.Exec(`INSERT INTO projeto_biblioteca(projeto_id,diretorio,ativa) VALUES(?,?,?) ON CONFLICT(projeto_id) DO UPDATE SET diretorio=excluded.diretorio,ativa=excluded.ativa,verificado_em=CASE WHEN diretorio<>excluded.diretorio THEN '' ELSE verificado_em END,erro=CASE WHEN diretorio<>excluded.diretorio THEN '' ELSE erro END`, id, real, ativa)
	return err
}
func formatoMonitorado(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".md", ".markdown", ".txt", ".html", ".htm", ".docx", ".pdf", ".csv":
		return true
	}
	return false
}
func (r *Repositorio) SincronizarProjeto(ctx context.Context, id int64) error {
	return r.AtualizarProjeto(ctx, id, true)
}

// AtualizarProjeto só é chamado no uso do RAG ou após o clique em Atualizar RAG.
// A última tentativa (inclusive falha) limita consultas automáticas a uma por hora.
func (r *Repositorio) AtualizarProjeto(ctx context.Context, id int64, forcar bool) (retErr error) {
	monitorMu.Lock()
	defer monitorMu.Unlock()
	o, err := r.OrigemProjeto(id)
	if err != nil {
		return err
	}
	if o.Diretorio == "" || !o.Ativa {
		if forcar {
			return fmt.Errorf("ative uma pasta para este projeto")
		}
		return nil
	}
	if !forcar {
		if ultima, e := time.Parse(time.RFC3339, o.VerificadoEm); e == nil && time.Since(ultima) < time.Hour {
			if o.Erro != "" {
				return fmt.Errorf("RAG não atualizado: %s. Use Atualizar RAG para tentar novamente", o.Erro)
			}
			return nil
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	defer func() {
		msg := ""
		if retErr != nil {
			msg = retErr.Error()
		}
		r.DB.Exec(`UPDATE projeto_biblioteca SET verificado_em=?,erro=? WHERE projeto_id=?`, dados.Agora(), msg, id)
	}()
	info, err := os.Lstat(o.Diretorio)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("a pasta de origem está indisponível; o índice anterior foi preservado")
	}
	raiz, err := os.OpenRoot(o.Diretorio)
	if err != nil {
		return err
	}
	defer raiz.Close()
	vistos := map[string]bool{}
	pastasVistas := map[string]bool{}
	err = fs.WalkDir(raiz.FS(), ".", func(relativo string, d fs.DirEntry, walkErr error) error {
		p := filepath.Join(o.Diretorio, filepath.FromSlash(relativo))
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if relativo != "." {
				pastasVistas[relativo] = true
			}
			return nil
		}
		if !formatoMonitorado(p) {
			return nil
		}
		vistos[p] = true
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > 50<<20 {
			return fmt.Errorf("%s: arquivo maior que 50 MB", filepath.Base(p))
		}
		f, err := raiz.Open(filepath.FromSlash(relativo))
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(f, (50<<20)+1))
		f.Close()
		if err != nil {
			return err
		}
		depois, err := raiz.Lstat(filepath.FromSlash(relativo))
		if err != nil {
			return err
		}
		if !depois.ModTime().Equal(info.ModTime()) || depois.Size() != info.Size() || len(b) > 50<<20 {
			return fmt.Errorf("%s mudou durante a leitura; será conferido novamente", filepath.Base(p))
		}
		hash := sha256.Sum256(b)
		sha := hex.EncodeToString(hash[:])
		var docID int64
		var atual string
		var arquivado bool
		err = r.DB.QueryRow(`SELECT d.id,COALESCE(v.sha256,''),d.arquivado FROM documento d LEFT JOIN versao v ON v.id=d.versao_atual WHERE d.projeto_id=? AND d.origem=?`, id, p).Scan(&docID, &atual, &arquivado)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if docID > 0 {
			if _, err = r.DB.Exec(`UPDATE documento SET ausente=0 WHERE id=?`, docID); err != nil {
				return err
			}
			if atual == sha || arquivado {
				return nil
			}
			var numero int
			if err = r.DB.QueryRow(`SELECT numero FROM versao WHERE documento_id=? AND sha256=?`, docID, sha).Scan(&numero); err == nil {
				return r.restaurarVersaoMonitorada(docID, numero)
			} else if err != sql.ErrNoRows {
				return err
			}
		}
		rel, err := filepath.Rel(o.Diretorio, filepath.Dir(p))
		if err != nil {
			return err
		}
		if rel == "." {
			rel = ""
		}
		rel = filepath.ToSlash(rel)
		_, err = r.Enviar(ctx, docID, Metadados{ProjetoID: id, Pasta: rel, Origem: p}, filepath.Base(p), "Atualização da pasta monitorada", b)
		return err
	})
	if err != nil {
		return err
	}
	for pasta := range pastasVistas {
		if _, err = r.DB.Exec(`INSERT OR IGNORE INTO biblioteca_pasta(projeto_id,caminho,monitorada) VALUES(?,?,1)`, id, pasta); err != nil {
			return err
		}
	}
	rowsPastas, err := r.DB.Query(`SELECT caminho FROM biblioteca_pasta WHERE projeto_id=? AND monitorada=1`, id)
	if err != nil {
		return err
	}
	var antigas []string
	for rowsPastas.Next() {
		var p string
		if err = rowsPastas.Scan(&p); err != nil {
			break
		}
		antigas = append(antigas, p)
	}
	if err == nil {
		err = rowsPastas.Err()
	}
	rowsPastas.Close()
	if err != nil {
		return err
	}
	for _, p := range antigas {
		if !pastasVistas[p] {
			if _, err = r.DB.Exec(`DELETE FROM biblioteca_pasta WHERE projeto_id=? AND caminho=? AND monitorada=1`, id, p); err != nil {
				return err
			}
		}
	}
	rows, err := r.DB.Query(`SELECT id,origem FROM documento WHERE projeto_id=? AND origem<>''`, id)
	if err != nil {
		return err
	}
	type ausente struct {
		id int64
		p  string
	}
	var ds []ausente
	for rows.Next() {
		var d ausente
		if err = rows.Scan(&d.id, &d.p); err != nil {
			break
		}
		ds = append(ds, d)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return err
	}
	for _, d := range ds {
		if _, err = r.DB.Exec(`UPDATE documento SET ausente=? WHERE id=?`, !vistos[d.p], d.id); err != nil {
			return err
		}
	}
	return nil
}
func (r *Repositorio) restaurarVersaoMonitorada(id int64, numero int) error {
	dados.BibliotecaMu.Lock()
	defer dados.BibliotecaMu.Unlock()
	md, err := r.Conteudo(id, numero)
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
	var vid int64
	var titulo string
	if err = tx.QueryRow(`SELECT v.id,d.titulo FROM versao v JOIN documento d ON d.id=v.documento_id WHERE documento_id=? AND numero=?`, id, numero).Scan(&vid, &titulo); err != nil {
		return err
	}
	if err = indexar(tx, id, vid, titulo, md, cfg); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE documento SET versao_atual=?,atualizado_em=?,ausente=0 WHERE id=?`, vid, dados.Agora(), id); err != nil {
		return err
	}
	return tx.Commit()
}
