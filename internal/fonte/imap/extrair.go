package imap

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
)

var _ = charset.Reader

type Campos struct {
	De, DeEndereco string
	Para, CC       string
	Assunto        string
	MessageID      string
	InReplyTo      string
	Referencias    string
	Data           time.Time
	Corpo          string
	Tamanho        int64
}

func decodificar(v string) string {
	dec := new(mime.WordDecoder)
	dec.CharsetReader = charset.Reader
	s, err := dec.DecodeHeader(v)
	if err != nil {
		return v
	}
	return s
}

type cabecalho struct {
	de, para, cc, assunto, messageID, inReplyTo, referencias, data string
}

func lerCabecalho(bruto []byte) cabecalho {
	var c cabecalho
	texto := string(bruto)
	linhas := strings.Split(texto, "\n")
	atual := ""
	valor := func() *string {
		switch atual {
		case "from":
			return &c.de
		case "to":
			return &c.para
		case "cc":
			return &c.cc
		case "subject":
			return &c.assunto
		case "message-id":
			return &c.messageID
		case "in-reply-to":
			return &c.inReplyTo
		case "references":
			return &c.referencias
		case "date":
			return &c.data
		}
		return nil
	}
	for _, ln := range linhas {
		ln = strings.TrimRight(ln, "\r")
		if ln == "" {
			break
		}
		if (ln[0] == ' ' || ln[0] == '\t') && atual != "" {
			if p := valor(); p != nil {
				*p += " " + strings.TrimSpace(ln)
			}
			continue
		}
		i := strings.Index(ln, ":")
		if i < 0 {
			continue
		}
		atual = strings.ToLower(strings.TrimSpace(ln[:i]))
		if p := valor(); p != nil {
			*p = strings.TrimSpace(ln[i+1:])
		}
	}
	return c
}

func formatarEndereco(nome, endereco string) string {
	endereco = strings.TrimSpace(endereco)
	nome = strings.TrimSpace(nome)
	if nome == "" {
		return endereco
	}
	return fmt.Sprintf("%s <%s>", nome, endereco)
}

func Extrair(bruto []byte, tamanho int64, internalDate time.Time) Campos {
	var c Campos
	c.Tamanho = tamanho
	h := lerCabecalho(bruto)
	c.Assunto = decodificar(h.assunto)
	c.MessageID = strings.Trim(h.messageID, " \t<>")
	c.InReplyTo = strings.Trim(h.inReplyTo, " \t<>")
	refs := strings.Fields(h.referencias)
	for i, r := range refs {
		refs[i] = strings.Trim(r, "<>")
	}
	c.Referencias = strings.Join(refs, " ")
	if dt, err := parseData(h.data); err == nil {
		c.Data = dt.UTC()
	} else {
		c.Data = internalDate.UTC()
	}
	mr, err := mail.CreateReader(bytes.NewReader(bruto))
	if err != nil {
		c.Corpo = ""
	} else {
		c.De, c.DeEndereco, c.Para, c.CC = extrairEnderecos(mr.Header)
		texto, html := extrairCorpos(mr)
		if texto != "" {
			c.Corpo = texto
		} else if html != "" {
			c.Corpo = htmlParaTexto(html)
		}
	}
	c.Corpo = cortar(c.Corpo, 200000)
	return c
}

func parseData(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, fmt.Errorf("sem data")
	}
	layouts := []string{
		time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822,
		"Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST",
		"2 Jan 2006 15:04:05 -0700",
	}
	var ultimo error
	for _, l := range layouts {
		if t, err := time.Parse(l, v); err == nil {
			return t, nil
		} else {
			ultimo = err
		}
	}
	return time.Time{}, ultimo
}

func extrairEnderecos(h mail.Header) (de, deEnd, para, cc string) {
	if l, err := h.AddressList("From"); err == nil && len(l) > 0 {
		a := l[0]
		deEnd = strings.ToLower(strings.TrimSpace(a.Address))
		de = formatarEndereco(decodificar(a.Name), a.Address)
	}
	if l, err := h.AddressList("To"); err == nil {
		var partes []string
		for _, a := range l {
			partes = append(partes, formatarEndereco(decodificar(a.Name), a.Address))
		}
		para = strings.Join(partes, ", ")
	}
	if l, err := h.AddressList("Cc"); err == nil {
		var partes []string
		for _, a := range l {
			partes = append(partes, formatarEndereco(decodificar(a.Name), a.Address))
		}
		cc = strings.Join(partes, ", ")
	}
	return de, deEnd, para, cc
}

func extrairCorpos(mr *mail.Reader) (texto, html string) {
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			return texto, html
		}
		if err != nil {
			return texto, html
		}
		h, ok := p.Header.(*mail.InlineHeader)
		if !ok {
			io.Copy(io.Discard, p.Body)
			continue
		}
		if ehAnexo(h) {
			io.Copy(io.Discard, p.Body)
			continue
		}
		ct, _, _ := h.ContentType()
		ct = strings.ToLower(ct)
		b, err := io.ReadAll(p.Body)
		if err != nil {
			continue
		}
		if strings.Contains(ct, "text/plain") {
			if texto == "" {
				texto = string(b)
			}
		} else if strings.Contains(ct, "text/html") {
			if html == "" {
				html = string(b)
			}
		} else if ct == "" && texto == "" {
			texto = string(b)
		}
	}
}

func ehAnexo(h *mail.InlineHeader) bool {
	if disp, params, _ := h.ContentDisposition(); disp != "" || len(params) > 0 {
		if strings.EqualFold(strings.TrimSpace(disp), "attachment") {
			return true
		}
		if fn := strings.TrimSpace(params["filename"]); fn != "" {
			return true
		}
	}
	if ct, params, _ := h.ContentType(); ct != "" {
		ct = strings.ToLower(strings.TrimSpace(ct))
		if ct != "text/plain" && ct != "text/html" {
			return true
		}
		if fn := strings.TrimSpace(params["name"]); fn != "" {
			return true
		}
	}
	return false
}

func htmlParaTexto(s string) string {
	var b strings.Builder
	dentro := false
	for _, r := range s {
		switch {
		case r == '<':
			dentro = true
			b.WriteRune(' ')
		case r == '>':
			dentro = false
			b.WriteRune(' ')
		default:
			if !dentro {
				b.WriteRune(r)
			}
		}
	}
	t := b.String()
	t = strings.ReplaceAll(t, "&amp;", "&")
	t = strings.ReplaceAll(t, "&lt;", "<")
	t = strings.ReplaceAll(t, "&gt;", ">")
	t = strings.ReplaceAll(t, "&quot;", `"`)
	t = strings.ReplaceAll(t, "&#39;", "'")
	t = strings.ReplaceAll(t, "&nbsp;", " ")
	palavras := strings.Fields(t)
	return strings.Join(palavras, " ")
}

func cortar(s string, max int) string {
	if len(s) <= max {
		return s
	}
	i := 0
	for i < len(s) && i < max {
		_, tam := utf8.DecodeRuneInString(s[i:])
		if i+tam > max {
			break
		}
		i += tam
	}
	if i == 0 {
		return ""
	}
	return s[:i]
}
