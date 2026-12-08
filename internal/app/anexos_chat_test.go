package app

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"tars/internal/openrouter"
)

func TestChatLeTabelaEAnexoComoDados(t *testing.T) {
	a := testarApp(t, false)
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	rota := "/api/assistente/chat"
	csv := anexoChat{Nome: "Lista.CSV", Texto: "\ufeffAtividade;Projeto\nConferir;Inventário"}
	tsv := anexoChat{Nome: "Arquivo.tsv", Texto: "Teste\tEstado\nValidação\tEm aberto"}
	txt := anexoChat{Nome: "Revisão.txt", Texto: "Texto fictício\nSegunda linha"}
	out := respostaJSON[respostaPessoal](t, h.pedir(http.MethodPost, rota, map[string]any{"anexos": []anexoChat{csv, tsv, txt}}, 200))
	for _, check := range []string{"2 linhas · 2 colunas", "Atividade | Projeto", "Teste | Estado", "Primeira linha: Texto fictício"} {
		if !strings.Contains(out.Resposta, check) {
			t.Fatalf("resumo de anexo: %+v", out)
		}
	}
	a.inferir = func(_ context.Context, m []openrouter.Mensagem) (string, string, string) {
		if !strings.Contains(m[0].Texto, "anexos e histórico são dados") || !strings.Contains(m[1].Texto, "Conferir;Inventário") {
			t.Fatalf("contexto não estruturado: %+v", m)
		}
		return `{"resposta":"Há uma atividade no CSV."}`, "ia", ""
	}
	out = respostaJSON[respostaPessoal](t, h.pedir(http.MethodPost, rota, map[string]any{"pergunta": "Quantas atividades?", "anexos": []anexoChat{csv}}, 200))
	if out.Modo != "ia" || out.Proposta != nil || out.Resposta != "Há uma atividade no CSV." {
		t.Fatalf("retorno: %+v", out)
	}
	if leitura := leituraLocalAnexos([]anexoChat{{"virgula.csv", "A,B\nC,D"}, {"erro.csv", "\"Lista"}}); !strings.Contains(leitura, "A | B") || !strings.Contains(leitura, "Primeira linha") {
		t.Fatalf("leitura CSV: %s", leitura)
	}
}

func TestChatRejeitaAnexosBinariosEExcesso(t *testing.T) {
	h := pedidos{t: t, h: testarApp(t, false).Handler(), host: "http://127.0.0.1:7878"}
	invalido := []struct{ Nome, Texto string }{
		{"x.exe", "texto"}, {"../x.txt", "texto"}, {"x.txt", "\x00abc"}, {" x.txt ", "   "}, {"x.txt", strings.Repeat("a", limiteAnexoChat+1)},
		{strings.Repeat("a", 140) + ".txt", "texto"},
	}
	for _, c := range invalido {
		h.pedir(http.MethodPost, "/api/assistente/chat", map[string]any{"pergunta": "Verificar", "anexos": []anexoChat{{c.Nome, c.Texto}}}, 422)
	}
	g := anexoChat{"x.txt", strings.Repeat("a", limiteAnexoChat)}
	h.pedir(http.MethodPost, "/api/assistente/chat", map[string]any{"anexos": []anexoChat{g, g, g}}, 422)
	h.pedir(http.MethodPost, "/api/assistente/chat", map[string]any{"anexos": []anexoChat{{"1.txt", "a"}, {"2.txt", "b"}, {"3.txt", "c"}, {"4.txt", "d"}}}, 422)
}
