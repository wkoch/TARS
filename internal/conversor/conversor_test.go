package conversor

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFormatos(t *testing.T) {
	for _, c := range []struct{ nome, texto, quer string }{{"a.md", "# Título", "# Título"}, {"a.csv", "Nome;Prazo;Local\nEntrega;20;Setor", "| Nome | Prazo | Local |"}, {"a.html", "<script>ruim</script><h1>Manual</h1><ul><li><b>Faça</b></li></ul><a href='/x'>Link</a><table><tr><td>A</td><td>B</td></tr></table>", "# Manual"}} {
		t.Run(c.nome, func(t *testing.T) {
			s, _, err := Converter(context.Background(), c.nome, []byte(c.texto), "")
			if err != nil || !strings.Contains(s, c.quer) || strings.Contains(s, "ruim") {
				t.Fatalf("%q %v", s, err)
			}
		})
	}
	if _, _, err := Converter(context.Background(), "a.xlsx", nil, ""); err == nil {
		t.Fatal("aceitou xlsx")
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	w.Write([]byte(`<w:document xmlns:w="w"><w:body><w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Título</w:t></w:r></w:p><w:tbl><w:tr><w:tc><w:p><w:r><w:t>A</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:body></w:document>`))
	z.Close()
	s, _, err := Converter(context.Background(), "a.docx", b.Bytes(), "")
	if err != nil || !strings.Contains(s, "## **Título**") || !strings.Contains(s, "| A |") {
		t.Fatalf("%q %v", s, err)
	}
}
func TestPDF(t *testing.T) {
	if _, _, err := Converter(context.Background(), "a.pdf", nil, filepath.Join(t.TempDir(), "ausente")); err == nil {
		t.Fatal("programa ausente")
	}
	if runtime.GOOS == "windows" {
		t.Skip("falso pdftotext usa script Unix")
	}
	p := filepath.Join(t.TempDir(), "pdftotext")
	os.WriteFile(p, []byte("#!/bin/sh\nprintf 'Texto sintético'\n"), 0700)
	s, _, err := Converter(context.Background(), "a.pdf", []byte("falso"), p)
	if err != nil || s != "Texto sintético" {
		t.Fatalf("%q %v", s, err)
	}
}

func TestSaidaDoPDFRespeitaLimiteDuranteCopia(t *testing.T) {
	saida := limitado{max: 8}
	// Tal como um pipe, esta origem permite que io.Copy escolha o método do destino.
	copiar := func(s string) (int64, error) {
		return io.Copy(&saida, struct{ io.Reader }{strings.NewReader(s)})
	}
	if n, err := copiar("abcd1234"); err != nil || n != 8 {
		t.Fatalf("no limite: %d, %v", n, err)
	}
	if _, err := copiar("x"); err == nil || saida.texto.String() != "abcd1234" {
		t.Fatal("a cópia excedeu o limite")
	}
}
func TestCSVAmostraCompleta(t *testing.T) {
	b, err := os.ReadFile("../../testdata/biblioteca/tabela.csv")
	if err != nil {
		t.Fatal(err)
	}
	esperado, err := os.ReadFile("../../testdata/biblioteca/tabela.esperado.md")
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := Converter(context.Background(), "tabela.csv", b, "")
	if err != nil || s != string(esperado) {
		t.Fatalf("conversão: %q, esperado %q; %v", s, esperado, err)
	}
}
func TestHTMLAmostraCompleta(t *testing.T) {
	b, err := os.ReadFile("../../testdata/biblioteca/manual.html")
	if err != nil {
		t.Fatal(err)
	}
	quer, err := os.ReadFile("../../testdata/biblioteca/manual.esperado.md")
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := Converter(context.Background(), "manual.html", b, "")
	if err != nil {
		t.Fatal(err)
	}
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	if strings.TrimSpace(s) != strings.TrimSpace(string(quer)) {
		t.Fatalf("conversão: %q; esperado %q", s, quer)
	}
}
