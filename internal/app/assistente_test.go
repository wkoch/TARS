package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"tars/internal/conecta"
	"tars/internal/openrouter"
	"tars/internal/paineltrabalho"
)

func TestChatPessoalPropõeEAguardaConfirmacao(t *testing.T) {
	ctx := context.Background()
	a := testarApp(t, false)
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	outra := pedidos{t: t, h: testarApp(t, false).Handler(), host: h.host}
	chat := func(pergunta string) respostaPessoal {
		t.Helper()
		return respostaJSON[respostaPessoal](t, h.pedir("POST", "/api/assistente/chat", map[string]string{"pergunta": pergunta}, 200))
	}
	h.pedir("POST", "/api/assistente/chat", map[string]string{"pergunta": " "}, 422)
	d := chat("Crie uma tarefa Revisar a ata")
	if d.Proposta == nil || d.Proposta.Titulo != "Criar tarefa" {
		t.Fatalf("proposta: %+v", d)
	}
	painel := func() paineltrabalho.Painel {
		t.Helper()
		return respostaJSON[paineltrabalho.Painel](t, h.pedir("GET", "/api/painel", nil, 200))
	}
	if len(painel().Tarefas) != 0 {
		t.Fatal("criou antes da confirmação")
	}
	form := map[string]string{"id": d.Proposta.ID}
	outra.pedir("POST", "/api/assistente/aplicar", form, 422)
	h.pedir("POST", "/api/assistente/aplicar", form, 200)
	h.pedir("POST", "/api/assistente/aplicar", form, 422)
	tarefa := painel().Tarefas[0]
	if tarefa.Titulo != "Revisar a ata" {
		t.Fatalf("alteração errada: %+v", tarefa)
	}
	urgencia := chat("Priorize revisar a ata")
	if urgencia.Proposta == nil {
		t.Fatal("não propôs foco")
	}
	h.pedir("POST", "/api/assistente/aplicar", map[string]string{"id": urgencia.Proposta.ID}, 200)
	if len(painel().Agora) != 1 {
		t.Fatal("prioridade não aplicada")
	}
	if d := chat("Qual atividade devo fazer agora?"); len(d.Itens) != 1 || d.Itens[0].ID != tarefa.ID {
		t.Fatalf("foco pessoal: %+v", d)
	}
	var resposta string
	modo := "ia"
	a.inferir = func(_ context.Context, m []openrouter.Mensagem) (string, string, string) {
		if len(m) != 2 || !strings.Contains(m[0].Texto, "criar_evento") || !strings.Contains(m[1].Texto, "Revisar a ata") {
			t.Fatalf("contexto: %+v", m)
		}
		return resposta, modo, ""
	}
	resposta = fmt.Sprintf("{\"resposta\":\"Atualizar descrição\",\"itens\":[%d,9999],\"acao\":\"editar_tarefa\",\"argumentos\":{\"item\":%d,\"descricao\":\"Revisar o texto\",\"prazo\":\"2099-02-02\"}}", tarefa.ID, tarefa.ID)
	d = chat("Acrescente descrição e prazo na ata")
	if d.Proposta == nil || len(d.Itens) != 1 || d.Modo != "ia" {
		t.Fatalf("proposta da IA: %+v", d)
	}
	h.pedir("POST", "/api/assistente/aplicar", map[string]string{"id": d.Proposta.ID}, 200)
	item, err := a.Dados.Item(ctx, tarefa.ID)
	if err != nil || item.Titulo != tarefa.Titulo || item.Detalhe != "Revisar o texto" || item.Prazo != "2099-02-02" {
		t.Fatalf("a edição perdeu campos: %+v, %v", item, err)
	}
	resposta = `{"resposta":"Operação","acao":"remover_conta","argumentos":{}}`
	if d := chat("Remova minha conta"); d.Proposta != nil || d.Aviso == "" {
		t.Fatalf("aceitou ação fora do escopo: %+v", d)
	}
	resposta = "resposta inválida"
	if d := chat("Mostre a ata"); d.Aviso == "" || d.Proposta != nil {
		t.Fatalf("aceitou formato inválido: %+v", d)
	}
	resposta = ""
	modo = "limite"
	if d := chat("Mostre a ata"); d.Modo != "limite" || len(d.Itens) != 1 {
		t.Fatalf("perdeu busca local: %+v", d)
	}
}

func TestRegistrosETriagemDeAtividades(t *testing.T) {
	a := testarApp(t, false)
	ctx := context.Background()
	agora := time.Now()
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	if err := a.Dados.Demonstrar(ctx, agora); err != nil {
		t.Fatal(err)
	}
	p, err := a.Dados.Painel(ctx, agora)
	if err != nil {
		t.Fatal(err)
	}
	var direto, barulho int64
	for id, c := range p.Correio {
		if c.Direto {
			direto = id
		}
		if c.Oculto() {
			barulho = id
		}
	}
	if direto == 0 || barulho == 0 {
		t.Fatal("triagem não carregada")
	}
	rota := func(id int64, sufixo string) string { return fmt.Sprintf("/api/itens/%d/%s", id, sufixo) }
	h.pedir("GET", rota(999999, "detalhes"), nil, 404)
	w := h.pedir("GET", rota(direto, "detalhes"), nil, 200)
	if !strings.Contains(w.Body.String(), "janela proposta") {
		t.Fatal("prévia ausente")
	}
	h.pedir("POST", rota(barulho, "triagem"), map[string]string{"classe": "incorreta"}, 422)
	h.pedir("POST", rota(barulho, "triagem"), map[string]string{"classe": "manter"}, 200)
	h.pedir("POST", rota(direto, "notas"), map[string]any{"tipo": "errado", "texto": "teste"}, 422)
	h.pedir("POST", rota(direto, "notas"), map[string]any{"tipo": "parcial", "texto": "Levantamento sintético", "finalizar": true}, 422)
	h.pedir("POST", rota(direto, "notas"), map[string]any{"tipo": "parcial", "texto": "Validação do nobreak fictício"}, 200)
	ch := respostaJSON[respostaPessoal](t, h.pedir("POST", "/api/assistente/chat", map[string]string{"pergunta": "Mostre e-mail sobre nobreak"}, 200))
	if len(ch.Itens) != 1 || ch.Itens[0].ID != direto {
		t.Fatalf("busca ignorou notas: %+v", ch)
	}
	ch = respostaJSON[respostaPessoal](t, h.pedir("POST", "/api/assistente/chat", map[string]string{"pergunta": "Quais e-mails citam janela proposta?"}, 200))
	if len(ch.Itens) != 1 || ch.Itens[0].ID != direto {
		t.Fatalf("busca ignorou prévia: %+v", ch)
	}
	d := p.Delegacoes[0]
	h.pedir("POST", rota(d.Item.ID, "notas"), map[string]any{"tipo": "conclusao", "texto": "Teste", "finalizar": true}, 404)
	n, err := a.Dados.Notas(ctx, d.Item.ID)
	if err != nil || len(n) != 0 {
		t.Fatal("conclusão indevida gravou nota")
	}
	h.pedir("POST", rota(direto, "notas"), map[string]any{"tipo": "conclusao", "texto": "Finalização fictícia", "finalizar": true}, 200)
	h.pedir("POST", rota(direto, "notas"), map[string]any{"tipo": "nota", "texto": "Registro após conclusão"}, 200)
	p, err = a.Dados.Painel(ctx, agora)
	if err != nil || p.Correio[barulho].Oculto() || p.Concluidas[0].ID != direto {
		t.Fatalf("estado de triagem ou histórico divergente: %+v, %v", p.Correio, err)
	}
	w = h.pedir("GET", rota(direto, "detalhes"), nil, 200)
	for _, texto := range []string{"Finalização fictícia", "Registro após conclusão", "Validação do nobreak fictício"} {
		if !strings.Contains(w.Body.String(), texto) {
			t.Fatal("nota perdida: " + texto)
		}
	}
}

func TestValidacaoDasAcoesDoAssistente(t *testing.T) {
	app := testarApp(t, false)
	p := paineltrabalho.Painel{
		Projetos:   []paineltrabalho.Projeto{{ID: "proj", Nome: "Projeto de teste"}},
		Secoes:     []paineltrabalho.Secao{{ID: 2, Projeto: "proj", Nome: "Seção de teste"}},
		Delegacoes: []paineltrabalho.Delegacao{{ID: 3, Pessoa: "Pessoa fictícia", Item: paineltrabalho.Item{ID: 1, Titulo: "Atividade de teste"}}},
	}
	regs := []paineltrabalho.Registro{{Item: paineltrabalho.Item{ID: 1, Titulo: "Teste", Projeto: "proj", Tarefa: true}}}
	pedido := func(acao, dados string) *propostaPessoal {
		t.Helper()
		var args map[string]json.RawMessage
		if err := json.Unmarshal([]byte(dados), &args); err != nil {
			t.Fatal(err)
		}
		return app.propor(comandoAssistente{acao, args}, p, regs)
	}
	for _, c := range []struct{ acao, dados, rota string }{
		{"criar_tarefa", `{"titulo":"T","vincular":1,"projeto":"proj","secao":2}`, "/api/tarefas"},
		{"editar_tarefa", `{"item":1,"projeto":"proj"}`, "/api/tarefas/1"},
		{"reabrir", `{"item":1}`, "/api/tarefas/1/reabrir"},
		{"concluir", `{"item":1}`, "/api/itens/1/concluir"},
		{"subtarefa", `{"item":1,"id":5,"remover":true}`, "/api/tarefas/1/subtarefas"},
		{"lixeira", `{"item":1,"remover":false}`, "/api/tarefas/1/lixeira"},
		{"criar_projeto", `{"nome":"P"}`, "/api/projetos"},
		{"editar_projeto", `{"projeto":"proj","nome":"P"}`, "/api/projetos/proj"},
		{"arquivar_projeto", `{"projeto":"proj","arquivar":true}`, "/api/projetos/proj/arquivo"},
		{"criar_secao", `{"projeto":"proj","nome":"P"}`, "/api/projetos/proj/secoes"},
		{"editar_secao", `{"projeto":"proj","secao":2,"nome":"P"}`, "/api/projetos/proj/secoes/2"},
		{"remover_secao", `{"projeto":"proj","secao":2}`, "/api/projetos/proj/secoes/2/remover"},
		{"foco", `{"item":1,"foco":"agora"}`, "/api/itens/1/foco"},
		{"delegar", `{"item":1,"pessoa":"P","motivo":"M","previsto":"2099-01-02"}`, "/api/itens/1/delegar"},
		{"retorno", `{"delegacao":3,"resultado":"M"}`, "/api/delegacoes/3/retorno"},
		{"reagendar", `{"delegacao":3,"previsto":"2099-01-02","motivo":"M"}`, "/api/delegacoes/3/reagendar"},
		{"nota", `{"item":1,"tipo":"nota","texto":"M"}`, "/api/itens/1/notas"},
		{"triagem", `{"item":1,"classe":"ruido"}`, "/api/itens/1/triagem"},
		{"sincronizar", `{}`, "/api/sync/conecta"},
		{"criar_evento", `{"titulo":"T","inicio":"2099-01-01T16:00","minutos":30,"emails":["p@example.test"]}`, "/api/agenda/eventos"},
	} {
		t.Run(c.acao, func(t *testing.T) {
			if r := pedido(c.acao, c.dados); r == nil || r.rota != c.rota || (c.acao == "editar_tarefa" && !strings.Contains(string(r.corpo), `"secao":0`)) {
				t.Fatalf("proposta divergente: %+v", r)
			}
		})
	}
	for _, caso := range []struct{ acao, args string }{
		{"criar_tarefa", `{"titulo":null}`}, {"criar_tarefa", `{"titulo":"T","vincular":9}`}, {"criar_tarefa", `{"titulo":"T","secao":9}`},
		{"criar_tarefa", `{"titulo":"T","projeto":"ausente"}`}, {"criar_tarefa", `{"titulo":"T","credencial":"segredo"}`},
		{"foco", `{"item":0,"foco":"agora"}`}, {"foco", `{"item":1}`}, {"criar_evento", `{"titulo":"T","inicio":"t","minutos":30,"emails":[false]}`},
		{"editar_projeto", `{"projeto":"../admin","nome":"P"}`}, {"retorno", `{"delegacao":9,"resultado":"M"}`},
	} {
		if r := pedido(caso.acao, caso.args); r != nil {
			t.Fatalf("aceitou dados inválidos: %+v", caso)
		}
	}
}

func TestFocoIAValidaIDsENaoOcultaEmailDireto(t *testing.T) {
	a := testarApp(t, false)
	ctx := context.Background()
	now := time.Now()
	if err := a.Dados.Demonstrar(ctx, now); err != nil {
		t.Fatal(err)
	}
	p, err := a.Dados.Painel(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range p.Foco {
		if err := a.Dados.Marcar(ctx, item.ID, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	p, err = a.Dados.Painel(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	var direto, ruido int64
	for id, c := range p.Correio {
		if c.Direto {
			direto = id
		}
		if c.Oculto() {
			ruido = id
		}
	}
	id := p.Sugestoes[0].ID
	texto := fmt.Sprintf(`{"foco":[{"id":9999,"motivo":"Inexistente"},{"id":%d,"motivo":"Prazo explícito"},{"id":%d,"motivo":"Duplicado"}],"emails":[{"id":%d,"classe":"ruido","motivo":"Ignorar"},{"id":%d,"classe":"ruido","motivo":"Boletim"}]}`, id, id, direto, ruido)
	a.inferir = func(_ context.Context, msg []openrouter.Mensagem) (string, string, string) {
		if strings.Contains(msg[1].Texto, "sexta-feira às 18h") {
			t.Fatal("triagem enviou corpo")
		}
		return texto, "ia", ""
	}
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	type retorno struct {
		Foco, Emails []recomendacao
		Modo, Aviso  string
	}
	chamar := func() retorno {
		return respostaJSON[retorno](t, h.pedir("POST", "/api/assistente/foco", map[string]any{}, 200))
	}
	out := chamar()
	if len(out.Foco) != 1 || out.Foco[0].ID != id || len(out.Emails) != 1 || out.Emails[0].ID != ruido {
		t.Fatalf("validação das sugestões: %+v", out)
	}
	c, err := a.Dados.Correio(ctx, ruido)
	if err != nil || c.Manual != "" {
		t.Fatal("IA mudou a triagem sem confirmação")
	}
	texto = "inválido"
	if out := chamar(); len(out.Foco) != 3 || out.Modo != "busca" || out.Aviso == "" {
		t.Fatalf("fallback do foco: %+v", out)
	}
}

func TestAgendaPessoalRevista(t *testing.T) {
	a := testarApp(t, false)
	a.Email = "conta@example.test"
	a.abrirAgenda = func(conecta.Agenda) clienteAgenda { return &agendaTeste{} }
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	rota := "/api/agenda/eventos"
	h.pedir(http.MethodPost, rota, map[string]any{"inicio": "ontem"}, 422)
	b := map[string]any{"titulo": "Revisão fictícia", "inicio": "2099-01-01T11:00", "minutos": 30, "emails": []string{"inválido"}}
	h.pedir(http.MethodPost, rota, b, 422)
	b["emails"] = []string{"conta@example.test", "pessoa@example.test", "pessoa@example.test"}
	h.pedir(http.MethodPost, rota, b, 422)
	if err := a.Dados.SalvarAgenda(context.Background(), "https://agenda.example.test", "conta@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := gravarCofre(a.nomeCofre(), "agenda", "teste"); err != nil {
		t.Fatal(err)
	}
	h.pedir(http.MethodPost, rota, b, 200)
	h.pedir(http.MethodPost, "/api/assistente/chat", map[string]string{"pergunta": "O que tenho na agenda?"}, 200)
}
