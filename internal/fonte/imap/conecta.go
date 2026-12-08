package imap

import (
	"context"
	"fmt"
	"strings"

	gimap "github.com/emersion/go-imap/v2"

	"tars/internal/paineltrabalho"
)

const Webmail = "https://conecta.pr.gov.br/SOGo"

func Recentes(ctx context.Context, usuario, senha string) ([]paineltrabalho.Item, error) {
	return recentes(ctx, usuario, senha, discarContexto)
}

func recentes(ctx context.Context, usuario, senha string, discar func(context.Context, string, string) (*clienteReal, error)) ([]paineltrabalho.Item, error) {
	cl, err := discar(ctx, usuario, senha)
	if err != nil {
		return nil, err
	}
	defer cl.Interromper()
	parar := context.AfterFunc(ctx, func() { _ = cl.Interromper() })
	defer parar()
	caixa, err := cl.c.Select("INBOX", &gimap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, err
	}
	if caixa.NumMessages == 0 {
		return nil, nil
	}
	var seq gimap.SeqSet
	inicio := uint32(1)
	if caixa.NumMessages > 200 {
		inicio = caixa.NumMessages - 199
	}
	seq.AddRange(inicio, caixa.NumMessages)
	mensagens, err := cl.c.Fetch(seq, &gimap.FetchOptions{UID: true, Envelope: true, InternalDate: true}).Collect()
	if err != nil {
		return nil, err
	}
	itens := make([]paineltrabalho.Item, 0, len(mensagens))
	for _, m := range mensagens {
		if m.UID == 0 || m.Envelope == nil {
			continue
		}
		e := m.Envelope
		titulo := strings.TrimSpace(e.Subject)
		if titulo == "" {
			titulo = "E-mail sem assunto"
		}
		var remetentes []string
		for _, a := range e.From {
			nome := a.Name
			if nome == "" {
				nome = a.Addr()
			}
			if nome != "" {
				remetentes = append(remetentes, nome)
			}
		}
		ocorrido := m.InternalDate
		if ocorrido.IsZero() {
			ocorrido = e.Date
		}
		var data int64
		if !ocorrido.IsZero() {
			data = ocorrido.UnixMilli()
		}
		itens = append(itens, paineltrabalho.Item{
			Referencia: fmt.Sprintf("%s/INBOX/%d/%d", usuario, caixa.UIDValidity, m.UID),
			Titulo:     titulo, Detalhe: strings.Join(remetentes, ", "), Link: Webmail, Ocorrido: data,
		})
	}
	return itens, nil
}
