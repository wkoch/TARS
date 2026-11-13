package imap

import (
	"strings"
	"testing"
	"time"
)

func TestExtrairTextoSimples(t *testing.T) {
	bruto := "From: Chefe <chefe@exemplo.com>\r\nTo: eu@exemplo.com\r\nSubject: Oi\r\nDate: Mon, 10 Nov 2026 10:00:00 -0300\r\nMessage-ID: <a1@exemplo.com>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nOl corpo\r\n"
	c := Extrair([]byte(bruto), int64(len(bruto)), time.Now())
	if c.DeEndereco != "chefe@exemplo.com" {
		t.Fatalf("de = %q", c.DeEndereco)
	}
	if c.Assunto != "Oi" {
		t.Fatalf("assunto = %q", c.Assunto)
	}
	if !strings.Contains(c.Corpo, "Ol corpo") {
		t.Fatalf("corpo = %q", c.Corpo)
	}
	if c.MessageID != "a1@exemplo.com" {
		t.Fatalf("message-id = %q", c.MessageID)
	}
}

func TestExtrairMultipart(t *testing.T) {
	bruto := "From: a@exemplo.com\r\nSubject: multi\r\nDate: Mon, 10 Nov 2026 10:00:00 -0300\r\nMessage-ID: <m1@e>\r\nContent-Type: multipart/alternative; boundary=\"B\"\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\ntexto puro\r\n--B\r\nContent-Type: text/html\r\n\r\n<html><body>html rico</body></html>\r\n--B--\r\n"
	c := Extrair([]byte(bruto), int64(len(bruto)), time.Now())
	if !strings.Contains(c.Corpo, "texto puro") {
		t.Fatalf("deveria preferir text/plain, veio %q", c.Corpo)
	}
}

func TestExtrairSoHTML(t *testing.T) {
	bruto := "From: a@exemplo.com\r\nSubject: h\r\nDate: Mon, 10 Nov 2026 10:00:00 -0300\r\nMessage-ID: <h1@e>\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<html><body><b>Negrito</b> e <a href=\"x\">link</a></body></html>\r\n"
	c := Extrair([]byte(bruto), int64(len(bruto)), time.Now())
	if strings.Contains(c.Corpo, "<b>") || strings.Contains(c.Corpo, "<a") {
		t.Fatalf("HTML não convertido: %q", c.Corpo)
	}
	if !strings.Contains(c.Corpo, "Negrito") || !strings.Contains(c.Corpo, "link") {
		t.Fatalf("texto perdido: %q", c.Corpo)
	}
}

func TestExtrairAssuntoCodificado(t *testing.T) {
	casos := []struct{ bruto, quer string }{
		{"=?UTF-8?B?UmVsYXTDs3JpbyBkZSBlbWFpbA==?=", "Relatório de email"},
		{"=?ISO-8859-1?Q?Relat=F3rio?=", "Relatório"},
	}
	for _, c := range casos {
		bruto := "From: a@exemplo.com\r\nSubject: " + c.bruto + "\r\nDate: Mon, 10 Nov 2026 10:00:00 -0300\r\nMessage-ID: <x@e>\r\nContent-Type: text/plain\r\n\r\ncorpo\r\n"
		got := Extrair([]byte(bruto), int64(len(bruto)), time.Now())
		if got.Assunto != c.quer {
			t.Errorf("assunto = %q, queria %q", got.Assunto, c.quer)
		}
	}
}

func TestExtrairSemDataUsaInternal(t *testing.T) {
	interno := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	bruto := "From: a@exemplo.com\r\nSubject: s\r\nMessage-ID: <s@e>\r\nContent-Type: text/plain\r\n\r\nc\r\n"
	c := Extrair([]byte(bruto), int64(len(bruto)), interno)
	if !c.Data.Equal(interno) {
		t.Fatalf("data = %v, queria %v", c.Data, interno)
	}
}

func TestExtrairIgnoraAnexoTexto(t *testing.T) {
	bruto := "From: a@exemplo.com\r\nSubject: a\r\nDate: Mon, 10 Nov 2026 10:00:00 -0300\r\nMessage-ID: <ax@e>\r\nContent-Type: multipart/mixed; boundary=\"B\"\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\ncorpo principal\r\n--B\r\nContent-Type: text/plain; name=\"notas.txt\"\r\nContent-Disposition: attachment; filename=\"notas.txt\"\r\n\r\nNAO DEVERIA APARECER\r\n--B--\r\n"
	c := Extrair([]byte(bruto), int64(len(bruto)), time.Now())
	if !strings.Contains(c.Corpo, "corpo principal") {
		t.Fatalf("corpo principal perdido: %q", c.Corpo)
	}
	if strings.Contains(c.Corpo, "NAO DEVERIA") {
		t.Fatalf("anexo vazou para o corpo: %q", c.Corpo)
	}
}

func TestCortarNaoQuebraRuna(t *testing.T) {
	got := cortar("áéíóú", 4)
	if got != "áé" {
		t.Fatalf("cortar = %q, queria %q", got, "áé")
	}
	if !strings.Contains("áé", got) {
		t.Fatalf("corte inválido: %q", got)
	}
}

// ehAnexo decide o que é anexo: attachment, filename, tipo não-texto ou name=.
// Exercitado via Extrair com multipart: cada parte testa um ramo.
func TestEhAnexoRamos(t *testing.T) {
	corpo := "--B\r\nContent-Type: text/plain\r\n\r\nprincipal\r\n" +
		"--B\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment\r\n\r\nPDF\r\n" +
		"--B\r\nContent-Type: text/plain; name=\"a.txt\"\r\n\r\nNAME\r\n" +
		"--B--\r\n"
	bruto := "From: a@exemplo.com\r\nSubject: a\r\nDate: Mon, 10 Nov 2026 10:00:00 -0300\r\nMessage-ID: <ax@e>\r\nContent-Type: multipart/mixed; boundary=\"B\"\r\n\r\n" + corpo
	c := Extrair([]byte(bruto), int64(len(bruto)), time.Now())
	if !strings.Contains(c.Corpo, "principal") {
		t.Fatalf("corpo perdido: %q", c.Corpo)
	}
	for _, vazou := range []string{"PDF", "NAME"} {
		if strings.Contains(c.Corpo, vazou) {
			t.Fatalf("anexo %q vazou: %q", vazou, c.Corpo)
		}
	}
}
