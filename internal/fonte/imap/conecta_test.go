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

func TestRecentesLeApenasMetadadosEmModoSomenteLeitura(t *testing.T) {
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
			return `* 205 FETCH (UID 9001 INTERNALDATE "07-Dec-2026 10:03:05 +0000" ENVELOPE ("Mon, 7 Dec 2026 09:00:00 +0000" NIL ((NIL NIL "remetente" "example.test")) NIL NIL NIL NIL NIL NIL "<teste@example.test>"))` + "\r\n" + ok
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
	for len(comandos) > 0 {
		c := <-comandos
		if strings.Contains(c, "BODY") || strings.Contains(c, "STORE") || strings.HasPrefix(c, "SELECT ") {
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
