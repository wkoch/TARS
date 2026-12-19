package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tars/internal/captura"
	"tars/internal/conecta"
	"tars/internal/openrouter"
	"tars/internal/paineltrabalho"
)

func TestPlanoAprendeEReutilizaDecisao(t *testing.T) {
	a := testarApp(t, false)
	ctx := context.Background()
	agora := time.Now()
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	criar := func(titulo, prazo string) int64 {
		return respostaJSON[struct{ ID int64 }](t, h.pedir(http.MethodPost, "/api/tarefas", map[string]string{
			"titulo": titulo, "prazo": prazo,
		}, 200)).ID
	}
	prazo := criar("Prazo da atividade fictícia", agora.In(fusoAgenda()).Format(time.DateOnly))
	rotina := criar("Revisão fictícia", "")
	proximoCaso := int64(0)
	preferencia := "Traga primeiro a revisão quando liberar a janela da mudança."
	chamadas := 0
	a.inferir = func(_ context.Context, msg []openrouter.Mensagem) (string, string, string) {
		chamadas++
		if msg[0].Texto != instrucoesPlano {
			t.Fatalf("análise diferente do plano: %s", msg[0].Texto)
		}
		var c contextoPlano
		if err := json.Unmarshal([]byte(msg[1].Texto), &c); err != nil {
			t.Fatal(err)
		}
		if len(c.Preferencias) > 0 {
			return fmt.Sprintf(`[{"id":99999,"motivo":"ID inventado"},{"id":%d,"acao":"Revisar antes da mudança","motivo":"A revisão libera a janela.","preferencia":%d}]`,
				proximoCaso, c.Preferencias[0].ID), "ia", ""
		}
		return fmt.Sprintf(`[{"id":%d,"motivo":"Prazo registrado."}]`, prazo), "ia", ""
	}
	ler := func() planoDoDia {
		return respostaJSON[struct{ Plano planoDoDia }](t, h.pedir(http.MethodGet, "/api/painel", nil, 200)).Plano
	}
	analisar := func() {
		t.Helper()
		if err := a.atualizarPlano(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if p := ler(); p.Modo != "local" || p.Itens[0].ID != prazo {
		t.Fatalf("GET precisa devolver plano local imediatamente: %+v", p)
	}
	analisar()
	analisar()
	if p := ler(); p.Modo != "ia" || chamadas != 1 || p.Itens[0].ID != prazo {
		t.Fatalf("decisão não foi reutilizada: %+v, %d chamadas", p, chamadas)
	}
	h.pedir(http.MethodPost, "/api/plano/corrigir", map[string]any{
		"item": prazo, "acao": "adiar", "texto": preferencia, "lembrar": true,
	}, 200)
	if p := ler(); p.Modo != "local" || p.Itens[0].ID != rotina || len(p.Preferencias) != 1 {
		t.Fatalf("correção não foi aplicada antes da IA: %+v", p)
	}
	reaberto, err := paineltrabalho.Abrir(filepath.Join(a.Base, "trabalho.db"))
	if err != nil {
		t.Fatal(err)
	}
	estado, err := reaberto.EstadoPlano(ctx, paineltrabalho.Hoje())
	reaberto.Close()
	if err != nil || len(estado.Preferencias) != 1 || estado.Preferencias[0].Texto != preferencia {
		t.Fatalf("a preferência não sobreviveu à reabertura: %+v, %v", estado, err)
	}
	proximoCaso = criar("Revisar a janela fictícia seguinte", "")
	analisar()
	p := ler()
	if p.Modo != "ia" || p.Itens[0].ID != proximoCaso || p.Itens[0].Preferencia != p.Preferencias[0].ID ||
		p.Itens[0].Acao != "Revisar antes da mudança" || chamadas != 2 {
		t.Fatalf("a IA não reaplicou a preferência: %+v", p)
	}
	rota := fmt.Sprintf("/api/plano/preferencias/%d", p.Preferencias[0].ID)
	h.pedir(http.MethodPost, rota, map[string]string{"texto": "Atualizar o critério fictício."}, 200)
	p = ler()
	if p.Modo != "local" || p.Preferencias[0].Texto != "Atualizar o critério fictício." {
		t.Fatalf("edição não invalidou a análise: %+v", p)
	}
	h.pedir(http.MethodPost, fmt.Sprintf("/api/plano/preferencias/%d", p.Preferencias[0].ID), map[string]bool{"esquecer": true}, 200)
	if p := ler(); len(p.Preferencias) != 0 || slices.ContainsFunc(p.Itens, func(i itemPlano) bool { return i.ID == prazo }) {
		t.Fatalf("esquecer preferência desfez ajuste do caso: %+v", p)
	}
	h.pedir(http.MethodPost, "/api/plano/corrigir", map[string]any{"item": prazo, "acao": "priorizar", "lembrar": true}, 422)
	h.pedir(http.MethodPost, "/api/plano/corrigir", map[string]any{"item": prazo, "delegacao": 7, "acao": "adiar"}, 422)
	h.pedir(http.MethodPost, rota, map[string]bool{"esquecer": true}, 404)
}

func TestPlanoAcompanhaRetornoInstitucional(t *testing.T) {
	a := testarApp(t, false)
	ctx := context.Background()
	h := pedidos{t: t, h: a.Handler(), host: "http://127.0.0.1:7878"}
	agora := time.Now()
	html, err := os.ReadFile("../../testdata/workflow/inbox.html")
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Dados.Capturar(ctx, captura.Corpo{Fonte: "workflow", URL: "https://expresso.pr.gov.br/",
		CapturadoEm: agora.AddDate(0, 0, -20).Format(time.RFC3339),
		Partes:      map[string]string{"table_elements_inbox": string(html)}}, agora)
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.Dados.Painel(ctx, agora)
	if err != nil || len(p.Fila) == 0 {
		t.Fatalf("amostra sem chamado: %v", err)
	}
	item := p.Fila[0]
	h.pedir(http.MethodPost, fmt.Sprintf("/api/itens/%d/delegar", item.ID),
		map[string]string{"pessoa": "Pessoa de teste", "motivo": "Conferir laudo fictício", "previsto": p.Hoje}, 200)
	ler := func() planoDoDia {
		return respostaJSON[struct{ Plano planoDoDia }](t, h.pedir(http.MethodGet, "/api/painel", nil, 200)).Plano
	}
	cobrar := ler().Itens[0]
	if cobrar.ID != item.ID || cobrar.Delegacao == 0 || !strings.Contains(cobrar.Rascunho, "Pessoa de teste") {
		t.Fatalf("retorno antigo não apareceu com cobrança pronta: %+v", cobrar)
	}
	dados := map[string]any{"item": item.ID, "delegacao": cobrar.Delegacao, "acao": "cobrada"}
	h.pedir(http.MethodPost, "/api/plano/corrigir", dados, 200)
	h.pedir(http.MethodPost, "/api/plano/corrigir", dados, 200)
	if slices.ContainsFunc(ler().Itens, func(i itemPlano) bool { return i.ID == item.ID }) {
		t.Fatal("cobrança registrada continua no plano")
	}
	if err := a.Dados.GravarCorreio(ctx, []paineltrabalho.Item{
		{Referencia: "ficticio/a", Titulo: "Laudo para chamado #" + item.Referencia + "0",
			Ocorrido: time.Now().Add(2 * time.Second).UnixMilli(), Email: &paineltrabalho.Correio{Texto: "Outra demanda fictícia."}},
		{Referencia: "ficticio/b", Titulo: "Laudo de teste",
			Ocorrido: time.Now().Add(time.Second).UnixMilli(), Email: &paineltrabalho.Correio{Texto: "Segue o laudo do chamado #" + item.Referencia + "."}},
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	conferir := ler().Itens[0]
	if conferir.ID != item.ID || conferir.Acao != "Conferir possível retorno" || conferir.Mensagem == 0 || conferir.Assunto != "Laudo de teste" {
		t.Fatalf("mensagem nova não reabriu acompanhamento correto: %+v", conferir)
	}
	h.pedir(http.MethodPost, fmt.Sprintf("/api/delegacoes/%d/retorno", cobrar.Delegacao),
		map[string]string{"resultado": "Laudo fictício entregue. Falta validar a assinatura."}, 200)
	segue := ler().Itens[0]
	if segue.ID != cobrar.ID || segue.Delegacao != 0 || segue.Acao != "Dar seguimento ao retorno" || !strings.Contains(segue.Resultado, "Falta validar") {
		t.Fatalf("retorno não virou a próxima etapa: %+v", segue)
	}
}

func TestPlanoAutomaticoProtegeUrgenciaEFazFallback(t *testing.T) {
	a := testarApp(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	agora := time.Now()
	if err := a.Dados.Demonstrar(ctx, agora); err != nil {
		t.Fatal(err)
	}
	chamadas := make(chan struct{}, 3)
	a.inferir = func(_ context.Context, _ []openrouter.Mensagem) (string, string, string) {
		chamadas <- struct{}{}
		return `[{"id":99887,"motivo":"Prioridade inexistente."}]`, "ia", ""
	}
	fim := make(chan struct{})
	go func() { defer close(fim); a.atualizarPeriodicamente(ctx, time.Hour, time.Hour) }()
	select {
	case <-chamadas:
	case <-time.After(time.Second):
		t.Fatal("o plano não analisou automaticamente")
	}
	cancel()
	<-fim
	ctx = context.Background()
	p, err := a.Dados.Painel(ctx, agora)
	if err != nil {
		t.Fatal(err)
	}
	plano, err := a.planoParaPainel(ctx, p, time.Now())
	if err != nil || plano.Modo != "local" || plano.Itens[0].ID != p.Agora[0].ID || plano.Aviso == "" {
		t.Fatalf("plano inválido substituiu urgência explícita: %+v, %v", plano, err)
	}
	a.organizacaoAtiva = func(context.Context) bool { return false }
	if err := a.atualizarPlano(ctx, agora); err != nil || len(chamadas) != 0 {
		t.Fatalf("fez análise sem configuração de IA: %v", err)
	}
}

func TestJanelaDeAgendaDoPlano(t *testing.T) {
	a := testarApp(t, false)
	ctx := context.Background()
	hora := time.Date(2026, 11, 17, 9, 0, 0, 0, fusoAgenda())
	evento := conecta.Evento{Inicio: hora.Add(20 * time.Minute), Fim: hora.Add(time.Hour)}
	agenda := &agendaOrganizacaoTeste{original: evento}
	a.abrirAgenda = func(conecta.Agenda) clienteAgenda { return agenda }
	if err := a.Dados.SalvarAgenda(ctx, "https://example.test/dav/calendario/", "agenda@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := gravarCofre(a.nomeCofre(), "agenda", "senha-ficticia"); err != nil {
		t.Fatal(err)
	}
	a.atualizarAgendaPlano(ctx, hora)
	j := a.janelaDoPlano(hora)
	if !j.Disponivel || !j.Curta || j.LivreAte != evento.Inicio.Format(time.RFC3339) {
		t.Fatalf("janela curta não foi calculada: %+v", j)
	}
	hora = hora.Add(25 * time.Minute)
	a.atualizarAgendaPlano(ctx, hora)
	j = a.janelaDoPlano(hora)
	if j.OcupadoAte != evento.Fim.Format(time.RFC3339) || j.LivreAte != "" {
		t.Fatalf("horário ocupado incorreto: %+v", j)
	}
	agenda.falhar = true
	a.atualizarAgendaPlano(ctx, hora.Add(4*time.Minute))
	if !a.janelaDoPlano(hora).Disponivel {
		t.Fatal("consultou agenda antes do intervalo")
	}
	a.atualizarAgendaPlano(ctx, hora.Add(16*time.Minute))
	if a.janelaDoPlano(hora.Add(16 * time.Minute)).Disponivel {
		t.Fatal("falha tratada como agenda disponível")
	}
}
