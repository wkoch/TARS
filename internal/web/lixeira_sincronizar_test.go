package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/fonte/imap"
	"tars/internal/segredo"
)

func TestBotaoLixeiraSincronizaAntesDaAnaliseEReuneCliques(t *testing.T) {
	var consultas, pedidos, movimentos atomic.Int32
	s := servidorIA(t, func(r *http.Request) *http.Response {
		pedidos.Add(1)
		return respHTTP(200, `{"answers":{"descartavel":{"type":"noul","noul":0.98}},"usage":{"cost":0}}`)
	})
	if err := segredo.GuardarOpenRouter(chaveTeste); err != nil {
		t.Fatal(err)
	}
	if err := dados.GravarConfig(s.db, map[string]string{"ia.ativa": "true", "ia.triagem": "false", "ia.modelo_triagem": "~typesafe/jev-latest"}); err != nil {
		t.Fatal(err)
	}
	s.moverLixeira = func(context.Context, []int64, string) (*imap.Resultado, error) {
		movimentos.Add(1)
		return nil, errors.New("movimento inesperado")
	}
	iniciou, liberar := make(chan struct{}), make(chan struct{})
	var liberarUmaVez sync.Once
	continuar := func() { liberarUmaVez.Do(func() { close(liberar) }) }
	s.Agendar(func() error {
		if consultas.Add(1) == 1 {
			close(iniciou)
		}
		<-liberar
		_, err := s.db.Exec(`INSERT INTO item(id,tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em)
			VALUES(88,'email','imap','lixeira','Boletim recém-chegado','triado','x','x','x','x');
			INSERT INTO email(id,pasta,uidvalidity,uid,data,sincronizado_em) VALUES(85,'INBOX',7,85,'2026-01-01T00:00:00Z','x');
			INSERT INTO item_email(item_id,email_id) VALUES(88,85)`)
		return err
	})
	ctx, cancel := context.WithCancel(t.Context())
	fim := s.iniciarAnaliseLixeira(ctx)
	t.Cleanup(func() { continuar(); cancel(); <-fim })
	const pagina = "/triagem/lixeira"
	const acao = pagina + "/sincronizar"
	const andamento = pagina + "/andamento"
	inicio := chama(t, s, "GET", pagina, nil, false)
	if inicio.Code != 200 || !strings.Contains(inicio.Body.String(), "Sincronizar e analisar") || !strings.Contains(inicio.Body.String(), "Ainda não há recomendações.") {
		t.Fatalf("tela vazia: HTTP %d", inicio.Code)
	}
	if w := chama(t, s, "GET", acao, nil, false); w.Code != http.StatusNotFound {
		t.Fatalf("GET da ação: %d", w.Code)
	}
	semToken := httptest.NewRequest("POST", acao, nil)
	semToken.Host = "127.0.0.1:7878"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, semToken)
	if w.Code != 403 {
		t.Fatalf("POST sem token: %d", w.Code)
	}
	s.exigirLogin = true
	if w := chama(t, s, "POST", acao, nil, false); w.Code != 401 {
		t.Fatalf("POST sem sessão: %d", w.Code)
	}
	s.exigirLogin = false
	if consultas.Load() != 0 || pedidos.Load() != 0 {
		t.Fatal("iniciou trabalho sem clique autenticado")
	}
	w = chama(t, s, "POST", acao, nil, false)
	if w.Code != 303 || w.Header().Get("Location") != pagina+"?acompanhar=1" {
		t.Fatalf("POST: %d, %v", w.Code, w.Header())
	}
	select {
	case <-iniciou:
	case <-time.After(3 * time.Second):
		t.Fatal("não iniciou sincronização")
	}
	for range 2 {
		if w = chama(t, s, "POST", acao, nil, false); w.Code != 303 {
			t.Fatalf("acompanhar: %d", w.Code)
		}
	}
	fragmento := chama(t, s, "GET", andamento, nil, true)
	if !strings.Contains(fragmento.Body.String(), "Consultando") || !strings.Contains(fragmento.Body.String(), `hx-trigger="every 2s"`) {
		t.Fatalf("andamento: %s", fragmento.Body)
	}
	if pedidos.Load() != 0 {
		t.Fatal("pediu à IA antes de ler o Expresso")
	}
	continuar()
	for fim := time.Now().Add(4 * time.Second); s.analiseLixeira.estadoAtual().Rodando; {
		if time.Now().After(fim) {
			t.Fatal("a análise não terminou")
		}
		time.Sleep(time.Millisecond)
	}
	if w = chama(t, s, "GET", andamento, nil, true); w.Header().Get("HX-Redirect") != pagina {
		t.Fatalf("não atualizou a lista ao terminar: %v", w.Header())
	}
	tela := chama(t, s, "GET", pagina, nil, false)
	for _, quer := range []string{"1 conversa analisada", "Boletim recém-chegado", "98% de chance", "A movimentação está desativada"} {
		if !strings.Contains(tela.Body.String(), quer) {
			t.Errorf("faltou %q na página final", quer)
		}
	}
	if strings.Contains(tela.Body.String(), "data-mover-lixeira") || strings.Contains(tela.Body.String(), "data-marcar-todos") {
		t.Fatal("ofereceu movimentação com permissão desligada")
	}
	if contaLixeira(s.db) != 1 || consultas.Load() != 1 || pedidos.Load() != 1 || movimentos.Load() != 0 {
		t.Fatalf("contagem=%d sync=%d ia=%d movimentos=%d", contaLixeira(s.db), consultas.Load(), pedidos.Load(), movimentos.Load())
	}
}

func TestLixeiraInformaFalhaIMAPouIADesligada(t *testing.T) {
	s := servidorFluxo(t)
	if w := chama(t, s, "POST", "/triagem/lixeira/sincronizar", nil, false); w.Code != 503 {
		t.Fatalf("sem trabalhador: %d", w.Code)
	}
	s.Agendar(func() error { return errors.New("detalhe da conta") })
	res := s.sincronizarEAnalisarLixeira(t.Context())
	if !res.Erro || res.Config != "email" || strings.Contains(res.Mensagem, "detalhe da conta") {
		t.Fatalf("falha IMAP: %+v", res)
	}
	s.Agendar(func() error { return nil })
	res = s.sincronizarEAnalisarLixeira(t.Context())
	if !res.Erro || res.Config != "ia" || !strings.Contains(res.Mensagem, "Caixa sincronizada") || !strings.Contains(res.Mensagem, "Ligue a IA") {
		t.Fatalf("IA desligada: %+v", res)
	}
}

func TestConfiguracaoMostraPastaDaExtensaoEErroOperacional(t *testing.T) {
	s := servidorFluxo(t)
	s.pastaExtensao = "/pasta do TARS/Extensão"
	pagina := func() string { return chama(t, s, "GET", "/config?aba=fontes", nil, false).Body.String() }
	for _, texto := range []string{s.pastaExtensao, "Carregar sem compactação", "Recarregar"} {
		if !strings.Contains(pagina(), texto) {
			t.Errorf("faltou %q", texto)
		}
	}
	s.erroExtensao = errors.New("escrita indisponível")
	corpo := pagina()
	if !strings.Contains(corpo, s.pastaExtensao) || !strings.Contains(corpo, "Não foi possível preparar") || !strings.Contains(corpo, "escrita indisponível") {
		t.Fatal("configuração ocultou a falha da instalação")
	}
}
