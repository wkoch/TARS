package ia

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	// Número de protocolo (99.001.234-5): nunca pode virar CPF.
	reProtocolo = regexp.MustCompile(`\b\d{2}\.\d{3}\.\d{3}-\d\b`)
	reCNPJ      = regexp.MustCompile(`\b\d{2}\.?\d{3}\.?\d{3}/?\d{4}-?\d{2}\b`)
	reCPF       = regexp.MustCompile(`\b\d{3}\.?\d{3}\.?\d{3}-?\d{2}\b`)
	reEmail     = regexp.MustCompile(`\b[\w.+-]+@[\w-]+\.[\w.-]+\b`)
	reTelefone  = regexp.MustCompile(`\(?\b\d{2}\)?\s?9?\d{4}-?\d{4}\b`)
)

// Mascarar troca CPF, CNPJ, e-mail e telefone por marcas, antes de o texto sair do PC.
// Os números de protocolo ficam como estão.
func Mascarar(texto string) string {
	var guardados []string
	texto = reProtocolo.ReplaceAllStringFunc(texto, func(m string) string {
		guardados = append(guardados, m)
		return fmt.Sprintf("\x00P%d\x00", len(guardados)-1)
	})
	texto = reCNPJ.ReplaceAllString(texto, "[CNPJ]")
	texto = reCPF.ReplaceAllString(texto, "[CPF]")
	texto = reEmail.ReplaceAllString(texto, "[EMAIL]")
	texto = reTelefone.ReplaceAllString(texto, "[TELEFONE]")
	for i, g := range guardados {
		texto = strings.Replace(texto, fmt.Sprintf("\x00P%d\x00", i), g, 1)
	}
	return texto
}
