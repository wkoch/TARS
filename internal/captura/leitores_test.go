package captura

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lerAmostra(t *testing.T, nome string) string {
	t.Helper()
	raiz := ".."
	for i := 0; i < 4; i++ {
		if b, err := os.ReadFile(filepath.Join(raiz, "testdata", nome)); err == nil {
			return string(b)
		}
		raiz = filepath.Join(raiz, "..")
	}
	t.Fatalf("amostra %s não encontrada", nome)
	return ""
}

// parseChamados contra a amostra real (via leitor real ou reserva local):
// 4 chamados, 2 do setor, completa=true (8.4).
func TestParseChamadosAmostra(t *testing.T) {
	l, err := parseChamados(LimparHTML(lerAmostra(t, "workflow/inbox.html")))
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Linhas) != 4 {
		t.Fatalf("linhas = %d, queria 4", len(l.Linhas))
	}
	if !l.Completa {
		t.Error("inbox sem paginação devia ser completa")
	}
	setor := 0
	porChave := map[string]map[string]any{}
	for _, ln := range l.Linhas {
		porChave[ln.Chave] = ln.Dados
		if v, _ := ln.Dados["FilaDoSetor"].(bool); v {
			setor++
		}
	}
	if setor != 2 {
		t.Errorf("do setor = %d, queria 2", setor)
	}
}

// parseDetalhe contra a amostra: protocolo, área, sistemas, prioridade (8.5).
func TestParseDetalheAmostra(t *testing.T) {
	url := "https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=984&activity_id=984"
	l, err := parseDetalhe(LimparHTML(lerAmostra(t, "workflow/detalhe_984_aproximado.html")), url)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Linhas) != 1 {
		t.Fatalf("linhas = %d, queria 1", len(l.Linhas))
	}
	d := l.Linhas[0].Dados
	for campo, want := range map[string]string{
		"Numero": "P-90002-15", "Area": "GXYZ - Gerência Fictícia", "Prioridade": "alta",
	} {
		if got, _ := d[campo].(string); got != want {
			t.Errorf("%s = %q, queria %q", campo, got, want)
		}
	}
	tem := false
	if ss, ok := d["Sistemas"].([]any); ok {
		for _, s := range ss {
			if s == "APPAWeb" {
				tem = true
			}
		}
	} else if ss, ok := d["Sistemas"].([]string); ok {
		for _, s := range ss {
			if s == "APPAWeb" {
				tem = true
			}
		}
	}
	if !tem {
		t.Errorf("Sistemas sem APPAWeb: %v", d["Sistemas"])
	}
}

// Detalhe sem "Dados da Ocorrência" = sessão expirada: erro, sem item.
func TestParseDetalheSessaoExpirada(t *testing.T) {
	_, err := parseDetalheLocal("<html><body>login</body></html>", "https://x/?iid=1")
	if err == nil {
		t.Error("sessão expirada devia falhar")
	}
}

// Lê as três listas do eProtocolo (ponte com o leitor real).
func TestLerPartesEprotocolo(t *testing.T) {
	pend, err := lerPendencias(LimparHTML(lerAmostra(t, "eprotocolo/inicial_pendencias.html")))
	if err != nil {
		t.Fatal(err)
	}
	if len(pend.Linhas) != 4 || !pend.Completa {
		t.Errorf("pendencias: linhas=%d completa=%v, queria 4/true", len(pend.Linhas), pend.Completa)
	}
	assin, err := lerAssinaturas(LimparHTML(lerAmostra(t, "eprotocolo/inicial_pendencias.html")))
	if err != nil {
		t.Fatal(err)
	}
	if len(assin.Linhas) != 2 {
		t.Errorf("assinaturas: linhas=%d, queria 2", len(assin.Linhas))
	}
	form := map[string]string{"codLocal": "APPA/COSIST", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": ""}
	local, err := lerProtocolosLocal(LimparHTML(lerAmostra(t, "eprotocolo/local_normal_cosist.html")), form)
	if err != nil {
		t.Fatal(err)
	}
	if len(local.Linhas) != 6 {
		t.Errorf("protocolos_local: linhas=%d, queria 6", len(local.Linhas))
	}
	if local.Escopo != "local=APPA/COSIST;sit=T;tipo=D;ano=" {
		t.Errorf("escopo = %q", local.Escopo)
	}
}

// Pagina parcial: pagina=2, paginas=3, completa=false, sem divergência
// (só compara total quando paginas==1).
func TestLerProtocolosLocalParcial(t *testing.T) {
	form := map[string]string{"codLocal": "GTEC", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": ""}
	local, err := lerProtocolosLocal(LimparHTML(lerAmostra(t, "eprotocolo/local_normal_gtec_p2de3.html")), form)
	if err != nil {
		t.Fatal(err)
	}
	if local.Pagina != 2 || local.Paginas != 3 {
		t.Errorf("pagina=%d paginas=%d, queria 2/3", local.Pagina, local.Paginas)
	}
	if local.Completa || local.Divergente {
		t.Errorf("parcial devia ser completa=false divergente=false: %+v", local)
	}
}

// LerParte mapeia cada parte para o leitor certo; detalhe usa a url (iid).
func TestLerParteTodas(t *testing.T) {
	form := map[string]string{"codLocal": "APPA/COSIST", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": ""}
	casos := []struct{ fonte, parte, amostra string }{
		{"eprotocolo", "tabela_minhas_pendencias_protocolos", "eprotocolo/inicial_pendencias.html"},
		{"eprotocolo", "tabela_pendencias_documentos_nao_protocolados", "eprotocolo/inicial_pendencias.html"},
		{"eprotocolo", "tabela_protocolos_local", "eprotocolo/local_normal_cosist.html"},
		{"workflow", "table_elements_inbox", "workflow/inbox.html"},
	}
	for _, c := range casos {
		l, err := LerParte(c.fonte, c.parte, mustLista(t, c.fonte, c.parte), LimparHTML(lerAmostra(t, c.amostra)), "https://x", form)
		if err != nil {
			t.Errorf("%s/%s: %v", c.fonte, c.parte, err)
			continue
		}
		if len(l.Linhas) == 0 {
			t.Errorf("%s/%s: nenhuma linha", c.fonte, c.parte)
		}
	}
	url := "https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=984&activity_id=984"
	l, err := LerParte("workflow", "detalhe", "chamado_detalhe", LimparHTML(lerAmostra(t, "workflow/detalhe_984_aproximado.html")), url, form)
	if err != nil || len(l.Linhas) != 1 {
		t.Errorf("detalhe: %v linhas=%d", err, len(l.Linhas))
	}
	if _, err := LerParte("x", "y", "?", "<html></html>", "", nil); err == nil {
		t.Error("parte desconhecida devia falhar")
	}
}

func mustLista(t *testing.T, fonte, parte string) string {
	t.Helper()
	l, err := parteParaLista(fonte, parte)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// Helpers puros da reserva local.
func TestTextoSimplesESoDigitos(t *testing.T) {
	if got := textoSimples("  a\u00a0 b   c "); got != "a b c" {
		t.Errorf("texto = %q", got)
	}
	if got := soDigitos("99.001.234-5"); got != "990012345" {
		t.Errorf("digitos = %q", got)
	}
	if got := itoa(0); got != "0" {
		t.Errorf("itoa(0) = %q", got)
	}
	if got := itoa(-42); got != "-42" {
		t.Errorf("itoa(-42) = %q", got)
	}
}

func TestParseDataHora(t *testing.T) {
	if got, _ := parseDataHora("06/10/2026"); got != "2026-10-06" {
		t.Errorf("só data = %q", got)
	}
	got, err := parseDataHora("06/10/2026 09:00")
	if err != nil || !strings.HasPrefix(got, "2026-10-06") {
		t.Errorf("com hora = %q, %v", got, err)
	}
	if _, err := parseDataHora("não é data"); err == nil {
		t.Error("data inválida devia falhar")
	}
}

func TestPrioridadeMarcada(t *testing.T) {
	for _, tc := range []struct{ html, want string }{
		{`<img src="icon_checked.png"></td><td>Emergência total</td>`, "emergencia"},
		{`<img src="icon_checked.png"></td><td>Urgência</td>`, "urgencia"},
		{`<img src="icon_checked.png"></td><td>Alta</td>`, "alta"},
		{`<img src="icon_checked.png"></td><td>Média</td>`, "media"},
		{`<img src="icon_checked.png"></td><td>Baixa</td>`, "baixa"},
		{`<img src="icon_checked_none.png"></td><td>Alta</td>`, ""},
		{`<img src="x.png"></td><td>Alta</td>`, ""},
	} {
		if got := prioridadeMarcada("<table><tr><td>" + tc.html + "</tr></table>"); got != tc.want {
			t.Errorf("prioridade de %q = %q, queria %q", tc.html, got, tc.want)
		}
	}
}

// Reserva local: HTML sem onclick (pós-limpeza), com workflowInboxActionView.
// Cobre o caminho de fallback se o leitor real rejeitar (8.4).
func TestParseChamadosLocalFallback(t *testing.T) {
	html := `<table id="table_elements_inbox"><tr class="x"><td>06/10/2026 09:00</td>` +
		`<td><a onclick="nada()">Proc</a></td>` +
		`<td>P-90002-15 - Rede e Internet</td><td><img src="pr3.png"></td>` +
		`<td>Atividade X</td><td>*</td></tr>` +
		`<tr class="table_elements_tr_line"><td colspan="6">sep</td></tr>` +
		`<tr><td>só</td><td>duas</td></tr>` +
		`<tr><td>07/10/2026</td><td>Proc2 workflowInboxActionView(77, 1)</td>` +
		`<td>P-77</td><td></td><td>At2</td><td>Fulano</td></tr></table>`
	l, err := parseChamadosLocal(html)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Linhas) != 1 {
		t.Fatalf("linhas = %d, queria 1 (só a com iid via view)", len(l.Linhas))
	}
	d := l.Linhas[0].Dados
	if d["AtribuidoA"] != "Fulano" || d["Numero"] != "P-77" {
		t.Errorf("linha = %v", d)
	}
	if _, err := parseChamadosLocal(""); err == nil {
		t.Error("vazio devia falhar")
	}
	if _, err := parseChamadosLocal("<html></html>"); err == nil {
		t.Error("sem tabela devia falhar")
	}
}

// Reserva local do detalhe por rótulos (8.5), sem depender do leitor real.
func TestParseDetalheLocalFallback(t *testing.T) {
	html := `<html><body><p>Dados da Ocorrência</p><table>` +
		`<tr><td>Protocolo</td><td>P-90002-15</td></tr>` +
		`<tr><td>Área</td><td>GXYZ</td></tr>` +
		`<tr><td>Data</td><td>06/10/2026 09:00</td></tr>` +
		`</table><table><tr><td><img src="icon_checked.png"></td><td>APPAWeb</td></tr>` +
		`<tr><td><img src="icon_checked_none.png"></td><td>Outro</td></tr></table>` +
		`<table><tr><td><img src="icon_checked.png"></td><td>Alta prioridade</td></tr></table>` +
		`</body></html>`
	l, err := parseDetalheLocal(html, "https://x/?iid=984")
	if err != nil {
		t.Fatal(err)
	}
	d := l.Linhas[0].Dados
	if d["Numero"] != "P-90002-15" || d["Area"] != "GXYZ" {
		t.Errorf("detalhe = %v", d)
	}
	if d["Prioridade"] != "alta" {
		t.Errorf("prioridade = %v", d["Prioridade"])
	}
	if _, err := parseDetalheLocal("", "https://x"); err == nil {
		t.Error("vazio devia falhar")
	}
}
