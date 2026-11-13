package web

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"tars/internal/itens"
)

// postParte envia uma captura com uma parte e devolve o corpo decodificado.
func postParte(t *testing.T, s *Servidor, fonte, parte, html string, form map[string]string) (int, map[string]any) {
	t.Helper()
	if form == nil {
		form = map[string]string{}
	}
	corpo := map[string]any{
		"fonte": fonte, "url": "https://x", "capturado_em": "2026-11-12T10:00:00Z",
		"partes": map[string]any{parte: html}, "formulario": form,
	}
	w := postCaptura(t, s, "tok", corpo, "", "", nil)
	var resp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	return w.Code, resp
}

func contar(t *testing.T, s *Servidor, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestConciliadorPendencias(t *testing.T) {
	s := servidorCaptura(t, "tok")
	html := lerAmostra(t, "eprotocolo/inicial_pendencias.html")
	code, _ := postParte(t, s, "eprotocolo", "tabela_minhas_pendencias_protocolos", html, nil)
	if code != 200 {
		t.Fatalf("captura = %d", code)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM item WHERE tipo = 'protocolo'`); n != 4 {
		t.Fatalf("protocolos = %d, queria 4", n)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM item WHERE tipo = 'assinatura'`); n != 0 {
		t.Fatalf("assinatura nesta parte = %d, queria 0", n)
	}
	// recaptura sem a linha 70000001 marca saiu
	idx := strings.Index(html, "70000001_protocoloFormatadoComPrioridadeRestricao")
	if idx < 0 {
		t.Fatal("amostra sem 70000001")
	}
	// encontra o <tr> anterior e o </tr> posterior
	ini := strings.LastIndex(html[:idx], "<tr>")
	fimRel := strings.Index(html[idx:], "</tr>")
	if ini < 0 || fimRel < 0 {
		t.Fatal("não achei o tr da 70000001")
	}
	htmlSem := html[:ini] + html[idx+fimRel+len("</tr>"):]
	// mantém a captura completa: ajusta o total de 4 para 3
	htmlSem = strings.Replace(htmlSem, "Total de 4 registros", "Total de 3 registros", -1)
	code, _ = postParte(t, s, "eprotocolo", "tabela_minhas_pendencias_protocolos", htmlSem, nil)
	if code != 200 {
		t.Fatalf("recaptura = %d", code)
	}
	var saiu string
	_ = s.db.QueryRow(`SELECT COALESCE(saiu_da_fonte,'') FROM item WHERE fonte='eprotocolo' AND chave_fonte='proto:990012345'`).Scan(&saiu)
	if saiu == "" {
		t.Fatal("proto:990012345 deveria ter saiu_da_fonte")
	}
	// com ela de volta, limpa
	code, _ = postParte(t, s, "eprotocolo", "tabela_minhas_pendencias_protocolos", html, nil)
	if code != 200 {
		t.Fatalf("recaptura 3 = %d", code)
	}
	_ = s.db.QueryRow(`SELECT COALESCE(saiu_da_fonte,'') FROM item WHERE fonte='eprotocolo' AND chave_fonte='proto:990012345'`).Scan(&saiu)
	if saiu != "" {
		t.Fatalf("voltou: saiu_da_fonte deveria limpar, veio %q", saiu)
	}
	var estado string
	_ = s.db.QueryRow(`SELECT estado FROM item WHERE fonte='eprotocolo' AND chave_fonte='proto:990012345'`).Scan(&estado)
	if estado == "concluido" || estado == "descartado" {
		t.Fatalf("sair da lista não muda estado, veio %q", estado)
	}
}

func TestConciliadorLocalCosist(t *testing.T) {
	s := servidorCaptura(t, "tok")
	html := lerAmostra(t, "eprotocolo/local_normal_cosist.html")
	form := map[string]string{"codLocal": "APPA/COSIST", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": ""}
	code, _ := postParte(t, s, "eprotocolo", "tabela_protocolos_local", html, form)
	if code != 200 {
		t.Fatalf("captura = %d", code)
	}
	var doSetor int
	_ = s.db.QueryRow(`SELECT do_setor FROM item WHERE fonte='eprotocolo' AND chave_fonte='proto:990100001'`).Scan(&doSetor)
	if doSetor != 0 {
		t.Fatalf("990100001 meu: do_setor = %d", doSetor)
	}
	_ = s.db.QueryRow(`SELECT do_setor FROM item WHERE fonte='eprotocolo' AND chave_fonte='proto:990100005'`).Scan(&doSetor)
	if doSetor != 1 {
		t.Fatalf("990100005 setor: do_setor = %d", doSetor)
	}
	for _, chave := range []string{"proto:990100002", "proto:990100003", "proto:990100004", "proto:990100006"} {
		if n := contar(t, s, `SELECT COUNT(*) FROM item WHERE fonte='eprotocolo' AND chave_fonte = ?`, chave); n != 0 {
			t.Fatalf("%s não deveria virar item, veio %d", chave, n)
		}
	}
	// parcial gtec não marca ausência: usa outro escopo, então nada muda aqui;
	// confirma que a captura parcial não marcou ausente nos registros dela
	gtec := lerAmostra(t, "eprotocolo/local_normal_gtec_p2de3.html")
	formG := map[string]string{"codLocal": "APPA/GTEC", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": ""}
	code, _ = postParte(t, s, "eprotocolo", "tabela_protocolos_local", gtec, formG)
	if code != 200 {
		t.Fatalf("gtec = %d", code)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM registro WHERE fonte='eprotocolo' AND lista='protocolos_local' AND escopo LIKE '%GTEC%' AND ausente_desde IS NOT NULL`); n != 0 {
		t.Fatalf("parcial não marca ausência, veio %d", n)
	}
}

func TestConciliadorInboxEDetalhe(t *testing.T) {
	s := servidorCaptura(t, "tok")
	html := lerAmostra(t, "workflow/inbox.html")
	// A extensão (browser) envia o DOM serializado em UTF-8; as amostras em
	// disco estão em latin-1, então converte aqui para simular o envio real.
	html = latin1BytesParaUTF8([]byte(html))
	code, _ := postParte(t, s, "workflow", "table_elements_inbox", html, nil)
	if code != 200 {
		t.Fatalf("inbox = %d", code)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM item WHERE tipo = 'chamado'`); n != 4 {
		t.Fatalf("chamados = %d, queria 4", n)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM item WHERE tipo = 'chamado' AND do_setor = 1`); n != 2 {
		t.Fatalf("chamados do setor = %d, queria 2", n)
	}
	// detalhe do P-90002-15: 5 úteis após 06/10/2026 -> 2026-10-14 (pula fds + 12/10)
	det := latin1BytesParaUTF8([]byte(lerAmostra(t, "workflow/detalhe_984_aproximado.html")))
	corpo := map[string]any{
		"fonte": "workflow", "url": "https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=9000002&activity_id=984",
		"capturado_em": "2026-11-12T10:00:00Z",
		"partes":       map[string]any{"detalhe": det},
	}
	r := postCapturaRaw(t, s, corpo)
	if r.Code != 200 {
		t.Fatalf("detalhe = %d (%s)", r.Code, r.Body.String())
	}
	var prazo, titulo, extra string
	_ = s.db.QueryRow(`SELECT COALESCE(prazo,''), titulo, COALESCE(extra,'{}') FROM item WHERE fonte='workflow' AND chave_fonte='wf:9000002'`).Scan(&prazo, &titulo, &extra)
	if prazo != "2026-10-14" {
		t.Fatalf("prazo detalhe = %q, queria 2026-10-14", prazo)
	}
	if !strings.Contains(titulo, "P-90002-15") {
		t.Fatalf("título sem numero: %q", titulo)
	}
	// manual não é sobrescrito
	if _, err := s.db.Exec(`UPDATE item SET prazo = '2026-12-31', extra = '{"prazo_manual":true}' WHERE fonte='workflow' AND chave_fonte='wf:9000002'`); err != nil {
		t.Fatal(err)
	}
	r2 := postCapturaRaw(t, s, corpo)
	if r2.Code != 200 {
		t.Fatalf("redetalhe = %d", r2.Code)
	}
	_ = s.db.QueryRow(`SELECT COALESCE(prazo,'') FROM item WHERE fonte='workflow' AND chave_fonte='wf:9000002'`).Scan(&prazo)
	if prazo != "2026-12-31" {
		t.Fatalf("manual sobrescrito: %q", prazo)
	}
}

func postCapturaRaw(t *testing.T, s *Servidor, corpo map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return postCaptura(t, s, "tok", corpo, "", "", nil)
}

func latin1ParaUTF8(s string) string {
	return latin1BytesParaUTF8([]byte(s))
}

func latin1BytesParaUTF8(b []byte) string {
	out := make([]rune, 0, len(b))
	for _, c := range b {
		out = append(out, rune(c))
	}
	return string(out)
}

func TestFaxinaArquivarEFoco(t *testing.T) {
	s := servidorCaptura(t, "tok")
	html := lerAmostra(t, "eprotocolo/local_arquivo_cosist.html")
	form := map[string]string{"codLocal": "APPA/COSIST", "indProcessoLocal": "O", "tipoProcessoLocal": "D", "anoFiltro": ""}
	code, _ := postParte(t, s, "eprotocolo", "tabela_protocolos_local", html, form)
	if code != 200 {
		t.Fatalf("arquivo = %d", code)
	}
	// o lote arquivar:APPA/COSIST tem 2 itens (o terceiro tem outro motivo)
	r := httptest.NewRequest("GET", "/faxina", nil)
	r.Host = "127.0.0.1:7878"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("faxina = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Arquivar 2 protocolos (APPA/COSIST)") {
		t.Fatalf("lote arquivar ausente: %s", w.Body.String()[:2000])
	}
	// pôr no foco cria a tarefa
	r2 := httptest.NewRequest("POST", "/faxina/foco", strings.NewReader("lote=arquivar:APPA/COSIST"))
	r2.Host = "127.0.0.1:7878"
	r2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r2.Header.Set("X-CSRF-Token", s.csrf)
	w2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(w2, r2)
	if w2.Code != 200 {
		t.Fatalf("foco = %d (%s)", w2.Code, w2.Body.String())
	}
	var titulo, pronto string
	_ = s.db.QueryRow(`SELECT titulo, pronto_quando FROM item WHERE tipo='tarefa' ORDER BY id DESC LIMIT 1`).Scan(&titulo, &pronto)
	if titulo != "Arquivar 2 protocolos (APPA/COSIST)" {
		t.Fatalf("título foco = %q", titulo)
	}
	if pronto != "a lista no eProtocolo chegar a zero" {
		t.Fatalf("pronto_quando = %q", pronto)
	}
	// nova captura sem os dois conclui a tarefa
	htmlSem := html
	for _, alvo := range []string{"990200001", "990200002"} {
		for {
			idx := strings.Index(htmlSem, alvo+"_motivo")
			if idx < 0 {
				break
			}
			htmlSem = htmlSem[:idx] + "REMOVIDO_motivo" + htmlSem[idx+len(alvo+"_motivo"):]
		}
	}
	_ = htmlSem
	// monta html só com o terceiro protocolo: remove os trs dos dois primeiros
	// (simplificação: captura vazia do mesmo escopo marca ausência de todos)
	terceiro := extrairLinha(html, "990200003")
	if terceiro == "" {
		t.Fatal("sem terceiro protocolo na amostra")
	}
	htmlSoTerceiro := substituirTabela(html, terceiro)
	// captura completa: ajusta o total para 1 linha
	htmlSoTerceiro = strings.Replace(htmlSoTerceiro, "Total de 3 registros", "Total de 1 registro", -1)
	code, _ = postParte(t, s, "eprotocolo", "tabela_protocolos_local", htmlSoTerceiro, form)
	if code != 200 {
		t.Fatalf("recaptura arquivo = %d", code)
	}
	var estado string
	_ = s.db.QueryRow(`SELECT estado FROM item WHERE tipo='tarefa' ORDER BY id DESC LIMIT 1`).Scan(&estado)
	if estado != "concluido" {
		t.Fatalf("tarefa deveria concluir, veio %q", estado)
	}
}

func extrairLinha(html, cod string) string {
	marca := cod + "_nomeInteressadoNaoAutoridadeOuAutoridade"
	idx := strings.Index(html, marca)
	if idx < 0 {
		return ""
	}
	ini := strings.LastIndex(html[:idx], "<tr")
	if ini < 0 {
		return ""
	}
	fimRel := strings.Index(html[idx:], "</tr>")
	if fimRel < 0 {
		return ""
	}
	return html[ini : idx+fimRel+len("</tr>")]
}

func substituirTabela(html, linhaUnica string) string {
	// troca o conteúdo entre <tbody><tr> (cabeçalho) e </tbody></table> da tabela local
	marca := "tabela_protocolos_local"
	idx := strings.Index(html, marca)
	if idx < 0 {
		return html
	}
	ini := strings.Index(html[idx:], "</th>")
	if ini < 0 {
		return html
	}
	ini += idx
	// fim do cabeçalho: </tr> após ini
	fimCab := strings.Index(html[ini:], "</tr>")
	fimCab += ini + len("</tr>")
	fimTab := strings.Index(html[fimCab:], "</tbody>")
	if fimTab < 0 {
		return html
	}
	fimTab += fimCab
	return html[:fimCab] + linhaUnica + html[fimTab:]
}

func TestPrazoManualPreservaExtra(t *testing.T) {
	s := servidorCaptura(t, "tok")
	html := latin1BytesParaUTF8([]byte(lerAmostra(t, "workflow/inbox.html")))
	code, _ := postParte(t, s, "workflow", "table_elements_inbox", html, nil)
	if code != 200 {
		t.Fatalf("inbox = %d", code)
	}
	if _, err := s.db.Exec(`UPDATE item SET extra = '{"iid":"9000001","categoria":"x"}' WHERE fonte='workflow' AND chave_fonte='wf:9000001'`); err != nil {
		t.Fatal(err)
	}
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item WHERE fonte='workflow' AND chave_fonte='wf:9000001'`).Scan(&id)
	rep := itens.Novo(s.db)
	if err := rep.EditarPrazo(id, "2026-12-20"); err != nil {
		t.Fatal(err)
	}
	var extra string
	_ = s.db.QueryRow(`SELECT extra FROM item WHERE id = ?`, id).Scan(&extra)
	if !strings.Contains(extra, `"prazo_manual":true`) {
		t.Fatalf("sem prazo_manual: %s", extra)
	}
	if !strings.Contains(extra, `"categoria":"x"`) {
		t.Fatalf("extra existente perdido: %s", extra)
	}
	if err := rep.EditarPrazo(id, ""); err != nil {
		t.Fatal(err)
	}
	var prazo string
	_ = s.db.QueryRow(`SELECT COALESCE(prazo,''), extra FROM item WHERE id = ?`, id).Scan(&prazo, &extra)
	if prazo != "" {
		t.Fatalf("prazo deveria limpar, veio %q", prazo)
	}
	if !strings.Contains(extra, `"prazo_manual":true`) {
		t.Fatalf("limpar perdeu manual: %s", extra)
	}
}
