package web

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

type rtFalso func(r *http.Request) (*http.Response, error)

func (f rtFalso) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respHTTP(status int, corpo string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(corpo)), Header: http.Header{}}
}

const chaveTeste = "sk-or-v1-CHAVE-INVENTADA-SO-PARA-TESTE"

func servidorIA(t *testing.T, resposta func(r *http.Request) *http.Response) *Servidor {
	t.Helper()
	keyring.MockInit()
	s := servidorFluxo(t)
	s.ia.UsarTransporte(rtFalso(func(r *http.Request) (*http.Response, error) { return resposta(r), nil }))
	return s
}

const chatOK = `{"choices":[{"message":{"content":"ok"}}],"provider":"Amazon Bedrock","usage":{"prompt_tokens":10,"completion_tokens":2,"cost":0.000004}}`

func TestConfigIAFluxoCompleto(t *testing.T) {
	s := servidorIA(t, func(r *http.Request) *http.Response { return respHTTP(200, chatOK) })
	corpo := chama(t, s, "GET", "/config?aba=ia", nil, false).Body.String()
	if !strings.Contains(corpo, "Modelos aprovados") || !strings.Contains(corpo, "~typesafe/jev-latest") || !strings.Contains(corpo, "nenhuma chave guardada") {
		t.Fatalf("a aba IA devia listar os modelos aprovados e dizer que não há chave")
	}
	aprov := "~anthropic/claude-haiku-latest\n~typesafe/jev-latest\n~anthropic/claude-sonnet-latest"
	form := func(extra url.Values) url.Values {
		f := url.Values{"aprovados": {aprov}, "modelo_triagem": {"~anthropic/claude-haiku-latest"}, "modelo_forte": {"~anthropic/claude-sonnet-latest"},
			"teto_dia": {"1,00"}, "teto_mes": {"20"}, "mascarar": {"true"}}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	// Ligar sem chave e sem teste: recusado, com recado no lugar.
	w := chama(t, s, "POST", "/config/ia", form(url.Values{"ativa": {"true"}}), true)
	if !strings.Contains(w.Body.String(), "Guarde a chave") {
		t.Fatalf("ligar sem chave: %s", w.Body.String())
	}
	// Chave estranha, modelo fora da lista, Jev como modelo forte, teto inválido.
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"chave": {"qualquer"}}), true); !strings.Contains(w.Body.String(), "sk-or-") {
		t.Fatalf("chave estranha: %s", w.Body.String())
	}
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"modelo_triagem": {"openai/outro"}}), true); !strings.Contains(w.Body.String(), "não está na lista") {
		t.Fatalf("modelo fora da lista: %s", w.Body.String())
	}
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"modelo_forte": {"~typesafe/jev-latest"}}), true); !strings.Contains(w.Body.String(), "Jev só responde") {
		t.Fatalf("jev como forte: %s", w.Body.String())
	}
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"teto_dia": {"muito"}}), true); !strings.Contains(w.Body.String(), "tetos") {
		t.Fatalf("teto inválido: %s", w.Body.String())
	}
	// Salva a chave.
	w = chama(t, s, "POST", "/config/ia", form(url.Values{"chave": {chaveTeste}}), true)
	if !strings.Contains(w.Body.String(), "Salvo") {
		t.Fatalf("salvar: %s", w.Body.String())
	}
	if k, _ := keyring.Get("TARS", "openrouter"); k != chaveTeste {
		t.Fatal("a chave devia estar no cofre")
	}
	var naBase int
	s.db.QueryRow(`SELECT COUNT(*) FROM config WHERE valor LIKE '%CHAVE-INVENTADA%'`).Scan(&naBase)
	if naBase != 0 {
		t.Fatal("a chave não pode ir para o banco")
	}
	corpo = chama(t, s, "GET", "/config?aba=ia", nil, false).Body.String()
	if strings.Contains(corpo, chaveTeste) || !strings.Contains(corpo, "guardada no cofre") {
		t.Fatal("a tela nunca mostra a chave")
	}
	// Ainda sem teste: ligar recusado.
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"ativa": {"true"}}), true); !strings.Contains(w.Body.String(), "teste de conexão") {
		t.Fatalf("ligar sem teste: %s", w.Body.String())
	}
	// Testar.
	w = chama(t, s, "POST", "/config/ia/testar", url.Values{"modelo_teste": {"~anthropic/claude-haiku-latest"}}, true)
	if !strings.Contains(w.Body.String(), "Amazon Bedrock") || !strings.Contains(w.Body.String(), "status ok") {
		t.Fatalf("testar: %s", w.Body.String())
	}
	// Agora liga.
	w = chama(t, s, "POST", "/config/ia", form(url.Values{"ativa": {"true"}}), true)
	if !strings.Contains(w.Body.String(), "Salvo") {
		t.Fatalf("ligar depois do teste: %s", w.Body.String())
	}
	// Custo no rodapé e item no menu, sem destaque.
	pag := chama(t, s, "GET", "/projetos", nil, false).Body.String()
	if !strings.Contains(pag, "IA hoje US$ 0,01") || !strings.Contains(pag, `href="/ia"`) {
		t.Fatalf("o rodapé devia mostrar o custo e o menu devia ter IA")
	}
	if !strings.Contains(chama(t, s, "GET", "/ia", nil, false).Body.String(), "Últimas chamadas") {
		t.Fatal("tela /ia")
	}
}

func TestFalhaDeModeloApareceEmTodasAsTelas(t *testing.T) {
	falhar := true
	s := servidorIA(t, func(r *http.Request) *http.Response {
		if falhar {
			return respHTTP(400, `{"error":"modelo indisponível"}`)
		}
		return respHTTP(200, chatOK)
	})
	keyring.Set("TARS", "openrouter", chaveTeste)
	s.db.Exec(`UPDATE config SET valor = 'true' WHERE chave = 'ia.ativa'`)
	if w := chama(t, s, "POST", "/config/ia/testar", url.Values{"modelo_teste": {"~anthropic/claude-haiku-latest"}}, true); !strings.Contains(w.Body.String(), "status erro") {
		t.Fatalf("o teste devia mostrar o erro: %s", w.Body.String())
	}
	for _, alvo := range []string{"/", "/projetos", "/triagem", "/config", "/ia"} {
		corpo := chama(t, s, "GET", alvo, nil, false).Body.String()
		if !strings.Contains(corpo, `class="aviso-ia falha"`) || !strings.Contains(corpo, "falhou 1 vez") {
			t.Errorf("GET %s devia mostrar a faixa de falha do modelo", alvo)
		}
	}
	falhar = false
	for i := 0; i < 3; i++ {
		chama(t, s, "POST", "/config/ia/testar", url.Values{"modelo_teste": {"~anthropic/claude-haiku-latest"}}, true)
	}
	if corpo := chama(t, s, "GET", "/projetos", nil, false).Body.String(); strings.Contains(corpo, "aviso-ia") {
		t.Fatal("depois de 3 acertos a faixa devia sumir")
	}
}

func TestIADesligadaNaoMostraNada(t *testing.T) {
	s := servidorFluxo(t)
	corpo := chama(t, s, "GET", "/projetos", nil, false).Body.String()
	if strings.Contains(corpo, "IA hoje") || strings.Contains(corpo, `href="/ia"`) || strings.Contains(corpo, "aviso-ia") {
		t.Fatal("com a IA desligada não aparece custo, menu nem faixa")
	}
	if w := chama(t, s, "GET", "/ia", nil, false); w.Code != 200 || !strings.Contains(w.Body.String(), "A IA está desligada") {
		t.Fatalf("/ia desligada: %d", w.Code)
	}
	// O painel público e o modo trabalho nunca mostram o gasto.
	ids := criarItens(t, s, 1, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids}, false)
	if strings.Contains(chama(t, s, "GET", "/trabalho", nil, false).Body.String(), "IA hoje") {
		t.Fatal("o modo trabalho não mostra o gasto")
	}
}
