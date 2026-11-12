package itens

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

func Escanear(rows *sql.Rows) (LinhaFila, error) {
	return escanearLinha(rows)
}

func Colunas() string {
	return colunas
}

func escanearLinha(rows *sql.Rows) (LinhaFila, error) {
	var l LinhaFila
	var prazo, ate, proj, ordem sql.NullString
	var projID sql.NullInt64
	var ordemI sql.NullInt64
	var raw string
	var enc int
	err := rows.Scan(&l.ID, &l.Tipo, &l.Fonte, &l.ChaveFonte, &l.Titulo, &l.Resumo, &l.Solicitante, &l.Estado,
		&prazo, &ate, &l.AguardandoQuem, &l.ProntoQuando, &projID, &ordemI,
		&l.EntrouEm, &l.UltimoMovimento, &l.Score, &raw, &enc)
	if err != nil {
		return l, err
	}
	_ = proj
	_ = ordem
	if prazo.Valid {
		l.Prazo = prazo.String
	}
	if ate.Valid {
		l.AguardandoAte = ate.String
	}
	if projID.Valid {
		v := projID.Int64
		l.ProjetoID = &v
	}
	if ordemI.Valid {
		v := ordemI.Int64
		l.Ordem = &v
	}
	l.Encalhado = enc == 1
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &l.Detalhe)
	}
	return l, nil
}

const colunas = `id, tipo, fonte, chave_fonte, titulo, resumo, solicitante, estado,
	prazo, aguardando_ate, aguardando_quem, pronto_quando, projeto_id, ordem,
	entrou_em, ultimo_movimento, score, score_detalhe, encalhado`

func (r *Repositorio) ListarAba(aba string) ([]LinhaFila, error) {
	var q string
	switch aba {
	case "novos":
		q = `SELECT ` + colunas + ` FROM item WHERE estado = 'novo' ORDER BY score DESC`
	case "fila":
		q = `SELECT ` + colunas + ` FROM item WHERE estado IN ('novo','triado') AND encalhado = 0 ORDER BY score DESC`
	case "aguardando":
		q = `SELECT ` + colunas + ` FROM item WHERE estado = 'aguardando' ORDER BY aguardando_ate ASC`
	case "encalhados":
		q = `SELECT ` + colunas + ` FROM item WHERE estado IN ('novo','triado','aguardando') AND encalhado = 1 ORDER BY score DESC`
	default:
		return nil, fmt.Errorf("aba inválida")
	}
	rows, err := r.db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("listar: %w", err)
	}
	defer rows.Close()
	var lista []LinhaFila
	for rows.Next() {
		l, err := escanearLinha(rows)
		if err != nil {
			return nil, fmt.Errorf("listar: %w", err)
		}
		lista = append(lista, l)
	}
	return lista, rows.Err()
}

func (r *Repositorio) ContarAbas() (novos, fila, aguardando, encalhados int) {
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE estado = 'novo'`).Scan(&novos)
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE estado IN ('novo','triado') AND encalhado = 0`).Scan(&fila)
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE estado = 'aguardando'`).Scan(&aguardando)
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE estado IN ('novo','triado','aguardando') AND encalhado = 1`).Scan(&encalhados)
	return
}

func (r *Repositorio) Buscar(termo string, limite int) ([]LinhaFila, error) {
	if limite <= 0 || limite > 50 {
		limite = 20
	}
	rows, err := r.db.Query(`SELECT `+colunas+` FROM item
		WHERE estado IN ('novo','triado','no_foco','aguardando') AND titulo LIKE '%' || ? || '%' COLLATE NOCASE
		ORDER BY score DESC LIMIT ?`, termo, limite)
	if err != nil {
		return nil, fmt.Errorf("buscar: %w", err)
	}
	defer rows.Close()
	var lista []LinhaFila
	for rows.Next() {
		l, err := escanearLinha(rows)
		if err != nil {
			return nil, fmt.Errorf("buscar: %w", err)
		}
		lista = append(lista, l)
	}
	return lista, rows.Err()
}
