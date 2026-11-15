package web

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

// Com a IA desligada o painel diz como ligar e nada sai do PC.
func TestAssistenteSemIA(t *testing.T) {
	s := servidorFluxo(t)
	if b := chama(t, s, "GET", "/assistente", nil, true).Body.String(); !strings.Contains(b, "A IA está desligada") || !strings.Contains(b, "Peça qualquer coisa") {
		t.Fatalf("painel sem IA: %s", b)
	}
	b := chama(t, s, "POST", "/assistente", url.Values{"texto": {"o que vence hoje?"}}, true).Body.String()
	if !strings.Contains(b, "A IA está desligada. Ligue em Configuração") {
		t.Fatalf("envio sem IA: %s", b)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM conversa_msg`).Scan(&n)
	if n != 0 {
		t.Fatal("com a IA desligada nenhuma mensagem é guardada como enviada")
	}
}

// O arquivo vai para a Biblioteca sem chamar a IA e aparece na conversa.
func TestArquivoNoAssistenteVaiParaBiblioteca(t *testing.T) {
	s := servidorFluxo(t)
	s.UsarBiblioteca(t.TempDir())
	var corpo bytes.Buffer
	mw := multipart.NewWriter(&corpo)
	fw, _ := mw.CreateFormFile("arquivo", "plano-de-acao.md")
	io.WriteString(fw, "# Plano\n\n- Levantar requisitos\n- Montar protótipo\n")
	mw.Close()
	r := httptest.NewRequest("POST", "/assistente/arquivo", &corpo)
	r.Host = "127.0.0.1:7878"
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("X-CSRF-Token", s.csrf)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "plano-de-acao") {
		t.Fatalf("arquivo = %d %s", w.Code, w.Body.String())
	}
	var docs, msgs, chamadas int
	s.db.QueryRow(`SELECT COUNT(*) FROM documento`).Scan(&docs)
	s.db.QueryRow(`SELECT COUNT(*) FROM conversa_msg WHERE documento_id IS NOT NULL`).Scan(&msgs)
	s.db.QueryRow(`SELECT COUNT(*) FROM chamada_ia`).Scan(&chamadas)
	if docs != 1 || msgs != 1 || chamadas != 0 {
		t.Fatalf("documentos %d, mensagens com anexo %d, chamadas à IA %d", docs, msgs, chamadas)
	}
}

// A conversa vira plano; aprovar no painel executa e devolve a conversa.
func TestAssistenteConversaEAprova(t *testing.T) {
	amanha := time.Now().In(dados.Local()).AddDate(0, 0, 1).Format("2006-01-02")
	s := servidorIA(t, scriptado(
		chamadasJSON(`delegar|{"item_id":1,"quem":"Ana","cobrar_em":"`+amanha+`"}`),
		`{"choices":[{"message":{"content":"Proponho delegar para a Ana."}}],"usage":{"cost":0.0002}}`,
	))
	ligarIAForte(s)
	criarItens(t, s, 1, "chamado")
	b := chama(t, s, "POST", "/assistente", url.Values{"texto": {"delegue isto para a Ana"}, "item": {"1"}, "rota": {"/triagem"}}, true).Body.String()
	for _, quer := range []string{"delegue isto para a Ana", "Proponho delegar para a Ana.", "Delegar “", "a Ana, cobrar em " + amanha, "Aprovar as marcadas"} {
		if !strings.Contains(b, quer) {
			t.Errorf("conversa sem %q", quer)
		}
	}
	var estado string
	s.db.QueryRow(`SELECT estado FROM item WHERE id = 1`).Scan(&estado)
	if estado == "aguardando" {
		t.Fatal("a IA não executa nada antes da aprovação")
	}
	var acao int64
	s.db.QueryRow(`SELECT id FROM plano_acao`).Scan(&acao)
	b = chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {fmt.Sprint(acao)}, "volta": {"assistente"}}, true).Body.String()
	if !strings.Contains(b, `id="assist-msgs"`) || !strings.Contains(b, "Delegado a Ana") {
		t.Fatalf("depois de aprovar: %s", b)
	}
	var quem string
	s.db.QueryRow(`SELECT estado, aguardando_quem FROM item WHERE id = 1`).Scan(&estado, &quem)
	if estado != "aguardando" || quem != "Ana" {
		t.Fatalf("item depois de aprovar: %s %s", estado, quem)
	}
}
