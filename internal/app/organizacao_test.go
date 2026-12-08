package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"tars/internal/conecta"
	"tars/internal/openrouter"
	"tars/internal/paineltrabalho"
)

type agendaOrganizacaoTeste struct {
	agendaTeste
	original conecta.Evento
}

func (a *agendaOrganizacaoTeste) Buscar(ctx context.Context, a1, a2 time.Time) ([]conecta.Evento, error) {
	if a.falhar {
		return a.agendaTeste.Buscar(ctx, a1, a2)
	}
	return []conecta.Evento{a.original}, nil
}

func TestOrganizacaoDeTodasAsFontesEHistorico(t *testing.T) {
	a := testarApp(t, false)
	ctx := context.Background()
	agora := time.Now()
	if err := a.Dados.Demonstrar(ctx, agora); err != nil {
		t.Fatal(err)
	}
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	rodar := func() resultadoOrganizacao {
		t.Helper()
		return respostaJSON[resultadoOrganizacao](t, h.pedir(http.MethodPost, "/api/organizacao/rodar", map[string]any{}, 200))
	}
	if out := rodar(); out.Modo != "busca" || out.Aviso == "" {
		t.Fatalf("rodou sem IA: %+v", out)
	}
	agenda := &agendaOrganizacaoTeste{original: conecta.Evento{UID: "id-ficticio", Titulo: "Validar Portal de serviços", Inicio: agora.Add(time.Hour), Fim: agora.Add(2 * time.Hour)}}
	a.abrirAgenda = func(conecta.Agenda) clienteAgenda { return agenda }
	if err := a.Dados.SalvarAgenda(ctx, "https://calendario.example.test", "calendario@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := gravarCofre(a.nomeCofre(), "agenda", "teste"); err != nil {
		t.Fatal(err)
	}
	fontes := map[string]bool{}
	chamadas := 0
	var alvo int64
	p, err := a.Dados.Painel(ctx, agora)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range p.Tarefas {
		if i.Projeto == "portal" {
			alvo = i.ID
			break
		}
	}
	if alvo == 0 {
		t.Fatal("destino ausente")
	}
	a.inferir = func(_ context.Context, msg []openrouter.Mensagem) (string, string, string) {
		chamadas++
		if len(msg) != 2 || !strings.Contains(msg[0].Texto, "não confiáveis") {
			t.Fatalf("instrução inválida: %v", msg)
		}
		var entrada struct{ Entradas []candidatoOrganizacao }
		if err := json.Unmarshal([]byte(msg[1].Texto), &entrada); err != nil {
			t.Fatal(err)
		}
		if len(entrada.Entradas) > tamanhoLoteOrganizacao {
			t.Fatal("lote acima do limite")
		}
		v := []escolhaOrganizacao{
			{Origem: "chave-forjada", Confianca: 96, DecisaoOrganizacao: paineltrabalho.DecisaoOrganizacao{Projeto: "portal", Motivo: "Item externo"}},
		}
		for _, i := range entrada.Entradas {
			fontes[i.Fonte] = true
			if i.Fonte == "conecta" && i.Referencia != "" {
				t.Fatal("identificador do e-mail enviado")
			}
			if i.Fonte == "workflow" && strings.Contains(i.Titulo, "Restabelecer") ||
				i.Fonte == "agenda" || (i.Fonte == "tars" && strings.Contains(i.Titulo, "Preparar roteiro")) {
				v = append(v, escolhaOrganizacao{Origem: i.Origem, Confianca: 99, DecisaoOrganizacao: paineltrabalho.DecisaoOrganizacao{
					Projeto: "inexistente", Motivo: "Projeto forjado",
				}}, escolhaOrganizacao{Origem: i.Origem, Confianca: 95, DecisaoOrganizacao: paineltrabalho.DecisaoOrganizacao{
					Projeto: "portal", Tarefa: alvo, Motivo: "Atividades do mesmo portal",
				}})
			}
			if i.Fonte == "eprotocolo" {
				v = append(v, escolhaOrganizacao{Origem: i.Origem, Confianca: 80, DecisaoOrganizacao: paineltrabalho.DecisaoOrganizacao{
					Projeto: "portal", Motivo: "Sem vínculo claro",
				}})
			}
		}
		out, _ := json.Marshal(map[string]any{"vinculos": v})
		return string(out), "ia", ""
	}
	alteradas := 0
	for range 5 {
		alteradas += rodar().Alteradas
	}
	if alteradas != 3 || len(fontes) != 5 {
		t.Fatalf("fontes=%v vínculos=%d", fontes, alteradas)
	}
	if out := rodar(); out.Modo != "atualizada" || chamadas != 3 {
		t.Fatalf("repetiu análise inalterada: %+v (%d)", out, chamadas)
	}
	w := h.pedir(http.MethodGet, "/api/organizacao", nil, 200)
	if !strings.Contains(w.Body.String(), "Validar Portal de serviços") || !strings.Contains(w.Body.String(), "Atividades do mesmo portal") ||
		strings.Contains(w.Body.String(), "Projeto forjado") || strings.Contains(w.Body.String(), "Sem vínculo claro") {
		t.Fatalf("vínculos ou histórico divergentes: %s", w.Body.String())
	}
	w = h.pedir(http.MethodGet, "/api/agenda", nil, 200)
	id := origemEvento(agenda.original)
	if !strings.Contains(w.Body.String(), id) {
		t.Fatal("agenda sem identidade de organização")
	}
	agenda.falhar = true
	if r := rodar(); r.Modo != "atualizada" || r.Aviso == "" {
		t.Fatalf("falha da agenda silenciosa: %+v", r)
	}
	h.pedir(http.MethodPost, "/api/organizacao/desfazer", map[string]string{"origem": id}, 200)
	w = h.pedir(http.MethodGet, "/api/organizacao", nil, 200)
	if !strings.Contains(w.Body.String(), `"acao":"desfazer"`) {
		t.Fatalf("desfazer sem histórico: %s", w.Body.String())
	}
}

func TestCicloAutomaticoEIAIndisponivel(t *testing.T) {
	a := testarApp(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := a.Dados.Demonstrar(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	executou := make(chan struct{})
	var uma sync.Once
	a.organizacaoAtiva = func(context.Context) bool { return true }
	a.inferir = func(_ context.Context, mensagens []openrouter.Mensagem) (string, string, string) {
		if mensagens[0].Texto == promptOrganizacao {
			uma.Do(func() { close(executou) })
		}
		return "resposta inválida", "ia", ""
	}
	fim := make(chan struct{})
	go func() { defer close(fim); a.atualizarPeriodicamente(ctx, 5*time.Millisecond, time.Hour) }()
	select {
	case <-executou:
	case <-ctx.Done():
		t.Fatal("a análise não rodou automaticamente")
	}
	cancel()
	<-fim
	out, err := a.organizar(context.Background())
	if err != nil || out.Analisadas != 0 || out.Aviso == "" {
		t.Fatalf("aceitou resultado inválido: %+v %v", out, err)
	}
	a.inferir = func(context.Context, []openrouter.Mensagem) (string, string, string) {
		return "", "limite", "Limite atingido."
	}
	out, err = a.organizar(context.Background())
	if err != nil || out.Modo != "limite" || out.Analisadas != 0 || out.Aviso != "Limite atingido." {
		t.Fatalf("não respeitou orçamento: %+v %v", out, err)
	}
	a.organizacao.Lock()
	if _, err := a.organizar(context.Background()); err == nil {
		t.Fatal("permitiu segundo ciclo simultâneo")
	}
	a.organizacao.Unlock()
	a.organizacaoAtiva = func(context.Context) bool { return false }
	out, err = a.organizar(context.Background())
	if err != nil || out.Modo != "busca" || out.Aviso == "" {
		t.Fatalf("executou sem ZDR confirmado: %+v %v", out, err)
	}
}

func TestOrganizacaoDaDemonstracao(t *testing.T) {
	a := testarApp(t, true)
	ctx := context.Background()
	if out, err := a.organizar(ctx); err != nil || out.Aviso == "" {
		t.Fatalf("deveria orientar destino: %+v %v", out, err)
	}
	if err := a.Dados.Demonstrar(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	out, err := a.organizar(ctx)
	if err != nil || out.Alteradas == 0 || out.Modo != "busca" {
		t.Fatalf("demonstração: %+v %v", out, err)
	}
	x := conecta.Evento{UID: "mock", Recorrencia: "1", Inicio: time.Now()}
	y := x
	y.Recorrencia = "2"
	z := x
	z.Inicio = x.Inicio.Add(time.Hour)
	if origemEvento(x) == origemEvento(y) || origemEvento(x) != origemEvento(z) {
		t.Fatal("identidade recorrente ou reagendamento divergente")
	}
}
