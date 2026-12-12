package paineltrabalho

import (
	"context"
	"fmt"
	"time"
)

// Demonstrar povoa exclusivamente a sessão de exemplo em memória.
func (d *Dados) Demonstrar(ctx context.Context, agora time.Time) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range []Projeto{
		{ID: "rede", Nome: "Infraestrutura", Cor: "#6759cc", Descricao: "Manutenção de rede e conectividade das unidades."},
		{ID: "portal", Nome: "Portal de serviços", Cor: "#4a7a6e", Descricao: "Publicação e homologação do catálogo de atendimento."},
		{ID: "rotina", Nome: "Operação de TIC", Cor: "#a96250"},
	} {
		if _, err = tx.ExecContext(ctx, "INSERT INTO projetos(id,nome,cor,descricao) VALUES(?,?,?,?)", p.ID, p.Nome, p.Cor, p.Descricao); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO secoes(id,projeto,nome) VALUES
		(1,'rede','Preparação'),(2,'rede','Execução'),(3,'rede','Validação'),
		(4,'portal','Homologação'),(5,'rotina','Inventário')`); err != nil {
		return err
	}
	type exemplo struct {
		fonte, titulo, detalhe, proj, foco, pedido string
		dias                                       int
	}
	dados := []exemplo{
		{"workflow", "Restabelecer acesso ao portal de serviços", "Chamado de indisponibilidade · Atendimento", "", "agora", "Solicitação da coordenação · bloqueia o atendimento", 0},
		{"tars", "Revisar o plano de manutenção da rede", "Conferir a janela de serviço e a lista de unidades.", "rede", "normal", "", 0},
		{"eprotocolo", "Validar parecer técnico de aquisição", "Conferir a documentação técnica antes de tramitar.", "", "normal", "", 0},
		{"tars", "Consolidar ajustes do portal de serviços", "Reunir as observações feitas na homologação.", "portal", "normal", "", 0},
		{"workflow", "Erro ao emitir relatório de atendimento", "O relatório abre em branco após selecionar o período.", "", "", "", 0},
		{"conecta", "Retorno sobre a janela de manutenção", "Equipe de Infraestrutura", "", "", "", 0},
		{"eprotocolo", "Analisar minuta de renovação de contrato", "Aguardando análise das cláusulas técnicas.", "", "", "", 1},
		{"tars", "Atualizar inventário de equipamentos", "Conferir as unidades com registros pendentes.", "rotina", "", "", 1},
		{"conecta", "Convite para validação do catálogo", "Equipe de Serviços", "", "", "", 2},
		{"workflow", "Ajustar permissões do ambiente de homologação", "Verificar o perfil de acesso dos analistas.", "", "", "", 2},
		{"tars", "Entregar mapeamento de pontos de rede", "Aguardando consolidação dos andares.", "rede", "", "", 3},
		{"eprotocolo", "Revisar documentação de backup", "Conferir registro de testes de restauração.", "", "", "", 3},
		{"tars", "Conferir licenças de software", "Planilha de renovação e compras.", "rotina", "", "", 5},
		{"tars", "Confirmar perfis das equipes", "Perfis de acesso ao portal.", "portal", "", "", 6},
		{"tars", "Responder sobre a disponibilidade de salas", "", "", "", "", 0},
		{"tars", "Reservar janela de indisponibilidade", "Alinhar o melhor horário com as unidades.", "rede", "", "", 1},
		{"tars", "Verificar conectividade após a manutenção", "", "rede", "", "", 2},
		{"tars", "Separar materiais para a visita técnica", "", "", "", "", 2},
		{"tars", "Preparar roteiro do Portal de serviços", "Levar exemplos fictícios para a homologação.", "", "", "", 0},
		{"conecta", "Boletim semanal de tecnologia", "Lista institucional fictícia", "", "", "", 1},
	}
	for idx, e := range dados {
		instante := agora.AddDate(0, 0, -e.dias).Add(-time.Duration(idx) * 19 * time.Minute)
		ref := fmt.Sprintf("EX-%04d", 320+idx)
		tarefa := e.fonte == "tars"
		secao := map[int]int{1: 1, 3: 4, 7: 5, 10: 2, 12: 5, 13: 4, 15: 2, 16: 3}[idx]
		prioridade := map[int]int{1: 3, 3: 2, 15: 2, 16: 1}[idx]
		prazo := ""
		if tarefa && (idx == 1 || idx == 3 || idx == 7 || idx == 10 || idx == 15 || idx == 16) {
			prazo = agora.In(local).AddDate(0, 0, map[int]int{3: 1, 7: -1, 15: 3, 16: 6}[idx]).Format(time.DateOnly)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO itens
			(fonte,referencia,titulo,detalhe,ocorrido,visto,foco,marcado,pedido,projeto,tarefa,titulo_tarefa,descricao_tarefa,prazo_tarefa,prioridade,secao)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,NULLIF(?,0))`, e.fonte, ref, e.titulo, e.detalhe, instante.UnixMilli(), agora.UnixMilli(),
			e.foco, instante.UnixMilli(), e.pedido, e.proj, tarefa, e.titulo, e.detalhe, prazo, prioridade, secao)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if e.fonte == "conecta" {
			c := Correio{}
			switch idx {
			case 5:
				c = Correio{Direto: true, Mencao: true, Texto: "Olá, Pessoa de Teste. A janela proposta é sexta-feira às 18h. Por favor, confirme se a equipe pode acompanhar a validação."}
			case 8:
				c = Correio{Copia: true, Texto: "A equipe de Serviços enviou para acompanhamento o convite para revisar o catálogo."}
			default:
				c = Correio{Ruido: true, Texto: "Edição semanal fictícia, enviada para uma lista de distribuição. Sem ação solicitada."}
			}
			if err := gravarTriagem(ctx, tx, id, c); err != nil {
				return err
			}
		}
		switch idx {
		case 1:
			if _, err := tx.ExecContext(ctx, "INSERT INTO notas_atividade(item,tipo,texto,criado) VALUES(?,'parcial',?,?)", id, "Inventário das unidades conferido. Falta revisar o plano de contingência.", instante.UnixMilli()); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO subtarefas(item,titulo,concluida) VALUES
				(?,'Conferir inventário de unidades',1),(?,'Revisar plano de contingência',0)`, id, id); err != nil {
				return err
			}
		case 9, 10, 11:
			combinada := agora.In(local).AddDate(0, 0, idx-10).Format(time.DateOnly)
			pessoas := []string{"Marina Souza", "Rafael Lima", "Camila Ribeiro"}
			if _, err = tx.ExecContext(ctx, "INSERT INTO delegacoes(item,pessoa,motivo,criado,previsto) VALUES(?,?,?,?,?)", id, pessoas[idx-9], e.detalhe, instante.UnixMilli(), combinada); err != nil {
				return err
			}
		case 12, 13:
			if _, err = tx.ExecContext(ctx, "UPDATE itens SET concluido=? WHERE id=?", agora.AddDate(0, 0, -(idx-11)).UnixMilli(), id); err != nil {
				return err
			}
		}
	}
	for _, f := range []string{"workflow", "eprotocolo", "conecta"} {
		if err := estadoSync(ctx, tx, f, agora.Add(-12*time.Minute)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
