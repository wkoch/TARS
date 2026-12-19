package app

import (
	"fmt"
	"net/http"
	"testing"

	"tars/internal/paineltrabalho"
)

func TestProjetosESecoesEmModoNormalSemCredenciais(t *testing.T) {
	h := pedidos{t: t, h: testarApp(t, false).Handler(), host: "http://127.0.0.1:7878"}
	painel := func() paineltrabalho.Painel {
		return respostaJSON[paineltrabalho.Painel](t, h.pedir(http.MethodGet, "/api/painel", nil, 200))
	}
	projetos := "/api/projetos"
	tarefas := "/api/tarefas"
	projeto := func(nome string) string {
		r := h.pedir(http.MethodPost, projetos, map[string]string{"nome": nome, "cor": "#4a7a6e"}, 200)
		return respostaJSON[map[string]string](t, r)["id"]
	}
	p1, p2 := projeto("Laboratório"), projeto("Suporte")
	secoes := projetos + "/" + p1 + "/secoes"
	h.pedir(http.MethodPost, secoes, map[string]string{"nome": " "}, 422)
	h.pedir(http.MethodPost, secoes+"/texto", map[string]string{"nome": "Teste"}, 404)
	h.pedir(http.MethodPost, secoes, map[string]string{"nome": "Preparação"}, 200)
	idSecao := painel().Secoes[0].ID
	rotaSecao := fmt.Sprintf("%s/%d", secoes, idSecao)
	h.pedir(http.MethodPost, rotaSecao, map[string]string{"nome": "Em preparação"}, 200)
	h.pedir(http.MethodPost, tarefas+"/incorreto", map[string]string{"titulo": "Tarefa"}, 404)
	h.pedir(http.MethodPost, tarefas, map[string]any{"titulo": "Tarefa", "projeto": p2, "secao": idSecao}, 422)
	h.pedir(http.MethodPost, tarefas, map[string]any{"titulo": "Tarefa", "prioridade": 5}, 422)
	criada := respostaJSON[map[string]int64](t, h.pedir(http.MethodPost, tarefas, map[string]any{
		"titulo": "Planejar ensaio", "projeto": p1, "secao": idSecao, "prioridade": 3, "urgente": true, "pedido": "Teste",
	}, 200))["id"]
	rotaTarefa := fmt.Sprintf("%s/%d", tarefas, criada)
	h.pedir(http.MethodPost, rotaTarefa+"/subtarefas", map[string]any{"titulo": ""}, 422)
	h.pedir(http.MethodPost, rotaTarefa+"/subtarefas", map[string]any{"titulo": "Organizar materiais"}, 200)
	sub := painel().Subtarefas[criada][0]
	h.pedir(http.MethodPost, rotaTarefa+"/subtarefas", map[string]any{"id": sub.ID, "titulo": "Separar materiais", "concluida": true}, 200)
	h.pedir(http.MethodPost, fmt.Sprintf("%s/%d/subtarefas", tarefas, criada+1), map[string]any{"id": sub.ID, "remover": true}, 404)
	p := painel()
	if len(p.Agora) != 1 || p.Agora[0].Prioridade != 3 || p.Agora[0].Secao != idSecao || !p.Subtarefas[criada][0].Concluida {
		t.Fatalf("prioridade, seção ou subtarefa divergente: %+v", p)
	}
	arquivo := projetos + "/" + p1 + "/arquivo"
	h.pedir(http.MethodPost, arquivo, map[string]bool{"arquivar": true}, 200)
	concluir := fmt.Sprintf("/api/itens/%d/concluir", criada)
	h.pedir(http.MethodPost, concluir, map[string]bool{}, 404)
	h.pedir(http.MethodPost, tarefas, map[string]string{"titulo": "Outro", "projeto": p1}, 422)
	p = painel()
	if len(p.Agora) != 0 || len(p.Fila) != 0 || !p.Projetos[0].Arquivado {
		t.Fatalf("arquivo deixou tarefa ativa: %+v", p)
	}
	h.pedir(http.MethodPost, arquivo, map[string]bool{"arquivar": false}, 200)
	h.pedir(http.MethodPost, rotaSecao+"/remover", map[string]bool{}, 200)
	p = painel()
	if p.Tarefas[0].Secao != 0 || p.Tarefas[0].Projeto != p1 || len(p.Secoes) != 0 {
		t.Fatalf("a seção removida não conservou a tarefa no projeto: %+v", p)
	}
	h.pedir(http.MethodPost, rotaTarefa, map[string]any{"titulo": "Ensaiar", "projeto": p2, "prazo": "2099-05-02"}, 200)
	h.pedir(http.MethodPost, concluir, map[string]bool{}, 200)
	h.pedir(http.MethodPost, rotaTarefa+"/subtarefas", map[string]any{"id": sub.ID, "remover": true}, 404)
	h.pedir(http.MethodPost, rotaTarefa+"/reabrir", map[string]bool{}, 200)
	h.pedir(http.MethodPost, rotaTarefa+"/lixeira", map[string]bool{"remover": true}, 200)
	p = painel()
	if len(p.Fila) != 0 || !p.Tarefas[0].Removido {
		t.Fatalf("lixeira deixou tarefa ativa: %+v", p)
	}
	h.pedir(http.MethodPost, rotaTarefa+"/lixeira", map[string]bool{"remover": false}, 200)
	h.pedir(http.MethodPost, rotaTarefa+"/subtarefas", map[string]any{"id": sub.ID, "remover": true}, 200)
	p = painel()
	if p.Fila[0].Projeto != p2 || p.Fila[0].Prazo != "2099-05-02" || p.Fila[0].Titulo != "Ensaiar" || len(p.Subtarefas) != 0 {
		t.Fatalf("edição, restauração ou remoção de subtarefa divergente: %+v", p)
	}
}
