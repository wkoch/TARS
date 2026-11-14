package web

import (
	"net/url"
	"sync"
	"tars/internal/dados"
	"testing"
)

func planoDeTeste(t *testing.T, s *Servidor, em string) {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO plano(id,criado_em,pedido,modelo) VALUES(1,?,'teste','falso')`, em); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO plano_acao(id,plano_id,ordem,ferramenta,argumentos,resumo) VALUES(1,1,1,'criar_projeto','{"alias":"a","nome":"Projeto de teste"}','Criar projeto')`); err != nil {
		t.Fatal(err)
	}
}
func TestPlanoAprovacaoConcorrenteExecutaUmaVez(t *testing.T) {
	s := servidorFluxo(t)
	planoDeTeste(t, s, dados.Agora())
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {"1"}}, false)
		}()
	}
	close(start)
	wg.Wait()
	if n := contar(t, s, `SELECT COUNT(*) FROM projeto`); n != 1 {
		t.Fatalf("projetos: %d", n)
	}
}
func TestPlanoVencidoRecusadoSemGET(t *testing.T) {
	s := servidorFluxo(t)
	planoDeTeste(t, s, "2020-01-01T00:00:00Z")
	w := chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {"1"}}, false)
	if w.Code != 400 || contar(t, s, `SELECT COUNT(*) FROM projeto`) != 0 {
		t.Fatalf("plano vencido: %d", w.Code)
	}
	var estado string
	s.db.QueryRow(`SELECT estado FROM plano WHERE id=1`).Scan(&estado)
	if estado != "expirado" {
		t.Fatal(estado)
	}
}
func TestPlanoInterrompidoNaoRepeteAoReiniciar(t *testing.T) {
	s := servidorFluxo(t)
	planoDeTeste(t, s, dados.Agora())
	s.db.Exec(`UPDATE plano SET estado='aplicado'`)
	s.db.Exec(`UPDATE plano_acao SET estado='aprovada'`)
	if err := recuperarPlanos(s.db); err != nil {
		t.Fatal(err)
	}
	var estado string
	s.db.QueryRow(`SELECT estado FROM plano_acao`).Scan(&estado)
	if estado != "falhou" {
		t.Fatal(estado)
	}
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {"1"}}, false); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if contar(t, s, `SELECT COUNT(*) FROM projeto`) != 0 {
		t.Fatal("repetiu ação interrompida")
	}
}
