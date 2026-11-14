package ia

import (
	"encoding/json"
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

// Mantém identificadores do protocolo de ferramentas e mascara o texto e seus argumentos.
func mascararSaida(v any) any {
	switch x := v.(type) {
	case string:
		return Mascarar(x)
	case []any:
		for i, e := range x {
			x[i] = mascararSaida(e)
		}
	case map[string]any:
		for k, e := range x {
			switch k {
			case "model", "id", "tool_call_id", "name", "type":
				continue
			case "arguments":
				if texto, ok := e.(string); ok {
					var args any
					if json.Unmarshal([]byte(texto), &args) == nil {
						b, err := json.Marshal(mascararSaida(args))
						if err == nil {
							x[k] = string(b)
							continue
						}
					}
				}
			}
			x[k] = mascararSaida(e)
		}
	}
	return v
}
