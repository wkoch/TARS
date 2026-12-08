package paineltrabalho

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tars/internal/captura"
)

func abrirTeste(t *testing.T) *Dados {
	t.Helper()
	d, err := Abrir(filepath.Join(t.TempDir(), "trabalho.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestFocoConcorrenteUrgenciasERetorno(t *testing.T) {
	ctx := context.Background()
	d := abrirTeste(t)
	agora := time.Now()
	tarefas := []Item{
		{TickID: "antiga", Titulo: "Antiga", Ocorrido: agora.Add(-48 * time.Hour).UnixMilli(), Prazo: Hoje()},
		{TickID: "recente", Titulo: "Recente", Ocorrido: agora.Add(-time.Hour).UnixMilli()},
		{TickID: "outra", Titulo: "Outra", Ocorrido: agora.Add(-2 * time.Hour).UnixMilli()},
		{TickID: "mais", Titulo: "Mais", Ocorrido: agora.Add(-3 * time.Hour).UnixMilli()},
		{TickID: "final", Titulo: "Final", Ocorrido: agora.Add(-4 * time.Hour).UnixMilli()},
	}
	if err := d.GravarTickTick(ctx, nil, tarefas, agora); err != nil {
		t.Fatal(err)
	}
	ler := func() Painel {
		t.Helper()
		p, err := d.Painel(ctx, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := ler()
	if len(p.Fila) != 5 || p.Fila[0].TickID != "recente" {
		t.Fatalf("a data mais recente deve vencer prazo anterior: %+v", p.Fila)
	}
	porID := make(map[string]int64)
	for _, i := range p.Fila {
		porID[i.TickID] = i.ID
	}
	var grupo sync.WaitGroup
	var fixadas atomic.Int32
	for _, i := range p.Fila[:4] {
		grupo.Go(func() {
			if d.Marcar(ctx, i.ID, "normal", "") == nil {
				fixadas.Add(1)
			}
		})
	}
	grupo.Wait()
	if fixadas.Load() != 3 {
		t.Fatalf("esperava 3 vagas fixadas, obtive %d", fixadas.Load())
	}
	if err := d.Marcar(ctx, porID["antiga"], "agora", "Pedido da coordenação"); err != nil {
		t.Fatal(err)
	}
	p = ler()
	if len(p.Agora) != 1 || len(p.Foco) != 3 {
		t.Fatalf("urgência deve ser extra: foco=%d urgências=%d", len(p.Foco), len(p.Agora))
	}
	if err := d.Delegar(ctx, porID["antiga"], "Pessoa teste", "Aguardar parecer", "2099-01-01"); err != nil {
		t.Fatal(err)
	}
	p = ler()
	if len(p.Agora) != 0 || len(p.Delegacoes) != 1 {
		t.Fatal("delegada deve sair das urgências")
	}
	id := p.Delegacoes[0].ID
	if err := d.Reagendar(ctx, id, "2099-01-02", "Pediram um dia"); err != nil {
		t.Fatal(err)
	}
	if err := d.Retorno(ctx, id, "Parecer chegou"); err != nil {
		t.Fatal(err)
	}
	p = ler()
	h := p.Delegacoes[0]
	if h.Resultado != "Parecer chegou" || len(h.Mudancas) != 1 || h.Mudancas[0].Anterior != "2099-01-01" || p.Fila[0].TickID != "antiga" {
		t.Fatalf("retorno e histórico divergentes: %+v", h)
	}
}

func TestCapturaCompletaEDataDePrimeiraObservacao(t *testing.T) {
	ctx := context.Background()
	d := abrirTeste(t)
	agora := time.Now().UTC().Truncate(time.Millisecond)
	html, err := os.ReadFile("../../testdata/workflow/inbox.html")
	if err != nil {
		t.Fatal(err)
	}
	in := captura.Corpo{Fonte: "workflow", CapturadoEm: agora.Format(time.RFC3339Nano), Partes: map[string]string{"table_elements_inbox": string(html)}}
	if _, err := d.Capturar(ctx, in, agora); err != nil {
		t.Fatal(err)
	}
	p, err := d.Painel(ctx, agora)
	if err != nil || len(p.Fila) == 0 {
		t.Fatalf("captura ausente: %v", err)
	}
	lista := "workflow/chamados/"
	leitura := captura.Leitura{Fonte: "workflow", Lista: "chamados", Pagina: 1, Paginas: 1, Completa: true,
		Linhas: []captura.Linha{{Chave: "9999", Dados: map[string]any{"Processo": "Título sem data"}}}}
	nova := agora.Add(time.Minute).UnixMilli()
	aplicar := func(data int64) captura.Resultado {
		t.Helper()
		tx, err := d.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		r, err := gravarCaptura(ctx, tx, leitura, data)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := aplicar(nova); r.Sairam != len(p.Fila) {
		t.Fatalf("%s devia retirar %d: %+v", lista, len(p.Fila), r)
	}
	if r := aplicar(nova - 1); !r.Ignorada {
		t.Fatal("captura antiga foi aceita")
	}
	aplicar(nova + 1000)
	p, err = d.Painel(ctx, agora)
	if err != nil || len(p.Fila) != 1 || p.Fila[0].Ocorrido != nova {
		t.Fatalf("recaptura mudou a data inicial: %+v, %v", p.Fila, err)
	}
}

func TestPriorizaUrgenciasEDesempataPorPrazo(t *testing.T) {
	a := []Item{
		{ID: 1, Foco: "agora", Marcado: 2, Ocorrido: 5},
		{ID: 2, Foco: "agora", Marcado: 3, Ocorrido: 1},
		{ID: 3, Ocorrido: 7},
		{ID: 4, Ocorrido: 7, Prazo: "2026-12-06"},
		{ID: 5, Ocorrido: 4},
		{ID: 6, Ocorrido: 4},
	}
	ordenar(a[:2], "2026-12-07")
	ordenar(a[2:], "2026-12-07")
	ids := []int64{2, 1, 4, 3, 6, 5}
	for i, id := range ids {
		if a[i].ID != id {
			t.Fatalf("posição %d: %d, queria %d", i, a[i].ID, id)
		}
	}
}

func TestReconciliacaoPreservaVinculoEReverteLoteInvalido(t *testing.T) {
	ctx := context.Background()
	d := abrirTeste(t)
	agora := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	if err := d.GravarCorreio(ctx, []Item{{Referencia: "email-1", Titulo: "E-mail de origem"}}, agora); err != nil {
		t.Fatal(err)
	}
	ler := func() Painel {
		t.Helper()
		p, err := d.Painel(ctx, agora)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	id := ler().Fila[0].ID
	if err := d.GravarTarefa(ctx, Item{}, id, false, ""); err == nil {
		t.Fatal("vínculo sem ID remoto aceito")
	}
	if err := d.GravarTarefa(ctx, Item{TickID: "vinculada"}, id, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := d.GravarTarefa(ctx, Item{TickID: "outro"}, id, false, ""); err == nil {
		t.Fatal("vínculo existente foi sobrescrito")
	}
	projetos := []Projeto{{ID: "p", Nome: "Projeto original"}}
	validas := []Item{{TickID: "vinculada", Projeto: "p", Titulo: "Nome remoto"}, {TickID: "t", Projeto: "p", Titulo: "Atividade de teste"}}
	if err := d.GravarTickTick(ctx, projetos, validas, agora.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, caso := range []struct {
		projetos []Projeto
		tarefas  []Item
	}{
		{[]Projeto{{ID: "p", Nome: "Não publicar"}, {Nome: "Sem identificador"}}, validas},
		{[]Projeto{{ID: "p", Nome: "Não publicar"}}, append(validas, Item{Titulo: "Sem ID"})},
	} {
		if err := d.GravarTickTick(ctx, caso.projetos, caso.tarefas, agora.Add(2*time.Minute)); err == nil {
			t.Fatal("sincronização parcial foi aceita")
		}
		if p := ler(); len(p.Projetos) != 1 || p.Projetos[0].Nome != "Projeto original" || len(p.Fila) != 2 {
			t.Fatalf("lote inválido mudou o painel: %+v", p)
		}
	}
	if err := d.GravarTickTick(ctx, projetos, nil, agora.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	p := ler()
	if len(p.Fila) != 1 || p.Fila[0].ID != id || p.Fila[0].Titulo != "E-mail de origem" || p.Fila[0].Projeto != "p" {
		t.Fatalf("item institucional foi sobrescrito ou removido: %+v", p.Fila)
	}
}

func TestPrioridadeEmLoteNaoAplicaParcialmente(t *testing.T) {
	ctx := context.Background()
	d := abrirTeste(t)
	if err := d.GravarTarefa(ctx, Item{TickID: "válida", Titulo: "Candidata"}, 0, false, ""); err != nil {
		t.Fatal(err)
	}
	p, err := d.Painel(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	id := p.Fila[0].ID
	if err := d.PriorizarEmLote(ctx, []int64{id, id + 10}, "Motivo"); err == nil {
		t.Fatal("o lote com ID ausente teria sucesso")
	}
	item, err := d.Item(ctx, id)
	if err != nil || item.Foco != "" || item.Pedido != "" {
		t.Fatalf("houve alteração parcial: %+v %v", item, err)
	}
	for _, caso := range []struct{ foco, pedido string }{
		{"incorreto", ""}, {"agora", strings.Repeat("x", 301)},
	} {
		if err = d.Marcar(ctx, id, caso.foco, caso.pedido); err == nil {
			t.Fatal("prioridade inválida foi aplicada")
		}
	}
	if err = d.Delegar(ctx, id, "", "Motivo", "2099-03-01"); err == nil {
		t.Fatal("delegação sem pessoa foi aceita")
	}
	if err = d.Reagendar(ctx, id, "", "Motivo"); err == nil {
		t.Fatal("reagendamento sem data foi aceito")
	}
}

func TestBancoRecusaVersaoIncompativel(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "futuro.db")
	d, err := Abrir(caminho)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.db.Exec("PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if d, err = Abrir(caminho); err == nil {
		d.Close()
		t.Fatal("abriu schema que o binário não conhece")
	}
}
