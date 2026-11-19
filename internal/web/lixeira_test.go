package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"tars/internal/fonte/imap"
	"tars/internal/ia"
)

func emailsDescartaveis(t *testing.T, s *Servidor, n int) []string {
	t.Helper()
	var ids []string
	for i := 0; i < n; i++ {
		r, err := s.db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('email','imap',?,?, 'novo','x','x','x','x')`,
			fmt.Sprintf("k%d", i), fmt.Sprintf("Newsletter %d", i))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		re, _ := s.db.Exec(`INSERT INTO email(pasta,uidvalidity,uid,de,data,sincronizado_em) VALUES ('INBOX',7,?, 'Loja <ofertas@loja.example>','2026-11-01T10:00:00Z','x')`, 100+i)
		eid, _ := re.LastInsertId()
		s.db.Exec(`INSERT INTO item_email(item_id,email_id) VALUES (?,?)`, id, eid)
		ia.GravarSugestao(s.db, id, &ia.SugestaoIA{Modelo: "typesafe/jev-1.14", Descartavel: 0.97})
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	return ids
}

func TestLixeiraDesligadaPorPadraoENada(t *testing.T) {
	s := servidorFluxo(t)
	emailsDescartaveis(t, s, 2)
	corpo := chama(t, s, "GET", "/triagem", nil, false).Body.String()
	if !strings.Contains(corpo, `href="/triagem/lixeira">Lixeira recomendada`) {
		t.Fatal("a aba deve ser encontrável mesmo antes de liberar a função")
	}
	if strings.Contains(corpo, "Mover para a lixeira") {
		t.Fatal("desligada: a Triagem não oferece a ação de mover")
	}
	if !strings.Contains(chama(t, s, "GET", "/triagem/lixeira", nil, false).Body.String(), "A movimentação está desativada") {
		t.Fatal("a página explica que está desligada")
	}
	if w := chama(t, s, "POST", "/triagem/lixeira/confirmar", url.Values{"id": {"1"}}, false); w.Code != 400 {
		t.Fatalf("confirmar desligada = %d", w.Code)
	}
	if w := chama(t, s, "POST", "/triagem/lixeira/mover", url.Values{"id": {"1"}, "confirmo": {"1"}}, false); w.Code != 502 {
		t.Fatalf("mover desligada = %d (o executor também recusa)", w.Code)
	}
	// Liberar exige testar antes.
	w := chama(t, s, "POST", "/config/imap/lixeira", url.Values{"ativa": {"true"}}, true)
	if !strings.Contains(w.Body.String(), "Teste a lixeira") {
		t.Fatalf("liberar sem teste: %s", w.Body.String())
	}
}

func TestEntradaMantemAbasEmTodasAsTelas(t *testing.T) {
	s := servidorFluxo(t)
	emailsDescartaveis(t, s, 2)
	abas := []struct{ rota, href, rotulo string }{
		{"/triagem", "/triagem?aba=novos&amp;dono=todos", "Novos"},
		{"/triagem?aba=aguardando", "/triagem?aba=aguardando&amp;dono=todos", "Aguardando"},
		{"/triagem?aba=encalhados", "/triagem?aba=encalhados&amp;dono=todos", "Encalhados"},
		{"/triagem?aba=sairam", "/triagem?aba=sairam&amp;dono=todos", "Saíram da fonte"},
		{"/triagem/lixeira", "/triagem/lixeira", "Lixeira recomendada"},
	}
	for i, atual := range abas {
		t.Run(atual.rotulo, func(t *testing.T) {
			w := chama(t, s, "GET", atual.rota, nil, false)
			_, inicio, abriu := strings.Cut(w.Body.String(), `<nav class="seg-v2" id="abas"`)
			nav, _, fechou := strings.Cut(inicio, "</nav>")
			if w.Code != 200 || !abriu || !fechou || strings.Count(nav, `aria-current="page"`) != 1 {
				t.Fatalf("abas de %s: HTTP %d, %s", atual.rota, w.Code, nav)
			}
			for j, aba := range abas {
				link := fmt.Sprintf(`href="%s">%s<span class="n">`, aba.href, aba.rotulo)
				if aba.rota == "/triagem/lixeira" {
					link += "2</span>"
				}
				if j == i {
					link = `aria-current="page" ` + link
				}
				if !strings.Contains(nav, link) {
					t.Errorf("aba ausente ou incorreta: %s", link)
				}
			}
		})
	}
}

func TestLixeiraFluxoComConfirmacao(t *testing.T) {
	s := servidorFluxo(t)
	ids := emailsDescartaveis(t, s, 3)
	s.testarLixeira = func() (string, error) { return "Trash", nil }
	var movidos []int64
	s.moverLixeira = func(ctx context.Context, ids []int64, assinatura string) (*imap.Resultado, error) {
		movidos = ids
		return &imap.Resultado{Destino: "Trash", Movidos: len(ids), Itens: len(ids)}, nil
	}
	w := chama(t, s, "POST", "/config/imap/lixeira/testar", nil, true)
	if !strings.Contains(w.Body.String(), "Nada foi movido") || !strings.Contains(w.Body.String(), "Trash") {
		t.Fatalf("testar: %s", w.Body.String())
	}
	if !strings.Contains(chama(t, s, "POST", "/config/imap/lixeira", url.Values{"ativa": {"true"}, "pasta": {"Trash"}}, true).Body.String(), "Salvo") {
		t.Fatal("liberar depois do teste")
	}
	// A Triagem agora mostra a aba, com a contagem, e o botão no lote.
	corpo := chama(t, s, "GET", "/triagem", nil, false).Body.String()
	if !strings.Contains(corpo, `href="/triagem/lixeira">Lixeira recomendada<span class="n">3</span>`) || !strings.Contains(corpo, "Mover para a lixeira") {
		t.Fatalf("a Triagem devia ter a aba com 3 e o botão do lote")
	}
	lista := chama(t, s, "GET", "/triagem/lixeira", nil, false).Body.String()
	for _, quer := range []string{"Newsletter 0", "Loja &lt;ofertas@loja.example&gt;", "01/11/2026", "97% de chance", "Mover para a lixeira", "data-marcar-todos"} {
		if !strings.Contains(lista, quer) {
			t.Errorf("a lista devia conter %q", quer)
		}
	}
	_, recomendadas, abriu := strings.Cut(lista, `<ul class="lixeira-lista`)
	linhas, _, fechou := strings.Cut(recomendadas, "</ul>")
	if !abriu || !fechou || strings.Contains(linhas, " checked") {
		t.Fatal("nada vem marcado por padrão")
	}
	// A prévia para o prompt traz a contagem e nada foi movido ainda.
	conf := chama(t, s, "POST", "/triagem/lixeira/confirmar", url.Values{"id": {ids[0], ids[1]}}, false).Body.String()
	var previa previaLixeira
	if err := json.Unmarshal([]byte(conf), &previa); err != nil {
		t.Fatal(err)
	}
	if previa.Mensagens != 2 || previa.Itens != 2 || len(previa.IDs) != 2 || previa.Lote == "" || movidos != nil {
		t.Fatalf("prévia: %s", conf)
	}
	lote := tokenLote(t, conf)
	// Sem a confirmação certa, nada é movido.
	if w := chama(t, s, "POST", "/triagem/lixeira/mover", url.Values{"id": {ids[0], ids[1]}, "confirmo": {"5"}}, false); w.Code != 400 || movidos != nil {
		t.Fatalf("contagem errada = %d", w.Code)
	}
	if w := chama(t, s, "POST", "/triagem/lixeira/mover", url.Values{"id": {ids[0], ids[1]}}, false); w.Code != 400 {
		t.Fatalf("sem confirmação = %d", w.Code)
	}
	res := chama(t, s, "POST", "/triagem/lixeira/mover", url.Values{"id": {ids[0], ids[1]}, "confirmo": {"2"}, "lote": {lote}}, false)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "2 mensagens movidas para “Trash”") || !strings.Contains(res.Body.String(), "Nada foi apagado") || len(movidos) != 2 {
		t.Fatalf("mover: %d %s %v", res.Code, res.Body.String(), movidos)
	}
	if !strings.Contains(res.Body.String(), `aria-current="page" href="/triagem/lixeira">Lixeira recomendada`) {
		t.Fatal("o resultado deve manter a aba da Lixeira selecionada")
	}
	// Item que não é e-mail ou sem mensagem na caixa não entra na confirmação.
	s.db.Exec(`UPDATE email SET removido = 1`)
	if w := chama(t, s, "POST", "/triagem/lixeira/confirmar", url.Values{"id": {ids[2]}}, false); w.Code != 400 {
		t.Fatalf("sem mensagem na caixa = %d", w.Code)
	}
	// Erro do servidor vira página com explicação.
	s.moverLixeira = func(ctx context.Context, ids []int64, assinatura string) (*imap.Resultado, error) {
		return nil, fmt.Errorf("o servidor não oferece o comando MOVE; nada foi movido")
	}
	s.db.Exec(`UPDATE email SET removido=0`)
	conf = chama(t, s, "POST", "/triagem/lixeira/confirmar", url.Values{"id": {ids[2]}}, false).Body.String()
	w = chama(t, s, "POST", "/triagem/lixeira/mover", url.Values{"id": {ids[2]}, "confirmo": {"1"}, "lote": {tokenLote(t, conf)}}, false)
	if w.Code != 502 || !strings.Contains(w.Body.String(), "não oferece o comando MOVE") {
		t.Fatalf("erro do servidor: %d", w.Code)
	}
}

func tokenLote(t *testing.T, resposta string) string {
	t.Helper()
	var p previaLixeira
	if err := json.Unmarshal([]byte(resposta), &p); err != nil {
		t.Fatal(err)
	}
	if p.Lote == "" {
		t.Fatal("prévia sem lote")
	}
	return p.Lote
}

func TestLixeiraRecusaMudancaDoLoteMesmoComMesmaContagem(t *testing.T) {
	s := servidorFluxo(t)
	ids := emailsDescartaveis(t, s, 1)
	s.db.Exec(`UPDATE config SET valor='true' WHERE chave='imap.lixeira_ativa'`)
	conf := chama(t, s, "POST", "/triagem/lixeira/confirmar", url.Values{"id": ids}, false).Body.String()
	token := tokenLote(t, conf)
	chamou := false
	s.moverLixeira = func(context.Context, []int64, string) (*imap.Resultado, error) {
		chamou = true
		return &imap.Resultado{}, nil
	}
	s.db.Exec(`UPDATE email SET uid=uid+1`)
	w := chama(t, s, "POST", "/triagem/lixeira/mover", url.Values{"id": ids, "confirmo": {"1"}, "lote": {token}}, false)
	if w.Code != 409 || chamou {
		t.Fatalf("lote substituído: %d executou=%t", w.Code, chamou)
	}
	w = chama(t, s, "POST", "/triagem/lixeira/mover", url.Values{"id": ids, "confirmo": {"1"}, "lote": {token + "alterado"}}, false)
	if w.Code != 400 || chamou {
		t.Fatal("aceitou confirmação adulterada")
	}
}
func TestLixeiraNovaMensagemExigeConfirmacao(t *testing.T) {
	s := servidorFluxo(t)
	ids := emailsDescartaveis(t, s, 1)
	s.db.Exec(`UPDATE config SET valor='true' WHERE chave='imap.lixeira_ativa'`)
	conf := chama(t, s, "POST", "/triagem/lixeira/confirmar", url.Values{"id": ids}, false).Body.String()
	r, err := s.db.Exec(`INSERT INTO email(pasta,uidvalidity,uid,data,sincronizado_em) VALUES('INBOX',7,999,'2026-11-14T10:00:00Z','x')`)
	if err != nil {
		t.Fatal(err)
	}
	eid, _ := r.LastInsertId()
	s.db.Exec(`INSERT INTO item_email(item_id,email_id) VALUES(?,?)`, ids[0], eid)
	chamou := false
	s.moverLixeira = func(context.Context, []int64, string) (*imap.Resultado, error) {
		chamou = true
		return &imap.Resultado{}, nil
	}
	w := chama(t, s, "POST", "/triagem/lixeira/mover", url.Values{"id": ids, "confirmo": {"1"}, "lote": {tokenLote(t, conf)}}, false)
	if w.Code != 409 || chamou {
		t.Fatalf("mensagem não revisada: %d executou=%t", w.Code, chamou)
	}
}

func TestLixeiraJSONContaMensagensEExecutaSoComAceite(t *testing.T) {
	s := servidorFluxo(t)
	ids := emailsDescartaveis(t, s, 1)
	s.db.Exec(`UPDATE config SET valor='true' WHERE chave='imap.lixeira_ativa'`)
	r, err := s.db.Exec(`INSERT INTO email(pasta,uidvalidity,uid,data,sincronizado_em) VALUES ('INBOX',7,999,'2026-11-14T10:00:00Z','x')`)
	if err != nil {
		t.Fatal(err)
	}
	eid, _ := r.LastInsertId()
	s.db.Exec(`INSERT INTO item_email(item_id,email_id) VALUES (?,?)`, ids[0], eid)
	chamadas := 0
	s.moverLixeira = func(context.Context, []int64, string) (*imap.Resultado, error) {
		chamadas++
		return &imap.Resultado{Movidos: 2, Itens: 1, Destino: "INBOX/Lixeira"}, nil
	}
	pedir := func(alvo string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", alvo, strings.NewReader(form.Encode()))
		req.Host = "127.0.0.1:7878"
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-CSRF-Token", s.csrf)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w
	}
	previa := pedir("/triagem/lixeira/confirmar", url.Values{"id": ids})
	var p previaLixeira
	if err = json.Unmarshal(previa.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if previa.Code != 200 || p.Itens != 1 || p.Mensagens != 2 || chamadas != 0 || strings.Contains(previa.Body.String(), "<html") {
		t.Fatalf("prévia não é só dados: %d %s", previa.Code, previa.Body.String())
	}
	form := url.Values{"id": ids, "lote": {p.Lote}}
	if w := pedir("/triagem/lixeira/mover", form); w.Code != 400 || chamadas != 0 || !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		t.Fatal("executou sem aceite ou retornou outra tela", w.Code)
	}
	form.Set("confirmo", "1")
	w := pedir("/triagem/lixeira/mover", form)
	var res struct {
		Movidos int `json:"movidos"`
		Itens   int `json:"itens"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || res.Movidos != 2 || res.Itens != 1 || chamadas != 1 {
		t.Fatal(w.Code, w.Body.String(), chamadas)
	}
}
