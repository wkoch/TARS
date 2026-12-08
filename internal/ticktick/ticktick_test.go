package ticktick

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestContratoMCP(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "ticktick-teste", Version: "1"}, nil)
	schema := map[string]any{"type": "object", "additionalProperties": true}
	tool := func(nome string, resposta any, texto bool, validar func(map[string]any)) {
		t.Helper()
		server.AddTool(&mcp.Tool{Name: nome, InputSchema: schema}, func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if validar != nil {
				var args map[string]any
				if err := json.Unmarshal(r.Params.Arguments, &args); err != nil {
					t.Error(err)
				}
				validar(args)
			}
			if !texto {
				return &mcp.CallToolResult{StructuredContent: resposta}, nil
			}
			b, err := json.Marshal(resposta)
			if err != nil {
				return nil, err
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil
		})
	}
	tool("list_projects", map[string]any{"result": []map[string]any{{"id": "p1", "name": "Teste"}}}, false, nil)
	tool("filter_tasks", map[string]any{"result": []map[string]any{
		{"id": "t1", "projectId": "p1", "title": "Recente", "createdTime": "2026-12-07T10:00:00Z"},
		{"id": "n1", "projectId": "p1", "title": "Nota", "kind": "NOTE"},
	}}, true, func(a map[string]any) {
		if a["client_timezone"] != "America/Sao_Paulo" {
			t.Errorf("fuso: %v", a)
		}
	})
	tool("create_project", map[string]any{"id": "p2", "name": "Novo"}, false, nil)
	tool("create_task", map[string]any{"result": map[string]any{"id": "t2", "title": "Agora", "projectId": "p1"}}, false, func(a map[string]any) {
		f, _ := a["task"].(map[string]any)
		if f["priority"] != float64(5) || f["projectId"] != "p1" || f["isAllDay"] != true {
			t.Errorf("criação: %v", a)
		}
	})
	tool("complete_task", map[string]any{"result": map[string]any{"id": "t2", "status": 2}}, false, func(a map[string]any) {
		if a["project_id"] != "p1" || a["task_id"] != "t2" {
			t.Errorf("conclusão: %v", a)
		}
	})
	tool("update_project", map[string]any{"id": "p2", "name": "Renomeado"}, false, func(a map[string]any) {
		if a["project_id"] != "p2" || a["name"] != "Renomeado" {
			t.Errorf("renomear projeto: %v", a)
		}
	})
	tool("update_task", map[string]any{"result": map[string]any{"id": "t2"}}, false, func(a map[string]any) {
		f, _ := a["task"].(map[string]any)
		if f["id"] != "t2" || f["projectId"] != "p1" || f["title"] != "Revisada" {
			t.Errorf("renomear tarefa: %v", a)
		}
	})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-ficticio" {
			http.Error(w, "token ausente", 401)
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := conectar(ctx, s.URL, "token-ficticio")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	projetos, tarefas, err := c.Listar(ctx)
	if err != nil || len(projetos) != 1 || len(tarefas) != 1 || tarefas[0].Ocorrido <= 0 {
		t.Fatalf("consultas: %+v %+v %v", projetos, tarefas, err)
	}
	p, err := c.CriarProjeto(ctx, "Novo")
	if err != nil || p.ID != "p2" {
		t.Fatalf("criar projeto: %+v %v", p, err)
	}
	i, err := c.CriarTarefa(ctx, "Agora", "", "p1", "2026-12-08", true)
	if err != nil || i.TickID != "t2" {
		t.Fatalf("criar tarefa: %+v %v", i, err)
	}
	if err := c.RenomearProjeto(ctx, p.ID, "Renomeado"); err != nil {
		t.Fatal(err)
	}
	if err := c.RenomearTarefa(ctx, i, "Revisada"); err != nil {
		t.Fatal(err)
	}
	if err := c.Concluir(ctx, "p1", "t2"); err != nil {
		t.Fatal(err)
	}
}
