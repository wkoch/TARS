package web

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
	"tars/internal/projetos"
)

type acaoDeTeste struct {
	ferramenta string
	args       map[string]any
}

func planoComAcoes(t *testing.T, s *Servidor, acoes ...acaoDeTeste) url.Values {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO plano(id,criado_em,pedido,modelo) VALUES(1,?,'pedido de teste','falso')`, dados.Agora()); err != nil {
		t.Fatal(err)
	}
	forma := url.Values{}
	for i, acao := range acoes {
		b, err := json.Marshal(acao.args)
		if err != nil {
			t.Fatal(err)
		}
		res, err := s.db.Exec(`INSERT INTO plano_acao(plano_id,ordem,ferramenta,argumentos,resumo) VALUES(1,?,?,?,'ação de teste')`, i+1, acao.ferramenta, string(b))
		if err != nil {
			t.Fatal(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		forma.Add("acao", strconv.FormatInt(id, 10))
	}
	return forma
}

func TestPlanoEditaProjetoItemEAguardandoSomenteNaAprovacao(t *testing.T) {
	s := servidorFluxo(t)
	pid, err := projetos.Novo(s.db).Criar("Projeto original", "Descrição original", "", "")
	if err != nil {
		t.Fatal(err)
	}
	id, err := itens.Novo(s.db).CriarManual("nota", "Item de teste", &pid)
	if err != nil {
		t.Fatal(err)
	}
	prazo := time.Now().In(dados.Local()).AddDate(0, 0, 7).Format("2006-01-02")
	forma := planoComAcoes(t, s,
		acaoDeTeste{"editar_projeto", map[string]any{"id": pid, "nome": "Projeto revisado", "descricao": "", "estado": "ativo", "prazo": prazo}},
		acaoDeTeste{"editar_item", map[string]any{"id": id, "prazo": prazo, "pronto_quando": "Revisão conferida"}},
		acaoDeTeste{"mudar_estado", map[string]any{"id": id, "estado": "triado"}},
		acaoDeTeste{"mudar_estado", map[string]any{"id": id, "estado": "aguardando", "aguardando_ate": prazo, "aguardando_quem": "Equipe de teste"}},
	)
	var nome, estado string
	s.db.QueryRow(`SELECT nome FROM projeto WHERE id=?`, pid).Scan(&nome)
	s.db.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado)
	if nome != "Projeto original" || estado != "novo" {
		t.Fatal("proposta já alterou os dados")
	}
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", forma, false); w.Code != 303 {
		t.Fatalf("aprovação: %d %s", w.Code, w.Body.String())
	}
	p, err := projetos.Novo(s.db).Obter(pid)
	if err != nil || p.Nome != "Projeto revisado" || p.Descricao != "" || p.Prazo != prazo {
		t.Fatalf("projeto: %+v erro=%v", p, err)
	}
	var pronto, ate, quem, prazoItem string
	if err := s.db.QueryRow(`SELECT estado,prazo,pronto_quando,aguardando_ate,aguardando_quem FROM item WHERE id=?`, id).Scan(&estado, &prazoItem, &pronto, &ate, &quem); err != nil {
		t.Fatal(err)
	}
	if estado != "aguardando" || prazoItem != prazo || pronto != "Revisão conferida" || ate != prazo || quem != "Equipe de teste" {
		t.Fatalf("item: %s prazo=%s pronto=%q até=%s quem=%s", estado, prazoItem, pronto, ate, quem)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM evento WHERE tipo='ia_acao' AND origem='ia'`); n != 4 {
		t.Fatalf("eventos de ações aprovadas: %d", n)
	}
}

func TestPlanoNaoConcluiProjetoComTarefaAbertaEContinuaOutrasAcoes(t *testing.T) {
	s := servidorFluxo(t)
	rep := projetos.Novo(s.db)
	pid, err := rep.Criar("Com tarefa", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := itens.Novo(s.db).CriarTarefa(pid, "Tarefa pendente", "", ""); err != nil {
		t.Fatal(err)
	}
	forma := planoComAcoes(t, s,
		acaoDeTeste{"editar_projeto", map[string]any{"id": pid, "estado": "concluido"}},
		acaoDeTeste{"criar_projeto", map[string]any{"alias": "outro", "nome": "Outra ação aprovada"}},
	)
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", forma, false); w.Code != 303 {
		t.Fatal(w.Code)
	}
	p, err := rep.Obter(pid)
	if err != nil || p.Estado != "ativo" {
		t.Fatalf("concluiu projeto com tarefa: %+v, %v", p, err)
	}
	if contar(t, s, `SELECT COUNT(*) FROM plano_acao WHERE estado='falhou'`) != 1 || contar(t, s, `SELECT COUNT(*) FROM plano_acao WHERE estado='feita'`) != 1 {
		t.Fatal("falha de uma ação impediu a outra")
	}
}

func TestPlanoConcluiProjetoSemTarefaAberta(t *testing.T) {
	s := servidorFluxo(t)
	pid, err := projetos.Novo(s.db).Criar("Pronto", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	forma := planoComAcoes(t, s, acaoDeTeste{"editar_projeto", map[string]any{"id": pid, "estado": "concluido"}})
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", forma, false); w.Code != 303 {
		t.Fatal(w.Code)
	}
	p, err := projetos.Novo(s.db).Obter(pid)
	if err != nil || p.Estado != "concluido" {
		t.Fatalf("projeto: %+v, %v", p, err)
	}
}

func TestPlanoNaoRepeteEscritaQuandoEventoFalha(t *testing.T) {
	s := servidorFluxo(t)
	planoDeTeste(t, s, dados.Agora())
	if _, err := s.db.Exec(`CREATE TRIGGER falhar_evento_ia BEFORE INSERT ON evento WHEN NEW.tipo='ia_acao' BEGIN SELECT RAISE(ABORT,'falha simulada'); END`); err != nil {
		t.Fatal(err)
	}
	forma := url.Values{"acao": {"1"}}
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", forma, false); w.Code != 303 {
		t.Fatal(w.Code)
	}
	var estado, resultado string
	if err := s.db.QueryRow(`SELECT estado,resultado FROM plano_acao WHERE id=1`).Scan(&estado, &resultado); err != nil {
		t.Fatal(err)
	}
	if estado != "falhou" || !strings.Contains(resultado, "ação aplicada") {
		t.Fatalf("falha parcial oculta: %s %s", estado, resultado)
	}
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", forma, false); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM projeto`); n != 1 {
		t.Fatalf("escrita repetida: %d", n)
	}
}

func TestPlanoRecuperaFalhaAoRegistrarResultadoSemRepetirEscrita(t *testing.T) {
	s := servidorFluxo(t)
	planoDeTeste(t, s, dados.Agora())
	if _, err := s.db.Exec(`CREATE TRIGGER falhar_resultado BEFORE UPDATE ON plano_acao WHEN NEW.estado='feita' BEGIN SELECT RAISE(ABORT,'falha simulada'); END`); err != nil {
		t.Fatal(err)
	}
	forma := url.Values{"acao": {"1"}}
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", forma, false); w.Code != 500 {
		t.Fatal(w.Code)
	}
	if err := recuperarPlanos(s.db); err != nil {
		t.Fatal(err)
	}
	if contar(t, s, `SELECT COUNT(*) FROM plano_acao WHERE estado='falhou'`) != 1 {
		t.Fatal("resultado incerto não apareceu após recuperar")
	}
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", forma, false); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM projeto`); n != 1 {
		t.Fatalf("escrita repetida: %d", n)
	}
}

func TestPlanoDescarteReverteTudoSeAtualizarAcaoFalhar(t *testing.T) {
	s := servidorFluxo(t)
	planoDeTeste(t, s, dados.Agora())
	if _, err := s.db.Exec(`CREATE TRIGGER falhar_descarte BEFORE UPDATE ON plano_acao WHEN NEW.estado='rejeitada' BEGIN SELECT RAISE(ABORT,'falha simulada'); END`); err != nil {
		t.Fatal(err)
	}
	if w := chama(t, s, "POST", "/ia/plano/1/descartar", nil, false); w.Code != 500 {
		t.Fatal(w.Code)
	}
	if contar(t, s, `SELECT COUNT(*) FROM plano WHERE estado='pendente'`) != 1 || contar(t, s, `SELECT COUNT(*) FROM plano_acao WHERE estado='pendente'`) != 1 {
		t.Fatal("descarte parcial persistido")
	}
}
