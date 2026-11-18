package web

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"tars/internal/foco"
	"tars/internal/itens"
	"tars/internal/projetos"
)

func TestAuditoriaConclusaoPreservaCampos(t *testing.T) {
	for _, origem := range []string{"usuario", "ia"} {
		t.Run(origem, func(t *testing.T) {
			s := servidorFluxo(t)
			rep := projetos.Novo(s.db)
			id, err := rep.Criar("Nome anterior", "Descrição anterior", "", "")
			if err != nil {
				t.Fatal(err)
			}
			caminho := fmt.Sprintf("/projetos/%d", id)
			forma := url.Values{"nome": {"Nome aprovado"}, "descricao": {"Descrição aprovada"}, "prazo": {"2026-12-20"}, "estado": {"concluido"}}
			if origem == "ia" {
				caminho = "/ia/plano/1/aprovar"
				forma = planoComAcoes(t, s, acaoDeTeste{"editar_projeto", map[string]any{
					"id": id, "nome": "Nome aprovado", "descricao": "Descrição aprovada", "prazo": "2026-12-20", "estado": "concluido",
				}})
			}
			if w := chama(t, s, "POST", caminho, forma, false); w.Code != http.StatusSeeOther {
				t.Fatal(w.Code)
			}
			p, err := rep.Obter(id)
			if err != nil {
				t.Fatal(err)
			}
			if p.Estado != "concluido" || p.Nome != "Nome aprovado" || p.Descricao != "Descrição aprovada" || p.Prazo != "2026-12-20" {
				t.Fatalf("campos aprovados foram ignorados: estado=%q nome=%q descrição=%q prazo=%q", p.Estado, p.Nome, p.Descricao, p.Prazo)
			}
			var registrada string
			if err := s.db.QueryRow(`SELECT origem FROM evento WHERE tipo='projeto_estado' AND projeto_id=?`, id).Scan(&registrada); err != nil || registrada != origem {
				t.Fatalf("origem da conclusão = %q, erro=%v", registrada, err)
			}
		})
	}
}

func TestAuditoriaProjetoPermiteLimparCampos(t *testing.T) {
	s := servidorFluxo(t)
	rep := projetos.Novo(s.db)
	id, err := rep.Criar("Projeto inventado", "Descrição anterior", "", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	alvo := fmt.Sprintf("/projetos/%d", id)
	if w := chama(t, s, "POST", alvo, url.Values{"estado": {"pausado"}}, false); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	p, err := rep.Obter(id)
	if err != nil || p.Descricao != "Descrição anterior" || p.Prazo != "2026-12-20" {
		t.Fatalf("campos ausentes foram alterados: %+v, erro=%v", p, err)
	}
	for _, invalida := range []url.Values{{"nome": {""}}, {"prazo": {"2026-02-30"}}} {
		if w := chama(t, s, "POST", alvo, invalida, false); w.Code != http.StatusBadRequest {
			t.Fatalf("edição inválida: status=%d", w.Code)
		}
	}
	forma := url.Values{"nome": {"Projeto inventado"}, "descricao": {""}, "prazo": {""}, "estado": {"ativo"}}
	if w := chama(t, s, "POST", alvo, forma, false); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	p, err = rep.Obter(id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Descricao != "" || p.Prazo != "" {
		t.Fatalf("limpar não foi salvo: descrição=%q prazo=%q", p.Descricao, p.Prazo)
	}
}

func TestAuditoriaConclusaoReverteEdicaoEDescarte(t *testing.T) {
	s := servidorFluxo(t)
	rep := projetos.Novo(s.db)
	id, err := rep.Criar("Projeto original", "Descrição original", "", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if w := chama(t, s, "POST", fmt.Sprintf("/projetos/%d/tarefas", id), url.Values{"titulo": {"Tarefa aberta"}}, false); w.Code != http.StatusSeeOther {
		t.Fatalf("criar tarefa: status=%d", w.Code)
	}
	alvo := fmt.Sprintf("/projetos/%d", id)
	forma := url.Values{"estado": {"concluido"}, "nome": {"Nome aprovado"}, "descricao": {""}, "prazo": {""}}
	if w := chama(t, s, "POST", alvo, forma, false); w.Code != http.StatusBadRequest {
		t.Fatalf("concluiu com tarefa aberta: status=%d", w.Code)
	}
	if _, err := s.db.Exec(`CREATE TRIGGER recusar_conclusao BEFORE INSERT ON evento WHEN NEW.tipo='projeto_estado' BEGIN SELECT RAISE(ABORT, 'falha de gravação simulada'); END`); err != nil {
		t.Fatal(err)
	}
	forma.Set("descartar", "1")
	if w := chama(t, s, "POST", alvo, forma, false); w.Code != http.StatusBadRequest {
		t.Fatalf("concluiu apesar da falha: status=%d", w.Code)
	}
	p, err := rep.Obter(id)
	if err != nil || p.Estado != "ativo" || p.Nome != "Projeto original" || p.Descricao != "Descrição original" || p.Prazo != "2026-12-20" {
		t.Fatalf("edição parcial: %+v, erro=%v", p, err)
	}
	var descartadas int
	if err := s.db.QueryRow(`SELECT count(*) FROM item WHERE projeto_id=? AND estado='descartado'`, id).Scan(&descartadas); err != nil || descartadas != 0 {
		t.Fatalf("descarte parcial: %d, erro=%v", descartadas, err)
	}
}

func TestAuditoriaFechamentoNaoDuplicaEvento(t *testing.T) {
	s := servidorFluxo(t)
	id, err := itens.Novo(s.db).CriarManual("nota", "Nota inventada", nil)
	if err != nil {
		t.Fatal(err)
	}
	r := foco.Novo(s.db)
	if err := r.AbrirDia(hojeLocal(), []int64{id}); err != nil {
		t.Fatal(err)
	}
	escolhas, err := r.EscolhasDoDia(hojeLocal())
	if err != nil || len(escolhas) != 1 {
		t.Fatalf("escolhas=%v erro=%v", escolhas, err)
	}
	if err := r.MarcarFeito(escolhas[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := r.FecharDia(hojeLocal()); err != nil {
		t.Fatal(err)
	}
	const fechamentoOriginal = "2026-11-17T18:00:00Z"
	if _, err := s.db.Exec(`UPDATE dia SET fechado_em=? WHERE data=?`, fechamentoOriginal, hojeLocal()); err != nil {
		t.Fatal(err)
	}
	if err := r.FecharDia(hojeLocal()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo='dia_fechado' AND para=?`, hojeLocal()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("duplo clique registrou %d fechamentos", n)
	}
	var fechadoEm string
	if err := s.db.QueryRow(`SELECT fechado_em FROM dia WHERE data=?`, hojeLocal()).Scan(&fechadoEm); err != nil || fechadoEm != fechamentoOriginal {
		t.Fatalf("data do fechamento mudou: %q, erro=%v", fechadoEm, err)
	}
}
