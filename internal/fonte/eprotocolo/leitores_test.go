package eprotocolo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ler(t *testing.T, nome string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "eprotocolo", nome))
	if err != nil {
		t.Fatalf("ler %s: %v", nome, err)
	}
	return string(b)
}

func porCod(ps []Pendencia, cod string) Pendencia {
	for _, p := range ps {
		if p.CodPendencia == cod {
			return p
		}
	}
	return Pendencia{}
}

func TestMinhasPendencias(t *testing.T) {
	out, err := LerMinhasPendencias(ler(t, "inicial_pendencias.html"))
	if err != nil {
		t.Fatalf("LerMinhasPendencias: %v", err)
	}
	if len(out.Linhas) != 4 {
		t.Fatalf("linhas = %d, quero 4", len(out.Linhas))
	}
	p1 := porCod(out.Linhas, "70000001")
	if p1.NumeroFmt != "99.001.234-5" || p1.Numero != "990012345" {
		t.Errorf("70000001 numero = %q/%q", p1.NumeroFmt, p1.Numero)
	}
	if p1.Interessado != "EMPRESA EXEMPLO PORTUÁRIA LTDA" {
		t.Errorf("70000001 interessado = %q", p1.Interessado)
	}
	if p1.Assunto != "FIRMAS/ENTIDADES - CADASTRO" {
		t.Errorf("70000001 assunto = %q", p1.Assunto)
	}
	if p1.Local != "APPA/GTEC" {
		t.Errorf("70000001 local = %q", p1.Local)
	}
	if p1.Envio != "2025-12-15T19:18:00Z" {
		t.Errorf("70000001 envio = %q", p1.Envio)
	}
	if p1.DiasNoLocal != 331 {
		t.Errorf("70000001 dias = %d", p1.DiasNoLocal)
	}
	if p1.Prazo != "" {
		t.Errorf("70000001 prazo = %q, quero vazio", p1.Prazo)
	}
	if p1.Finalidade != "Analisar" || p1.FinalidadeObs != "" {
		t.Errorf("70000001 finalidade = %q/%q", p1.Finalidade, p1.FinalidadeObs)
	}
	if p1.Detalhamento != "Solicitação de Cadastro de Usuário - Pessoa Fictí" {
		t.Errorf("70000001 detalhamento = %q", p1.Detalhamento)
	}
	if p1.Situacao != "sem_pendencia_assinatura" {
		t.Errorf("70000001 situacao = %q", p1.Situacao)
	}
	if p1.SituacaoTexto != "Esse protocolo não possui pendências de assinatura abertas." {
		t.Errorf("70000001 situacaotexto = %q", p1.SituacaoTexto)
	}

	p2 := porCod(out.Linhas, "70000002")
	if p2.Situacao != "assinatura_pendente" {
		t.Errorf("70000002 situacao = %q", p2.Situacao)
	}
	if !strings.Contains(p2.SituacaoTexto, "Assinado por: Fulano de Tal") ||
		!strings.Contains(p2.SituacaoTexto, "Pendência: Assinatura com Beltrana Souza") {
		t.Errorf("70000002 situacaotexto = %q", p2.SituacaoTexto)
	}
	if strings.Contains(p2.SituacaoTexto, "<br>") {
		t.Errorf("70000002 situacaotexto com <br>: %q", p2.SituacaoTexto)
	}

	p3 := porCod(out.Linhas, "70000003")
	if p3.Situacao != "nao_visto" {
		t.Errorf("70000003 situacao = %q", p3.Situacao)
	}
	if p3.FinalidadeObs != "PARA CIÊNCIA" {
		t.Errorf("70000003 finalidadeobs = %q", p3.FinalidadeObs)
	}
	if p3.Local != "APPA/COSIST" {
		t.Errorf("70000003 local = %q", p3.Local)
	}

	p4 := porCod(out.Linhas, "70000004")
	if p4.Prazo != "2026-11-20" {
		t.Errorf("70000004 prazo = %q", p4.Prazo)
	}
	if p4.DiasNoLocal != 0 {
		t.Errorf("70000004 dias = %d", p4.DiasNoLocal)
	}

	if out.Pagina != 1 || out.Paginas != 1 {
		t.Errorf("paginacao = %d/%d", out.Pagina, out.Paginas)
	}
	if out.Total == nil || *out.Total != 4 {
		t.Errorf("total = %v, quero 4", out.Total)
	}
	if !out.Completa {
		t.Errorf("completa = false, quero true")
	}
	if out.Divergente {
		t.Errorf("divergente = true, quero false")
	}
}

func TestAssinaturas(t *testing.T) {
	out, err := LerAssinaturas(ler(t, "inicial_pendencias.html"))
	if err != nil {
		t.Fatalf("LerAssinaturas: %v", err)
	}
	if len(out.Linhas) != 2 {
		t.Fatalf("linhas = %d, quero 2", len(out.Linhas))
	}
	a1 := out.Linhas[0]
	if a1.Identificacao != "3000101" {
		t.Errorf("identificacao = %q", a1.Identificacao)
	}
	if a1.Documento != "COMUNICAÇÃO INTERNA 1111/2026" {
		t.Errorf("documento = %q", a1.Documento)
	}
	if a1.Detalhamento != "Pagamento de notas fiscais de exemplo - Medição 11" {
		t.Errorf("detalhamento = %q", a1.Detalhamento)
	}
	if a1.Solicitante != "Fulano de Tal" {
		t.Errorf("solicitante = %q", a1.Solicitante)
	}
	if a1.Arquivo != "medicao_11_exemplo.pdf" {
		t.Errorf("arquivo = %q", a1.Arquivo)
	}
	if a1.Criada != "2026-11-11T14:37:00Z" {
		t.Errorf("criada = %q", a1.Criada)
	}
	if a1.Prazo != "" {
		t.Errorf("prazo 3000101 = %q, quero vazio", a1.Prazo)
	}
	if a1.Tramite != "81000101" {
		t.Errorf("tramite 3000101 = %q", a1.Tramite)
	}
	a2 := out.Linhas[1]
	if a2.Identificacao != "3000102" {
		t.Errorf("identificacao = %q", a2.Identificacao)
	}
	if a2.Prazo != "2026-11-18" {
		t.Errorf("prazo 3000102 = %q", a2.Prazo)
	}
	if a2.Tramite != "81000102" {
		t.Errorf("tramite 3000102 = %q", a2.Tramite)
	}
	if !out.Completa {
		t.Errorf("completa = false, quero true")
	}
}

func porNumero(ps []ProtocoloLocal, numero string) ProtocoloLocal {
	for _, p := range ps {
		if p.Numero == numero {
			return p
		}
	}
	return ProtocoloLocal{}
}

func TestProtocolosLocalCosist(t *testing.T) {
	out, err := LerProtocolosLocal(ler(t, "local_normal_cosist.html"), map[string]string{
		"codLocal": "APPA/COSIST", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": "",
	})
	if err != nil {
		t.Fatalf("LerProtocolosLocal: %v", err)
	}
	if len(out.Linhas) != 6 {
		t.Fatalf("linhas = %d, quero 6", len(out.Linhas))
	}
	if !out.Completa {
		t.Errorf("completa = false, quero true")
	}
	if out.Escopo.Chave() != "local=APPA/COSIST;sit=T;tipo=D;ano=" {
		t.Errorf("escopo = %q", out.Escopo.Chave())
	}

	p1 := porNumero(out.Linhas, "990100001")
	if p1.NumeroFmt != "99.010.000-1" {
		t.Errorf("numerofmt = %q", p1.NumeroFmt)
	}
	if p1.Interessado != "ÓRGÃO FICTÍCIO DE TESTE" {
		t.Errorf("interessado = %q", p1.Interessado)
	}
	if p1.Assunto != "SEGURANCA DA INFORMACAO - INFORMACAO" {
		t.Errorf("assunto = %q", p1.Assunto)
	}
	if p1.Envio != "2026-11-10T18:39:00Z" {
		t.Errorf("envio = %q", p1.Envio)
	}
	if p1.Detalhamento != "CI No 0001/2026 - ANÁLISE DE SEGURANÇA DE EXEMPLO" {
		t.Errorf("detalhamento = %q", p1.Detalhamento)
	}
	if p1.AtribuidoPara != "Usuário Teste" {
		t.Errorf("atribuido = %q", p1.AtribuidoPara)
	}
	if p1.Situacao != "pendencia" {
		t.Errorf("situacao = %q", p1.Situacao)
	}
	if p1.PendenciaCom != "Usuário Teste" {
		t.Errorf("pendenciacom = %q", p1.PendenciaCom)
	}
	if p1.PodeCapturar {
		t.Errorf("podecapturar = true, quero false")
	}

	p2 := porNumero(out.Linhas, "990100002")
	if p2.Situacao != "pendencia" {
		t.Errorf("990100002 situacao = %q", p2.Situacao)
	}
	if p2.Passagens != 1 {
		t.Errorf("990100002 passagens = %d", p2.Passagens)
	}
	if p2.PendenciaCom != "Ciclano Lima" {
		t.Errorf("990100002 pendenciacom = %q", p2.PendenciaCom)
	}

	p3 := porNumero(out.Linhas, "990100003")
	if p3.Situacao != "analisado_sem_pendencia" {
		t.Errorf("990100003 situacao = %q", p3.Situacao)
	}
	if p3.AssinadoPor != "Usuário Teste" {
		t.Errorf("990100003 assinadopor = %q", p3.AssinadoPor)
	}
	if !p3.PodeCapturar {
		t.Errorf("990100003 podecapturar = false, quero true")
	}

	p5 := porNumero(out.Linhas, "990100005")
	if p5.Situacao != "nao_analisado" {
		t.Errorf("990100005 situacao = %q", p5.Situacao)
	}
	if p5.AtribuidoPara != "" {
		t.Errorf("990100005 atribuido = %q, quero vazio", p5.AtribuidoPara)
	}
}

func TestProtocolosLocalGtecP2(t *testing.T) {
	out, err := LerProtocolosLocal(ler(t, "local_normal_gtec_p2de3.html"), map[string]string{
		"codLocal": "APPA/GTEC", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": "",
	})
	if err != nil {
		t.Fatalf("LerProtocolosLocal: %v", err)
	}
	if len(out.Linhas) != 2 {
		t.Fatalf("linhas = %d, quero 2", len(out.Linhas))
	}
	if out.Pagina != 2 || out.Paginas != 3 {
		t.Errorf("paginacao = %d/%d", out.Pagina, out.Paginas)
	}
	if out.Total == nil || *out.Total != 250 {
		t.Errorf("total = %v, quero 250", out.Total)
	}
	if out.Completa {
		t.Errorf("completa = true, quero false")
	}
	if out.Divergente {
		t.Errorf("divergente = true, quero false")
	}
}

func TestProtocolosLocalArquivo(t *testing.T) {
	out, err := LerProtocolosLocal(ler(t, "local_arquivo_cosist.html"), map[string]string{
		"codLocal": "APPA/COSIST", "indProcessoLocal": "O", "tipoProcessoLocal": "D", "anoFiltro": "",
	})
	if err != nil {
		t.Fatalf("LerProtocolosLocal: %v", err)
	}
	if len(out.Linhas) != 3 {
		t.Fatalf("linhas = %d, quero 3", len(out.Linhas))
	}
	p1 := porNumero(out.Linhas, "990200001")
	if p1.AlteradoPor != "Usuário Teste" {
		t.Errorf("alteradopor = %q", p1.AlteradoPor)
	}
	if p1.Motivo != "Aguardando arquivamento." {
		t.Errorf("motivo = %q", p1.Motivo)
	}
	p3 := porNumero(out.Linhas, "990200003")
	if p3.Motivo != "Concluído." {
		t.Errorf("990200003 motivo = %q", p3.Motivo)
	}
}

func TestErros(t *testing.T) {
	if _, err := LerMinhasPendencias(""); err == nil {
		t.Errorf("HTML vazio: sem erro")
	}
	if _, err := LerAssinaturas(""); err == nil {
		t.Errorf("HTML vazio assinaturas: sem erro")
	}
	if _, err := LerProtocolosLocal("", nil); err == nil {
		t.Errorf("HTML vazio local: sem erro")
	}
	semColuna := `<html><body><table id="tabela_minhas_pendencias_protocolos"><tbody><tr><td><div id="1_protocoloFormatadoComPrioridadeRestricao">99.001.234-5</div></td></tr></tbody></table></body></html>`
	if _, err := LerMinhasPendencias(semColuna); err == nil || !strings.Contains(err.Error(), "Interessado") {
		t.Errorf("sem coluna: err = %v, quero citar Interessado", err)
	}
	semTabela := `<html><body><p>nada</p></body></html>`
	if _, err := LerProtocolosLocal(semTabela, nil); err == nil {
		t.Errorf("sem tabela: sem erro")
	}
	if NormalizarNome("  ÁPPA/Cosist ") != "appa/cosist" {
		t.Errorf("normalizar = %q", NormalizarNome("  ÁPPA/Cosist "))
	}
	if got, _ := ParseDataHora("20/11/2026"); got != "2026-11-20" {
		t.Errorf("só data = %q", got)
	}
	if got, _ := ParseDataHora("10/11/2026 15:39:00"); got != "2026-11-10T18:39:00Z" {
		t.Errorf("datahora = %q", got)
	}
}

func TestPrazoPendencia(t *testing.T) {
	p4 := porCod(mustLer(t), "70000004")
	if p4.Prazo != "2026-11-20" {
		t.Errorf("70000004 prazo = %q, queria 2026-11-20", p4.Prazo)
	}
	doc, err := carregar(`<table><tr><td>só uma</td></tr></table>`)
	if err != nil {
		t.Fatal(err)
	}
	tr := doc.Find("tr").First()
	if _, err := prazoPendencia(tr, "x"); err == nil {
		t.Error("sem 7ª célula devia falhar")
	}
	doc2, _ := carregar(`<table><tr><td>a</td><td>b</td><td>c</td><td>d</td><td>e</td><td>f</td><td>31/02/2026</td></tr></table>`)
	if _, err := prazoPendencia(doc2.Find("tr").First(), "y"); err == nil {
		t.Error("prazo inválido devia falhar")
	}
}

func mustLer(t *testing.T) []Pendencia {
	t.Helper()
	out, err := LerMinhasPendencias(ler(t, "inicial_pendencias.html"))
	if err != nil {
		t.Fatal(err)
	}
	return out.Linhas
}

func TestDicasBootstrapDepoisDeInicializar(t *testing.T) {
	for _, attr := range []string{"data-bs-original-title", "aria-label"} {
		html := strings.ReplaceAll(ler(t, "local_normal_cosist.html"), "title=", attr+"=")
		r, err := LerProtocolosLocal(html, map[string]string{"codLocal": "FICTICIO"})
		if err != nil || len(r.Linhas) == 0 {
			t.Fatalf("%s: %v", attr, err)
		}
		original, err := LerProtocolosLocal(ler(t, "local_normal_cosist.html"), nil)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range r.Linhas {
			if p.PendenciaCom != original.Linhas[i].PendenciaCom || p.Passagens != original.Linhas[i].Passagens {
				t.Fatalf("%s: dica perdida", attr)
			}
		}
	}
}
