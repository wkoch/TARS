package conciliador

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"tars/internal/dados"
	"tars/internal/fonte/eprotocolo"
)

// aplicarChamados: 10.4. eu->do_setor=0, fila->1, outra pessoa->só registro (+saiu).
func aplicarChamados(tx *sql.Tx, eu string, l Leitura, agora string) (novos, atualizados int, tocados []int64, err error) {
	visto := map[int64]bool{}
	euNorm := eprotocolo.NormalizarNome(eu)
	for _, ln := range l.Linhas {
		d := ln.Dados
		iid := str(d, "IID")
		if iid == "" {
			iid = ln.Chave
		}
		if iid == "" {
			continue
		}
		atrib := str(d, "AtribuidoA")
		fila := false
		if v, ok := d["FilaDoSetor"].(bool); ok {
			fila = v
		}
		chave := "wf:" + iid
		dono := eprotocolo.NormalizarNome(atrib)
		euDono := eu != "" && dono != "" && dono == euNorm
		if !euDono && !fila {
			// outra pessoa: só registro; se havia item, marca saiu.
			var id int64
			if err := tx.QueryRow(`SELECT id FROM item WHERE fonte = 'workflow' AND chave_fonte = ?`, chave).Scan(&id); err == nil {
				var saiu sql.NullString
				_ = tx.QueryRow(`SELECT saiu_da_fonte FROM item WHERE id = ?`, id).Scan(&saiu)
				if !saiu.Valid || saiu.String == "" {
					if _, err := tx.Exec(`UPDATE item SET saiu_da_fonte = ?, atualizado_em = ? WHERE id = ?`, agora, agora, id); err != nil {
						return 0, 0, nil, err
					}
					if err := dados.RegistrarEvento(tx, "saiu_da_fonte", &id, nil, "", "", "fonte", "{}"); err != nil {
						return 0, 0, nil, err
					}
					tocar(tx, id, &tocados, visto)
				}
			}
			continue
		}
		if eu == "" {
			continue
		}
		doSetor := 0
		if fila {
			doSetor = 1
		}
		titulo := str(d, "Numero") + " · " + str(d, "Categoria")
		if strings.TrimSpace(str(d, "Numero")) == "" {
			titulo = "chamado " + iid
		}
		extra := map[string]any{
			"iid": iid, "processo": str(d, "Processo"), "categoria": str(d, "Categoria"),
			"atividade": str(d, "Atividade"), "prioridade_icone": str(d, "PrioridadeIcone"),
		}
		extraB, _ := json.Marshal(extra)
		entrou := agora[:10]
		if dt := str(d, "Data"); len(dt) >= 10 {
			entrou = dt[:10]
		}
		var id int64
		var doAtual int
		var saiu sql.NullString
		var extraAtual string
		qerr := tx.QueryRow(`SELECT id, do_setor, saiu_da_fonte, COALESCE(extra,'{}') FROM item WHERE fonte = 'workflow' AND chave_fonte = ?`, chave).Scan(&id, &doAtual, &saiu, &extraAtual)
		if qerr == sql.ErrNoRows {
			res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, referencia, do_setor, extra, entrou_em, ultimo_movimento, criado_em, atualizado_em)
				VALUES ('chamado','workflow',?,?, 'novo', ?, ?, ?, ?, ?, ?, ?)`,
				chave, titulo, str(d, "Numero"), doSetor, string(extraB), entrou, entrou, agora, agora)
			if err != nil {
				return 0, 0, nil, err
			}
			nid, _ := res.LastInsertId()
			if err := dados.RegistrarEvento(tx, "item_criado", &nid, nil, "", titulo, "fonte", "{}"); err != nil {
				return 0, 0, nil, err
			}
			novos++
			tocar(tx, nid, &tocados, visto)
			continue
		} else if qerr != nil {
			return 0, 0, nil, qerr
		}
		mudou := false
		var curTitulo string
		_ = tx.QueryRow(`SELECT titulo FROM item WHERE id = ?`, id).Scan(&curTitulo)
		temDetalhe := false
		em := map[string]any{}
		_ = json.Unmarshal([]byte(extraAtual), &em)
		if _, ok := em["detalhe_em"]; ok {
			temDetalhe = true
		}
		if !temDetalhe && curTitulo != titulo {
			// Sem detalhe: o título provisório acompanha numero/categoria.
			if _, err := tx.Exec(`UPDATE item SET titulo = ?, atualizado_em = ? WHERE id = ?`, titulo, agora, id); err != nil {
				return 0, 0, nil, err
			}
			mudou = true
			if err := dados.RegistrarEvento(tx, "titulo", &id, nil, curTitulo, titulo, "fonte", "{}"); err != nil {
				return 0, 0, nil, err
			}
		}
		if doAtual != doSetor {
			if _, err := tx.Exec(`UPDATE item SET do_setor = ?, atualizado_em = ? WHERE id = ?`, doSetor, agora, id); err != nil {
				return 0, 0, nil, err
			}
			mudou = true
			if err := eventoCampo(tx, id, "do_setor", fmt.Sprintf("%d", doAtual), fmt.Sprintf("%d", doSetor), "fonte"); err != nil {
				return 0, 0, nil, err
			}
		}
		merged := map[string]any{}
		_ = json.Unmarshal([]byte(extraAtual), &merged)
		for k, v := range extra {
			merged[k] = v
		}
		mb, _ := json.Marshal(merged)
		if string(mb) != extraAtual {
			if _, err := tx.Exec(`UPDATE item SET extra = ?, atualizado_em = ? WHERE id = ?`, string(mb), agora, id); err != nil {
				return 0, 0, nil, err
			}
			mudou = true
		}
		if saiu.Valid && saiu.String != "" {
			if _, err := tx.Exec(`UPDATE item SET saiu_da_fonte = NULL, atualizado_em = ? WHERE id = ?`, agora, id); err != nil {
				return 0, 0, nil, err
			}
			mudou = true
			if err := dados.RegistrarEvento(tx, "voltou_a_fonte", &id, nil, "", "", "fonte", "{}"); err != nil {
				return 0, 0, nil, err
			}
		}
		if mudou {
			atualizados++
		}
		tocar(tx, id, &tocados, visto)
	}
	return novos, atualizados, tocados, nil
}

// aplicarDetalhe: 10.5. Atualiza o item wf:<IID> (se não existe, só grava a captura).
func aplicarDetalhe(tx *sql.Tx, db *sql.DB, cfg map[string]string, l Leitura, agora string) (novos, atualizados int, tocados []int64, err error) {
	_ = db
	feriados := map[string]bool{}
	if len(l.Linhas) == 0 {
		return 0, 0, nil, nil
	}
	ln := l.Linhas[0]
	d := ln.Dados
	iid := str(d, "IID")
	if iid == "" {
		iid = ln.Chave
	}
	if iid == "" {
		return 0, 0, nil, nil
	}
	rows, err := tx.Query(`SELECT data FROM feriado`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var s string
			rows.Scan(&s)
			feriados[s] = true
		}
	}
	chave := "wf:" + iid
	var id int64
	var extraAtual, prazoAtual string
	if err := tx.QueryRow(`SELECT id, COALESCE(extra,'{}'), COALESCE(prazo,'') FROM item WHERE fonte = 'workflow' AND chave_fonte = ?`, chave).Scan(&id, &extraAtual, &prazoAtual); err != nil {
		return 0, 0, nil, nil
	}
	titulo := corta(str(d, "Numero")+" · "+str(d, "Descricao"), 140)
	solicitante := str(d, "Solicitante")
	if area := str(d, "Area"); area != "" {
		solicitante += " (" + area + ")"
	}
	resumo := corta(str(d, "Descricao"), 2000)
	mudou := false
	set := func(col, de, para, evt string) error {
		if de == para {
			return nil
		}
		if _, err := tx.Exec(`UPDATE item SET `+col+` = ?, atualizado_em = ? WHERE id = ?`, para, agora, id); err != nil {
			return err
		}
		mudou = true
		return dados.RegistrarEvento(tx, evt, &id, nil, de, para, "fonte", "{}")
	}
	var curT, curS, curR string
	_ = tx.QueryRow(`SELECT titulo, solicitante, resumo FROM item WHERE id = ?`, id).Scan(&curT, &curS, &curR)
	if err := set("titulo", curT, titulo, "titulo"); err != nil {
		return 0, 0, nil, err
	}
	if err := set("solicitante", curS, solicitante, "campo_fonte"); err != nil {
		return 0, 0, nil, err
	}
	if err := set("resumo", curR, resumo, "campo_fonte"); err != nil {
		return 0, 0, nil, err
	}
	extra := map[string]any{}
	_ = json.Unmarshal([]byte(extraAtual), &extra)
	extra["area"] = str(d, "Area")
	extra["email"] = str(d, "Email")
	extra["telefone"] = str(d, "Telefone")
	extra["sistemas"] = d["Sistemas"]
	extra["prioridade"] = str(d, "Prioridade")
	extra["servico"] = str(d, "Servico")
	extra["detalhe_em"] = agora
	manual, _ := extra["prazo_manual"].(bool)
	// Prazo do chamado: sem manual e com prioridade marcada.
	if !manual {
		if prio := str(d, "Prioridade"); prio != "" {
			abertura := ""
			if dt := str(d, "Data"); len(dt) >= 10 {
				abertura = dt[:10]
			} else {
				var entrou string
				_ = tx.QueryRow(`SELECT entrou_em FROM item WHERE id = ?`, id).Scan(&entrou)
				if len(entrou) >= 10 {
					abertura = entrou[:10]
				}
			}
			if n, ok := slaDias(cfg, prio); ok && abertura != "" {
				prazoCalc := dados.SomarDiasUteis(abertura, n, feriados)
				if prazoCalc != prazoAtual {
					if _, err := tx.Exec(`UPDATE item SET prazo = ?, atualizado_em = ? WHERE id = ?`, prazoCalc, agora, id); err != nil {
						return 0, 0, nil, err
					}
					mudou = true
					if err := dados.RegistrarEvento(tx, "prazo", &id, nil, prazoAtual, prazoCalc, "fonte", "{}"); err != nil {
						return 0, 0, nil, err
					}
				}
				extra["prazo_origem"] = "sla:" + prio
			}
		}
	}
	nb, _ := json.Marshal(extra)
	if string(nb) != extraAtual {
		if _, err := tx.Exec(`UPDATE item SET extra = ?, atualizado_em = ? WHERE id = ?`, string(nb), agora, id); err != nil {
			return 0, 0, nil, err
		}
		mudou = true
	}
	if mudou {
		atualizados = 1
	}
	return 0, atualizados, []int64{id}, nil
}

func slaDias(cfg map[string]string, prio string) (int, bool) {
	var k string
	switch strings.ToLower(prio) {
	case "urgencia":
		k = "sla.urgencia"
	case "alta":
		k = "sla.alta"
	case "media":
		k = "sla.media"
	case "baixa":
		k = "sla.baixa"
	case "emergencia":
		k = "sla.emergencia"
	default:
		return 0, false
	}
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(cfg[k]), "%d", &n); err != nil {
		return 0, false
	}
	return n, true
}
