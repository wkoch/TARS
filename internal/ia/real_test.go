package ia

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/segredo"
)

// Testes com a rede de verdade. Só rodam com TARS_OPENROUTER_TEST_KEY definida (uma chave
// descartável, com limite de crédito baixo) e `-run Real`; sem a variável, são pulados.
func chaveReal(t *testing.T) string {
	t.Helper()
	k := os.Getenv("TARS_OPENROUTER_TEST_KEY")
	if k == "" {
		t.Skip("sem TARS_OPENROUTER_TEST_KEY")
	}
	return k
}

func clienteReal(t *testing.T) *Cliente {
	t.Helper()
	return clienteRealComChave(t, chaveReal(t))
}

func clienteRealComChave(t *testing.T, k string) *Cliente {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/real.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dados.GravarConfig(db, map[string]string{"ia.ativa": "true"})
	return Novo(db, func() (string, error) { return k, nil })
}

func TestRealAssistenteConsultaChamadosEProtocolo(t *testing.T) {
	var chave string
	if os.Getenv("TARS_TESTAR_CHAT_COM_COFRE") == "1" {
		var err error
		chave, err = segredo.LerOpenRouter()
		if err != nil {
			t.Skipf("cofre indisponível para o teste: %v", err)
		}
		if chave == "" {
			t.Skip("sem chave do OpenRouter no cofre")
		}
	} else {
		chave = chaveReal(t)
	}
	c := clienteRealComChave(t, chave)
	if err := dados.GravarConfig(c.db, map[string]string{
		"ia.modelo_forte": "~anthropic/claude-sonnet-latest", "ia.teto_dia_usd": "0.10",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(`WITH RECURSIVE num(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM num WHERE n < 23)
		INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em,do_setor)
		SELECT 'chamado','workflow','c'||n,'Chamado sintético '||n,'novo','2026-11-20','x','x','x',1 FROM num;
		INSERT INTO item(tipo,fonte,chave_fonte,titulo,referencia,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em,extra) VALUES
		('protocolo','eprotocolo','p1','Processo de teste','99.001.234-5','triado','2026-11-20','x','x','x','{"local":"Unidade Atlântica"}')`); err != nil {
		t.Fatal(err)
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	plano, err := NovoAgente(c).Conversar(ctx, "", nil,
		"Quantos chamados do setor entraram de 16 a 22 de novembro de 2026 e em qual unidade está o protocolo 99.001.234-5? Diga o número em algarismos.", "")
	if err != nil {
		t.Fatal(strings.ReplaceAll(err.Error(), chave, "[CHAVE]"))
	}
	var resposta string
	var acoes int
	if err := c.db.QueryRow(`SELECT resposta, (SELECT COUNT(*) FROM plano_acao WHERE plano_id = ?) FROM plano WHERE id = ?`,
		plano, plano).Scan(&resposta, &acoes); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resposta, "23") || !strings.Contains(resposta, "Unidade Atlântica") || acoes != 0 {
		t.Fatalf("consulta retornou %q e %d propostas", resposta, acoes)
	}
}

func TestRealChatComRetencaoZero(t *testing.T) {
	c := clienteReal(t)
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	r, err := c.Chat(ctx, Pedido{Finalidade: "teste", Modelo: "~anthropic/claude-haiku-latest", Usuario: "Responda apenas: ok", MaxTokens: 200})
	if err != nil {
		t.Fatal(err)
	}
	if r.Provedor == "" || r.CustoUSD <= 0 || r.Texto == "" {
		t.Fatalf("resposta real: %+v", r)
	}
	t.Logf("modelo=%s provedor=%s custo=US$%.6f %dms", r.Modelo, r.Provedor, r.CustoUSD, r.Duracao.Milliseconds())
}

func TestRealJevDecisoes(t *testing.T) {
	c := clienteReal(t)
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	r, err := c.Decidir(ctx, "teste", "~typesafe/jev-latest",
		[]string{"Assunto: URGENTE. O sistema de protocolo está fora do ar e o prazo vence sexta-feira."},
		map[string]Pergunta{
			"prazo":    {Tipo: "noul", Instrucoes: "A mensagem menciona um prazo?", Criterios: map[string]string{"true": "Há prazo", "false": "Não há prazo"}},
			"urgencia": {Tipo: "score", Instrucoes: "Quão urgente é?", Criterios: []string{"Nenhuma", "Baixa", "Média", "Alta", "Crítica"}},
			"acao":     {Tipo: "choice", Instrucoes: "Qual a próxima ação?", Criterios: map[string]string{"responder": "Responder", "decidir": "Decidir", "ler": "Só ler"}},
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if *r.Respostas["prazo"].Noul < 0.5 || *r.Respostas["urgencia"].Score < 2 || r.CustoUSD <= 0 {
		t.Fatalf("o Jev devia ver prazo e urgência: %+v", r)
	}
	t.Logf("jev=%s custo=US$%.7f %dms urgência=%.2f", r.Modelo, r.CustoUSD, r.Duracao.Milliseconds(), *r.Respostas["urgencia"].Score)
}

func TestRealTriagemCompleta(t *testing.T) {
	c := clienteReal(t)
	dados.GravarConfig(c.db, map[string]string{"ia.modelo_forte": "~anthropic/claude-haiku-latest"})
	// A chamada fica ligada ao item: os itens dos casos precisam existir.
	for id := 1; id <= 3; id++ {
		if _, err := c.db.Exec(`INSERT INTO item(id,tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES (?,'chamado','manual',?,'caso','novo','x','x','x','x')`, id, fmt.Sprint("real", id)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelar()
	casos := []struct {
		nome string
		e    EntradaTriagem
		quer func(s *SugestaoIA) bool
	}{
		{"urgente do portal", EntradaTriagem{ItemID: 1, Tipo: "email", Solicitante: "Maria Souza", Titulo: "URGENTE: portal do protocolo fora do ar",
			Corpo:    "Bom dia. O portal do protocolo está fora do ar desde ontem e o prazo do processo vence sexta-feira. Preciso que alguém verifique hoje.",
			Projetos: []ProjetoCand{{ID: 7, Nome: "Migração do portal", Descricao: "troca do portal de protocolo"}, {ID: 8, Nome: "Rotinas do setor", Descricao: "tarefas de rotina"}}},
			func(s *SugestaoIA) bool {
				return s.Urgencia >= 0.6 && s.TemPrazo >= 0.5 && s.Descartavel < 0.5 && s.Acao != ""
			}},
		{"mesmo assunto de um projeto", EntradaTriagem{ItemID: 3, Tipo: "chamado", Solicitante: "João", Titulo: "Homologar nova versão do portal de protocolo",
			Corpo:    "Solicito homologação da nova versão do portal de protocolo no ambiente de testes antes da virada.",
			Projetos: []ProjetoCand{{ID: 7, Nome: "Migração do portal", Descricao: "troca do portal de protocolo"}, {ID: 8, Nome: "Rotinas do setor", Descricao: "tarefas de rotina"}}},
			func(s *SugestaoIA) bool { return s.ProjetoID == 7 && s.Acao != "" }},
		{"propaganda", EntradaTriagem{ItemID: 2, Tipo: "email", Solicitante: "ofertas@loja.example", Titulo: "Black Friday: 70% de desconto em tudo!",
			Corpo: "Aproveite as ofertas imperdíveis. Para não receber mais e-mails, clique em descadastrar.", Projetos: []ProjetoCand{{ID: 7, Nome: "Migração do portal"}}},
			func(s *SugestaoIA) bool { return s.Descartavel >= 0.7 && s.ProjetoID == 0 && s.Acao == "" }},
	}
	for _, k := range casos {
		s, err := c.Triar(ctx, "~typesafe/jev-latest", k.e)
		if err != nil {
			t.Fatalf("%s: %v", k.nome, err)
		}
		t.Logf("%s: urgência %.2f (conf %.2f) ação=%q projeto=%d descartável %.2f prazo %.2f custo US$%.6f", k.nome, s.Urgencia, s.UrgenciaConf, s.Acao, s.ProjetoID, s.Descartavel, s.TemPrazo, s.CustoUSD)
		if !k.quer(s) {
			t.Errorf("%s: o Jev respondeu diferente do esperado: %+v", k.nome, s)
		}
	}
}

func TestRealAgenteProjetosDosItensSoltos(t *testing.T) {
	c := clienteReal(t)
	dados.GravarConfig(c.db, map[string]string{"ia.modelo_forte": "~anthropic/claude-sonnet-latest"})
	for i, tit := range []string{
		"Portal do protocolo fora do ar", "Homologar nova versão do portal de protocolo", "Dúvida sobre o novo portal de protocolo", "Prazo da virada do portal de protocolo",
		"Reunião de alinhamento do portal de protocolo", "Renovar licença do antivírus", "Atualizar o inventário de impressoras", "Convite para o almoço de fim de ano",
	} {
		c.db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('chamado','manual',?,?,'novo','x','x','x','x')`, "k"+string(rune('a'+i)), tit)
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancelar()
	id, err := NovoAgente(c).Pedir(ctx, "Olhe os itens abertos sem projeto e os projetos existentes. Para grupos de pelo menos 3 itens do mesmo assunto, proponha um projeto novo com poucas tarefas concretas e ligue os itens. Não invente nada.")
	if err != nil {
		t.Fatal(err)
	}
	var resposta string
	c.db.QueryRow(`SELECT resposta FROM plano WHERE id = ?`, id).Scan(&resposta)
	t.Logf("resposta: %s", resposta)
	rows, _ := c.db.Query(`SELECT ferramenta, resumo FROM plano_acao WHERE plano_id = ? ORDER BY ordem`, id)
	n := 0
	for rows.Next() {
		var f, r string
		rows.Scan(&f, &r)
		t.Logf("%s: %s", f, r)
		n++
	}
	rows.Close()
	var custo float64
	c.db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia WHERE plano_id = ?`, id).Scan(&custo)
	t.Logf("%d ações, custo US$%.4f", n, custo)
	if n == 0 {
		t.Error("o modelo devia propor um projeto para os 5 itens do portal")
	}
	var projs int
	c.db.QueryRow(`SELECT COUNT(*) FROM projeto`).Scan(&projs)
	if projs != 0 {
		t.Fatal("nada pode ter sido executado")
	}
}

func TestRealBenchmarkDeTodosOsModelos(t *testing.T) {
	c := clienteReal(t)
	ctx, cancelar := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancelar()
	var gasto float64
	for _, m := range Aprovados(c.cfg()) {
		r := c.AvaliarTriagem(ctx, m, 2.0, &gasto)
		t.Logf("%-38s acerto %3.0f%%  inválidas %2d/%d  p50 %5dms p95 %5dms  US$/mil %.4f  campos %v", m, r.Acerto*100, r.Invalidas, r.N, r.P50.Milliseconds(), r.P95.Milliseconds(), r.CustoMil, fmtCampos(r.PorCampo))
	}
	t.Logf("gasto total US$ %.4f", gasto)
}

func fmtCampos(m map[string]float64) string {
	return fmt.Sprintf("urg %.0f%% acao %.0f%% proj %.0f%% desc %.0f%% prazo %.0f%%", m["urgencia"]*100, m["acao"]*100, m["projeto"]*100, m["descartavel"]*100, m["prazo"]*100)
}

// TestRealRoteador mede o roteador com o Jev de verdade (etapa 8). O erro caro
// é o desvio indevido (responder com lista o que pedia raciocínio): ele falha
// o teste. Deixar de desviar uma consulta só custa o modelo forte e vai no log.
func TestRealRoteador(t *testing.T) {
	c := clienteReal(t)
	dados.GravarConfig(c.db, map[string]string{"ia.modelo_triagem": "~typesafe/jev-latest"})
	casos := []struct{ pedido, quer string }{
		{"O que vence esta semana?", "consulta:vence"},
		{"Quais prazos estão chegando?", "consulta:vence"},
		{"Tem alguma coisa atrasada?", "consulta:vence"},
		{"O que ainda falta fazer hoje?", "consulta:falta"},
		{"Quanto falta da folha de hoje?", "consulta:falta"},
		{"Quem está com o quê?", "consulta:quem"},
		{"O que está com a Ana?", "consulta:quem"},
		{"Lembre que a Dra. Helena só assina às terças", "memorizar"},
		{"Anote que o relatório do TCE sai sempre no dia 10", "memorizar"},
		{"Lembre-me de ligar para o João amanhã", ""},
		{"Por que o parecer do convênio está atrasado e o que eu digo à diretora?", ""},
		{"Escreva uma resposta educada recusando a reunião de sexta", ""},
		{"Delegue o ofício 214 para a Marta", ""},
		{"Abra o dia com o que for mais urgente", ""},
		{"Me ajude a pensar em como organizar o projeto do portal", ""},
		{"Me mostra os prazos da semana", "consulta:vence"},
		{"O que vence esta semana e qual devo fazer primeiro?", ""},
		{"Quanto falta para terminar o projeto do portal?", ""},
		{"Quem eu devo cobrar primeiro?", ""},
		{"Resuma o que aconteceu no projeto do portal esta semana", ""},
		{"O que você acha do prazo que o fornecedor propôs?", ""},
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancelar()
	certos, perdidos := 0, 0
	for _, k := range casos {
		r := c.Rotear(ctx, k.pedido, "")
		got := r.Tipo
		if r.Tipo == "consulta" {
			got += ":" + r.Consulta
		}
		switch {
		case got == k.quer:
			certos++
		case k.quer != "" && got == "":
			perdidos++
			t.Logf("não desviou (só custa o modelo forte): %q", k.pedido)
		default:
			t.Errorf("desvio errado: %q deu %q, queria %q", k.pedido, got, k.quer)
		}
	}
	var custo float64
	c.db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia`).Scan(&custo)
	t.Logf("roteador: %d de %d certos, %d consultas não desviadas, custo total US$%.6f", certos, len(casos), perdidos, custo)
}

// TestRealBibliotecaTrechos mede a nota do Jev aos trechos: o trecho que
// responde tem de vir primeiro, e os alheios devem sair.
func TestRealBibliotecaTrechos(t *testing.T) {
	c := clienteReal(t)
	dados.GravarConfig(c.db, map[string]string{"ia.modelo_triagem": "~typesafe/jev-latest"})
	ts := []biblioteca.Trecho{
		{Titulo: "Manual de compras", Secao: "Prazos", Texto: "A entrega do relatório de compras é feita até o dia 5 de cada mês, pelo sistema."},
		{Titulo: "Manual de compras", Secao: "Introdução", Texto: "Este manual reúne as regras gerais do setor de compras e foi revisado em 2025."},
		{Titulo: "Regimento", Secao: "Férias", Texto: "As férias devem ser marcadas com 30 dias de antecedência no sistema de pessoal."},
		{Titulo: "Relatórios", Secao: "Entrega", Texto: "O relatório anual de atividades é entregue à diretoria em março."},
		{Titulo: "Cardápio", Secao: "Semana", Texto: "Segunda-feira: arroz, feijão e frango assado. Terça-feira: massa."},
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelar()
	out := c.reordenarTrechos(ctx, "Até quando entrego o relatório de compras?", ts)
	for i, x := range out {
		t.Logf("%d. %s — %s", i+1, x.Titulo, x.Secao)
	}
	if len(out) == 0 || out[0].Secao != "Prazos" {
		t.Errorf("o trecho que responde devia vir primeiro")
	}
	for _, x := range out {
		if x.Titulo == "Cardápio" {
			t.Errorf("o cardápio não ajuda e devia sair")
		}
	}
}
