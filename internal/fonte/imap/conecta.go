package imap

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/PuerkitoBio/goquery"
	gimap "github.com/emersion/go-imap/v2"

	_ "github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"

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
	trecho := &gimap.FetchItemBodySection{Peek: true, Partial: &gimap.SectionPartial{Size: 16 << 10}}
	mensagens, err := cl.c.Fetch(seq, &gimap.FetchOptions{UID: true, Envelope: true, InternalDate: true, BodySection: []*gimap.FetchItemBodySection{trecho}}).Collect()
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
		texto, ruido := lerPrevia(m.FindBodySection(trecho))
		itens = append(itens, paineltrabalho.Item{
			Email:      &paineltrabalho.Correio{Texto: texto, Ruido: ruido, Para: enderecos(e.To), Cc: enderecos(e.Cc)},
			Referencia: fmt.Sprintf("%s/INBOX/%d/%d", usuario, caixa.UIDValidity, m.UID),
			Titulo:     titulo, Detalhe: strings.Join(remetentes, ", "), Link: Webmail, Ocorrido: data,
		})
	}
	return itens, nil
}

func enderecos(lista []gimap.Address) []string {
	var out []string
	for _, endereco := range lista {
		if addr := endereco.Addr(); addr != "" {
			out = append(out, addr)
		}
	}
	return out
}

// A leitura é parcial, em texto, sem carregar recursos remotos, renderizar HTML
// ou guardar anexos. Algumas mensagens só devolvem o envelope.
func lerPrevia(dados []byte) (string, bool) {
	r, _ := mail.CreateReader(bytes.NewReader(dados))
	if r == nil {
		return "", false
	}
	defer r.Close()
	spam := strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Spam-Flag")), "yes") ||
		strings.HasPrefix(strings.ToLower(r.Header.Get("X-Spam-Status")), "yes")
	precedencia := strings.ToLower(strings.TrimSpace(r.Header.Get("Precedence")))
	ruido := spam || (r.Header.Get("List-Unsubscribe") != "" && (precedencia == "bulk" || precedencia == "list"))
	var texto string
	for range 24 {
		p, _ := r.NextPart()
		if p == nil {
			break
		}
		h, ok := p.Header.(*mail.InlineHeader)
		if !ok {
			continue
		}
		tipo, _, _ := h.ContentType()
		if tipo != "text/plain" && tipo != "text/html" {
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(p.Body, 8<<10))
		if tipo == "text/plain" {
			return limitarPrevia(string(raw)), ruido
		}
		if doc, err := goquery.NewDocumentFromReader(bytes.NewReader(raw)); err == nil {
			doc.Find("head, script, style, iframe, noscript, template, [hidden]").Remove()
			doc.Find("br, p, div, li, tr").AfterHtml(" ")
			texto = doc.Text()
		}
	}
	return limitarPrevia(texto), ruido
}

func limitarPrevia(texto string) string {
	lista := []rune(strings.Join(strings.Fields(texto), " "))
	return string(lista[:min(len(lista), 2500)])
}
