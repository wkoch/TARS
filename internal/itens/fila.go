package itens

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"tars/internal/dados"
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
	lista, _, err := r.ListarFiltrado(Filtro{Aba: aba, Dono: dono})
	return lista, err
}

// Filtro descreve uma página da triagem. Limite 0 = sem limite.
type Filtro struct {
	Aba, Dono, Tipo, Busca string
	Projeto                string // "" = todos, "sem" = sem projeto, ou o id do projeto
	Limite, Deslocamento   int
}

// TiposFiltraveis são os tipos aceitos em Filtro.Tipo.
var TiposFiltraveis = []string{"email", "chamado", "protocolo", "assinatura", "reuniao", "tarefa", "nota"}

func abaConsulta(aba string) (onde, ordem string, err error) {
	switch aba {
	case "novos":
		return `estado = 'novo'`, `score DESC, id DESC`, nil
	case "fila":
		return `estado IN ('novo','triado') AND encalhado = 0`, `score DESC, id DESC`, nil
	case "aguardando":
		return `estado = 'aguardando'`, `aguardando_ate ASC, id DESC`, nil
	case "encalhados":
		return `estado IN ('novo','triado','aguardando') AND encalhado = 1`, `score DESC, id DESC`, nil
	case "sairam":
		return `COALESCE(saiu_da_fonte,'') <> '' AND estado IN ('novo','triado','no_foco','aguardando')`, `saiu_da_fonte DESC, id DESC`, nil
	}
	return "", "", fmt.Errorf("aba inválida")
}

// ListarFiltrado devolve uma página da aba (mais importantes primeiro) e o
// total que casa com o filtro, para a tela poder dizer "25 de 312".
func (r *Repositorio) ListarFiltrado(f Filtro) ([]LinhaFila, int, error) {
	onde, ordem, err := abaConsulta(f.Aba)
	if err != nil {
		return nil, 0, err
	}
	args := []any{}
	switch f.Dono {
	case "meus":
		onde += ` AND COALESCE(do_setor,0) = 0`
	case "setor":
		onde += ` AND COALESCE(do_setor,0) = 1`
	case "", "todos":
	default:
		return nil, 0, fmt.Errorf("filtro inválido")
	}
	if f.Tipo != "" {
		ok := false
		for _, t := range TiposFiltraveis {
			if t == f.Tipo {
				ok = true
			}
		}
		if !ok {
			return nil, 0, fmt.Errorf("tipo inválido")
		}
		onde += ` AND tipo = ?`
		args = append(args, f.Tipo)
	}
	switch f.Projeto {
	case "":
	case "sem":
		onde += ` AND projeto_id IS NULL`
	default:
		id, err := strconv.ParseInt(f.Projeto, 10, 64)
		if err != nil {
			return nil, 0, fmt.Errorf("projeto inválido")
		}
		onde += ` AND projeto_id = ?`
		args = append(args, id)
	}
	if b := strings.TrimSpace(f.Busca); b != "" {
		onde += ` AND (titulo LIKE '%' || ? || '%' COLLATE NOCASE OR COALESCE(referencia,'') LIKE '%' || ? || '%' COLLATE NOCASE OR solicitante LIKE '%' || ? || '%' COLLATE NOCASE)`
		args = append(args, b, b, b)
	}
	if f.Aba == "novos" || f.Aba == "fila" {
		ordem = r.ordemDireta() + ", " + ordem
	}
	var total int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE `+onde, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("contar: %w", err)
	}
	q := `SELECT ` + colunas + ` FROM item WHERE ` + onde + ` ORDER BY ` + ordem
	if f.Limite > 0 {
		q += ` LIMIT ? OFFSET ?`
		args = append(args, f.Limite, f.Deslocamento)
	}
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("listar: %w", err)
	}
	defer rows.Close()
	var lista []LinhaFila
	for rows.Next() {
		l, err := escanearLinha(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("listar: %w", err)
		}
		lista = append(lista, l)
	}
	return lista, total, rows.Err()
}

// ordemDireta é o começo do ORDER BY da Entrada: e-mails diretos recentes
// primeiro, do dia mais novo para o mais antigo (hoje, ontem...). O corte é
// uma data calculada aqui, nunca texto do usuário.
func (r *Repositorio) ordemDireta() string {
	corte := CorteDireto(r.db, dados.Hoje())
	return `(CASE WHEN tipo = 'email' AND direto_dia >= '` + corte + `' THEN 0 ELSE 1 END),
		(CASE WHEN tipo = 'email' AND direto_dia >= '` + corte + `' THEN direto_dia END) DESC`
}

// ListarDiretos devolve os e-mails diretos recentes ainda abertos na Entrada,
// do dia mais novo para o mais antigo e, no mesmo dia, pelo score.
func (r *Repositorio) ListarDiretos() ([]LinhaFila, error) {
	corte := CorteDireto(r.db, dados.Hoje())
	rows, err := r.db.Query(`SELECT `+colunas+` FROM item
		WHERE tipo = 'email' AND estado IN ('novo','triado') AND encalhado = 0 AND direto_dia >= ?
		ORDER BY direto_dia DESC, score DESC, id DESC`, corte)
	if err != nil {
		return nil, fmt.Errorf("e-mails diretos: %w", err)
	}
	defer rows.Close()
	var lista []LinhaFila
	for rows.Next() {
		l, err := escanearLinha(rows)
		if err != nil {
			return nil, err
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
