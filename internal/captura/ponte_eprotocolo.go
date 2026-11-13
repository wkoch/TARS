// Ponte entre internal/captura e o leitor real do eProtocolo
// (internal/fonte/eprotocolo, criado em paralelo pelo outro agente).
// Se aquele pacote ainda não existir quando este arquivo for compilado,
// o build quebra aqui — e só aqui — de propósito: é o único ponto de
// ligação. Os testes deste pacote usam stubs locais e passam sem ele.
package captura

import (
	"encoding/json"

	"tars/internal/fonte/eprotocolo"
)

func lerPendencias(htmlLimpo string) (Leitura, error) {
	r, err := eprotocolo.LerMinhasPendencias(htmlLimpo)
	if err != nil {
		return Leitura{}, err
	}
	out := Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Pagina: r.Pagina, Paginas: r.Paginas, Total: r.Total, Completa: r.Completa, Divergente: r.Divergente}
	for _, p := range r.Linhas {
		out.Linhas = append(out.Linhas, Linha{Chave: p.Numero, Dados: structParaMapa(p)})
	}
	return out, nil
}

func lerAssinaturas(htmlLimpo string) (Leitura, error) {
	r, err := eprotocolo.LerAssinaturas(htmlLimpo)
	if err != nil {
		return Leitura{}, err
	}
	out := Leitura{Fonte: "eprotocolo", Lista: "assinaturas", Pagina: r.Pagina, Paginas: r.Paginas, Total: r.Total, Completa: r.Completa, Divergente: r.Divergente}
	for _, a := range r.Linhas {
		out.Linhas = append(out.Linhas, Linha{Chave: a.Tramite, Dados: structParaMapa(a)})
	}
	return out, nil
}

func lerProtocolosLocal(htmlLimpo string, formulario map[string]string) (Leitura, error) {
	r, err := eprotocolo.LerProtocolosLocal(htmlLimpo, formulario)
	if err != nil {
		return Leitura{}, err
	}
	out := Leitura{Fonte: "eprotocolo", Lista: "protocolos_local", Escopo: r.Escopo.Chave(), Pagina: r.Pagina, Paginas: r.Paginas, Total: r.Total, Completa: r.Completa, Divergente: r.Divergente}
	for _, p := range r.Linhas {
		out.Linhas = append(out.Linhas, Linha{Chave: p.Numero, Dados: structParaMapa(p)})
	}
	return out, nil
}

func structParaMapa(v any) map[string]any {
	b, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}
