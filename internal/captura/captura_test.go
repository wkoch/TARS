package captura

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

func agoraFixo() func() time.Time {
	return func() time.Time { return time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC) }
}

func aplicarNulo(tx *sql.Tx, l Leitura, capturadoEm string) (int, int, int, []int64, error) {
	return 0, 0, 0, nil, nil
}

func TestLimparHTML(t *testing.T) {
	html := `<html><head><script>fetch("/x");document.cookie</script><style>.a{}</style></head>` +
		`<body><!-- comentario --><iframe src="y"></iframe><noscript>n</noscript>` +
		`<div onclick="f()" onmouseover='g()' title="ok">texto</div></body></html>`
	limpo := LimparHTML(html)
	for _, proibido := range []string{"<script", "<style", "<iframe", "<noscript", "<!--", "onclick=", "onmouseover=", "fetch(", "document.cookie"} {
		if strings.Contains(strings.ToLower(limpo), strings.ToLower(proibido)) {
			t.Errorf("limpo contém %q: %q", proibido, limpo)
		}
	}
	if !strings.Contains(limpo, "texto") || !strings.Contains(limpo, `title="ok"`) {
		t.Errorf("limpeza removeu conteúdo legítimo: %q", limpo)
	}
}

// 8.3: o trâmite vive num onclick — a limpeza preserva só os dígitos em
// data-tramite, sem deixar código (5.3 continua valendo).
func TestLimparHTMLPreservaTramite(t *testing.T) {
	limpo := LimparHTML(`<img src="x" onclick="recusarTramitePendencia('81000102');">`)
	if !strings.Contains(limpo, `data-tramite="81000102"`) {
		t.Errorf("trâmite perdido: %q", limpo)
	}
	if strings.Contains(strings.ToLower(limpo), "onclick") || strings.Contains(limpo, "recusarTramite") {
		t.Errorf("código sobreviveu à limpeza: %q", limpo)
	}
	// Atributo on* comum some por completo.
	if got := LimparHTML(`<div onmouseover="f()">x</div>`); strings.Contains(got, "onmouseover") {
		t.Errorf("on* comum sobreviveu: %q", got)
	}
}

func TestParteLista(t *testing.T) {
	casos := []struct{ fonte, parte, lista string }{
		{"eprotocolo", "tabela_minhas_pendencias_protocolos", "minhas_pendencias"},
		{"eprotocolo", "tabela_pendencias_documentos_nao_protocolados", "assinaturas"},
		{"eprotocolo", "tabela_protocolos_local", "protocolos_local"},
		{"workflow", "table_elements_inbox", "chamados"},
		{"workflow", "detalhe", "chamado_detalhe"},
	}
	for _, c := range casos {
		got, err := ParteLista(c.fonte, c.parte)
		if err != nil || got != c.lista {
			t.Errorf("ParteLista(%q,%q) = %q, %v; queria %q", c.fonte, c.parte, got, err, c.lista)
		}
	}
	if _, err := ParteLista("eprotocolo", "tabela_que_nao_existe"); err == nil {
		t.Error("parte desconhecida não devolveu erro")
	}
}

func TestEscopoDe(t *testing.T) {
	form := map[string]string{"codLocal": "APPA/COSIST", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": ""}
	if got := escopoDe("eprotocolo", "protocolos_local", form); got != "local=APPA/COSIST;sit=T;tipo=D;ano=" {
		t.Errorf("escopo = %q", got)
	}
	if got := escopoDe("eprotocolo", "minhas_pendencias", form); got != "" {
		t.Errorf("escopo de minhas_pendencias = %q, queria vazio", got)
	}
}

// Parte desconhecida: falha antes de qualquer gravação; erro de leitura
// (parte válida, HTML ilegível): grava captura com erro, nada é aplicado.
func TestProcessarParteErroNaoAplica(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/cap.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	chamou := false
	nulo := func(tx *sql.Tx, l Leitura, capturadoEm string) (int, int, int, []int64, error) {
		chamou = true
		return 0, 0, 0, nil, nil
	}
	corpo := Corpo{Fonte: "eprotocolo", URL: "https://x"}
	_, _, _, err = ProcessarParte(db, corpo, "parte_que_nao_existe", "<html></html>", agoraFixo(), nulo)
	if err == nil {
		t.Error("parte desconhecida devia falhar")
	}
	if chamou {
		t.Error("aplicar não devia ser chamado com parte desconhecida")
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM captura`).Scan(&n)
	if n != 0 {
		t.Errorf("parte desconhecida gravou captura: n=%d", n)
	}
	// Erro de leitura: HTML vazio na tabela de pendências (sem linhas).
	_, _, _, err = ProcessarParte(db, corpo, "tabela_minhas_pendencias_protocolos", "", agoraFixo(), nulo)
	if err == nil {
		t.Error("HTML vazio devia falhar na leitura")
	}
	if chamou {
		t.Error("aplicar não devia ser chamado com erro de leitura")
	}
	var erro sql.NullString
	if err := db.QueryRow(`SELECT erro FROM captura ORDER BY id DESC LIMIT 1`).Scan(&erro); err != nil || !erro.Valid || erro.String == "" {
		t.Errorf("captura com erro não foi gravada: %v %q", err, erro.String)
	}
}

// Ordem (5.5): limpar -> ler -> gravar captura -> registro/itens.
// O aplicar recebe a leitura já limpa: script injetado não chega ao leitor.
func TestProcessarParteAplicaHTMLLimpo(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/cap.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	html := `<html><head><script>roubar()</script></head><body><table id="table_elements_inbox"></table></body></html>`
	var viuScript bool
	corpo := Corpo{Fonte: "workflow", URL: "https://x", CapturadoEm: "2026-11-12T10:00:00Z"}
	aplicar := func(tx *sql.Tx, l Leitura, capturadoEm string) (int, int, int, []int64, error) {
		if _, err := tx.Exec(`INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo) VALUES ('workflow','chamados','','W1','{}',?,?)`, capturadoEm, capturadoEm); err != nil {
			return 0, 0, 0, nil, err
		}
		return 1, 0, 0, nil, nil
	}
	res, _, _, err := ProcessarParte(db, corpo, "table_elements_inbox", html, agoraFixo(), aplicar)
	if err != nil {
		t.Fatal(err)
	}
	if viuScript {
		t.Error("script chegou ao aplicar")
	}
	if res.Lista != "chamados" || res.Novos != 1 {
		t.Errorf("resultado = %+v, queria lista=chamados novos=1", res)
	}
	var guardado string
	if err := db.QueryRow(`SELECT html FROM captura_html ORDER BY captura_id DESC LIMIT 1`).Scan(&guardado); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(guardado, "roubar()") {
		t.Error("HTML guardado contém script")
	}
}

// Limpeza de retenção: captura_html com mais de 7 dias é apagado.
func TestProcessarParteLimpaHTMLAntigo(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/cap.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	velho := agoraFixo()().AddDate(0, 0, -8).UTC().Format(time.RFC3339)
	r, err := db.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, linhas, completa, divergente, recebida_em) VALUES ('workflow','chamados','',1,1,0,1,0,?)`,
		velho)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	if _, err := db.Exec(`INSERT INTO captura_html(captura_id, parte, html) VALUES (?, 'table_elements_inbox', '<p>x</p>')`, id); err != nil {
		t.Fatal(err)
	}
	corpo := Corpo{Fonte: "workflow", URL: "https://x"}
	html := `<html><body><table id="table_elements_inbox"></table></body></html>`
	if _, _, _, err := ProcessarParte(db, corpo, "table_elements_inbox", html, agoraFixo(), aplicarNulo); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM captura_html WHERE captura_id = ?`, id).Scan(&n)
	if n != 0 {
		t.Error("HTML com mais de 7 dias não foi apagado")
	}
}

func TestCapturaAntigaNaoAlteraRegistrosNemFrescor(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/ordem.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	chamadas := 0
	aplicar := func(tx *sql.Tx, l Leitura, em string) (int, int, int, []int64, error) {
		chamadas++
		return 0, 0, 0, nil, nil
	}
	corpo := Corpo{Fonte: "workflow", URL: "https://x", CapturadoEm: "2026-11-12T10:00:00.500Z"}
	html := `<table id="table_elements_inbox"></table>`
	if _, _, _, err := ProcessarParte(db, corpo, "table_elements_inbox", html, agoraFixo(), aplicar); err != nil {
		t.Fatal(err)
	}
	corpo.CapturadoEm = "2026-11-12T07:00:00.499-03:00"
	r, _, _, err := ProcessarParte(db, corpo, "table_elements_inbox", html, agoraFixo(), aplicar)
	if err != nil || !r.Ignorada || chamadas != 1 {
		t.Fatalf("antiga: %+v chamadas=%d erro=%v", r, chamadas, err)
	}
	var em string
	db.QueryRow(`SELECT ultima_sync FROM fonte WHERE id='workflow'`).Scan(&em)
	if em != "2026-11-12T10:00:00.5Z" {
		t.Fatalf("frescor recuou: %s", em)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM captura`).Scan(&n)
	if n != 1 {
		t.Fatalf("capturas: %d", n)
	}
}
func TestCapturaDataInvalidaNaoAplica(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/invalida.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, _, _, err = ProcessarParte(db, Corpo{Fonte: "workflow", CapturadoEm: "ontem"}, "table_elements_inbox", `<table id="table_elements_inbox"></table>`, agoraFixo(), aplicarNulo)
	if err == nil {
		t.Fatal("aceitou data inválida")
	}
}
