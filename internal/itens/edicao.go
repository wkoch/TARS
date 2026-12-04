package itens

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"tars/internal/dados"
)

func NovoID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("gerar id: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}

func (r *Repositorio) CriarManual(tipo, titulo string, projetoID *int64) (int64, error) {
	if !tiposValidos[tipo] {
		return 0, fmt.Errorf("tipo inválido")
	}
	titulo = strings.TrimSpace(titulo)
	if titulo == "" {
		return 0, fmt.Errorf("título é obrigatório")
	}
	estado := "triado"
	if tipo == "nota" {
		estado = "novo"
	}
	agora := dados.Agora()
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("criar item: %w", err)
	}
	chave := "manual:" + NovoID()
	var proj any
	if projetoID != nil {
		proj = *projetoID
	}
	res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, projeto_id, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES (?, 'manual', ?, ?, ?, ?, ?, ?, ?, ?)`, tipo, chave, titulo, estado, proj, agora, agora, agora, agora)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("criar item: %w", err)
	}
	id, _ := res.LastInsertId()
	if err := dados.RegistrarEvento(tx, "item_criado", &id, projetoID, "", titulo, "usuario", "{}"); err != nil {
		tx.Rollback()
		return 0, err
	}
	if err := RecalcularTx(tx, id); err != nil {
		tx.Rollback()
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("criar item: %w", err)
	}
	return id, nil
}

func (r *Repositorio) CriarTarefa(projetoID int64, titulo, prazo, prontoQuando string) (int64, error) {
	titulo = strings.TrimSpace(titulo)
	if titulo == "" {
		return 0, fmt.Errorf("título é obrigatório")
	}
	if utf8.RuneCountInString(prontoQuando) > 200 {
		return 0, fmt.Errorf("pronto_quando passa de 200 caracteres")
	}
	var n int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM projeto WHERE id = ?`, projetoID).Scan(&n); err != nil || n == 0 {
		return 0, fmt.Errorf("projeto não encontrado")
	}
	var maxOrdem sql.NullInt64
	_ = r.db.QueryRow(`SELECT MAX(ordem) FROM item WHERE projeto_id = ? AND tipo = 'tarefa'`, projetoID).Scan(&maxOrdem)
	ordem := int64(1)
	if maxOrdem.Valid {
		ordem = maxOrdem.Int64 + 1
	}
	agora := dados.Agora()
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("criar tarefa: %w", err)
	}
	res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, projeto_id, ordem, prazo, pronto_quando, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('tarefa', 'manual', 'tarefa:' || ?, ?, 'triado', ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?)`,
		NovoID(), titulo, projetoID, ordem, prazo, prontoQuando, agora, agora, agora, agora)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("criar tarefa: %w", err)
	}
	id, _ := res.LastInsertId()
	if err := dados.RegistrarEvento(tx, "item_criado", &id, &projetoID, "", titulo, "usuario", "{}"); err != nil {
		tx.Rollback()
		return 0, err
	}
	if err := RecalcularTx(tx, id); err != nil {
		tx.Rollback()
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("criar tarefa: %w", err)
	}
	return id, nil
}

func (r *Repositorio) ColarNota(texto string) (int64, error) {
	texto = strings.TrimSpace(strings.ReplaceAll(texto, "\r\n", "\n"))
	if texto == "" {
		return 0, fmt.Errorf("nota vazia")
	}
	linhas := strings.SplitN(texto, "\n", 2)
	titulo := strings.TrimSpace(linhas[0])
	if len(titulo) > 120 {
		titulo = titulo[:120]
	}
	resumo := ""
	if len(linhas) > 1 {
		resumo = strings.TrimSpace(linhas[1])
	}
	agora := dados.Agora()
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("colar nota: %w", err)
	}
	res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, resumo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('nota', 'notas', 'colada:' || ?, ?, ?, 'novo', ?, ?, ?, ?)`,
		NovoID(), titulo, resumo, agora, agora, agora, agora)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("colar nota: %w", err)
	}
	id, _ := res.LastInsertId()
	if err := dados.RegistrarEvento(tx, "item_criado", &id, nil, "", titulo, "usuario", "{}"); err != nil {
		tx.Rollback()
		return 0, err
	}
	if err := RecalcularTx(tx, id); err != nil {
		tx.Rollback()
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("colar nota: %w", err)
	}
	return id, nil
}

func (r *Repositorio) EditarPrazo(id int64, prazo string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := EditarPrazoTx(tx, id, prazo, "usuario"); err != nil {
		return err
	}
	return tx.Commit()
}

func EditarPrazoTx(tx *sql.Tx, id int64, prazo string, origem string) error {
	var atual sql.NullString
	var extraAtual string
	if err := tx.QueryRow(`SELECT prazo, COALESCE(extra,'{}') FROM item WHERE id = ?`, id).Scan(&atual, &extraAtual); err != nil {
		return fmt.Errorf("item não encontrado")
	}
	de := ""
	if atual.Valid {
		de = atual.String
	}
	// 10.6: prazo à mão (inclusive limpar) grava extra.prazo_manual=true;
	// preserva o resto do extra existente.
	extra := map[string]any{}
	_ = json.Unmarshal([]byte(extraAtual), &extra)
	extra["prazo_manual"] = true
	nb, _ := json.Marshal(extra)
	if _, err := tx.Exec(`UPDATE item SET prazo = NULLIF(?, ''), extra = ?, ultimo_movimento = ?, atualizado_em = ? WHERE id = ?`, prazo, string(nb), dados.Agora(), dados.Agora(), id); err != nil {
		return fmt.Errorf("editar prazo: %w", err)
	}
	if err := dados.RegistrarEvento(tx, "prazo", &id, nil, de, prazo, origem, "{}"); err != nil {
		return err
	}
	if err := RecalcularTx(tx, id); err != nil {
		return err
	}
	return nil
}

func (r *Repositorio) EditarProjeto(id int64, projetoID *int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := EditarProjetoTx(tx, id, projetoID, "usuario"); err != nil {
		return err
	}
	return tx.Commit()
}

func EditarProjetoTx(tx *sql.Tx, id int64, projetoID *int64, origem string) error {
	var atual sql.NullInt64
	if err := tx.QueryRow(`SELECT projeto_id FROM item WHERE id = ?`, id).Scan(&atual); err != nil {
		return fmt.Errorf("item não encontrado")
	}
	de := ""
	if atual.Valid {
		de = fmt.Sprintf("%d", atual.Int64)
	}
	para := ""
	var proj any
	if projetoID != nil {
		proj = *projetoID
		para = fmt.Sprintf("%d", *projetoID)
	}
	if _, err := tx.Exec(`UPDATE item SET projeto_id = ?, ultimo_movimento = ?, atualizado_em = ? WHERE id = ?`, proj, dados.Agora(), dados.Agora(), id); err != nil {
		return fmt.Errorf("editar projeto: %w", err)
	}
	if err := dados.RegistrarEvento(tx, "projeto", &id, projetoID, de, para, origem, "{}"); err != nil {
		return err
	}
	if err := RecalcularTx(tx, id); err != nil {
		return err
	}
	return nil
}

func (r *Repositorio) EditarProntoQuando(id int64, texto string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("editar pronto_quando: %w", err)
	}
	defer tx.Rollback()
	if err := EditarProntoQuandoTx(tx, id, texto, "usuario"); err != nil {
		return err
	}
	return tx.Commit()
}

// EditarProntoQuandoTx permite aplicar todos os campos de uma edição juntos.
func EditarProntoQuandoTx(tx *sql.Tx, id int64, texto, origem string) error {
	if utf8.RuneCountInString(texto) > 200 {
		return fmt.Errorf("passa de 200 caracteres")
	}
	var de string
	if err := tx.QueryRow(`SELECT pronto_quando FROM item WHERE id = ?`, id).Scan(&de); err != nil {
		return fmt.Errorf("item não encontrado")
	}
	if _, err := tx.Exec(`UPDATE item SET pronto_quando = ?, atualizado_em = ? WHERE id = ?`, texto, dados.Agora(), id); err != nil {
		return fmt.Errorf("editar pronto_quando: %w", err)
	}
	return dados.RegistrarEvento(tx, "pronto_quando", &id, nil, de, texto, origem, "{}")
}

func (r *Repositorio) TrocarOrdem(id int64, direcao int) error {
	return r.trocarOrdem(id, 0, direcao)
}

// TrocarOrdemNoProjeto confere também o projeto que constava no plano aprovado.
func (r *Repositorio) TrocarOrdemNoProjeto(id, projetoID int64, direcao int) error {
	return r.trocarOrdem(id, projetoID, direcao)
}

func (r *Repositorio) trocarOrdem(id, projetoID int64, direcao int) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("reordenar: %w", err)
	}
	var proj sql.NullInt64
	var ordem sql.NullInt64
	if err := tx.QueryRow(`SELECT projeto_id, ordem FROM item WHERE id = ? AND tipo = 'tarefa'`, id).Scan(&proj, &ordem); err != nil {
		tx.Rollback()
		return fmt.Errorf("tarefa não encontrada")
	}
	if !proj.Valid || !ordem.Valid {
		tx.Rollback()
		return fmt.Errorf("tarefa sem posição")
	}
	if projetoID > 0 && proj.Int64 != projetoID {
		tx.Rollback()
		return fmt.Errorf("a tarefa mudou de projeto desde a proposta")
	}
	var vizinho int64
	var ordemViz sql.NullInt64
	var q string
	if direcao < 0 {
		q = `SELECT id, ordem FROM item WHERE projeto_id = ? AND tipo = 'tarefa' AND ordem < ? ORDER BY ordem DESC LIMIT 1`
	} else {
		q = `SELECT id, ordem FROM item WHERE projeto_id = ? AND tipo = 'tarefa' AND ordem > ? ORDER BY ordem ASC LIMIT 1`
	}
	if err := tx.QueryRow(q, proj.Int64, ordem.Int64).Scan(&vizinho, &ordemViz); err != nil {
		tx.Rollback()
		return fmt.Errorf("já está no limite")
	}
	if _, err := tx.Exec(`UPDATE item SET ordem = ? WHERE id = ?`, ordemViz.Int64, id); err != nil {
		tx.Rollback()
		return fmt.Errorf("reordenar: %w", err)
	}
	if _, err := tx.Exec(`UPDATE item SET ordem = ? WHERE id = ?`, ordem.Int64, vizinho); err != nil {
		tx.Rollback()
		return fmt.Errorf("reordenar: %w", err)
	}
	return tx.Commit()
}

type LinhaFila struct {
	Item
	Detalhe Detalhe
}

// SaiuEm formata SaiuDaFonte (RFC 3339) como dd/mm para o selo.
func (l LinhaFila) SaiuEm() string {
	raw := strings.TrimSpace(l.SaiuDaFonte)
	if raw == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Format("02/01")
	}
	if len(raw) >= 10 {
		return raw[8:10] + "/" + raw[5:7]
	}
	return raw
}

func parseDetalhe(raw string) Detalhe {
	var d Detalhe
	if raw == "" {
		return d
	}
	_ = json.Unmarshal([]byte(raw), &d)
	return d
}
