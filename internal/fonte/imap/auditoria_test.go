package imap

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"
)

func TestAuditoriaCorpoIMAPLimitaBytesRecebidos(t *testing.T) {
	for _, tc := range []struct {
		nome, secao, conclusao string
		tamanho                int
		anunciado              uint32
		querErro               bool
	}{
		{"no limite", "", "OK", tamanhoMaxCorpo, 1, false},
		{"corpo excessivo", "", "OK", tamanhoMaxCorpo + 1, 1, true},
		{"cabecalho excessivo", "HEADER", "OK", tamanhoMaxCorpo + 1, 0, true},
		{"FETCH recusado depois do literal", "", "NO", 12, 1, true},
	} {
		t.Run(tc.nome, func(t *testing.T) {
			// net.Pipe usa memória; nenhum socket ou servidor real é necessário.
			servidor, cliente := net.Pipe()
			defer servidor.Close()
			defer cliente.Close()
			servidor.SetDeadline(time.Now().Add(5 * time.Second))
			cliente.SetDeadline(time.Now().Add(5 * time.Second))
			fim := make(chan error, 1)
			go func() {
				if _, err := io.WriteString(servidor, "* OK [CAPABILITY IMAP4rev1] pronto\r\n"); err != nil {
					fim <- err
					return
				}
				linha, err := bufio.NewReader(servidor).ReadString('\n')
				if err != nil {
					fim <- err
					return
				}
				if !strings.Contains(linha, "BODY.PEEK["+tc.secao+"]") {
					fim <- fmt.Errorf("FETCH alterou a leitura: %q", linha)
					return
				}
				_, err = fmt.Fprintf(servidor, "* 1 FETCH (UID 7 BODY[%s] {%d}\r\n%s)\r\n%s %s fetch\r\n", tc.secao, tc.tamanho, strings.Repeat("x", tc.tamanho), strings.Fields(linha)[0], tc.conclusao)
				fim <- err
			}()
			c := &clienteReal{c: imapclient.New(cliente, nil)}
			defer c.c.Close()
			b, err := c.BuscarCorpo("INBOX", 7, tc.anunciado) // tamanho anunciado não é confiável
			if tc.querErro {
				if err == nil || len(b) != 0 {
					t.Errorf("FETCH inválido aceito: bytes=%d erro=%v", len(b), err)
				}
			} else if err != nil || len(b) != tc.tamanho {
				t.Errorf("literal no limite recusado: bytes=%d erro=%v", len(b), err)
			}
			if err := <-fim; err != nil {
				t.Fatal(err)
			}
		})
	}
}
