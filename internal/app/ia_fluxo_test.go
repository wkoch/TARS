package app

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zalando/go-keyring"

	"tars/internal/openrouter"
	"tars/internal/paineltrabalho"
)

type roteadorTeste struct {
	invalido     bool
	err          error
	resposta     openrouter.Resultado
	mensagens    [][]openrouter.Mensagem
	reconciliada int64
}

func (c *roteadorTeste) Validar(context.Context, string) error {
	if c.invalido {
		return errors.New("chave simulada indisponível")
	}
	return nil
}
func (c *roteadorTeste) Responder(_ context.Context, _ string, m []openrouter.Mensagem) (openrouter.Resultado, error) {
	c.mensagens = append(c.mensagens, m)
	return c.resposta, c.err
}
func (c *roteadorTeste) CustoGeracao(_ context.Context, _ string, id string) (*int64, error) {
	if id != "pendencia-teste" {
		return nil, errors.New("geração ainda pendente")
	}
	return &c.reconciliada, nil
}

func TestConfiguracaoGastoEZDRDaChefia(t *testing.T) {
	keyring.MockInit()
	ctx := context.Background()
	base := t.TempDir()
	e, err := AbrirEquipe(ctx, base, "7878", "", base, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	g := &roteadorTeste{}
	e.openrouter = g
	entrar := func(id, perfil string) pedidos {
		t.Helper()
		_, err := e.db.ExecContext(ctx, `INSERT INTO contas(id,usuario,nome,email,perfil,senha) VALUES(?,?,?,?,?,X'01')`, id, id, id, id+"@example.test", perfil)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", e.origem.String()+"/api/auth/entrar", nil)
		e.novaSessao(w, r, Conta{ID: id, Usuario: id, Perfil: perfil})
		if w.Code != 200 {
			t.Fatalf("sessão de teste: %s", w.Body.String())
		}
		return pedidos{t: t, h: e.Handler(), host: e.origem.String(), cookie: w.Result().Cookies()[0]}
	}
	admin := entrar("admin", "admin")
	chefia := entrar("chefia", "chefia")
	william := entrar("william", "usuario")
	pessoa := entrar("pessoa", "usuario")
	for _, u := range []string{"william", "pessoa"} {
		conta, err := e.conta(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		p, err := e.painel(conta)
		if err != nil {
			t.Fatal(err)
		}
		i := paineltrabalho.FormularioTarefa{Titulo: "Wedo de " + u, Descricao: "detalhe confidencial"}
		if _, err = p.app.Dados.SalvarTarefa(ctx, 0, i); err != nil {
			t.Fatal(err)
		}
	}
	consulta := map[string]string{"pergunta": "@william Como está a Wedo?"}
	chat := func() map[string]any {
		t.Helper()
		return respostaJSON[map[string]any](t, chefia.pedir("POST", "/api/chefia/chat", consulta, 200))
	}
	if v := chat(); v["modo"] != "busca" || len(g.mensagens) != 0 {
		t.Fatalf("enviou consulta sem ZDR confirmado: %v", v)
	}
	config := "/api/admin/ia/config"
	admin.pedir("POST", config, map[string]any{"zdr": true}, 422)
	admin.pedir("POST", config, map[string]any{"zdr": true, "chave": "token inválido"}, 422)
	g.invalido = true
	admin.pedir("POST", config, map[string]any{"zdr": true, "chave": "sk-or-v1-teste"}, 422)
	g.invalido = false
	admin.pedir("POST", config, map[string]any{"zdr": true, "chave": "sk-or-v1-teste"}, 200)
	admin.pedir("POST", config, map[string]any{"zdr": true}, 200)
	real := int64(4100000)
	g.resposta = openrouter.Resultado{Texto: "Wedo de William em andamento.", Custo: &real, ID: "confirmada-teste"}
	if v := chat(); v["modo"] != "ia" || v["resposta"] != g.resposta.Texto || len(g.mensagens) != 1 {
		t.Fatalf("resumo não retornou: %v", v)
	}
	conteudo := g.mensagens[0][1].Texto
	if !strings.Contains(conteudo, "@william") || strings.Contains(conteudo, "Wedo de pessoa") || strings.Contains(conteudo, "detalhe confidencial") {
		t.Fatalf("escopo saiu da menção ou incluiu detalhes privados: %s", conteudo)
	}
	g.resposta = openrouter.Resultado{ID: "pendencia-teste"}
	g.err = errors.New("sem confirmação")
	if v := chat(); v["modo"] != "indisponivel" {
		t.Fatalf("falha externa não devolveu busca: %v", v)
	}
	w := admin.pedir("GET", "/api/admin/ia", nil, 200)
	if !strings.Contains(w.Body.String(), `"pendentes":1`) || !strings.Contains(w.Body.String(), `"cobrado":4100000`) || strings.Contains(w.Body.String(), "sk-or") {
		t.Fatalf("painel expôs credencial ou perdeu reserva: %s", w.Body)
	}
	g.reconciliada = 250000
	w = admin.pedir("POST", "/api/admin/ia/reconciliar", map[string]string{}, 200)
	if !strings.Contains(w.Body.String(), `"reconciliadas":1`) {
		t.Fatal("pendência não foi reconciliada")
	}
	admin.pedir("POST", "/api/admin/ia/limites", map[string]any{"valores": []string{"-1", "", ""}}, 422)
	admin.pedir("POST", "/api/admin/ia/limites", map[string]any{"usuario": "ausente", "valores": []string{"0", "", ""}}, 404)
	admin.pedir("POST", "/api/admin/ia/limites", map[string]any{"usuario": "chefia", "valores": []string{"0", "", ""}}, 200)
	antes := len(g.mensagens)
	if v := chat(); v["modo"] != "limite" || len(g.mensagens) != antes {
		t.Fatalf("consumo além do limite: %v", v)
	}
	g.err = nil
	g.resposta = openrouter.Resultado{Texto: `{"resposta":"Sugestão","acao":"criar_projeto","argumentos":{"nome":"Projeto pessoal fictício"}}`, Custo: &real, ID: "uso-pessoal"}
	william.pedir("POST", "/api/chefia/chat", consulta, 403)
	pessoal := "/api/assistente/chat"
	perguntaPessoal := map[string]string{"pergunta": "Organize meu trabalho sobre a Wedo"}
	out := respostaJSON[respostaPessoal](t, william.pedir("POST", pessoal, perguntaPessoal, 200))
	if out.Modo != "ia" || out.Proposta == nil || !strings.Contains(g.mensagens[antes][1].Texto, "Wedo de william") ||
		strings.Contains(g.mensagens[antes][1].Texto, "Wedo de pessoa") {
		t.Fatalf("chat pessoal teve escopo incorreto: %+v", out)
	}
	proposta := map[string]string{"id": out.Proposta.ID}
	pessoa.pedir("POST", "/api/assistente/aplicar", proposta, 422)
	william.pedir("POST", "/api/assistente/aplicar", proposta, 200)
	p, err := e.conta(ctx, "william")
	if err != nil {
		t.Fatal(err)
	}
	var custo int64
	if err := e.db.QueryRowContext(ctx, "SELECT custo FROM ia_chamadas WHERE conta=? AND geracao='uso-pessoal'", p.ID).Scan(&custo); err != nil || custo != real {
		t.Fatalf("consumo não foi registrado na conta: %d, %v", custo, err)
	}
	admin.pedir("POST", "/api/admin/ia/limites", map[string]any{"usuario": "william", "valores": []string{"0", "", ""}}, 200)
	antes = len(g.mensagens)
	if v := respostaJSON[respostaPessoal](t, william.pedir("POST", pessoal, perguntaPessoal, 200)); v.Modo != "limite" || len(g.mensagens) != antes {
		t.Fatalf("o chat pessoal não respeitou o limite: %+v", v)
	}
	admin.pedir("POST", config, map[string]any{"zdr": false}, 200)
	if v := chat(); v["modo"] != "busca" || len(g.mensagens) != antes {
		t.Fatalf("desativação ignorada: %v", v)
	}
	if err := gravarCofre(cofre, e.cofreIA, ""); err != nil {
		t.Fatal(err)
	}
	admin.pedir("POST", "/api/admin/ia/reconciliar", map[string]string{}, 422)
}
