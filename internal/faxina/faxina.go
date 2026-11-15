// Package faxina monta os lotes de fechamento (seção 11): arquivar,
// encaminhar, chamados antigos e e-mails antigos. "Presentes" = da última
// captura completa daquele escopo e sem ausente_desde.
package faxina

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"tars/internal/dados"
)

// Lote é um cartão da tela Faxina.
type Lote struct {
	ID        string
	Titulo    string
	Contagem  int
	Antigo    string // entrou_em/visto mais antigo
	Numeros   []string
	Assuntos  []string
	Descartar bool // só emails_antigos tem "Descartar todos"
}

func cfgInt(db *sql.DB, chave string, padrao int) int {
	var v string
	if err := db.QueryRow(`SELECT valor FROM config WHERE chave = ?`, chave).Scan(&v); err != nil {
		return padrao
	}
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err != nil {
		return padrao
	}
	return n
}

// Listar devolve os lotes com itens (cartão sem itens não aparece).
func Listar(db *sql.DB) ([]Lote, error) {
	var out []Lote
	arquivar, err := lotesArquivo(db)
	if err != nil {
		return nil, err
	}
	out = append(out, arquivar...)
	enc, err := lotesEncaminhar(db)
	if err != nil {
		return nil, err
	}
	out = append(out, enc...)
	ch, err := loteChamadosAntigos(db)
	if err != nil {
		return nil, err
	}
	if ch.Contagem > 0 {
		out = append(out, ch)
	}
	em, err := loteEmailsAntigos(db)
	if err != nil {
		return nil, err
	}
	if em.Contagem > 0 {
		out = append(out, em)
	}
	return out, nil
}

func escoposCompletos(db *sql.DB, fonte, lista string) ([]string, error) {
	rows, err := db.Query(`SELECT DISTINCT escopo FROM captura WHERE fonte = ? AND lista = ? AND completa = 1 AND divergente = 0`, fonte, lista)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var e string
		rows.Scan(&e)
		out = append(out, e)
	}
	return out, rows.Err()
}

// presentes devolve os registros sem ausente_desde da última captura completa.
func presentes(db *sql.DB, fonte, lista, escopo string) ([]registroLinha, error) {
	var out []registroLinha
	rows, err := db.Query(`SELECT chave, dados, visto_ultimo FROM registro WHERE fonte = ? AND lista = ? AND escopo = ? AND ausente_desde IS NULL`, fonte, lista, escopo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r registroLinha
		if err := rows.Scan(&r.Chave, &r.Dados, &r.Visto); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type registroLinha struct {
	Chave string
	Dados string
	Visto string
}

func campoJSON(dadosJSON, campo string) string {
	var m map[string]any
	_ = json.Unmarshal([]byte(dadosJSON), &m)
	v, _ := m[campo].(string)
	return v
}

func localDeEscopo(escopo string) string {
	for _, p := range strings.Split(escopo, ";") {
		if strings.HasPrefix(p, "local=") {
			return strings.TrimPrefix(p, "local=")
		}
	}
	return escopo
}

// lotesArquivo: presentes de protocolos_local com sit=O e Motivo começando
// com "Aguardando arquivamento", por local.
func lotesArquivo(db *sql.DB) ([]Lote, error) {
	escopos, err := escoposCompletos(db, "eprotocolo", "protocolos_local")
	if err != nil {
		return nil, err
	}
	porLocal := map[string]*Lote{}
	for _, esc := range escopos {
		if !strings.Contains(esc, "sit=O") {
			continue
		}
		regs, err := presentes(db, "eprotocolo", "protocolos_local", esc)
		if err != nil {
			return nil, err
		}
		for _, r := range regs {
			if !strings.HasPrefix(campoJSON(r.Dados, "Motivo"), "Aguardando arquivamento") {
				continue
			}
			local := localDeEscopo(esc)
			lt := porLocal[local]
			if lt == nil {
				lt = &Lote{ID: "arquivar:" + local}
				porLocal[local] = lt
			}
			lt.Numeros = append(lt.Numeros, campoJSON(r.Dados, "NumeroFmt"))
			if lt.Numeros[len(lt.Numeros)-1] == "" {
				lt.Numeros[len(lt.Numeros)-1] = r.Chave
			}
			lt.Assuntos = append(lt.Assuntos, campoJSON(r.Dados, "Assunto"))
			if lt.Antigo == "" || r.Visto < lt.Antigo {
				lt.Antigo = r.Visto
			}
		}
	}
	var out []Lote
	for local, lt := range porLocal {
		lt.Contagem = len(lt.Numeros)
		lt.Titulo = fmt.Sprintf("Arquivar %s (%s)", plural(lt.Contagem, "protocolo", "protocolos"), local)
		out = append(out, *lt)
	}
	return out, nil
}

// lotesEncaminhar: presentes com sit=T, analisado_sem_pendencia e sem dono.
func lotesEncaminhar(db *sql.DB) ([]Lote, error) {
	escopos, err := escoposCompletos(db, "eprotocolo", "protocolos_local")
	if err != nil {
		return nil, err
	}
	porLocal := map[string]*Lote{}
	for _, esc := range escopos {
		if !strings.Contains(esc, "sit=T") {
			continue
		}
		regs, err := presentes(db, "eprotocolo", "protocolos_local", esc)
		if err != nil {
			return nil, err
		}
		for _, r := range regs {
			if campoJSON(r.Dados, "Situacao") != "analisado_sem_pendencia" {
				continue
			}
			if strings.TrimSpace(campoJSON(r.Dados, "AtribuidoPara")) != "" {
				continue
			}
			local := localDeEscopo(esc)
			lt := porLocal[local]
			if lt == nil {
				lt = &Lote{ID: "encaminhar:" + local}
				porLocal[local] = lt
			}
			lt.Numeros = append(lt.Numeros, campoJSON(r.Dados, "NumeroFmt"))
			if lt.Numeros[len(lt.Numeros)-1] == "" {
				lt.Numeros[len(lt.Numeros)-1] = r.Chave
			}
			lt.Assuntos = append(lt.Assuntos, campoJSON(r.Dados, "Assunto"))
			if lt.Antigo == "" || r.Visto < lt.Antigo {
				lt.Antigo = r.Visto
			}
		}
	}
	var out []Lote
	for local, lt := range porLocal {
		lt.Contagem = len(lt.Numeros)
		lt.Titulo = fmt.Sprintf("Encaminhar %s (%s)", plural(lt.Contagem, "protocolo", "protocolos"), local)
		out = append(out, *lt)
	}
	return out, nil
}

// loteChamadosAntigos: wf: abertos, do_setor=0, entrou_em há mais de faxina.chamado_dias.
func loteChamadosAntigos(db *sql.DB) (Lote, error) {
	var lt Lote
	lt.ID = "chamados_antigos"
	dias := cfgInt(db, "faxina.chamado_dias", 30)
	limite := dados.Hoje()
	// entrou_em < hoje - dias (comparação de datas YYYY-MM-DD por string).
	rows, err := db.Query(`SELECT chave_fonte, COALESCE(referencia,''), entrou_em FROM item
		WHERE fonte = 'workflow' AND tipo = 'chamado' AND do_setor = 0
		AND estado IN ('novo','triado','no_foco','aguardando')`)
	if err != nil {
		return lt, err
	}
	defer rows.Close()
	for rows.Next() {
		var chave, ref, entrou string
		rows.Scan(&chave, &ref, &entrou)
		data := entrou
		if len(data) > 10 {
			data = data[:10]
		}
		if diasEntre(data, limite) <= dias {
			continue
		}
		lt.Numeros = append(lt.Numeros, ref)
		if lt.Antigo == "" || entrou < lt.Antigo {
			lt.Antigo = entrou
		}
	}
	lt.Contagem = len(lt.Numeros)
	lt.Titulo = "Revisar " + plural(lt.Contagem, "chamado antigo", "chamados antigos")
	return lt, rows.Err()
}

// loteEmailsAntigos: tipo email em novo há mais de faxina.email_dias.
func loteEmailsAntigos(db *sql.DB) (Lote, error) {
	var lt Lote
	lt.ID = "emails_antigos"
	lt.Descartar = true
	dias := cfgInt(db, "faxina.email_dias", 30)
	limite := dados.Hoje()
	rows, err := db.Query(`SELECT titulo, entrou_em FROM item WHERE tipo = 'email' AND estado = 'novo'`)
	if err != nil {
		return lt, err
	}
	defer rows.Close()
	for rows.Next() {
		var titulo, entrou string
		rows.Scan(&titulo, &entrou)
		data := entrou
		if len(data) > 10 {
			data = data[:10]
		}
		if diasEntre(data, limite) <= dias {
			continue
		}
		lt.Numeros = append(lt.Numeros, titulo)
		if lt.Antigo == "" || entrou < lt.Antigo {
			lt.Antigo = entrou
		}
	}
	lt.Contagem = len(lt.Numeros)
	lt.Titulo = "Descartar " + plural(lt.Contagem, "e-mail antigo", "e-mails antigos")
	return lt, rows.Err()
}

func diasEntre(a, b string) int {
	if len(a) < 10 || len(b) < 10 {
		return 0
	}
	if b < a {
		return 0
	}
	// conta dias entre datas YYYY-MM-DD por iteração simples.
	dias := 0
	d := a[:10]
	for d < b[:10] && dias < 10000 {
		d = proximoDia(d)
		dias++
	}
	return dias
}

func proximoDia(d string) string {
	diasNoMes := []int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	var a, m, dia int
	fmt.Sscanf(d, "%d-%d-%d", &a, &m, &dia)
	bissexto := (a%4 == 0 && a%100 != 0) || a%400 == 0
	dim := diasNoMes[m]
	if m == 2 && bissexto {
		dim = 29
	}
	dia++
	if dia > dim {
		dia = 1
		m++
		if m > 12 {
			m = 1
			a++
		}
	}
	return fmt.Sprintf("%04d-%02d-%02d", a, m, dia)
}

// plural escreve "1 chamado antigo" ou "3 chamados antigos".
func plural(n int, um, varios string) string {
	if n == 1 {
		return "1 " + um
	}
	return fmt.Sprintf("%d %s", n, varios)
}
