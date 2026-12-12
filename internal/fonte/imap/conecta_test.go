package imap

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func servidor(t *testing.T, saudacao string, responder func(string, string) string) (string, *tls.Config) {
	t.Helper()
	cert := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	cert.Close()
	conf := cert.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	conf.ServerName = "example.com"
	l, err := tls.Listen("tcp", "127.0.0.1:0", cert.TLS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	fim := make(chan struct{})
	go func() {
		defer close(fim)
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = fmt.Fprintf(c, "%s\r\n", saudacao)
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			tag, comando, _ := strings.Cut(sc.Text(), " ")
			r := responder(tag, comando)
			if r == "" {
				return
			}
			_, _ = fmt.Fprint(c, r)
		}
	}()
	t.Cleanup(func() { l.Close(); <-fim })
	return l.Addr().String(), conf
}

func TestRecentesLeEnvelopeEPreviaEmModoSomenteLeitura(t *testing.T) {
	comandos := make(chan string, 20)
	addr, tlsConfig := servidor(t, "* OK IMAP fictício", func(tag, cmd string) string {
		comandos <- cmd
		ok := tag + " OK concluído\r\n"
		switch {
		case cmd == "CAPABILITY":
			return "* CAPABILITY IMAP4rev1\r\n" + ok
		case strings.HasPrefix(cmd, "LOGIN "):
			return ok
		case strings.HasPrefix(cmd, "EXAMINE "):
			return "* 205 EXISTS\r\n* OK [UIDVALIDITY 77] validade\r\n" + tag + " OK [READ-ONLY] selecionada\r\n"
		case strings.HasPrefix(cmd, "FETCH 6:205 "):
			corpo := "Content-Type: text/plain; charset=UTF-8\r\nPrecedence: bulk\r\nList-Unsubscribe: <mailto:lista@example.test>\r\n\r\nOlá, Pessoa Teste. Confira o inventário."
			env := `("Mon, 7 Dec 2026 09:00:00 +0000" NIL ((NIL NIL "remetente" "example.test")) NIL NIL ((NIL NIL "destino" "example.test")) ((NIL NIL "copia" "example.test")) NIL NIL "<teste@example.test>")`
			return fmt.Sprintf("* 205 FETCH (UID 9001 INTERNALDATE \"07-Dec-2026 10:03:05 +0000\" ENVELOPE %s BODY[]<0> {%d}\r\n%s)\r\n", env, len(corpo), corpo) + ok
		default:
			return tag + " BAD operação inesperada\r\n"
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	d := func(ctx context.Context, u, s string) (*clienteReal, error) {
		return discarTLS(ctx, addr, tlsConfig, u, s)
	}
	itens, err := recentes(ctx, "login-teste", "senha-teste", d)
	if err != nil || len(itens) != 1 {
		t.Fatalf("itens=%+v erro=%v", itens, err)
	}
	i := itens[0]
	if i.Referencia != "login-teste/INBOX/77/9001" || i.Titulo != "E-mail sem assunto" || i.Detalhe != "remetente@example.test" ||
		i.Ocorrido != time.Date(2026, 12, 7, 10, 3, 5, 0, time.UTC).UnixMilli() {
		t.Fatalf("item inesperado: %+v", i)
	}
	if i.Email == nil || i.Email.Texto != "Olá, Pessoa Teste. Confira o inventário." || !i.Email.Ruido ||
		strings.Join(i.Email.Para, ",") != "destino@example.test" || strings.Join(i.Email.Cc, ",") != "copia@example.test" {
		t.Fatalf("prévia ou sinais divergentes: %+v", i.Email)
	}
	for len(comandos) > 0 {
		c := <-comandos
		if (strings.HasPrefix(c, "FETCH ") && !strings.Contains(c, "BODY.PEEK[]<0.16384>")) || strings.Contains(c, "STORE") || strings.HasPrefix(c, "SELECT ") {
			t.Errorf("comando incompatível com a leitura de metadados: %s", c)
		}
	}
}

func TestIMAPFalhaFechado(t *testing.T) {
	for _, c := range []struct {
		nome, saudacao, capacidade string
		login                      bool
	}{
		{"sem saudação", "mensagem inválida", "IMAP4rev1", true},
		{"pré autenticado", "* PREAUTH sessão prévia", "IMAP4rev1", true},
		{"sem protocolo", "* OK servidor", "UTF8=ACCEPT", true},
		{"login desativado", "* OK servidor", "IMAP4rev1 LOGINDISABLED", true},
		{"senha recusada", "* OK servidor", "IMAP4rev1", false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			addr, tc := servidor(t, c.saudacao, func(tag, cmd string) string {
				if cmd == "CAPABILITY" {
					return "* CAPABILITY " + c.capacidade + "\r\n" + tag + " OK capaz\r\n"
				}
				if c.login {
					return tag + " OK login\r\n"
				}
				return tag + " NO senha recusada\r\n"
			})
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			cl, err := discarTLS(ctx, addr, tc, "teste", "teste")
			if err == nil {
				cl.Interromper()
				t.Fatal("sessão indevida foi aberta")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := discarContexto(ctx, "teste", "teste"); err == nil {
		t.Fatal("contexto cancelado abriu conexão")
	}
	if _, err := recentes(ctx, "teste", "teste", func(context.Context, string, string) (*clienteReal, error) { return nil, errors.New("indisponível") }); err == nil {
		t.Fatal("falha na conexão foi ignorada")
	}
}

func TestPreviaConverteHTMLPreservaLimiteEIgnoraAnexo(t *testing.T) {
	texto, ruido := lerPrevia([]byte("Content-Type: text/html; charset=UTF-8\r\nX-Spam-Flag: YES\r\n\r\n<p>Mensagem</p><script>sigilo</script><div hidden>pixel</div><p>Teste</p>"))
	if texto != "Mensagem Teste" || !ruido {
		t.Fatalf("texto=%q ruído=%v", texto, ruido)
	}
	texto, _ = lerPrevia([]byte("Content-Type: text/plain; charset=UTF-8\r\nContent-Disposition: attachment; filename=test.txt\r\n\r\nNão extrair anexo."))
	if texto != "" {
		t.Fatalf("anexo processado: %q", texto)
	}
	texto, _ = lerPrevia([]byte("Content-Type: text/plain; charset=UTF-8\r\n\r\n" + strings.Repeat("a", 6000)))
	if len(texto) != 2500 {
		t.Fatalf("prévia fora do limite: %d", len(texto))
	}
}
