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
	for _, p := range []Projeto{{"rede", "Infraestrutura", "#6759cc"}, {"portal", "Portal de serviços", "#4a7a6e"}, {"rotina", "Operação de TIC", "#a96250"}} {
		if err = gravarProjeto(ctx, tx, p); err != nil {
			return err
		}
	}
	type exemplo struct {
		fonte, titulo, detalhe, proj, foco, pedido string
		dias                                       int
	}
	dados := []exemplo{
		{"workflow", "Restabelecer acesso ao portal de serviços", "Chamado de indisponibilidade · Atendimento", "", "agora", "Solicitação da coordenação · bloqueia o atendimento", 0},
		{"ticktick", "Revisar o plano de manutenção da rede", "Conferir a janela de serviço e a lista de unidades.", "rede", "normal", "", 0},
		{"eprotocolo", "Validar parecer técnico de aquisição", "Conferir a documentação técnica antes de tramitar.", "", "normal", "", 0},
		{"ticktick", "Consolidar ajustes do portal de serviços", "Reunir as observações feitas na homologação.", "portal", "normal", "", 0},
		{"workflow", "Erro ao emitir relatório de atendimento", "O relatório abre em branco após selecionar o período.", "", "", "", 0},
		{"conecta", "Retorno sobre a janela de manutenção", "Equipe de Infraestrutura", "", "", "", 0},
		{"eprotocolo", "Analisar minuta de renovação de contrato", "Aguardando análise das cláusulas técnicas.", "", "", "", 1},
		{"ticktick", "Atualizar inventário de equipamentos", "Conferir as unidades com registros pendentes.", "rotina", "", "", 1},
		{"conecta", "Convite para validação do catálogo", "Equipe de Serviços", "", "", "", 2},
		{"workflow", "Ajustar permissões do ambiente de homologação", "Verificar o perfil de acesso dos analistas.", "", "", "", 2},
		{"ticktick", "Entregar mapeamento de pontos de rede", "Aguardando consolidação dos andares.", "rede", "", "", 3},
		{"eprotocolo", "Revisar documentação de backup", "Conferir registro de testes de restauração.", "", "", "", 3},
		{"ticktick", "Conferir licenças de software", "Planilha de renovação e compras.", "rotina", "", "", 5},
		{"ticktick", "Confirmar perfis das equipes", "Perfis de acesso ao portal.", "portal", "", "", 6},
	}
	for idx, e := range dados {
		instante := agora.AddDate(0, 0, -e.dias).Add(-time.Duration(idx) * 19 * time.Minute)
		ref := fmt.Sprintf("EX-%04d", 320+idx)
		var tick any
		if e.fonte == "ticktick" {
			tick = "demo-" + ref
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO itens(fonte,referencia,titulo,detalhe,ocorrido,visto,foco,marcado,pedido,tick_id,projeto)
			VALUES(?,?,?,?,?,?,?,?,?,?,?)`, e.fonte, ref, e.titulo, e.detalhe, instante.UnixMilli(), agora.UnixMilli(), e.foco, instante.UnixMilli(), e.pedido, tick, e.proj)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		switch idx {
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
	for _, f := range []string{"workflow", "eprotocolo", "conecta", "ticktick"} {
		if err := estadoSync(ctx, tx, f, agora.Add(-12*time.Minute)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
