package web

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"tars/internal/dados"
	"tars/internal/fonte/imap"
)

func revisaoEmailTeste(t *testing.T) (*Servidor, int64) {
	t.Helper()
	s := servidorFluxo(t)
	ids := emailsDescartaveis(t, s, 2)
	var id int64
	fmt.Sscan(ids[0], &id)
	if err := dados.GravarConfig(s.db, map[string]string{"imap.lixeira_ativa": "true"}); err != nil {
		t.Fatal(err)
	}
	s.db.Exec(`UPDATE email SET corpo_texto='<script>alert(1)</script> Mensagem fictícia.',flags='\Flagged' WHERE id IN (SELECT email_id FROM item_email WHERE item_id=?)`, id)
	return s, id
}
func acaoRevisaoTeste(t *testing.T, s *Servidor, id int64, acao, token, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	f := url.Values{"lote": {token}}
	r := httptest.NewRequest("POST", fmt.Sprintf("/triagem/%d/email/%s", id, acao), strings.NewReader(f.Encode()))
	r.Host = "127.0.0.1:7878"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	r.Header.Set("X-CSRF-Token", csrf)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}
func tokenRevisaoTeste(t *testing.T, s *Servidor, id int64, acao string) string {
	t.Helper()
	d, err := s.dadosRevisaoTriagem(id, "/triagem")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range d["AcoesEmail"].([]acaoEmailVisao) {
		if a.Chave == acao {
			return a.Lote
		}
	}
	t.Fatal("ação ausente", acao)
	return ""
}
func TestRevisaoAbrePrimeiroENaoAlteraEmail(t *testing.T) {
	s, id := revisaoEmailTeste(t)
	s.moverLixeira = func(context.Context, []int64, string) (*imap.Resultado, error) {
		t.Fatal("MOVE na leitura")
		return nil, nil
	}
	s.organizarEmail = func(context.Context, []int64, string, string) (*imap.Resultado, error) {
		t.Fatal("organização na leitura")
		return nil, nil
	}
	w := chama(t, s, "GET", "/triagem", nil, false)
	if w.Code != 200 || strings.Count(w.Body.String(), `name="triagem-revisao" open`) != 1 {
		t.Fatal("primeiro item não veio expandido", w.Code)
	}
	w = chama(t, s, "GET", fmt.Sprintf("/triagem/%d/revisao", id), nil, false)
	for _, quer := range []string{"Prévia da mensagem", "Arquivar", "Apagar", "Spam", "&lt;script&gt;alert(1)&lt;/script&gt;"} {
		if !strings.Contains(w.Body.String(), quer) {
			t.Fatal("prévia incompleta", quer)
		}
	}
	if strings.Contains(w.Body.String(), "<script>alert(1)</script>") {
		t.Fatal("e-mail não escapado")
	}
	var flags, estado string
	s.db.QueryRow(`SELECT flags FROM email WHERE id IN (SELECT email_id FROM item_email WHERE item_id=?)`, id).Scan(&flags)
	s.db.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado)
	if flags != `\Flagged` || estado != "novo" {
		t.Fatal("ler alterou estado", flags, estado)
	}
}
func TestRevisaoAcaoVinculaFinalidadeDestinoEMensagens(t *testing.T) {
	s, id := revisaoEmailTeste(t)
	chamadas := 0
	s.organizarEmail = func(ctx context.Context, ids []int64, assinatura, acao string) (*imap.Resultado, error) {
		chamadas++
		if len(ids) != 1 || ids[0] != id || acao != "arquivar" || len(assinatura) != 64 {
			t.Fatal(ids, acao, assinatura)
		}
		return &imap.Resultado{Movidos: 1, Itens: 1}, nil
	}
	token := tokenRevisaoTeste(t, s, id, "arquivar")
	if w := acaoRevisaoTeste(t, s, id, "spam", token, s.csrf); w.Code != 400 || chamadas != 0 {
		t.Fatal("trocou finalidade")
	}
	dados.GravarConfig(s.db, map[string]string{"imap.arquivo": "Outra pasta"})
	if w := acaoRevisaoTeste(t, s, id, "arquivar", token, s.csrf); w.Code != 400 || chamadas != 0 {
		t.Fatal("trocou destino")
	}
	dados.GravarConfig(s.db, map[string]string{"imap.arquivo": "INBOX/Arquivo Geral"})
	s.db.Exec(`UPDATE email SET uid=uid+100 WHERE id IN(SELECT email_id FROM item_email WHERE item_id=?)`, id)
	if w := acaoRevisaoTeste(t, s, id, "arquivar", token, s.csrf); w.Code != 409 || chamadas != 0 {
		t.Fatal("trocou identidades")
	}
	token = tokenRevisaoTeste(t, s, id, "arquivar")
	if w := acaoRevisaoTeste(t, s, id, "arquivar", token, s.csrf); w.Code != 200 || chamadas != 1 {
		t.Fatal(w.Code, w.Body.String(), chamadas)
	}
}
func TestRevisaoExigeLoginCSRFLiberacaoEForaDoFoco(t *testing.T) {
	s, id := revisaoEmailTeste(t)
	token := tokenRevisaoTeste(t, s, id, "arquivar")
	chamou := false
	s.organizarEmail = func(context.Context, []int64, string, string) (*imap.Resultado, error) {
		chamou = true
		return &imap.Resultado{}, nil
	}
	if w := acaoRevisaoTeste(t, s, id, "arquivar", token, ""); w.Code != 403 {
		t.Fatal("sem CSRF", w.Code)
	}
	s.exigirLogin = true
	if w := acaoRevisaoTeste(t, s, id, "arquivar", token, s.csrf); w.Code != 401 {
		t.Fatal("sem login", w.Code)
	}
	s.exigirLogin = false
	dados.GravarConfig(s.db, map[string]string{"imap.lixeira_ativa": "false"})
	if w := acaoRevisaoTeste(t, s, id, "arquivar", token, s.csrf); w.Code != 400 {
		t.Fatal("sem liberação", w.Code)
	}
	dados.GravarConfig(s.db, map[string]string{"imap.lixeira_ativa": "true"})
	s.db.Exec(`UPDATE item SET estado='no_foco' WHERE id=?`, id)
	if w := acaoRevisaoTeste(t, s, id, "arquivar", token, s.csrf); w.Code != 409 {
		t.Fatal("no foco do dia", w.Code)
	}
	if chamou {
		t.Fatal("executou sem autorização ou com escolha pendente")
	}
}

func TestRevisaoResumoIAUmaVezMantemSugestoes(t *testing.T) {
	s, id := revisaoEmailTeste(t)
	_, err := s.db.Exec(`UPDATE sugestao SET resumo='Resumo sintético único da IA',descartavel=1 WHERE item_id=?`, id)
	if err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "GET", fmt.Sprintf("/triagem/%d/revisao", id), nil, false)
	if w.Code != 200 || strings.Count(w.Body.String(), "Resumo sintético único da IA") != 1 || !strings.Contains(w.Body.String(), "IA: parece descartável") {
		t.Fatal("resumo repetido ou sugestões perdidas", w.Code, w.Body.String())
	}
}
