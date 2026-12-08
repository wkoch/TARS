// Package ticktick acessa o servidor MCP oficial do TickTick.
package ticktick

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tars/internal/paineltrabalho"
)

const Endpoint = "https://mcp.ticktick.com"

type Cliente struct{ sessao *mcp.ClientSession }

type comToken struct{ token string }

func (t comToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(r)
}

func Abrir(ctx context.Context, token string) (*Cliente, error) {
	return conectar(ctx, Endpoint, token)
}

func conectar(ctx context.Context, url, token string) (*Cliente, error) {
	if token == "" {
		return nil, errors.New("Configure o token do TickTick nas integrações.")
	}
	httpClient := &http.Client{Transport: comToken{token}, Timeout: 35 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	client := mcp.NewClient(&mcp.Implementation{Name: "TARS", Version: "2.0.0"}, nil)
	sessao, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: url, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("conectar ao MCP TickTick: %w", err)
	}
	return &Cliente{sessao: sessao}, nil
}

func (c *Cliente) Close() error { return c.sessao.Close() }

type argumentos = map[string]any

func chamar[T any](ctx context.Context, c *Cliente, nome string, args argumentos) (T, error) {
	var zero T
	r, err := c.sessao.CallTool(ctx, &mcp.CallToolParams{Name: nome, Arguments: args})
	if err != nil {
		return zero, fmt.Errorf("%s: %w", nome, err)
	}
	if r.IsError {
		return zero, fmt.Errorf("o TickTick recusou %s", nome)
	}
	var b []byte
	if r.StructuredContent != nil {
		b, err = json.Marshal(r.StructuredContent)
		if err != nil {
			return zero, err
		}
	} else {
		for _, bloco := range r.Content {
			if t, ok := bloco.(*mcp.TextContent); ok && json.Valid([]byte(t.Text)) {
				b = []byte(t.Text)
				break
			}
		}
	}
	if len(b) == 0 {
		return zero, fmt.Errorf("%s: resposta MCP sem JSON", nome)
	}
	var obj struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if json.Unmarshal(b, &obj) == nil {
		if len(obj.Error) > 0 && string(obj.Error) != "null" {
			return zero, fmt.Errorf("o TickTick recusou %s", nome)
		}
		if len(obj.Result) > 0 {
			b = obj.Result
		}
		if json.Unmarshal(b, &obj) == nil && len(obj.Error) > 0 && string(obj.Error) != "null" {
			return zero, fmt.Errorf("o TickTick recusou %s", nome)
		}
	}
	if string(b) == "null" {
		return zero, fmt.Errorf("%s: resposta MCP vazia", nome)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return zero, fmt.Errorf("%s: formato MCP inesperado: %w", nome, err)
	}
	return out, nil
}

type projeto struct {
	ID     string
	Name   string
	Color  string
	Closed bool
}

func (p projeto) local() paineltrabalho.Projeto {
	return paineltrabalho.Projeto{ID: p.ID, Nome: p.Name, Cor: p.Color}
}

type tarefa struct {
	ID           string
	ProjectID    string
	Title        string
	Content      string
	Desc         string
	CreatedTime  string
	ModifiedTime string
	DueDate      string
	Status       int
	Kind         string
}

func (t tarefa) local() paineltrabalho.Item {
	detalhe := t.Content
	if detalhe == "" {
		detalhe = t.Desc
	}
	return paineltrabalho.Item{TickID: t.ID, Projeto: t.ProjectID, Titulo: t.Title, Detalhe: detalhe, Prazo: paineltrabalho.PrazoTickTick(t.DueDate),
		Ocorrido: max(paineltrabalho.DataTickTick(t.CreatedTime), paineltrabalho.DataTickTick(t.ModifiedTime))}
}

func (c *Cliente) Listar(ctx context.Context) ([]paineltrabalho.Projeto, []paineltrabalho.Item, error) {
	ps, err := chamar[[]projeto](ctx, c, "list_projects", argumentos{})
	if err != nil {
		return nil, nil, err
	}
	ts, err := chamar[[]tarefa](ctx, c, "filter_tasks", argumentos{
		"client_timezone": paineltrabalho.Fuso, "filter": argumentos{"status": []int{0}},
	})
	if err != nil {
		return nil, nil, err
	}
	projetos := make([]paineltrabalho.Projeto, 0, len(ps))
	fechados := make(map[string]bool)
	for _, p := range ps {
		if p.Closed {
			fechados[p.ID] = true
			continue
		}
		projetos = append(projetos, p.local())
	}
	itens := make([]paineltrabalho.Item, 0, len(ts))
	for _, t := range ts {
		if t.Status != 0 || strings.EqualFold(t.Kind, "NOTE") || fechados[t.ProjectID] {
			continue
		}
		itens = append(itens, t.local())
	}
	return projetos, itens, nil
}

func (c *Cliente) CriarProjeto(ctx context.Context, nome string) (paineltrabalho.Projeto, error) {
	p, err := chamar[projeto](ctx, c, "create_project", argumentos{"name": nome})
	return p.local(), err
}

func (c *Cliente) CriarTarefa(ctx context.Context, titulo, descricao, projeto, prazo string, urgente bool) (paineltrabalho.Item, error) {
	arg := argumentos{"title": titulo}
	if descricao != "" {
		arg["content"] = descricao
	}
	if projeto != "" {
		arg["projectId"] = projeto
	}
	if prazo != "" {
		arg["dueDate"] = prazo + "T00:00:00-03:00"
		arg["isAllDay"] = true
		arg["timeZone"] = paineltrabalho.Fuso
	}
	if urgente {
		arg["priority"] = 5
	}
	t, err := chamar[tarefa](ctx, c, "create_task", argumentos{"task": arg, "client_timezone": paineltrabalho.Fuso})
	if err != nil {
		return paineltrabalho.Item{}, err
	}
	if t.Title == "" {
		t.Title = titulo
	}
	if t.ProjectID == "" {
		t.ProjectID = projeto
	}
	i := t.local()
	if i.Ocorrido <= 0 {
		i.Ocorrido = time.Now().UnixMilli()
	}
	return i, nil
}

func (c *Cliente) Concluir(ctx context.Context, projeto, id string) error {
	_, err := chamar[map[string]any](ctx, c, "complete_task", argumentos{"project_id": projeto, "task_id": id})
	return err
}

func (c *Cliente) RenomearProjeto(ctx context.Context, id, nome string) error {
	_, err := chamar[map[string]any](ctx, c, "update_project", argumentos{"project_id": id, "name": nome})
	return err
}

func (c *Cliente) RenomearTarefa(ctx context.Context, item paineltrabalho.Item, titulo string) error {
	_, err := chamar[map[string]any](ctx, c, "update_task", argumentos{
		"task": argumentos{"id": item.TickID, "projectId": item.Projeto, "title": titulo},
	})
	return err
}
