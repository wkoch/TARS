// Package conciliador transforma linhas lidas (registros) em itens da fila
// (seção 10 da spec). Funções puras de banco: recebem a transação da captura.
//
// eu = config usuario.nome (comparado sem acento/maiúsculas). Vazio: grava e
// lê, mas não cria item de protocolo ou chamado; o indicador mostra
// "configure seu nome".
//
// A ligação final com os leitores: este pacote só recebe captura.Leitura
// (chave + mapa de campos), então funciona igual com o leitor real
// (internal/fonte/eprotocolo, já existente) e com os stubs locais do
// Workflow (internal/captura/stub_workflow.go) até internal/fonte/workflow
// existir. A troca do stub pelo leitor real não muda este pacote.
package conciliador

import (
	"database/sql"
	"encoding/json"

	"tars/internal/dados"
)

// Aplicar grava os registros (seção 9) e cria/atualiza itens (seção 10).
// Devolve (novos, atualizados, sairam, tocados).
func Aplicar(tx *sql.Tx, db *sql.DB, leitura Leitura, capturadoEm string) (novos, atualizados, sairam int, tocados []int64, err error) {
	cfg, err := lerConfigTx(tx)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	eu := cfg["usuario.nome"]
	agora := dados.Agora()
	if leitura.Lista == "chamado_detalhe" {
		n, a, toc, err := aplicarDetalhe(tx, db, cfg, leitura, agora)
		return n, a, 0, toc, err
	}
	vistas := map[string]bool{}
	for _, l := range leitura.Linhas {
		vistas[l.Chave] = true
		b, _ := json.Marshal(l.Dados)
		var id int64
		err := tx.QueryRow(`SELECT id FROM registro WHERE fonte = ? AND lista = ? AND escopo = ? AND chave = ?`,
			leitura.Fonte, leitura.Lista, leitura.Escopo, l.Chave).Scan(&id)
		if err == sql.ErrNoRows {
			if _, err := tx.Exec(`INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				leitura.Fonte, leitura.Lista, leitura.Escopo, l.Chave, string(b), agora, agora); err != nil {
				return 0, 0, 0, nil, err
			}
		} else if err != nil {
			return 0, 0, 0, nil, err
		} else {
			if _, err := tx.Exec(`UPDATE registro SET dados = ?, visto_ultimo = ?, ausente_desde = NULL WHERE id = ?`, string(b), agora, id); err != nil {
				return 0, 0, 0, nil, err
			}
		}
	}
	if leitura.Completa && !leitura.Divergente {
		rows, err := tx.Query(`SELECT chave FROM registro WHERE fonte = ? AND lista = ? AND escopo = ? AND ausente_desde IS NULL`, leitura.Fonte, leitura.Lista, leitura.Escopo)
		if err != nil {
			return 0, 0, 0, nil, err
		}
		var ausentes []string
		for rows.Next() {
			var c string
			rows.Scan(&c)
			if !vistas[c] {
				ausentes = append(ausentes, c)
			}
		}
		rows.Close()
		for _, c := range ausentes {
			if _, err := tx.Exec(`UPDATE registro SET ausente_desde = ? WHERE fonte = ? AND lista = ? AND escopo = ? AND chave = ? AND ausente_desde IS NULL`,
				agora, leitura.Fonte, leitura.Lista, leitura.Escopo, c); err != nil {
				return 0, 0, 0, nil, err
			}
		}
	}
	switch leitura.Fonte + "/" + leitura.Lista {
	case "eprotocolo/minhas_pendencias":
		novos, atualizados, tocados, err = aplicarPendencias(tx, eu, leitura, agora)
	case "eprotocolo/assinaturas":
		novos, atualizados, tocados, err = aplicarAssinaturas(tx, leitura, agora)
	case "eprotocolo/protocolos_local":
		novos, atualizados, tocados, err = aplicarProtocolosLocal(tx, db, eu, leitura, agora)
	case "workflow/chamados":
		novos, atualizados, tocados, err = aplicarChamados(tx, eu, leitura, agora)
	}
	if err != nil {
		return 0, 0, 0, nil, err
	}
	if leitura.Completa && !leitura.Divergente {
		switch leitura.Lista {
		case "minhas_pendencias", "assinaturas", "chamados":
			s, toc2, err := marcarSairam(tx, db, leitura.Fonte, leitura.Lista, leitura.Escopo, vistas, agora)
			if err != nil {
				return 0, 0, 0, nil, err
			}
			sairam = s
			tocados = append(tocados, toc2...)
		}
	}
	_ = capturadoEm
	_ = db
	return novos, atualizados, sairam, tocados, nil
}

// Leitura espelha captura.Leitura sem importar o pacote (evita ciclo).
type Leitura struct {
	Fonte      string
	Lista      string
	Escopo     string
	Pagina     int
	Paginas    int
	Total      *int
	Linhas     []Linha
	Completa   bool
	Divergente bool
}

type Linha struct {
	Chave string
	Dados map[string]any
}

func lerConfigTx(tx *sql.Tx) (map[string]string, error) {
	cfg := map[string]string{}
	rows, err := tx.Query(`SELECT chave, valor FROM config`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		rows.Scan(&k, &v)
		cfg[k] = v
	}
	return cfg, rows.Err()
}

func str(m map[string]any, k string) string {
	v, _ := m[k].(string)
	return v
}

func num(m map[string]any, k string) int {
	switch v := m[k].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

func corta(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func tocar(tx *sql.Tx, itemID int64, tocados *[]int64, visto map[int64]bool) {
	if !visto[itemID] {
		visto[itemID] = true
		*tocados = append(*tocados, itemID)
	}
}

func eventoCampo(tx *sql.Tx, itemID int64, campo, de, para, origem string) error {
	b, _ := json.Marshal(map[string]string{"campo": campo, "de": de, "para": para})
	return dados.RegistrarEvento(tx, "campo_fonte", &itemID, nil, "", "", origem, string(b))
}
