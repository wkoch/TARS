// Package demonstracao cria exclusivamente dados inventados em uma pasta nova.
package demonstracao

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/itens"
)

type escritor struct {
	tx  *sql.Tx
	err error
}

func (e *escritor) exec(q string, args ...any) int64 {
	if e.err != nil {
		return 0
	}
	var r sql.Result
	r, e.err = e.tx.Exec(q, args...)
	if e.err != nil {
		e.err = fmt.Errorf("dados fictícios (%s): %w", q, e.err)
		return 0
	}
	id, _ := r.LastInsertId()
	return id
}
func js(v any) string { b, _ := json.Marshal(v); return string(b) }

// Criar recusa uma pasta com conteúdo e nunca usa credenciais nem a rede.
func Criar(ctx context.Context, dir string, hoje time.Time) error {
	entradas, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(entradas) > 0 {
		return fmt.Errorf("a demonstração exige uma pasta vazia")
	}
	if err = dados.DiretorioPrivado(dir); err != nil {
		return err
	}
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	hoje = hoje.In(dados.Local())
	dia := func(n int) string { return hoje.AddDate(0, 0, n).Format("2006-01-02") }
	em := func(n, h int) string {
		d := hoje.AddDate(0, 0, n)
		return time.Date(d.Year(), d.Month(), d.Day(), h, 0, 0, 0, dados.Local()).UTC().Format(time.RFC3339)
	}
	cfg := map[string]string{"usuario.nome": "Alex Prado · demonstração", "imap.usuario": "", "ia.ativa": "false", "ia.triagem": "false", "painel.ativo": "false", "atualizacao.modo": "desligado", "ia.modelo_triagem": "~typesafe/jev-latest", "ia.modelo_forte": "~openai/gpt-sol-latest", "ia.modelos_aprovados": "~typesafe/jev-latest\n~openai/gpt-sol-latest", "faxina.chamado_dias": "30", "faxina.email_dias": "30"}
	if err = dados.GravarConfig(db, cfg); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	e := &escritor{tx: tx}
	cores := []string{"#5f6d7d", "#727645", "#807262", "#a2567c", "#7a62a9", "#227982"}
	projetos := []string{"Migração do portal de serviços", "Renovação do parque de impressão", "Inventário de equipamentos", "Rotinas e atendimento", "Plano de continuidade", "Base de conhecimento", "Rede do anexo · concluído", "Integração de sistemas · pausado"}
	for i, nome := range projetos {
		estado := "ativo"
		if i == 6 {
			estado = "concluido"
		}
		if i == 7 {
			estado = "pausado"
		}
		id := e.exec(`INSERT INTO projeto(nome,descricao,cor,estado,prazo,criado_em,atualizado_em) VALUES (?,?,?,?,?,?,?)`, nome, "Projeto fictício da equipe de tecnologia. Entrega acompanhada por tarefas e critérios de pronto.", cores[i%6], estado, func() string {
			if i == 6 {
				return dia(-8)
			}
			return dia(7 + i*3)
		}(), em(-44, 9), em(-1, 16))
		e.exec(`INSERT INTO evento(em,tipo,projeto_id,para,origem) VALUES (?,'projeto_criado',?,?,'usuario')`, em(-44, 9), id, nome)
	}
	titulos := []string{"Homologar o novo formulário do portal", "Conferir o termo de recebimento das impressoras", "Revisar acessos da equipe de atendimento", "Responder à consulta sobre certificado digital", "Consolidar o inventário do segundo andar", "Testar a recuperação do backup de arquivos", "Documentar a instalação de estações", "Acompanhar troca do switch do anexo", "Validar o relatório de disponibilidade", "Preparar orientação sobre autenticação", "Conferir o cronograma da migração", "Atualizar o roteiro de atendimento", "Validar a configuração de impressão segura", "Revisar o parecer técnico de aquisição", "Agendar janela de manutenção do portal", "Consultar a área de contratos", "Concluir teste de conectividade", "Organizar documentos da homologação", "Revisar a lista de equipamentos cedidos", "Atualizar o manual de continuidade", "Confirmar acesso à pasta compartilhada", "Conferir os testes com usuários", "Preparar ata do alinhamento técnico", "Analisar solicitação de expansão da rede"}
	pessoas := []string{"Marina Duarte", "Bruno Neves", "Lia Campos", "Equipe de contratos", "Caio Torres", "Núcleo de atendimento"}
	tipos := []string{"tarefa", "email", "chamado", "protocolo", "assinatura", "nota", "reuniao"}
	// Histórico de seis escolhas nos dias úteis, incluindo trocas e justificativas.
	for n := -44; n < 0; n++ {
		data := hoje.AddDate(0, 0, n)
		if data.Weekday() == time.Saturday || data.Weekday() == time.Sunday {
			continue
		}
		e.exec(`INSERT INTO dia(data,aberto_em,fechado_em) VALUES (?,?,?)`, dia(n), em(n, 9), em(n, 17))
		e.exec(`INSERT INTO evento(em,tipo,origem,dados) VALUES (?,'dia_aberto','usuario',?)`, em(n, 9), js(map[string]any{"data": dia(n)}))
		for p := 1; p <= 6; p++ {
			idx := (n+44)*6 + p
			titulo := titulos[idx%len(titulos)]
			tipo := tipos[idx%len(tipos)]
			id := e.exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,resumo,solicitante,estado,projeto_id,ordem,entrou_em,ultimo_movimento,criado_em,atualizado_em,pronto_quando) VALUES (?,'manual',?,?,?,?,'concluido',?,?,?,?,?,?,?)`, tipo, fmt.Sprintf("historico-%d-%d", n, p), titulo, "Registro fictício de trabalho acompanhado durante a demonstração.", pessoas[idx%6], 1+idx%6, p, em(n, 8), em(n, 16), em(n, 8), em(n, 16), "Verificação registrada e resultado documentado.")
			resultado := "feito"
			var cat any
			just := ""
			if p == 6 && n%3 == 0 {
				resultado = "nao_feito"
				cat = 2
				just = "A área responsável enviou a confirmação no dia seguinte."
			}
			escolha := e.exec(`INSERT INTO escolha(data,posicao,item_id,resultado,categoria_id,justificativa,criado_em,resolvido_em) VALUES (?,?,?,?,?,?,?,?)`, dia(n), p, id, resultado, cat, just, em(n, 9), em(n, 16))
			e.exec(`INSERT INTO evento(em,tipo,item_id,de,para,origem) VALUES (?,'estado_mudou',?,'no_foco','concluido','usuario')`, em(n, 16), id)
			if p == 1 && n%7 == 0 {
				anterior := e.exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,projeto_id,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('tarefa','manual',?,'Revisar documentação de rotina','triado',4,?,?,?,?)`, fmt.Sprintf("troca-%d", n), em(n, 8), em(n, 10), em(n, 8), em(n, 10))
				e.exec(`INSERT INTO escolha(data,posicao,item_id,resultado,categoria_id,justificativa,substituida_por,criado_em,resolvido_em) VALUES (?,1,?,'trocado',1,'Entrou uma validação com prazo no mesmo dia.',?,?,?)`, dia(n), anterior, escolha, em(n, 9), em(n, 10))
				e.exec(`INSERT INTO evento(em,tipo,item_id,origem,dados) VALUES (?,'escolha_trocada',?,'usuario',?)`, em(n, 10), anterior, js(map[string]any{"nova": id}))
			}
		}
		e.exec(`INSERT INTO evento(em,tipo,origem,dados) VALUES (?,'dia_fechado','usuario',?)`, em(n, 17), js(map[string]any{"data": dia(n)}))
	}
	// Fila atual: todos os tipos, fontes, estados, setor e prazos variados.
	var atuais []int64
	for i := 0; i < 72; i++ {
		tipo := tipos[i%7]
		fonte := "manual"
		switch tipo {
		case "email":
			fonte = "imap"
		case "chamado":
			fonte = "workflow"
		case "protocolo", "assinatura":
			fonte = "eprotocolo"
		case "nota":
			fonte = "notas"
		}
		estado := []string{"novo", "triado", "aguardando", "triado", "novo", "triado"}[i%6]
		idade := -(i%24 + 1)
		if i > 58 {
			idade = -40
		}
		if i < 6 {
			estado = "no_foco"
			idade = -2
		}
		if i == 0 || i == 1 {
			estado = "concluido"
		}
		projeto := any(1 + i%6)
		if i%5 == 0 && tipo != "tarefa" {
			projeto = nil
		}
		var prazo, aguarda any
		if i%3 != 0 {
			prazo = dia(i%13 - 3)
		}
		if estado == "aguardando" {
			aguarda = dia(i%5 - 1)
		}
		ref := ""
		if tipo == "chamado" {
			ref = fmt.Sprintf("DEMO-%04d", 1000+i)
		}
		if tipo == "protocolo" || tipo == "assinatura" {
			ref = fmt.Sprintf("90.100.%03d-0", i)
		}
		extra := map[string]any{"demonstracao": true}
		if tipo == "chamado" {
			extra["prioridade"] = "Média"
			extra["situacao"] = "Em atendimento"
			extra["atribuido_a"] = "Alex Prado"
		}
		if prazo != nil {
			extra["prazo_manual"] = 1
		}
		id := e.exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,resumo,solicitante,estado,prazo,aguardando_ate,aguardando_quem,pronto_quando,projeto_id,ordem,entrou_em,ultimo_movimento,criado_em,atualizado_em,referencia,do_setor,extra) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, tipo, fonte, fmt.Sprintf("demo-atual-%d", i), titulos[i%24], "Exemplo fictício. Precisamos conferir os registros, validar com a equipe e documentar o resultado antes de encerrar.", pessoas[i%6], estado, prazo, aguarda, func() string {
			if estado == "aguardando" {
				return "Equipe de contratos"
			}
			return ""
		}(), "Resultado validado pela área solicitante e evidência anexada.", projeto, i+1, em(idade, 10), em(idade/2, 14), em(idade, 10), em(idade/2, 14), ref, i%9 == 0, js(extra))
		atuais = append(atuais, id)
		e.exec(`INSERT INTO evento(em,tipo,item_id,origem,para) VALUES (?,'item_criado',?,?,?)`, em(idade, 10), id, fonte, estado)
		if tipo == "email" {
			var primeiro int64
			for m := 0; m < 1+i%3; m++ {
				msg := fmt.Sprintf("<demo-%d-%d@example.invalid>", i, m)
				responde := ""
				if m > 0 {
					responde = fmt.Sprintf("<demo-%d-0@example.invalid>", i)
				}
				eid := e.exec(`INSERT INTO email(pasta,uidvalidity,uid,message_id,in_reply_to,referencias,de,de_endereco,para,assunto,data,corpo_texto,tamanho,sincronizado_em) VALUES ('INBOX',1,?,?,?,?,?,?,?,?,?,?,?,?)`, i*10+m+1, msg, responde, responde, pessoas[i%6]+" <equipe@example.invalid>", "equipe@example.invalid", "alex@example.invalid", titulos[i%24], em(idade+m, 10), "Olá, Alex.\n\nEste e-mail é inteiramente fictício. Seguem os pontos para nossa conferência:\n1. Validar os dados do levantamento.\n2. Registrar o aceite da área.\n3. Informar a previsão de conclusão.\n\nObrigado,\nEquipe de demonstração", 320, em(idade+m, 10))
				if primeiro == 0 {
					primeiro = eid
				}
				e.exec(`INSERT INTO item_email(item_id,email_id) VALUES (?,?)`, id, eid)
			}
		}
		if i < 24 {
			contexto := js(map[string]any{"tipo": tipo, "titulo": titulos[i%24], "corpo": "Solicitação fictícia para conferir e responder.", "solicitante": pessoas[i%6], "hoje": dia(0)})
			sid := e.exec(`INSERT INTO sugestao(item_id,criada_em,modelo,urgencia,urgencia_conf,acao,acao_conf,projeto_id,projeto_conf,tem_prazo,contexto,resumo,urgencia_motivo,prazo,prazo_trecho) VALUES (?,?,'~typesafe/jev-latest',0.7,0.92,'responder',0.9,?,0.88,0.8,?,'Conferir os dados e registrar o aceite.','Solicitação com prazo e dependência de outra área.',?,'Validar até a data combinada.')`, id, em(-1, 11), 1+i%6, contexto, dia(3))
			if i%3 == 0 {
				e.exec(`INSERT INTO caso(sugestao_id,criado_em,campo,sugerido,escolhido,contexto) VALUES (?,?,'acao','responder','decidir',?)`, sid, em(-1, 12), contexto)
				e.exec(`UPDATE sugestao SET estado='corrigida' WHERE id=?`, sid)
			}
		}
	}
	e.exec(`INSERT INTO dia(data,aberto_em) VALUES (?,?)`, dia(0), em(0, 9))
	for i := 0; i < 6; i++ {
		var resultado, resolvido any
		if i < 2 {
			resultado = "feito"
			resolvido = em(0, 10+i)
		}
		e.exec(`INSERT INTO escolha(data,posicao,item_id,resultado,criado_em,resolvido_em) VALUES (?,?,?,?,?,?)`, dia(0), i+1, atuais[i], resultado, em(0, 9), resolvido)
	}
	for i, nome := range []string{"Resumo da semana", "Prazos dos próximos dias", "Revisão do portal", "Leitura das normas"} {
		contexto := []string{"foco_7d", "fila", "projeto:1", "biblioteca:Procedimentos"}[i]
		pid := e.exec(`INSERT INTO prompt(nome,texto,recorrencia,contexto,ativo,proxima,criado_em,atualizado_em) VALUES (?,?,'0 8 * * 1',?,?,?,?,?)`, nome, "Resuma os principais pontos, destaque pendências e sugira o próximo passo. Demonstração fictícia.", contexto, i != 3, em(2, 8), em(-40, 10), em(-1, 10))
		for n := -35; n < 0; n += 7 {
			nota := e.exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,resumo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('nota','ia',?,?,?,'triado',?,?,?,?)`, fmt.Sprintf("prompt-%d-%d", i, n), nome+" · "+dia(n), "Demonstração: portal em homologação; renovação de impressoras aguardando aceite; três prazos para conferir na próxima semana.", em(n, 8), em(n, 8), em(n, 8), em(n, 8))
			status := "ok"
			var falha any
			if i == 3 && n == -7 {
				status = "pulada"
				falha = "Prompt pausado na demonstração."
			}
			e.exec(`INSERT INTO execucao(prompt_id,agendada_para,iniciada_em,concluida_em,status,erro,item_id) VALUES (?,?,?,?,?,?,?)`, pid, em(n, 8), em(n, 8), em(n, 8), status, falha, nota)
		}
	}
	for n := -44; n <= 0; n++ {
		for i, f := range []string{"triagem", "prompt", "biblioteca", "agente", "avaliacao"} {
			status := "ok"
			var falha any
			if n == -3 && i == 0 {
				status = "erro"
				falha = "Demonstração: provedor indisponível durante uma tentativa."
			}
			e.exec(`INSERT INTO chamada_ia(em,finalidade,modelo,provedor,tokens_entrada,tokens_saida,custo_usd,duracao_ms,status,erro,item_id) VALUES (?,?,?,'Demonstração (valores simulados)',?,?,?, ?,?,?,?)`, em(n, 10+i), f, []string{"~typesafe/jev-latest", "~openai/gpt-sol-latest"}[i%2], 900+i*180, 120+i*70, 0.0008+float64(i)*0.0003, 380+i*230, status, falha, atuais[i])
		}
	}
	for i, estado := range []string{"pendente", "aplicado", "descartado", "expirado"} {
		pid := e.exec(`INSERT INTO plano(criado_em,pedido,modelo,estado,resposta) VALUES (?,?,'~openai/gpt-sol-latest',?,?)`, em(-i, 14), []string{"Organize os próximos passos do portal", "Reveja os prazos das impressoras", "Separe as pendências do inventário", "Prepare a revisão dos acessos"}[i], estado, "Plano fictício: confira as ações propostas antes de aprovar.")
		for j := 0; j < 2; j++ {
			ae := []string{"pendente", "feita", "rejeitada", "pendente"}[i]
			e.exec(`INSERT INTO plano_acao(plano_id,ordem,ferramenta,argumentos,resumo,motivo,estado) VALUES (?,?,'editar_item',?,?,?,?)`, pid, j+1, js(map[string]any{"id": atuais[7+j], "pronto_quando": "Aceite registrado pela área responsável."}), "Definir o critério de pronto da validação", "Explicitar o resultado esperado antes de começar.", ae)
		}
	}
	for i, tarefa := range []string{"triagem", "plano", "prazo", "casos"} {
		for j, modelo := range []string{"~typesafe/jev-latest", "~openai/gpt-sol-latest"} {
			e.exec(`INSERT INTO avaliacao(rodada,tarefa,modelo,n,acerto,invalidas,lat_p50_ms,lat_p95_ms,custo_total,custo_mil,detalhe) VALUES (?,?,?,20,?,0,?,?,0.012,0.6,?)`, em(-2, 15), tarefa, modelo, 0.85+float64(j)*0.05, 400+i*200, 900+i*300, `{"demonstracao":true,"urgencia":0.9,"acao":0.9,"descartavel":0.9,"projeto":0.85,"prazo":0.9}`)
		}
	}
	for i, escopo := range []string{"local=DEMO/TIC;sit=O", "local=DEMO/TIC;sit=T"} {
		e.exec(`INSERT INTO captura(fonte,lista,escopo,total,linhas,completa,recebida_em) VALUES ('eprotocolo','protocolos_local',?,6,6,1,?)`, escopo, em(0, 8))
		for j := 0; j < 6; j++ {
			e.exec(`INSERT INTO registro(fonte,lista,escopo,chave,dados,visto_primeiro,visto_ultimo) VALUES ('eprotocolo','protocolos_local',?,?,?,?,?)`, escopo, fmt.Sprintf("demo-%d-%d", i, j), js(map[string]any{"Motivo": "Aguardando arquivamento", "NumeroFmt": fmt.Sprintf("90.200.%03d-0", i*10+j), "Assunto": titulos[j], "Situacao": "analisado_sem_pendencia", "AtribuidoPara": ""}), em(-35, 9), em(0, 8))
		}
	}
	e.exec(`INSERT INTO captura(fonte,lista,escopo,total,linhas,completa,recebida_em) VALUES ('workflow','chamados','meus',12,12,1,?)`, em(0, 8))
	e.exec(`UPDATE fonte SET ultima_sync=? WHERE id IN ('imap','notas','eprotocolo','workflow')`, em(0, 8))
	e.exec(`INSERT INTO imap_estado(pasta,uidvalidity,ultimo_uid) VALUES ('INBOX',1,1000)`)
	e.exec(`INSERT INTO captura_html(captura_id,parte,html) SELECT MIN(id),'tabela','<table><tr><td>Exemplo inteiramente fictício</td></tr></table>' FROM captura`)
	e.exec(`INSERT INTO lixeira_operacao(alvos,destino,estado,criado_em) VALUES ('[]','Trash','cancelada',?)`, em(-4, 15))
	e.exec(`INSERT INTO pergunta_biblioteca(chamada_id,pergunta,resposta,fontes,item_id) SELECT MAX(id),'Como validar a recuperação do backup?','Demonstração: restaurar em ambiente isolado e registrar a conferência das evidências.','[]',? FROM chamada_ia WHERE finalidade='biblioteca'`, atuais[5])
	for i := 0; i < 7; i++ {
		estado := "concluido"
		pid := 7
		if i > 4 {
			estado = "triado"
			pid = 8
		}
		e.exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,projeto_id,ordem,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('tarefa','manual',?,?,?,?,?,?,?,?,?)`, fmt.Sprintf("entrega-%d", i), []string{"Levantar os pontos de rede", "Instalar o switch do anexo", "Certificar os novos pontos", "Validar a conectividade", "Registrar o aceite do anexo", "Mapear os sistemas envolvidos", "Aguardar definição do contrato"}[i], estado, pid, i, em(-39, 10), em(-7, 16), em(-39, 10), em(-7, 16))
	}
	e.exec(`INSERT INTO solicitante_peso(padrao,peso) VALUES ('Marina Duarte',0.8),('Núcleo de atendimento',0.7)`)
	e.exec(`INSERT INTO filtro_ignorar(campo,padrao) VALUES ('assunto','Boletim de demonstração'),('de','marketing@example.invalid')`)
	if e.err != nil {
		return e.err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	// Arquivos reais em disco e índice de busca criados pela própria Biblioteca.
	repo := biblioteca.Novo(db, dir)
	for i, titulo := range []string{"Roteiro de homologação do portal", "Procedimento de backup e recuperação", "Guia de instalação das impressoras", "Plano de continuidade de serviços", "Inventário do anexo", "Ata do alinhamento de outubro", "Política de revisão de acessos", "Manual anterior · arquivado"} {
		conteudo := fmt.Sprintf("# %s\n\nDocumento inteiramente fictício para demonstrar a Biblioteca.\n\n## Objetivo\nRegistrar os passos e as evidências necessárias à validação da equipe.\n\n## Procedimento\n1. Conferir a configuração no ambiente de testes.\n2. Registrar o resultado e o responsável.\n3. Solicitar aceite antes de concluir.\n\n## Critério de aceite\nTodos os cenários validados e aprovação registrada.\n", titulo)
		id, err := repo.Enviar(ctx, 0, biblioteca.Metadados{Titulo: titulo, Descricao: "Material fictício da equipe de tecnologia.", Cor: cores[i%6], Tags: []string{"Procedimentos", []string{"Portal", "Infraestrutura", "Atendimento"}[i%3]}}, "documento.md", "Versão inicial", []byte(conteudo))
		if err != nil {
			return err
		}
		if i < 4 {
			if _, err = repo.Enviar(ctx, id, biblioteca.Metadados{}, "documento.md", "Inclui evidências e critério de aceite", []byte(conteudo+"\n## Revisão\nConferência semanal das evidências e dos responsáveis.\n")); err != nil {
				return err
			}
		}
		if i == 7 {
			if err = repo.Arquivar(id, true); err != nil {
				return err
			}
		}
		if _, err = db.Exec(`UPDATE documento SET criado_em=?,atualizado_em=? WHERE id=?`, em(-40+i, 9), em(-i, 15), id); err != nil {
			return err
		}
		if _, err = db.Exec(`UPDATE versao SET criado_em=CASE WHEN numero=1 THEN ? ELSE ? END WHERE documento_id=?`, em(-40+i, 11), em(-2+i%2, 11), id); err != nil {
			return err
		}
	}
	return itens.Novo(db).RecalcularTodos()
}
