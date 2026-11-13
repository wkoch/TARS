package conciliador

import (
	"database/sql"
	"encoding/json"
	"strings"

	"tars/internal/dados"
)

// marcarSairam implementa 10.7: para captura completa e não divergente de
// minhas_pendencias, assinaturas e chamados, item aberto da mesma fonte e
// lista cuja chave não veio ganha saiu_da_fonte + evento. Protocolo só sai
// se também não estiver presente com dono = eu na última captura completa
// de protocolos_local daquele local. Volta: NULL + evento voltou_a_fonte.
// Nunca muda o estado.
func marcarSairam(tx *sql.Tx, db *sql.DB, fonte, lista, escopo string, vistas map[string]bool, agora string) (sairam int, tocados []int64, err error) {
	_ = db
	var tipo, chavePrefixo string
	switch fonte + "/" + lista {
	case "eprotocolo/minhas_pendencias":
		tipo, chavePrefixo = "protocolo", "proto:"
	case "eprotocolo/assinaturas":
		tipo, chavePrefixo = "assinatura", "assin:"
	case "workflow/chamados":
		tipo, chavePrefixo = "chamado", "wf:"
	default:
		return 0, nil, nil
	}
	rows, err := tx.Query(`SELECT id, chave_fonte FROM item WHERE fonte = ? AND tipo = ? AND estado IN ('novo','triado','no_foco','aguardando') AND saiu_da_fonte IS NULL`, fonte, tipo)
	if err != nil {
		return 0, nil, err
	}
	type alvo struct {
		id    int64
		chave string
	}
	var alvos []alvo
	for rows.Next() {
		var a alvo
		if err := rows.Scan(&a.id, &a.chave); err != nil {
			rows.Close()
			return 0, nil, err
		}
		if !strings.HasPrefix(a.chave, chavePrefixo) {
			continue
		}
		alvos = append(alvos, a)
	}
	rows.Close()
	// Presentes com dono = eu por local (só para protocolos): última captura
	// completa de protocolos_local por escopo.
	presentesEu := map[string]bool{}
	if tipo == "protocolo" {
		presentesEu, err = presentesProtocolosEu(tx)
		if err != nil {
			return 0, nil, err
		}
	}
	for _, a := range alvos {
		numero := strings.TrimPrefix(a.chave, chavePrefixo)
		if vistas[numero] {
			continue
		}
		if tipo == "protocolo" && presentesEu[numero] {
			continue
		}
		if _, err := tx.Exec(`UPDATE item SET saiu_da_fonte = ?, atualizado_em = ? WHERE id = ?`, agora, agora, a.id); err != nil {
			return 0, nil, err
		}
		if err := dados.RegistrarEvento(tx, "saiu_da_fonte", &a.id, nil, "", "", "fonte", "{}"); err != nil {
			return 0, nil, err
		}
		sairam++
		tocados = append(tocados, a.id)
	}
	return sairam, tocados, nil
}

// presentesProtocolosEu devolve os Números presentes com dono = eu na última
// captura completa de protocolos_local de cada escopo (10.7): registro sem
// ausente_desde cujo dados.AtribuidoPara normalizado é o eu.
func presentesProtocolosEu(tx *sql.Tx) (map[string]bool, error) {
	out := map[string]bool{}
	var eu string
	_ = tx.QueryRow(`SELECT valor FROM config WHERE chave = 'usuario.nome'`).Scan(&eu)
	euNorm := normalizar(eu)
	if euNorm == "" {
		return out, nil
	}
	rows, err := tx.Query(`SELECT chave, dados FROM registro WHERE fonte = 'eprotocolo' AND lista = 'protocolos_local' AND ausente_desde IS NULL`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c, dj string
		if err := rows.Scan(&c, &dj); err != nil {
			return out, err
		}
		var m map[string]any
		_ = json.Unmarshal([]byte(dj), &m)
		if normalizar(strDe(m, "AtribuidoPara")) == euNorm {
			out[c] = true
		}
	}
	return out, rows.Err()
}

func normalizar(s string) string {
	return eprotocoloNorm(s)
}

func strDe(m map[string]any, k string) string {
	v, _ := m[k].(string)
	return v
}
