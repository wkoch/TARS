package paineltrabalho

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tars/internal/captura"
)

func TestMigraTarefasComIdentidadesEHistorico(t *testing.T) {
	ctx := context.Background()
	caminho := filepath.Join(t.TempDir(), "trabalho.db")
	antigo, err := sql.Open("sqlite", caminho)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { antigo.Close() })
	ddl, err := os.ReadFile("../../testdata/paineltrabalho/v1.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := antigo.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	_, err = antigo.Exec(`
		PRAGMA user_version=1;
		INSERT INTO projetos VALUES ('p1','Projeto de teste','#6759cc');
		INSERT INTO itens(id,fonte,referencia,titulo,detalhe,link,visto,presente,concluido,foco,tick_id,projeto,prazo)
		VALUES
		  (11,'ticktick','t1','Planejar roteiro','Descrição fictícia','',2000,1,0,'normal','t1','p1','2099-03-03'),
		  (12,'workflow','102','Chamado de teste','Dados da captura','https://exemplo.test',2000,0,0,'','t2','p1',''),
		  (13,'ticktick','t3','Registro concluído','','',1000,0,3000,'','t3','p1',''),
		  (14,'ticktick','t4','Ausente no último sincronismo','','',1000,0,0,'','t4','p1',''),
		  (15,'ticktick','t5','Tarefa delegada','','',1000,0,0,'','t5','inexistente',''),
		  (16,'conecta','mail-1','E-mail de teste','','',2000,1,0,'',NULL,'','');
		INSERT INTO delegacoes(id,item,pessoa,motivo,criado,previsto) VALUES (21,15,'Pessoa de teste','Validar roteiro',2000,'2099-03-01');
		INSERT INTO mudancas_delegacao(id,delegacao,ocorrido,anterior,novo,motivo)
		  VALUES (31,21,3000,'2099-02-28','2099-03-01','Nova janela de teste');
		INSERT INTO capturas_itens VALUES ('workflow/chamados/',12,2000);
		INSERT INTO config VALUES ('sync/ticktick','2026-12-07T15:00:00Z'),('imap/usuario','login-teste');`)
	if err != nil {
		t.Fatal(err)
	}
	antigo.Close()
	for range 2 {
		d, err := Abrir(caminho)
		if err != nil {
			t.Fatal(err)
		}
		p, err := d.Painel(ctx, time.Now())
		if err != nil {
			d.Close()
			t.Fatal(err)
		}
		itens := make(map[int64]Item)
		for _, i := range p.Tarefas {
			itens[i.ID] = i
		}
		var fk int
		err = d.db.QueryRow("SELECT item FROM capturas_itens").Scan(&fk)
		login, e := d.Config(ctx, "imap/usuario")
		d.Close()
		if err != nil || e != nil || fk != 12 || login != "login-teste" || len(p.Fontes) != 0 {
			t.Fatalf("referência de captura ou configuração divergente: %d %s %v %v %v", fk, login, p.Fontes, err, e)
		}
		if len(itens) != 5 || len(p.Projetos) != 1 || p.Projetos[0].ID != "p1" || len(p.Foco) != 1 ||
			itens[11].Fonte != "tars" || itens[11].Prazo != "2099-03-03" || itens[11].Projeto != "p1" ||
			itens[12].Fonte != "workflow" || itens[12].Referencia != "102" || itens[12].Link != "https://exemplo.test" ||
			itens[13].Concluido != 3000 || !itens[14].Removido || itens[15].Removido || itens[15].Projeto != "" {
			t.Fatalf("migração divergente: %+v", p)
		}
		if len(p.Delegacoes) != 1 || p.Delegacoes[0].ID != 21 || p.Delegacoes[0].Item.ID != 15 ||
			len(p.Delegacoes[0].Mudancas) != 1 || p.Delegacoes[0].Mudancas[0].Anterior != "2099-02-28" {
			t.Fatalf("histórico de delegação divergente: %+v", p.Delegacoes)
		}
	}
}

func TestRecapturaPreservaEdicaoDaTarefa(t *testing.T) {
	ctx := context.Background()
	d := abrirTeste(t)
	agora := time.Now()
	aplicar := func(instante time.Time, linhas []captura.Linha) {
		t.Helper()
		tx, err := d.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		l := captura.Leitura{Fonte: "workflow", Lista: "chamados", Paginas: 1, Completa: true, Linhas: linhas}
		if _, err := gravarCaptura(ctx, tx, l, instante.UnixMilli()); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	chamado := func(titulo string) []captura.Linha {
		return []captura.Linha{{Chave: "42", Dados: map[string]any{"Processo": titulo}}}
	}
	aplicar(agora, chamado("Chamado de teste"))
	p, err := d.Painel(ctx, agora)
	if err != nil || len(p.Fila) != 1 {
		t.Fatalf("chamado ausente: %v", err)
	}
	id := p.Fila[0].ID
	f := FormularioTarefa{Titulo: "Revisar a resposta", Descricao: "Nota local", Prazo: "2099-02-28", Vincular: id, Prioridade: 3}
	if novo, err := d.SalvarTarefa(ctx, 0, f); err != nil || novo != id {
		t.Fatalf("não conservou o id: %d, %v", novo, err)
	}
	if _, err := d.SalvarTarefa(ctx, 0, f); err == nil {
		t.Fatal("duplicou uma tarefa vinculada")
	}
	aplicar(agora.Add(time.Hour), chamado("Título capturado novamente"))
	var origem string
	if err := d.db.QueryRow("SELECT titulo FROM itens WHERE id=?", id).Scan(&origem); err != nil || origem != "Título capturado novamente" {
		t.Fatalf("dados de origem não foram atualizados: %q, %v", origem, err)
	}
	aplicar(agora.Add(2*time.Hour), nil)
	p, err = d.Painel(ctx, agora)
	if err != nil || len(p.Fila) != 1 || p.Fila[0].ID != id {
		t.Fatalf("tarefa local saiu da fila após desaparecer da fonte: %+v, %v", p.Fila, err)
	}
	item := p.Fila[0]
	if item.Titulo != f.Titulo || item.Detalhe != f.Descricao || item.Prazo != f.Prazo ||
		item.Prioridade != 3 || item.Link == "" || item.Referencia != "42" {
		t.Fatalf("recaptura atingiu campos locais: %+v", item)
	}
}

func TestMigracaoReverteSeUmaReferenciaForInvalida(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "trabalho.db")
	d, err := sql.Open("sqlite", caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ddl, err := os.ReadFile("../../testdata/paineltrabalho/v1.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(string(ddl) + `
		PRAGMA user_version=1;
		INSERT INTO itens(id,fonte,referencia,titulo,visto,tick_id)
		  VALUES(11,'ticktick','t1','Tarefa de teste',1000,'t1');
		INSERT INTO capturas_itens VALUES('workflow/chamados/',99,2000);`); err != nil {
		t.Fatal(err)
	}
	if migrado, err := Abrir(caminho); err == nil {
		migrado.Close()
		t.Fatal("migrou referência institucional inválida")
	}
	var versao int
	var chave string
	err = d.QueryRow("PRAGMA user_version").Scan(&versao)
	e := d.QueryRow("SELECT tick_id FROM itens WHERE id=11").Scan(&chave)
	if err != nil || e != nil || versao != 1 || chave != "t1" {
		t.Fatalf("migração parcial: versão=%d chave=%s erros=%v/%v", versao, chave, err, e)
	}
}
