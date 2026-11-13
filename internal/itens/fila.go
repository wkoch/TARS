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
	var enc, doSetor int
	err := rows.Scan(&l.ID, &l.Tipo, &l.Fonte, &l.ChaveFonte, &l.Titulo, &l.Resumo, &l.Solicitante, &l.Estado,
		&prazo, &ate, &l.AguardandoQuem, &l.ProntoQuando, &projID, &ordemI,
		&l.EntrouEm, &l.UltimoMovimento, &l.Score, &raw, &enc,
		&l.Referencia, &doSetor, &l.Extra, &l.SaiuDaFonte)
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
	l.DoSetor = doSetor == 1
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &l.Detalhe)
	}
	return l, nil
}

const colunas = `id, tipo, fonte, chave_fonte, titulo, resumo, solicitante, estado,
	prazo, aguardando_ate, aguardando_quem, pronto_quando, projeto_id, ordem,
	entrou_em, ultimo_movimento, score, score_detalhe, encalhado,
	COALESCE(referencia,''), COALESCE(do_setor,0), COALESCE(extra,'{}'), COALESCE(saiu_da_fonte,'')`

func (r *Repositorio) ListarAba(aba string) ([]LinhaFila, error) {
	return r.ListarAbaDono(aba, "")
}

// ListarAbaDono lista como ListarAba e filtra por dono quando dono != "":
// "meus" = do_setor=0, "setor" = do_setor=1.
func (r *Repositorio) ListarAbaDono(aba, dono string) ([]LinhaFila, error) {
	donoFiltro := ""
	switch dono {
	case "meus":
		donoFiltro = ` AND COALESCE(do_setor,0) = 0`
	case "setor":
		donoFiltro = ` AND COALESCE(do_setor,0) = 1`
	case "", "todos":
	default:
		return nil, fmt.Errorf("filtro inválido")
	}
	var q string
	switch aba {
	case "novos":
		q = `SELECT ` + colunas + ` FROM item WHERE estado = 'novo'` + donoFiltro + ` ORDER BY score DESC`
	case "fila":
		q = `SELECT ` + colunas + ` FROM item WHERE estado IN ('novo','triado') AND encalhado = 0` + donoFiltro + ` ORDER BY score DESC`
	case "aguardando":
		q = `SELECT ` + colunas + ` FROM item WHERE estado = 'aguardando'` + donoFiltro + ` ORDER BY aguardando_ate ASC`
	case "encalhados":
		q = `SELECT ` + colunas + ` FROM item WHERE estado IN ('novo','triado','aguardando') AND encalhado = 1` + donoFiltro + ` ORDER BY score DESC`
	case "sairam":
		q = `SELECT ` + colunas + ` FROM item WHERE COALESCE(saiu_da_fonte,'') <> '' AND estado IN ('novo','triado','no_foco','aguardando')` + donoFiltro + ` ORDER BY saiu_da_fonte DESC`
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

// ContarSairam conta os itens abertos com saiu_da_fonte preenchido (10.7).
func (r *Repositorio) ContarSairam() (n int) {
	_ = r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE COALESCE(saiu_da_fonte,'') <> '' AND estado IN ('novo','triado','no_foco','aguardando')`).Scan(&n)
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
