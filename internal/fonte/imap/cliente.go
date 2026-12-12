package imap

import (
	"context"
	"crypto/tls"
	"fmt"
	"mime"
	"net"
	"time"

	gimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"
)

// O manual do Conecta, seção 8.2.1.1, mantém o servidor IMAP do Expresso.
const (
	HostExpresso  = "expresso.pr.gov.br"
	PortaExpresso = "993"
)

type clienteReal struct {
	c *imapclient.Client
}

func discarContexto(ctx context.Context, usuario, senha string) (*clienteReal, error) {
	return discarTLS(ctx, net.JoinHostPort(HostExpresso, PortaExpresso),
		&tls.Config{ServerName: HostExpresso, MinVersion: tls.VersionTLS12}, usuario, senha)
}

func discarTLS(ctx context.Context, endereco string, tlsConfig *tls.Config, usuario, senha string) (*clienteReal, error) {
	dec := &mime.WordDecoder{CharsetReader: charset.Reader}
	opcoes := &imapclient.Options{
		WordDecoder: dec,
		Dialer:      &net.Dialer{Timeout: 30 * time.Second},
		TLSConfig:   tlsConfig,
	}
	d := tls.Dialer{NetDialer: opcoes.Dialer, Config: opcoes.TLSConfig}
	conn, err := d.DialContext(ctx, "tcp", endereco)
	if err != nil {
		return nil, fmt.Errorf("conectar: %w", err)
	}
	c := imapclient.New(conn, opcoes)
	parar := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer parar()
	fechar := func() { c.Close() }
	if err := c.WaitGreeting(); err != nil {
		fechar()
		return nil, fmt.Errorf("greeting: %w", err)
	}
	if c.State() != gimap.ConnStateNotAuthenticated {
		fechar()
		return nil, fmt.Errorf("estado inesperado antes do login")
	}
	caps, err := c.Capability().Wait()
	if err != nil {
		fechar()
		return nil, fmt.Errorf("capabilities: %w", err)
	}
	if !caps.Has(gimap.CapIMAP4rev1) && !caps.Has(gimap.CapIMAP4rev2) {
		fechar()
		return nil, fmt.Errorf("servidor sem IMAP4rev1/IMAP4rev2")
	}
	if caps.Has(gimap.CapLoginDisabled) {
		fechar()
		return nil, fmt.Errorf("servidor recusou login (LOGINDISABLED)")
	}
	if err := c.Login(usuario, senha).Wait(); err != nil {
		fechar()
		return nil, fmt.Errorf("login: %w", err)
	}
	if _, err := c.Capability().Wait(); err != nil {
		fechar()
		return nil, fmt.Errorf("capabilities: %w", err)
	}
	return &clienteReal{c: c}, nil
}

// Interromper fecha o transporte sem esperar um LOGOUT durante o encerramento.
func (cl *clienteReal) Interromper() error { return cl.c.Close() }
