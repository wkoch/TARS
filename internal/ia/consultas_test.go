package ia

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAssistenteContaEPaginaItensDaSemana(t *testing.T) {
	const filtros = `"tipo":"chamado","dono":"setor","estado":"todos","entrada_de":"2026-11-16","entrada_ate":"2026-11-22","prazo_ate":"2026-11-30","na_fonte":true`
	r := &roteiro{voltas: []string{
		chamadasDeFerramenta("buscar_itens|{"+filtros+"}", "buscar_itens|{"+filtros+`,"pagina":2}`, "buscar_itens|{"+filtros+`,"somente_total":true}`),
		texto2("Entraram 22 chamados do setor."),
	}}
	ag, cli := agenteDe(t, r)
	if _, err := cli.db.Exec(`WITH RECURSIVE num(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM num WHERE n < 21)
		INSERT INTO item(id,tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em,do_setor,prazo)
		SELECT n,'chamado','workflow','c'||n,'Chamado '||n,'novo','2026-11-22','x','x','x',1,'2026-11-28' FROM num;
		INSERT INTO item(id,tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em,do_setor,prazo,saiu_da_fonte) VALUES
		(22,'chamado','workflow','c22','Chamado de domingo','concluido','2026-11-23T02:59:59Z','x','x','x',1,'2026-11-30',''),
		(23,'chamado','workflow','c23','Chamado de segunda','novo','2026-11-23T03:00:00Z','x','x','x',1,'2026-11-30',''),
		(24,'chamado','workflow','c24','Chamado pessoal','novo','2026-11-22','x','x','x',0,'2026-11-30',''),
		(25,'chamado','workflow','c25','Chamado com prazo posterior','novo','2026-11-22','x','x','x',1,'2026-12-01',''),
		(26,'chamado','workflow','c26','Chamado removido da fonte','novo','2026-11-22','x','x','x',1,'2026-11-30','2026-11-22T10:00:00Z'),
		(27,'protocolo','eprotocolo','p27','Protocolo do setor','novo','2026-11-22','x','x','x',1,'2026-11-30','')`); err != nil {
		t.Fatal(err)
	}
	if _, err := ag.Conversar(context.Background(), "", nil, "Quantos chamados entraram no setor nessa semana? Mostre a lista.", ""); err != nil {
		t.Fatal(err)
	}
	for i, esperado := range []struct{ itens, proxima int }{{20, 2}, {2, 0}, {0, 0}} {
		resultado := resultadoDaFerramenta(t, r, i)
		var consulta struct {
			Total   int                `json:"total"`
			Itens   []struct{ ID int } `json:"itens"`
			Proxima int                `json:"proxima_pagina"`
		}
		if err := json.Unmarshal([]byte(resultado), &consulta); err != nil {
			t.Fatal(err)
		}
		if consulta.Total != 22 || len(consulta.Itens) != esperado.itens || consulta.Proxima != esperado.proxima {
			t.Fatalf("página %d: %s", i+1, resultado)
		}
		if i == 1 && (consulta.Itens[0].ID != 2 || consulta.Itens[1].ID != 1) {
			t.Fatalf("a segunda página repetiu ou pulou itens: %s", resultado)
		}
		if i == 2 && strings.Contains(resultado, `"itens"`) {
			t.Fatalf("a contagem trouxe registros: %s", resultado)
		}
	}
}

func TestAssistenteConsultaDadosDaFonteETarefasEmOrdem(t *testing.T) {
	r := &roteiro{voltas: []string{
		chamadasDeFerramenta(`obter_item|{"id":1}`, `obter_item|{"id":2}`, `obter_projeto|{"id":1,"estado":"abertos"}`,
			`buscar_itens|{"tipo":"protocolo","campo_fonte":"local","valor_fonte":"unidade de teste","somente_total":true}`),
		texto2("Dados do chamado, do protocolo e do projeto."),
	}}
	ag, cli := agenteDe(t, r)
	if _, err := cli.db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES (1,'Portal','x','x');
		INSERT INTO item(id,tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em,projeto_id,ordem,extra) VALUES
		(1,'chamado','workflow','c1','Ajuste de rede','novo','x','x','x','x',1,NULL,
		'{"atividade":"Conferência","sistemas":["Portal"],"prioridade":"Alta","email":"teste@exemplo.test","segredo":"CAMPO-INTERNO"}'),
		(2,'protocolo','eprotocolo','p1','Protocolo fictício','novo','x','x','x','x',1,NULL,
		'{"local":"Unidade de teste","finalidade":"Conferir","situacao":"Em análise","dias_no_local":3}'),
		(3,'tarefa','manual','t1','Segunda tarefa','triado','x','x','x','x',1,2,'{}'),
		(4,'tarefa','manual','t2','Primeira tarefa','aguardando','x','x','x','x',1,1,'{}'),
		(5,'tarefa','manual','t3','Tarefa concluída','concluido','x','x','x','x',1,3,'{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := ag.Conversar(context.Background(), "", nil, "Diga a atividade do chamado, o local do protocolo e as tarefas pendentes do Portal.", ""); err != nil {
		t.Fatal(err)
	}
	chamado := resultadoDaFerramenta(t, r, 0)
	for _, esperado := range []string{"Conferência", "Portal", "Alta", "[EMAIL]"} {
		if !strings.Contains(chamado, esperado) {
			t.Fatalf("faltou %q no chamado: %s", esperado, chamado)
		}
	}
	if strings.Contains(chamado, "teste@exemplo.test") || strings.Contains(chamado, "CAMPO-INTERNO") {
		t.Fatalf("dado indevido no resultado: %s", chamado)
	}
	protocolo := resultadoDaFerramenta(t, r, 1)
	if !strings.Contains(protocolo, "Unidade de teste") || !strings.Contains(protocolo, "Em análise") {
		t.Fatalf("faltaram dados do protocolo: %s", protocolo)
	}
	projeto := resultadoDaFerramenta(t, r, 2)
	primeira := strings.Index(projeto, "Primeira tarefa")
	segunda := strings.Index(projeto, "Segunda tarefa")
	if primeira < 0 || segunda <= primeira || strings.Contains(projeto, "Tarefa concluída") || !strings.Contains(projeto, `"total":2`) {
		t.Fatalf("ordem ou estado incorreto: %s", projeto)
	}
	if contagem := resultadoDaFerramenta(t, r, 3); contagem != `{"total":1}` {
		t.Fatalf("busca pelo local do protocolo: %s", contagem)
	}
}

func resultadoDaFerramenta(t *testing.T, r *roteiro, posicao int) string {
	t.Helper()
	if len(r.corpos) < 2 {
		t.Fatalf("chamadas do agente: %d", len(r.corpos))
	}
	for _, bruto := range r.corpos[1]["messages"].([]any) {
		msg := bruto.(map[string]any)
		if msg["role"] == "tool" && msg["tool_call_id"] == fmt.Sprintf("c%d", posicao) {
			return msg["content"].(string)
		}
	}
	t.Fatalf("resultado da ferramenta %d ausente", posicao)
	return ""
}

func TestAssistenteConsultaConclusaoDeItemReaberto(t *testing.T) {
	r := &roteiro{voltas: []string{
		chamadasDeFerramenta(`buscar_historico|{"q":"Revisar contrato","conclusoes":true,"de":"2026-11-19","ate":"2026-11-19"}`),
		texto2("Você concluiu a revisão em 19/11/2026."),
	}}
	ag, cli := agenteDe(t, r)
	if _, err := cli.db.Exec(`INSERT INTO item(id,tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em)
		VALUES (1,'chamado','manual','contrato','Revisar contrato','triado','x','x','x','x');
		INSERT INTO evento(em,tipo,item_id,de,para,origem,dados) VALUES
		('2026-11-19T02:00:00Z','estado',1,'triado','concluido','usuario','{}'),
		('2026-11-20T01:00:00Z','estado',1,'triado','concluido','usuario','{"nota":"DETALHE-PRIVADO"}'),
		('2026-11-20T02:00:00Z','estado',1,'concluido','triado','usuario','{}')`); err != nil {
		t.Fatal(err)
	}
	plano, err := ag.Conversar(context.Background(), "", nil, "Quando revisei o contrato?", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.corpos) != 2 {
		t.Fatalf("chamadas: %d", len(r.corpos))
	}
	b, _ := json.Marshal(r.corpos[1]["messages"])
	saida := string(b)
	if !strings.Contains(saida, "2026-11-19T22:00:00-03:00") || !strings.Contains(saida, "Revisar contrato") ||
		strings.Contains(saida, "2026-11-18T23:00:00-03:00") || strings.Contains(saida, "DETALHE-PRIVADO") {
		t.Fatalf("resultado da consulta: %s", saida)
	}
	var acoes int
	if err := cli.db.QueryRow(`SELECT COUNT(*) FROM plano_acao WHERE plano_id = ?`, plano).Scan(&acoes); err != nil || acoes != 0 {
		t.Fatalf("ações para consulta: %d, %v", acoes, err)
	}
}

func TestAssistenteLeMensagensDaDataLocalComMascara(t *testing.T) {
	r := &roteiro{voltas: []string{
		chamadasDeFerramenta(`buscar_mensagens|{"de":"2026-11-19"}`),
		chamadasDeFerramenta(`ler_mensagem|{"mensagem_id":12}`),
		texto2("A vistoria vence cedo."),
	}}
	ag, cli := agenteDe(t, r)
	if _, err := cli.db.Exec(`INSERT INTO item(id,tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em,direto_dia)
		VALUES (1,'email','imap','vistoria','Conversa da vistoria','novo','2026-11-18T09:00:00Z','x','x','x','2026-11-19');
		INSERT INTO email(id,pasta,uidvalidity,uid,assunto,data,corpo_texto,sincronizado_em,removido) VALUES
		(11,'INBOX',1,11,'Mensagem de ontem','2026-11-19T01:07:00Z','Ontem','x',0),
		(12,'INBOX',1,12,'Vistoria','2026-11-20T01:07:00Z','Prazo da vistoria: amanhã. Contato ficticio@exemplo.test','x',0),
		(13,'INBOX',1,13,'Mensagem removida','2026-11-19T12:00:00Z','Removida','x',1);
		INSERT INTO item_email(item_id,email_id) VALUES (1,11),(1,12),(1,13)`); err != nil {
		t.Fatal(err)
	}
	if _, err := ag.Conversar(context.Background(), "", nil, "Quais os e-mails de 19/11?", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.corpos) != 3 {
		t.Fatalf("chamadas: %d", len(r.corpos))
	}
	b, _ := json.Marshal(r.corpos[1]["messages"])
	busca := string(b)
	if !strings.Contains(busca, `"mensagem_id\":12`) || !strings.Contains(busca, "2026-11-19T22:07:00-03:00") ||
		strings.Contains(busca, "Mensagem de ontem") || strings.Contains(busca, "Mensagem removida") {
		t.Fatalf("resultado da busca: %s", busca)
	}
	b, _ = json.Marshal(r.corpos[2]["messages"])
	if leitura := string(b); !strings.Contains(leitura, "Prazo da vistoria: amanhã") ||
		!strings.Contains(leitura, "[EMAIL]") || strings.Contains(leitura, "ficticio@exemplo.test") {
		t.Fatalf("resultado da leitura: %s", leitura)
	}
}
