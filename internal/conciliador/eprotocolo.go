package conciliador

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"tars/internal/dados"
	"tars/internal/fonte/eprotocolo"
)

// chaveProto = "proto:<Numero>".
func aplicarPendencias(tx *sql.Tx, eu string, l Leitura, agora string) (novos, atualizados int, tocados []int64, err error) {
	visto := map[int64]bool{}
	for _, ln := range l.Linhas {
		d := ln.Dados
		numero := str(d, "Numero")
		if numero == "" {
			continue
		}
		titulo := str(d, "NumeroFmt") + " · " + str(d, "Detalhamento")
		resumo := str(d, "Assunto") + " · " + str(d, "Finalidade")
		if obs := str(d, "FinalidadeObs"); obs != "" {
			resumo += " (" + obs + ")"
		}
		var envio string
		if e := str(d, "Envio"); e != "" {
			envio = e
			if len(envio) > 10 {
				// Envio é RFC 3339; entrou_em guarda a data de entrada (YYYY-MM-DD).
				envio = envio[:10]
			}
		}
		if envio == "" {
			envio = agora[:10]
		}
		extra := map[string]any{
			"cod_pendencia": str(d, "CodPendencia"), "local": str(d, "Local"),
			"finalidade": str(d, "Finalidade"), "situacao": str(d, "Situacao"),
			"dias_no_local": num(d, "DiasNoLocal"), "envio": str(d, "Envio"),
		}
		if eu == "" {
			continue
		}
		chave := "proto:" + numero
		var id int64
		var estado, prazoAtual, entrouAtual, ultMov string
		var saiu sql.NullString
		var extraAtual string
		qerr := tx.QueryRow(`SELECT id, estado, COALESCE(prazo,''), entrou_em, ultimo_movimento, saiu_da_fonte, COALESCE(extra,'{}') FROM item WHERE fonte = 'eprotocolo' AND chave_fonte = ?`, chave).
			Scan(&id, &estado, &prazoAtual, &entrouAtual, &ultMov, &saiu, &extraAtual)
		extraB, _ := json.Marshal(extra)
		prazoNovo := str(d, "Prazo")
		if qerr == sql.ErrNoRows {
			prazoIns := sql.NullString{}
			if prazoNovo != "" {
				prazoIns = sql.NullString{String: prazoNovo, Valid: true}
			}
			res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, resumo, solicitante, estado, prazo, referencia, do_setor, extra, entrou_em, ultimo_movimento, criado_em, atualizado_em)
				VALUES ('protocolo','eprotocolo',?,?,?,?, 'novo', ?, ?, 0, ?, ?, ?, ?, ?)`,
				chave, titulo, resumo, str(d, "Interessado"), prazoIns, str(d, "NumeroFmt"), string(extraB), envio, envio, agora, agora)
			if err != nil {
				return 0, 0, nil, err
			}
			nid, _ := res.LastInsertId()
			var pid *int64 = &nid
			_ = pid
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
		atualiza := func(col, de, para string, evt bool) error {
			if de == para {
				return nil
			}
			if _, err := tx.Exec(`UPDATE item SET `+col+` = ?, atualizado_em = ? WHERE id = ?`, para, agora, id); err != nil {
				return err
			}
			mudou = true
			if evt {
				evTipo := "campo_fonte"
				b, _ := json.Marshal(map[string]string{"campo": strings.TrimPrefix(col, ""), "de": de, "para": para})
				if col == "titulo" || col == "prazo" {
					if err := dados.RegistrarEvento(tx, col, &id, nil, de, para, "fonte", "{}"); err != nil {
						return err
					}
				} else if err := dados.RegistrarEvento(tx, evTipo, &id, nil, "", "", "fonte", string(b)); err != nil {
					return err
				}
			}
			return nil
		}
		var curTitulo, curResumo, curSol, curRef string
		if err := tx.QueryRow(`SELECT titulo, resumo, solicitante, referencia FROM item WHERE id = ?`, id).Scan(&curTitulo, &curResumo, &curSol, &curRef); err != nil {
			return 0, 0, nil, err
		}
		for _, campo := range []struct{ nome, de, para string }{
			{"titulo", curTitulo, titulo}, {"resumo", curResumo, resumo}, {"solicitante", curSol, str(d, "Interessado")}, {"referencia", curRef, str(d, "NumeroFmt")},
		} {
			if err := atualiza(campo.nome, campo.de, campo.para, true); err != nil {
				return 0, 0, nil, err
			}
		}
		// prazo só quando o usuário não definiu à mão (10.6).
		extraMap := map[string]any{}
		_ = json.Unmarshal([]byte(extraAtual), &extraMap)
		manual, _ := extraMap["prazo_manual"].(bool)
		if !manual && prazoNovo != "" && prazoAtual != prazoNovo {
			if _, err := tx.Exec(`UPDATE item SET prazo = ?, atualizado_em = ? WHERE id = ?`, prazoNovo, agora, id); err != nil {
				return 0, 0, nil, err
			}
			mudou = true
			if err := dados.RegistrarEvento(tx, "prazo", &id, nil, prazoAtual, prazoNovo, "fonte", "{}"); err != nil {
				return 0, 0, nil, err
			}
		}
		// Mesclar extra preservando prazo_manual (10.6).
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
		// Envio mudou (protocolo voltou ao local): atualiza entrou_em/ultimo_movimento;
		// concluido/descartado volta para triado com evento.
		envioAnterior, _ := extraMap["envio"].(string)
		novoMovimento := str(d, "Envio") != "" && envioAnterior != "" && str(d, "Envio") != envioAnterior
		if novoMovimento || (envio != "" && len(entrouAtual) >= 10 && envio != entrouAtual[:10]) {
			if _, err := tx.Exec(`UPDATE item SET entrou_em = ?, ultimo_movimento = ?, atualizado_em = ? WHERE id = ?`, envio, agora, agora, id); err != nil {
				return 0, 0, nil, err
			}
			mudou = true
			if estado == "concluido" || estado == "descartado" {
				if _, err := tx.Exec(`UPDATE item SET estado = 'triado' WHERE id = ?`, id); err != nil {
					return 0, 0, nil, err
				}
				if err := dados.RegistrarEvento(tx, "estado", &id, nil, estado, "triado", "fonte", "{}"); err != nil {
					return 0, 0, nil, err
				}
			}
		}
		// Voltou à lista: limpa saiu_da_fonte com evento.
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

// aplicarAssinaturas: chave "assin:<Tramite>", tipo assinatura (10.2).
func aplicarAssinaturas(tx *sql.Tx, l Leitura, agora string) (novos, atualizados int, tocados []int64, err error) {
	visto := map[int64]bool{}
	for _, ln := range l.Linhas {
		d := ln.Dados
		tramite := str(d, "Tramite")
		if tramite == "" {
			tramite = ln.Chave
		}
		if tramite == "" {
			continue
		}
		titulo := corta(str(d, "Documento")+" · "+str(d, "Detalhamento"), 140)
		resumo := "Arquivo: " + str(d, "Arquivo")
		chave := "assin:" + tramite
		prazoNovo := str(d, "Prazo")
		var id int64
		var estado string
		var saiu sql.NullString
		qerr := tx.QueryRow(`SELECT id, estado, saiu_da_fonte FROM item WHERE fonte = 'eprotocolo' AND chave_fonte = ?`, chave).Scan(&id, &estado, &saiu)
		extra := map[string]any{"tramite": tramite, "identificacao": str(d, "Identificacao")}
		extraB, _ := json.Marshal(extra)
		if qerr == sql.ErrNoRows {
			prazoIns := sql.NullString{}
			if prazoNovo != "" {
				prazoIns = sql.NullString{String: prazoNovo, Valid: true}
			}
			criada := str(d, "Criada")
			entrou := agora[:10]
			if len(criada) >= 10 {
				entrou = criada[:10]
			}
			res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, resumo, solicitante, estado, prazo, referencia, do_setor, extra, entrou_em, ultimo_movimento, criado_em, atualizado_em)
				VALUES ('assinatura','eprotocolo',?,?,?,?, 'novo', ?, ?, 0, ?, ?, ?, ?, ?)`,
				chave, titulo, resumo, str(d, "Solicitante"), prazoIns, str(d, "Documento"), string(extraB), entrou, entrou, agora, agora)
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
		if curTitulo != titulo {
			if _, err := tx.Exec(`UPDATE item SET titulo = ?, atualizado_em = ? WHERE id = ?`, titulo, agora, id); err != nil {
				return 0, 0, nil, err
			}
			mudou = true
			if err := dados.RegistrarEvento(tx, "titulo", &id, nil, curTitulo, titulo, "fonte", "{}"); err != nil {
				return 0, 0, nil, err
			}
		}
		var prazoAtual string
		_ = tx.QueryRow(`SELECT COALESCE(prazo,'') FROM item WHERE id = ?`, id).Scan(&prazoAtual)
		var extraAtual string
		_ = tx.QueryRow(`SELECT COALESCE(extra,'{}') FROM item WHERE id = ?`, id).Scan(&extraAtual)
		extraMap := map[string]any{}
		_ = json.Unmarshal([]byte(extraAtual), &extraMap)
		manual, _ := extraMap["prazo_manual"].(bool)
		if !manual && prazoNovo != "" && prazoAtual != prazoNovo {
			if _, err := tx.Exec(`UPDATE item SET prazo = ?, atualizado_em = ? WHERE id = ?`, prazoNovo, agora, id); err != nil {
				return 0, 0, nil, err
			}
			mudou = true
			if err := dados.RegistrarEvento(tx, "prazo", &id, nil, prazoAtual, prazoNovo, "fonte", "{}"); err != nil {
				return 0, 0, nil, err
			}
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

// aplicarProtocolosLocal implementa a tabela 10.3.
func aplicarProtocolosLocal(tx *sql.Tx, db *sql.DB, eu string, l Leitura, agora string) (novos, atualizados int, tocados []int64, err error) {
	visto := map[int64]bool{}
	euNorm := eprotocolo.NormalizarNome(eu)
	for _, ln := range l.Linhas {
		d := ln.Dados
		numero := str(d, "Numero")
		if numero == "" {
			continue
		}
		atrib := str(d, "AtribuidoPara")
		sit := str(d, "Situacao")
		dono := eprotocolo.NormalizarNome(atrib)
		euDono := eu != "" && dono != "" && dono == euNorm
		semDono := strings.TrimSpace(atrib) == ""
		chave := "proto:" + numero
		switch {
		case euDono:
			n, a, id, err := upsertProtoLocal(tx, chave, d, l.Escopo, 0, agora)
			if err != nil {
				return 0, 0, nil, err
			}
			novos += n
			atualizados += a
			if id != 0 {
				tocar(tx, id, &tocados, visto)
			}
		case sit == "nao_analisado" && semDono:
			if eu == "" {
				continue
			}
			n, a, id, err := upsertProtoLocal(tx, chave, d, l.Escopo, 1, agora)
			if err != nil {
				return 0, 0, nil, err
			}
			novos += n
			atualizados += a
			if id != 0 {
				tocar(tx, id, &tocados, visto)
			}
		default:
			// só registro. Se havia item do setor e agora tem dono:
			var id int64
			var doSetor int
			if err := tx.QueryRow(`SELECT id, do_setor FROM item WHERE fonte = 'eprotocolo' AND chave_fonte = ?`, chave).Scan(&id, &doSetor); err == nil && doSetor == 1 {
				if euDono {
					// tratado acima; não chega aqui
				} else if !semDono {
					if _, err := tx.Exec(`UPDATE item SET saiu_da_fonte = ?, atualizado_em = ? WHERE id = ?`, agora, agora, id); err != nil {
						return 0, 0, nil, err
					}
					if err := dados.RegistrarEvento(tx, "saiu_da_fonte", &id, nil, "", "", "fonte", "{}"); err != nil {
						return 0, 0, nil, err
					}
					tocar(tx, id, &tocados, visto)
				}
			}
		}
	}
	_ = db
	return novos, atualizados, tocados, nil
}

func upsertProtoLocal(tx *sql.Tx, chave string, d map[string]any, escopo string, doSetor int, agora string) (novos, atualizados int, id int64, err error) {
	var id0 int64
	var doAtual int
	var saiu sql.NullString
	var extraAtual string
	qerr := tx.QueryRow(`SELECT id, do_setor, saiu_da_fonte, COALESCE(extra,'{}') FROM item WHERE fonte = 'eprotocolo' AND chave_fonte = ?`, chave).Scan(&id0, &doAtual, &saiu, &extraAtual)
	merged := map[string]any{}
	_ = json.Unmarshal([]byte(extraAtual), &merged)
	merged["local"] = escopoLocal(escopo)
	mb, _ := json.Marshal(merged)
	if qerr == sql.ErrNoRows {
		titulo := str(d, "NumeroFmt") + " · " + str(d, "Detalhamento")
		if strings.TrimSpace(str(d, "Detalhamento")) == "" {
			titulo = str(d, "NumeroFmt")
		}
		envio := str(d, "Envio")
		entrou := agora[:10]
		if len(envio) >= 10 {
			entrou = envio[:10]
		}
		res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, resumo, solicitante, estado, referencia, do_setor, extra, entrou_em, ultimo_movimento, criado_em, atualizado_em)
			VALUES ('protocolo','eprotocolo',?,?,?,?,'novo',?,?, ?,?,?,?,?)`,
			chave, titulo, str(d, "Assunto"), str(d, "Interessado"), str(d, "NumeroFmt"), doSetor, string(mb), entrou, entrou, agora, agora)
		if err != nil {
			return 0, 0, 0, err
		}
		nid, _ := res.LastInsertId()
		if err := dados.RegistrarEvento(tx, "item_criado", &nid, nil, "", titulo, "fonte", "{}"); err != nil {
			return 0, 0, 0, err
		}
		return 1, 0, nid, nil
	} else if qerr != nil {
		return 0, 0, 0, qerr
	}
	mudou := false
	if doAtual != doSetor {
		if _, err := tx.Exec(`UPDATE item SET do_setor = ?, atualizado_em = ? WHERE id = ?`, doSetor, agora, id0); err != nil {
			return 0, 0, 0, err
		}
		mudou = true
		if err := eventoCampo(tx, id0, "do_setor", fmt.Sprint(doAtual), fmt.Sprint(doSetor), "fonte"); err != nil {
			return 0, 0, 0, err
		}
	}
	if string(mb) != extraAtual {
		if _, err := tx.Exec(`UPDATE item SET extra = ?, atualizado_em = ? WHERE id = ?`, string(mb), agora, id0); err != nil {
			return 0, 0, 0, err
		}
		mudou = true
	}
	if saiu.Valid && saiu.String != "" {
		if _, err := tx.Exec(`UPDATE item SET saiu_da_fonte = NULL, atualizado_em = ? WHERE id = ?`, agora, id0); err != nil {
			return 0, 0, 0, err
		}
		mudou = true
		if err := dados.RegistrarEvento(tx, "voltou_a_fonte", &id0, nil, "", "", "fonte", "{}"); err != nil {
			return 0, 0, 0, err
		}
	}
	if mudou {
		return 0, 1, id0, nil
	}
	return 0, 0, id0, nil
}

func escopoLocal(escopo string) string {
	for _, p := range strings.Split(escopo, ";") {
		if strings.HasPrefix(p, "local=") {
			return strings.TrimPrefix(p, "local=")
		}
	}
	return ""
}
