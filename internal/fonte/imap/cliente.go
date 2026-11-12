package imap

import (
	"fmt"
	"io"
	"mime"
	"strconv"
	"strings"
	"time"

	gimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"

	"tars/internal/segredo"
)

func lerSenha(usuario string) (string, error) {
	return segredo.LerImap(usuario)
}

type clienteReal struct {
	c *imapclient.Client
}

func discar(cfg map[string]string, senha string) (*clienteReal, error) {
	dec := &mime.WordDecoder{CharsetReader: charset.Reader}
	opcoes := &imapclient.Options{WordDecoder: dec}
	endereco := cfg["imap.host"] + ":" + cfg["imap.porta"]
	var c *imapclient.Client
	var err error
	if cfg["imap.tls"] == "starttls" {
		c, err = imapclient.DialStartTLS(endereco, opcoes)
	} else {
		c, err = imapclient.DialTLS(endereco, opcoes)
	}
	if err != nil {
		return nil, fmt.Errorf("conectar: %w", err)
	}
	if err := c.Login(cfg["imap.usuario"], senha).Wait(); err != nil {
		c.Close()
		return nil, fmt.Errorf("login: %w", err)
	}
	return &clienteReal{c: c}, nil
}

func (cl *clienteReal) Fechar() error {
	_ = cl.c.Logout().Wait()
	return cl.c.Close()
}

func (cl *clienteReal) Selecionar(pasta string) (uint32, error) {
	d, err := cl.c.Select(pasta, &gimap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return 0, fmt.Errorf("selecionar %s: %w", pasta, err)
	}
	return d.UIDValidity, nil
}

func (cl *clienteReal) BuscarNovos(pasta string, desde time.Time, aposUID uint32) ([]uint32, error) {
	criterio := &gimap.SearchCriteria{}
	if !desde.IsZero() {
		criterio.Since = desde
	}
	if aposUID > 0 {
		criterio.UID = append(criterio.UID, faixaUID(aposUID+1))
	}
	d, err := cl.c.UIDSearch(criterio, nil).Wait()
	if err != nil {
		return nil, err
	}
	todos := uidsParaLista(d)
	var out []uint32
	for _, u := range todos {
		if u > aposUID {
			out = append(out, u)
		}
	}
	return out, nil
}

func faixaUID(inicio uint32) gimap.UIDSet {
	var s gimap.UIDSet
	s.AddRange(gimap.UID(inicio), gimap.UID(0))
	return s
}

func (cl *clienteReal) BuscarTodos(pasta string) ([]uint32, error) {
	d, err := cl.c.UIDSearch(&gimap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return nil, err
	}
	return uidsParaLista(d), nil
}

func uidsParaLista(d *gimap.SearchData) []uint32 {
	if d == nil || d.All == nil {
		return nil
	}
	var out []uint32
	for _, u := range d.AllUIDs() {
		out = append(out, uint32(u))
	}
	return out
}

func (cl *clienteReal) BuscarMetadados(uids []uint32) ([]metaMsg, error) {
	conjunto := gimap.UIDSet{}
	for _, u := range uids {
		conjunto.AddNum(gimap.UID(u))
	}
	opcoes := &gimap.FetchOptions{UID: true, Flags: true, InternalDate: true, RFC822Size: true}
	cmd := cl.c.Fetch(conjunto, opcoes)
	defer cmd.Close()
	var out []metaMsg
	for {
		msg := cmd.Next()
		if msg == nil {
			break
		}
		buf, err := msg.Collect()
		if err != nil {
			continue
		}
		var fl []string
		for _, f := range buf.Flags {
			fl = append(fl, string(f))
		}
		out = append(out, metaMsg{
			UID:          uint32(buf.UID),
			Flags:        strings.Join(fl, " "),
			InternalDate: buf.InternalDate,
			Tamanho:      uint32(buf.RFC822Size),
		})
	}
	return out, cmd.Close()
}

func (cl *clienteReal) BuscarCorpo(pasta string, uid, tamanho uint32) ([]byte, error) {
	secao := &gimap.FetchItemBodySection{Peek: true}
	if tamanho == 0 {
		secao.Specifier = gimap.PartSpecifierHeader
	}
	opcoes := &gimap.FetchOptions{BodySection: []*gimap.FetchItemBodySection{secao}}
	cmd := cl.c.Fetch(gimap.UIDSetNum(gimap.UID(uid)), opcoes)
	defer cmd.Close()
	for {
		msg := cmd.Next()
		if msg == nil {
			break
		}
		for {
			item := msg.Next()
			if item == nil {
				break
			}
			if corpo, ok := item.(imapclient.FetchItemDataBodySection); ok {
				return io.ReadAll(corpo.Literal)
			}
		}
	}
	if err := cmd.Close(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("corpo não veio (uid %d)", uid)
}

func (cl *clienteReal) BuscarFlags(uids []uint32) (map[uint32]string, error) {
	conjunto := gimap.UIDSet{}
	for _, u := range uids {
		conjunto.AddNum(gimap.UID(u))
	}
	opcoes := &gimap.FetchOptions{UID: true, Flags: true}
	cmd := cl.c.Fetch(conjunto, opcoes)
	defer cmd.Close()
	out := map[uint32]string{}
	for {
		msg := cmd.Next()
		if msg == nil {
			break
		}
		buf, err := msg.Collect()
		if err != nil {
			continue
		}
		var fl []string
		for _, f := range buf.Flags {
			fl = append(fl, string(f))
		}
		out[uint32(buf.UID)] = strings.Join(fl, " ")
	}
	return out, cmd.Close()
}

func Testar(cfg map[string]string, senha string) (string, error) {
	cl, err := discar(cfg, senha)
	if err != nil {
		return "", err
	}
	defer cl.Fechar()
	var partes []string
	for _, pasta := range dividirPastas(cfg["imap.pastas"]) {
		d, err := cl.c.Status(pasta, &gimap.StatusOptions{NumMessages: true}).Wait()
		if err != nil {
			return "", fmt.Errorf("%s: %w", pasta, err)
		}
		n := uint32(0)
		if d.NumMessages != nil {
			n = *d.NumMessages
		}
		partes = append(partes, fmt.Sprintf("%s: %s mensagens", pasta, milhar(n)))
	}
	return strings.Join(partes, "; "), nil
}

func milhar(n uint32) string {
	s := strconv.FormatUint(uint64(n), 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	resto := len(s) % 3
	if resto > 0 {
		b.WriteString(s[:resto])
		b.WriteString(".")
	}
	for i := resto; i < len(s); i += 3 {
		b.WriteString(s[i : i+3])
		if i+3 < len(s) {
			b.WriteString(".")
		}
	}
	return b.String()
}
