package app

import (
	"encoding/csv"
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"tars/internal/paineltrabalho"
)

type anexoChat struct {
	Nome  string `json:"nome"`
	Texto string `json:"texto"`
}

const limiteAnexoChat = 12 << 10
const limiteTotalAnexosChat = 24 << 10

func validarAnexosChat(anexos []anexoChat) error {
	if len(anexos) > 3 {
		return paineltrabalho.Regra("Anexe até três arquivos por conversa.")
	}
	total := 0
	for i := range anexos {
		a := &anexos[i]
		a.Nome = strings.TrimSpace(a.Nome)
		a.Texto = strings.TrimPrefix(a.Texto, "\ufeff")
		total += len(a.Texto)
		if a.Nome == "" || utf8.RuneCountInString(a.Nome) > 140 || strings.ContainsAny(a.Nome, "/\\") || strings.ContainsFunc(a.Nome, unicode.IsControl) {
			return paineltrabalho.Regra("O nome de um anexo é inválido.")
		}
		switch strings.ToLower(path.Ext(a.Nome)) {
		case ".txt", ".csv", ".tsv", ".md", ".json", ".log":
		default:
			return paineltrabalho.Regra("Use arquivos TXT, CSV, TSV, MD, JSON ou LOG.")
		}
		if len(a.Texto) > limiteAnexoChat || total > limiteTotalAnexosChat {
			return paineltrabalho.Regra("Use até 12 KiB por arquivo e 24 KiB no total.")
		}
		if strings.TrimSpace(a.Texto) == "" || !utf8.ValidString(a.Texto) || strings.ContainsFunc(a.Texto, func(r rune) bool {
			return unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r'
		}) {
			return paineltrabalho.Regra("Um dos arquivos está vazio ou não contém texto legível.")
		}
	}
	return nil
}

func leituraLocalAnexos(anexos []anexoChat) string {
	saida := []string{"Recebi os arquivos. A interpretação pela IA usa o OpenRouter configurado no modo equipe."}
	for _, a := range anexos {
		primeira, _, _ := strings.Cut(strings.TrimSpace(a.Texto), "\n")
		linha := a.Nome + " · Primeira linha: " + curto(strings.TrimSpace(primeira), 180)
		ext := strings.ToLower(path.Ext(a.Nome))
		if ext == ".csv" || ext == ".tsv" {
			r := csv.NewReader(strings.NewReader(a.Texto))
			r.FieldsPerRecord = -1
			if ext == ".tsv" {
				r.Comma = '\t'
			} else if strings.Count(primeira, ";") > strings.Count(primeira, ",") {
				r.Comma = ';'
			}
			if rows, err := r.ReadAll(); err == nil && len(rows) > 0 {
				linha = fmt.Sprintf("%s · %d linhas · %d colunas · %s", a.Nome, len(rows), len(rows[0]), curto(strings.Join(rows[0], " | "), 180))
			}
		}
		saida = append(saida, linha)
	}
	return strings.Join(saida, "\n")
}
