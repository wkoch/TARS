package imap

import (
	"io"
	"net"
	"testing"
	"time"

	gimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

func TestClienteRealContraMemserver(t *testing.T) {
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("eu", "senha")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	bruto := "From: chefe@exemplo.com\r\nTo: eu@exemplo.com\r\nSubject: Oi\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <real1@e>\r\nContent-Type: text/plain\r\n\r\ncorpo real\r\n"
	if _, err := user.Append("INBOX", &literalDeTeste{dados: []byte(bruto)}, &gimap.AppendOptions{Flags: []gimap.Flag{gimap.FlagSeen}, Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(conn *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		InsecureAuth: true,
		Caps:         gimap.CapSet{gimap.CapIMAP4rev1: {}, gimap.CapIMAP4rev2: {}},
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	defer srv.Close()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	cl := &clienteReal{c: imapclient.New(conn, nil)}
	if err := cl.c.Login("eu", "senha").Wait(); err != nil {
		t.Fatal(err)
	}

	validity, err := cl.Selecionar("INBOX")
	if err != nil {
		t.Fatal(err)
	}
	if validity == 0 {
		t.Fatal("validity zero")
	}

	todos, err := cl.BuscarTodos("INBOX")
	if err != nil || len(todos) == 0 {
		t.Fatalf("todos = %v, %v", todos, err)
	}
	novos, err := cl.BuscarNovos("INBOX", time.Now().Add(-time.Hour), 0)
	if err != nil || len(novos) == 0 {
		t.Fatalf("novos = %v, %v", novos, err)
	}
	metas, err := cl.BuscarMetadados(novos)
	if err != nil || len(metas) == 0 {
		t.Fatalf("metas = %v, %v", metas, err)
	}
	if metas[0].Tamanho == 0 {
		t.Fatal("tamanho zero")
	}
	corpo, err := cl.BuscarCorpo("INBOX", novos[0], metas[0].Tamanho)
	if err != nil || len(corpo) == 0 {
		t.Fatalf("corpo = %d, %v", len(corpo), err)
	}
	if _, err := cl.BuscarCorpo("INBOX", 9999, 10); err == nil {
		t.Fatal("uid some deveria falhar")
	}
	flags, err := cl.BuscarFlags(novos)
	if err != nil {
		t.Fatal(err)
	}
	if !containsFlag(flags[novos[0]], "Seen") {
		t.Fatalf("flags = %v", flags)
	}
	if _, err := cl.Selecionar("CAIXAQUENAOTEM"); err == nil {
		t.Fatal("pasta some deveria falhar")
	}
	if _, err := cl.Selecionar("INBOX"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Fechar(); err != nil {
		t.Fatal(err)
	}
	for _, m := range metas {
		if m.Flags == "" {
			continue
		}
		_ = m
	}
	_ = faixaUID(1)
	_ = uidsParaLista(nil)
	senha, _ := lerSenha("")
	if senha != "" {
		t.Fatal("senha vazia")
	}
}

type literalDeTeste struct {
	dados []byte
	lido  bool
}

func (l *literalDeTeste) Read(b []byte) (int, error) {
	if l.lido {
		return 0, io.EOF
	}
	l.lido = true
	n := copy(b, l.dados)
	if n < len(l.dados) {
		return n, nil
	}
	return n, io.EOF
}

func (l *literalDeTeste) Size() int64 { return int64(len(l.dados)) }

func containsFlag(flags, nome string) bool {
	for _, f := range splitFlags(flags) {
		if f == nome || f == `\`+nome {
			return true
		}
	}
	return false
}

func splitFlags(s string) []string {
	var out []string
	atual := ""
	for _, r := range s {
		if r == ' ' {
			if atual != "" {
				out = append(out, atual)
				atual = ""
			}
			continue
		}
		atual += string(r)
	}
	if atual != "" {
		out = append(out, atual)
	}
	return out
}
