package biblioteca

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"tars/internal/dados"
)

const sufixoExclusao = ".apagar"

func (r *Repositorio) Apagar(id int64) error {
	dados.BibliotecaMu.Lock()
	defer dados.BibliotecaMu.Unlock()
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var arquivado bool
	if err := tx.QueryRow(`SELECT arquivado FROM documento WHERE id=?`, id).Scan(&arquivado); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("documento não encontrado")
		}
		return err
	}
	if !arquivado {
		return fmt.Errorf("arquive o documento antes de apagar")
	}
	raiz, err := r.abrirRaizBiblioteca()
	if err != nil {
		return err
	}
	defer raiz.Close()
	nome := strconv.FormatInt(id, 10)
	marcador := nome + sufixoExclusao
	info, err := raiz.Lstat(nome)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("pasta do documento inválida")
	}
	if _, err := raiz.Lstat(marcador); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("há uma exclusão pendente para esse documento")
	}
	if _, err := tx.Exec(`DELETE FROM trecho WHERE documento_id=?`, id); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM documento WHERE id=? AND arquivado=1`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("o documento mudou antes da exclusão")
	}
	// A pasta renomeada é o registro persistente da exclusão em andamento.
	// Se o processo cair, a existência do documento no banco decide seu destino.
	if err := raiz.Rename(nome, marcador); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return errors.Join(err, r.recuperarExclusao(raiz, nome, id))
	}
	return raiz.RemoveAll(marcador)
}

func (r *Repositorio) abrirRaizBiblioteca() (*os.Root, error) {
	dadosLocais, err := os.OpenRoot(r.Dir)
	if err != nil {
		return nil, err
	}
	defer dadosLocais.Close()
	info, err := dadosLocais.Lstat("biblioteca")
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("pasta da biblioteca inválida")
	}
	return dadosLocais.OpenRoot("biblioteca")
}

// RecuperarExclusoes resolve marcadores de exclusão deixados por um encerramento.
func (r *Repositorio) RecuperarExclusoes() error {
	dados.BibliotecaMu.Lock()
	defer dados.BibliotecaMu.Unlock()
	raiz, err := r.abrirRaizBiblioteca()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer raiz.Close()
	pasta, err := raiz.Open(".")
	if err != nil {
		return err
	}
	entradas, err := pasta.ReadDir(-1)
	pasta.Close()
	if err != nil {
		return err
	}
	var falhas []error
	for _, entrada := range entradas {
		nome, ok := strings.CutSuffix(entrada.Name(), sufixoExclusao)
		if !ok {
			continue
		}
		id, err := strconv.ParseInt(nome, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != nome {
			continue
		}
		if err := r.recuperarExclusao(raiz, nome, id); err != nil {
			falhas = append(falhas, fmt.Errorf("recuperar documento %d: %w", id, err))
		}
	}
	return errors.Join(falhas...)
}

func (r *Repositorio) recuperarExclusao(raiz *os.Root, nome string, id int64) error {
	marcador := nome + sufixoExclusao
	info, err := raiz.Lstat(marcador)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("marcador de exclusão não é uma pasta")
	}
	if _, err := raiz.Lstat(nome); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("existem duas pastas para o documento; ambas foram preservadas")
	}
	var existe bool
	if err := r.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM documento WHERE id=?)`, id).Scan(&existe); err != nil {
		return err
	}
	if existe {
		return raiz.Rename(marcador, nome)
	}
	return raiz.RemoveAll(marcador)
}
