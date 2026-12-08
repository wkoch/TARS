package eprotocolo

import (
	"fmt"
	"strings"
	"testing"
)

func linhas(cod string, campos []string, valores []string, extras string) string {
	var b strings.Builder
	b.WriteString("<tr>")
	for i, c := range campos {
		fmt.Fprintf(&b, `<td><div id="%s_%s">%s</div></td>`, cod, c, valores[i])
	}
	b.WriteString(extras + "</tr>")
	return b.String()
}

func TestLeitoresRecusamLinhaIncompletaOuInvalida(t *testing.T) {
	tipos := []struct {
		nome, tabela    string
		campos, valores []string
		extras          string
		ler             func(string) error
	}{
		{"pendências", tabelaPendencias,
			[]string{"protocoloFormatadoComPrioridadeRestricao", "nomeInteressadoNaoAutoridadeOuAutoridade", "assuntoPalavraChave", "localPara", "dataEntregaFormatada", "diasParados", "situacaoFormatado"},
			[]string{"12.345.678-9", "Pessoa fictícia", "Assunto", "Unidade", "07/12/2026 13:10", "2", `<img src="desconhecido.png">`},
			`<td><div class="exibirComplementoPendencia">Revisar</div></td><td><div data-numero-protocolo="123">Detalhes</div></td>`,
			func(s string) error { _, err := LerMinhasPendencias(s); return err }},
		{"assinaturas", tabelaAssinaturas,
			[]string{"identificacaoDocumento", "descricaoDocumento", "detalhamentoDocumento", "complementoPendencia", "dataCriacaoFormatado", "dataPrazoFormatada"},
			[]string{"Memorando 1", "Documento", "Detalhes", "Solicitação", "07/12/2026 13:10", "10/12/2026"},
			`<td><div title="Funcionário que criou a Pendência">Solicitante fictício</div><img data-tramite="123"></td>`,
			func(s string) error { _, err := LerAssinaturas(s); return err }},
		{"protocolos locais", tabelaProtocolosLocal,
			[]string{"nomeInteressadoNaoAutoridadeOuAutoridade", "nomeAssunto", "dataHoraEnvio", "atribuidoPara", "prazoPendencia"},
			[]string{"Pessoa fictícia", "Assunto", "07/12/2026 13:10", "Unidade", "10/12/2026"},
			`<td><a id="mais_anexos_101">12.345.678-9</a><div data-numero-protocolo="123">Detalhes</div><img title="Protocolo fictício" src="desconhecido.png"></td>`,
			func(s string) error { _, err := LerProtocolosLocal(s, nil); return err }},
	}
	for _, tipo := range tipos {
		t.Run(tipo.nome, func(t *testing.T) {
			primeira := linhas("101", tipo.campos, tipo.valores, tipo.extras)
			segunda := linhas("102", tipo.campos, tipo.valores, tipo.extras)
			montar := func(a, b string) string { return `<table id="` + tipo.tabela + `">` + a + b + "</table>" }
			if err := tipo.ler(montar(primeira, segunda)); err != nil {
				t.Fatalf("fixture válida: %v", err)
			}
			if err := tipo.ler("<p>Sessão expirada</p>"); err == nil {
				t.Fatal("sem tabela deveria falhar")
			}
			// A coluna existe na tabela, mas falta em uma das linhas. O leitor
			// deve rejeitar a captura em vez de aceitar dados desordenados.
			for _, campo := range tipo.campos[1:] {
				if err := tipo.ler(montar(strings.Replace(primeira, "101_"+campo, "101_outra_coluna", 1), segunda)); err == nil {
					t.Errorf("linha sem %s foi aceita", campo)
				}
			}
			for i, v := range tipo.valores {
				if !strings.Contains(v, "/2026") && tipo.campos[i] != "diasParados" {
					continue
				}
				ruins := append([]string(nil), tipo.valores...)
				ruins[i] = "dado inválido"
				if err := tipo.ler(montar(linhas("101", tipo.campos, ruins, tipo.extras), segunda)); err == nil {
					t.Errorf("valor inválido para %s foi aceito", tipo.campos[i])
				}
			}
			if err := tipo.ler(montar(linhas("101", tipo.campos, tipo.valores, ""), segunda)); err == nil {
				t.Error("linha sem atributos complementares foi aceita")
			}
			if err := tipo.ler(montar(linhas("101", tipo.campos, tipo.valores, ""), "")); err == nil {
				t.Error("tabela sem atributos complementares foi aceita")
			}
		})
	}
}
