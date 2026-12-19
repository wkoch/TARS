package paineltrabalho

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestOrganizacaoMoveComHistoricoEProtegeMudancasManuais(t *testing.T) {
	ctx := context.Background()
	d := abrirTeste(t)
	projeto := func(nome string) string {
		t.Helper()
		id, err := d.SalvarProjeto(ctx, "", Projeto{Nome: nome})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b := projeto("Rede de teste"), projeto("Calendário de teste")
	tarefa := func(titulo, projeto string) int64 {
		t.Helper()
		id, err := d.SalvarTarefa(ctx, 0, FormularioTarefa{Titulo: titulo, Projeto: projeto})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	alvo := tarefa("Revisar rede", a)
	fonte := tarefa("Conferir inventário sintético", "")
	edicao := tarefa("Separar material fictício", "")
	if err := d.SalvarSecao(ctx, a, 0, "Preparação"); err != nil {
		t.Fatal(err)
	}
	p, err := d.Painel(ctx, time.Now())
	if err != nil || len(p.Secoes) != 1 {
		t.Fatal(err)
	}
	secao := p.Secoes[0].ID
	entrada := func(id int64) EntradaOrganizacao {
		t.Helper()
		i, err := d.Item(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return EntradaOrganizacao{Item: i.ID, Titulo: i.Titulo, Fonte: i.Fonte, ProjetoAtual: i.Projeto, SecaoAtual: i.Secao, Origem: OrigemItem(id)}
	}
	aplicar := func(e EntradaOrganizacao, plano DecisaoOrganizacao, muda bool) {
		t.Helper()
		ok, err := d.AplicarOrganizacao(ctx, e, "hash-ficticio", plano)
		if err != nil || ok != muda {
			t.Fatalf("ok=%v erro=%v plano=%+v", ok, err, plano)
		}
	}
	decisao := DecisaoOrganizacao{Tarefa: alvo, Projeto: a, Secao: secao, Motivo: "Mesmo trabalho de inventário"}
	aplicar(entrada(fonte), decisao, true)
	i := entrada(fonte)
	if i.ProjetoAtual != a || i.SecaoAtual != secao {
		t.Fatalf("movimento não aplicado: %+v", i)
	}
	aplicar(i, decisao, false)
	aplicar(i, DecisaoOrganizacao{}, false)
	if i := entrada(fonte); i.ProjetoAtual != a {
		t.Fatal("uma proposta vazia apagou o projeto")
	}
	aplicar(entrada(edicao), DecisaoOrganizacao{Tarefa: alvo, Projeto: b, Motivo: "Destino divergente"}, false)
	aplicar(entrada(edicao), DecisaoOrganizacao{Tarefa: edicao, Projeto: b, Motivo: "Vínculo consigo mesmo"}, false)
	aplicar(entrada(edicao), DecisaoOrganizacao{Projeto: b, Secao: secao, Motivo: "Seção divergente"}, false)
	aplicar(entrada(edicao), DecisaoOrganizacao{Projeto: "ausente", Motivo: "Projeto ausente"}, false)
	aplicar(entrada(edicao), decisao, true)
	antiga := entrada(edicao)
	if _, err := d.SalvarTarefa(ctx, edicao, FormularioTarefa{Titulo: antiga.Titulo, Projeto: b}); err != nil {
		t.Fatal(err)
	}
	aplicar(antiga, decisao, false)
	estados, err := d.EstadosOrganizacao(ctx)
	if err != nil || !estados[OrigemItem(edicao)].Bloqueado {
		t.Fatalf("mudança manual desprotegida: %+v %v", estados, err)
	}
	v, err := d.VinculosOrganizacao(ctx)
	if err != nil || len(v) != 1 || v[0].NomeTarefa != "Revisar rede" || !v[0].Movido {
		t.Fatalf("vínculos: %+v %v", v, err)
	}
	if err := d.DesfazerOrganizacao(ctx, OrigemItem(fonte)); err != nil {
		t.Fatal(err)
	}
	if err := d.DesfazerOrganizacao(ctx, OrigemItem(fonte)); err == nil {
		t.Fatal("desfez duas vezes")
	}
	if i := entrada(fonte); i.ProjetoAtual != "" || i.SecaoAtual != 0 {
		t.Fatalf("não voltou para a caixa: %+v", i)
	}
	if i := entrada(edicao); i.ProjetoAtual != b {
		t.Fatalf("edição manual alterada: %+v", i)
	}
	h, err := d.HistoricoOrganizacao(ctx)
	if err != nil || len(h) != 4 || h[0].Acao != "desfazer" || h[1].Acao != "manual" {
		t.Fatalf("histórico: %+v %v", h, err)
	}
}

func TestOrganizacaoReconciliaAgendaSemDuplicar(t *testing.T) {
	ctx := context.Background()
	d := abrirTeste(t)
	p, err := d.SalvarProjeto(ctx, "", Projeto{Nome: "Reuniões de teste"})
	if err != nil {
		t.Fatal(err)
	}
	ev := EntradaOrganizacao{Origem: "agenda-marcador", Fonte: "agenda", Titulo: "Revisão fictícia", Inicio: "2099-01-01T08:00:00Z", Fim: "2099-01-01T09:00:00Z"}
	if err := d.ReconciliarEventos(ctx, []EntradaOrganizacao{ev}); err != nil {
		t.Fatal(err)
	}
	decisao := DecisaoOrganizacao{Projeto: p, Motivo: "Assunto de teste"}
	ok, err := d.AplicarOrganizacao(ctx, ev, "1", decisao)
	if !ok || err != nil {
		t.Fatalf("agenda não vinculada: %v %v", ok, err)
	}
	atual := ev
	atual.Inicio = "2099-01-01T10:00:00Z"
	atual.Fim = "2099-01-01T11:00:00Z"
	if err := d.ReconciliarEventos(ctx, []EntradaOrganizacao{atual}); err != nil {
		t.Fatal(err)
	}
	if ok, err := d.AplicarOrganizacao(ctx, ev, "2", decisao); ok || err != nil {
		t.Fatalf("aceitou evento antigo: %v %v", ok, err)
	}
	v, err := d.VinculosOrganizacao(ctx)
	if err != nil || len(v) != 1 || v[0].Inicio != atual.Inicio || v[0].Movido {
		t.Fatalf("agenda não reconciliada: %+v %v", v, err)
	}
	if err := d.ReconciliarEventos(ctx, nil); err != nil {
		t.Fatal(err)
	}
	v, err = d.VinculosOrganizacao(ctx)
	if err != nil || len(v) != 0 {
		t.Fatalf("evento removido aparece: %+v %v", v, err)
	}
	h, err := d.HistoricoOrganizacao(ctx)
	if err != nil || len(h) != 1 {
		t.Fatalf("histórico indevido: %+v %v", h, err)
	}
}

func TestPrimeiroMovimentoManualParaCaixaDeEntrada(t *testing.T) {
	ctx := context.Background()
	d := abrirTeste(t)
	p, err := d.SalvarProjeto(ctx, "", Projeto{Nome: "Projeto fictício"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := d.SalvarTarefa(ctx, 0, FormularioTarefa{Titulo: "Revisar material", Projeto: p})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.SalvarTarefa(ctx, id, FormularioTarefa{Titulo: "Revisar material"}); err != nil {
		t.Fatal(err)
	}
	e := EntradaOrganizacao{Origem: OrigemItem(id), Item: id, Titulo: "Revisar material", Fonte: "tars"}
	if ok, err := d.AplicarOrganizacao(ctx, e, "1", DecisaoOrganizacao{Projeto: p, Motivo: "Mesmo tema"}); ok || err != nil {
		t.Fatalf("a primeira análise moveu tarefa deixada manualmente na caixa: %v %v", ok, err)
	}
}

func TestMigracaoDaVersaoTresPreservaTarefasENotas(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "trabalho.db")
	d, err := Abrir(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := d.SalvarTarefa(ctx, 0, FormularioTarefa{Titulo: "Tarefa fictícia"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.RegistrarNota(ctx, id, "parcial", "Parte executada", false); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("DROP TABLE organizacao_historico; DROP TABLE organizacao_vinculos; PRAGMA user_version=3"); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d, err = Abrir(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	i, err := d.Item(ctx, id)
	n, errNotas := d.Notas(ctx, id)
	estado, errOrg := d.EstadosOrganizacao(ctx)
	if err != nil || errNotas != nil || errOrg != nil || i.Titulo != "Tarefa fictícia" || len(n) != 1 || n[0].Texto != "Parte executada" || len(estado) != 0 {
		t.Fatalf("migração divergente: %+v %+v %+v %v %v %v", i, n, estado, err, errNotas, errOrg)
	}
}
