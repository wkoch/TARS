package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ler(t *testing.T, nome string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "workflow", nome))
	if err != nil {
		t.Fatalf("ler %s: %v", nome, err)
	}
	// Amostras do Expresso em ISO-8859-1: reler como latin-1.
	for i := 0; i < len(b); i++ {
		if b[i] >= 0x80 {
			var sb strings.Builder
			for _, c := range b {
				sb.WriteRune(rune(c))
			}
			return sb.String()
		}
	}
	return string(b)
}

func porIID(cs []Chamado, iid int) Chamado {
	for _, c := range cs {
		if c.IID == iid {
			return c
		}
	}
	return Chamado{}
}

func TestChamados(t *testing.T) {
	out, err := LerChamados(ler(t, "inbox.html"))
	if err != nil {
		t.Fatalf("LerChamados: %v", err)
	}
	if len(out.Linhas) != 4 {
		t.Fatalf("linhas = %d, quero 4", len(out.Linhas))
	}
	c4 := porIID(out.Linhas, 9000004)
	if c4.Numero != "P-90004-15" {
		t.Errorf("9000004 numero = %q", c4.Numero)
	}
	if c4.Categoria != "Sistemas: Appaweb, CargaOnline, eProtocolo, PSP etc." {
		t.Errorf("9000004 categoria = %q", c4.Categoria)
	}
	if !c4.FilaDoSetor || c4.AtribuidoA != "" {
		t.Errorf("9000004 fila=%v atribuido=%q", c4.FilaDoSetor, c4.AtribuidoA)
	}
	if c4.Processo != "Serviços e Ocorrências Paraná (v1.0)" {
		t.Errorf("9000004 processo = %q", c4.Processo)
	}
	if c4.PrioridadeIcone != "pr0" {
		t.Errorf("9000004 icone = %q", c4.PrioridadeIcone)
	}
	if c4.Atividade != "Executar" {
		t.Errorf("9000004 atividade = %q", c4.Atividade)
	}
	if c4.Data != "2026-11-11T17:49:00Z" {
		t.Errorf("9000004 data = %q", c4.Data)
	}

	c3 := porIID(out.Linhas, 9000003)
	if !c3.FilaDoSetor {
		t.Errorf("9000003 fila = false, quero true")
	}

	c2 := porIID(out.Linhas, 9000002)
	if c2.FilaDoSetor {
		t.Errorf("9000002 fila = true, quero false")
	}
	if c2.AtribuidoA != "Usuário Teste" {
		t.Errorf("9000002 atribuido = %q", c2.AtribuidoA)
	}

	c1 := porIID(out.Linhas, 9000001)
	if c1.Numero != "P-90001-15" {
		t.Errorf("9000001 numero = %q", c1.Numero)
	}
	if c1.Categoria != "Rede e Internet" {
		t.Errorf("9000001 categoria = %q", c1.Categoria)
	}
	if !strings.HasPrefix(c1.Data, "2024-12-02") {
		t.Errorf("9000001 data = %q, quero dez/2024", c1.Data)
	}

	if !out.Completa {
		t.Errorf("completa = false, quero true")
	}
	if out.Divergente {
		t.Errorf("divergente = true, quero false")
	}
}

func TestDetalhe(t *testing.T) {
	url := "https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=9000002&activity_id=984"
	d, err := LerDetalhe(ler(t, "detalhe_984_aproximado.html"), url)
	if err != nil {
		t.Fatalf("LerDetalhe: %v", err)
	}
	if d.IID != 9000002 {
		t.Errorf("iid = %d", d.IID)
	}
	if d.Data != "2026-10-06T12:18:00Z" {
		t.Errorf("data = %q", d.Data)
	}
	if d.OrganizacaoOrigem != "APPA - Administração dos Portos de Paranaguá e Antonina" {
		t.Errorf("org = %q", d.OrganizacaoOrigem)
	}
	if d.Area != "GXYZ - Gerência Fictícia" {
		t.Errorf("area = %q", d.Area)
	}
	if d.Autor != "Fulana Exemplo" {
		t.Errorf("autor = %q", d.Autor)
	}
	if d.Solicitante != "Fulana Exemplo" {
		t.Errorf("solicitante = %q", d.Solicitante)
	}
	if d.Email != "fulana.exemplo@exemplo.invalid" {
		t.Errorf("email = %q", d.Email)
	}
	if d.Telefone != "(00)0000-0000" {
		t.Errorf("telefone = %q", d.Telefone)
	}
	if d.Protocolo != "P-90002-15" {
		t.Errorf("protocolo = %q", d.Protocolo)
	}
	if d.AtribuidoPara != "Usuário Teste" {
		t.Errorf("atribuido = %q", d.AtribuidoPara)
	}
	if d.Categoria != "Sistemas: Appaweb, CargaOnline, eProtocolo, PSP etc." {
		t.Errorf("categoria = %q", d.Categoria)
	}
	if d.Servico != "Para atendimento de problemas técnicos nos sistemas da APPA." {
		t.Errorf("servico = %q", d.Servico)
	}
	if d.DescricaoSolicitacao != "Pedido de exemplo: liberar o acesso de um perfil de teste à tela 9999 do sistema." {
		t.Errorf("descricao = %q", d.DescricaoSolicitacao)
	}
	if len(d.Sistemas) != 1 || d.Sistemas[0] != "APPAWeb" {
		t.Errorf("sistemas = %v", d.Sistemas)
	}
	if d.Prioridade != "alta" {
		t.Errorf("prioridade = %q", d.Prioridade)
	}
}

func TestDetalheErros(t *testing.T) {
	url := "https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=9000002&activity_id=984"
	if _, err := LerChamados(""); err == nil {
		t.Errorf("HTML vazio chamados: sem erro")
	}
	if _, err := LerDetalhe("", url); err == nil {
		t.Errorf("HTML vazio detalhe: sem erro")
	}
	if _, err := LerDetalhe(ler(t, "detalhe_984_aproximado.html"), "https://x/"); err == nil {
		t.Errorf("url sem iid: sem erro")
	}
	if got, _ := ParseDataHora("06/10/2026 09:18"); got != "2026-10-06T12:18:00Z" {
		t.Errorf("datahora = %q", got)
	}
}

func TestDatasLimites(t *testing.T) {
	if got, err := ParseDataHora("06/10/2026 09:00:59"); err != nil || !strings.HasPrefix(got, "2026-10-06") {
		t.Errorf("com segundos = %q, %v", got, err)
	}
	for _, ruim := range []string{"", "ontem", "32/01/2026", "06/13/2026", "06/10/2026 25:00", "06/10/2026 09:99"} {
		if _, err := ParseDataHora(ruim); err == nil {
			t.Errorf("%q devia falhar", ruim)
		}
	}
}

func TestDecodificar(t *testing.T) {
	utf := "ação çedilha"
	if decodificar(utf) != utf {
		t.Error("UTF-8 válido não devia mudar")
	}
	latin := "Relat\xf3rio"
	if got := decodificar(latin); !strings.Contains(got, "Relat") {
		t.Errorf("latin-1 = %q", got)
	}
}

func TestDividirIdentificador(t *testing.T) {
	n, c := dividirIdentificador("P-90001-15 - Rede e Internet")
	if n != "P-90001-15" || c != "Rede e Internet" {
		t.Errorf("= %q, %q", n, c)
	}
	n, c = dividirIdentificador("P-90001-15")
	if n != "P-90001-15" || c != "" {
		t.Errorf("sem categoria = %q, %q", n, c)
	}
}

func TestChamadosErros(t *testing.T) {
	if _, err := LerChamados(""); err == nil {
		t.Error("vazio devia falhar")
	}
	if _, err := LerChamados("<html><body>sem tabela</body></html>"); err == nil {
		t.Error("sem tabela devia falhar")
	}
}

func TestPrioridadesTodas(t *testing.T) {
	for in, want := range map[string]string{
		"Urgência máxima": "urgencia", "Urgencia": "urgencia",
		"Alta prioridade": "alta", "Média": "media", "Media": "media",
		"Baixa": "baixa", "Emergência": "emergencia", "Emergencia": "emergencia",
		"Qualquer coisa": "",
	} {
		if got := codigoPrioridade(in); got != want {
			t.Errorf("codigoPrioridade(%q) = %q, queria %q", in, got, want)
		}
	}
}
