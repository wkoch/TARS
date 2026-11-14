package web

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCapturaAtrasadaNaoFazItemSairDaFonte(t *testing.T) {
	s := servidorCaptura(t, "tok")
	html := lerAmostra(t, "eprotocolo/inicial_pendencias.html")
	idx := strings.Index(html, "70000001_protocoloFormatadoComPrioridadeRestricao")
	if idx < 0 {
		t.Fatal("linha ausente da amostra")
	}
	ini := strings.LastIndex(html[:idx], "<tr>")
	fim := strings.Index(html[idx:], "</tr>")
	menos := strings.ReplaceAll(html[:ini]+html[idx+fim+len("</tr>"):], "Total de 4 registros", "Total de 3 registros")
	for i, h := range []string{html, menos} {
		em := []string{"2026-11-14T10:00:00Z", "2026-11-13T10:00:00Z"}[i]
		w := postCaptura(t, s, "tok", map[string]any{"fonte": "eprotocolo", "url": "https://x", "capturado_em": em, "partes": map[string]any{"tabela_minhas_pendencias_protocolos": h}, "formulario": map[string]string{}}, "", "", nil)
		if w.Code != 200 {
			t.Fatalf("captura: %d %s", w.Code, w.Body.String())
		}
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM item WHERE saiu_da_fonte IS NOT NULL`); n != 0 {
		t.Fatalf("%d itens saíram por captura antiga", n)
	}
}
func TestTrabalhadoresDaIAParamAntesDeFecharBanco(t *testing.T) {
	s := servidorFluxo(t)
	ctx, cancelar := context.WithCancel(context.Background())
	esperar := s.IniciarIA(ctx)
	cancelar()
	fim := make(chan struct{})
	go func() { esperar(); close(fim) }()
	select {
	case <-fim:
	case <-time.After(time.Second):
		t.Fatal("trabalhadores não encerraram")
	}
}
