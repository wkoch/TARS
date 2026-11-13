package conciliador

import (
	"database/sql"
	"strings"
	"testing"

	"tars/internal/dados"
)

func bancoTeste(t *testing.T, nome string) *sql.DB {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/conc.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`UPDATE config SET valor = ? WHERE chave = 'usuario.nome'`, nome); err != nil {
		t.Fatal(err)
	}
	return db
}

func aplicar(t *testing.T, db *sql.DB, l Leitura) (novos, atualizados, sairam int) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	n, a, s, _, err := Aplicar(tx, db, l, "2026-11-12T10:00:00Z")
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return n, a, s
}

func linha(chave string, campos map[string]any) Linha {
	return Linha{Chave: chave, Dados: campos}
}

// Sem nome configurado: registro é gravado mas nenhum item é criado (10).
func TestSemNomeNaoCriaItem(t *testing.T) {
	db := bancoTeste(t, "")
	l := Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true,
		Linhas: []Linha{linha("990012345", map[string]any{
			"Numero": "990012345", "NumeroFmt": "99.001.234-5", "Detalhamento": "Assunto X",
			"Interessado": "Fulano", "Assunto": "A", "Finalidade": "F", "Envio": "2026-11-10T10:00:00Z",
		})}}
	if n, _, _ := aplicar(t, db, l); n != 0 {
		t.Errorf("novos = %d, queria 0 sem usuario.nome", n)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM registro`).Scan(&n)
	if n != 1 {
		t.Errorf("registro não foi gravado: n=%d", n)
	}
}

// Minhas pendências: cria 1 protocolo; recaptura sem a linha marca saiu;
// com a linha de volta limpa (10.7).
func TestSaiuEVoltouProtocolo(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	completa := Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true,
		Linhas: []Linha{linha("990012345", map[string]any{
			"Numero": "990012345", "NumeroFmt": "99.001.234-5", "Detalhamento": "Assunto X",
			"Interessado": "Fulano", "Assunto": "A", "Finalidade": "F", "Envio": "2026-11-10T10:00:00Z",
		})}}
	if n, _, _ := aplicar(t, db, completa); n != 1 {
		t.Fatalf("novos = %d, queria 1", n)
	}
	vazia := Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true}
	if _, _, s := aplicar(t, db, vazia); s != 1 {
		t.Fatalf("sairam = %d, queria 1", s)
	}
	var estado, saiu sql.NullString
	_ = db.QueryRow(`SELECT estado, saiu_da_fonte FROM item WHERE chave_fonte = 'proto:990012345'`).Scan(&estado, &saiu)
	if !saiu.Valid || estado.String == "concluido" {
		t.Errorf("saiu-da-fonte não deve mudar estado: estado=%q saiu=%q", estado.String, saiu.String)
	}
	if _, _, _ = aplicar(t, db, completa); true {
		var saiu2 sql.NullString
		_ = db.QueryRow(`SELECT saiu_da_fonte FROM item WHERE chave_fonte = 'proto:990012345'`).Scan(&saiu2)
		if saiu2.Valid {
			t.Errorf("voltou mas saiu_da_fonte continua: %q", saiu2.String)
		}
	}
	var ev int
	_ = db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo IN ('saiu_da_fonte','voltou_a_fonte')`).Scan(&ev)
	if ev < 2 {
		t.Errorf("eventos saiu/voltou = %d, queria >= 2", ev)
	}
}

// Reabertura: Envio mudou e o item estava concluído -> volta a triado (10.1).
func TestReaberturaProtocolo(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	base := map[string]any{"Numero": "990012345", "NumeroFmt": "99.001.234-5", "Detalhamento": "A",
		"Assunto": "A", "Finalidade": "F", "Interessado": "Fulano", "Envio": "2026-11-10T10:00:00Z"}
	aplicar(t, db, Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true,
		Linhas: []Linha{linha("990012345", base)}})
	if _, err := db.Exec(`UPDATE item SET estado = 'concluido' WHERE chave_fonte = 'proto:990012345'`); err != nil {
		t.Fatal(err)
	}
	base["Envio"] = "2026-11-12T10:00:00Z" // voltou ao local
	if _, a, _ := aplicar(t, db, Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true,
		Linhas: []Linha{linha("990012345", base)}}); a != 1 {
		t.Fatalf("atualizados = %d, queria 1", a)
	}
	var estado, entrou string
	_ = db.QueryRow(`SELECT estado, entrou_em FROM item WHERE chave_fonte = 'proto:990012345'`).Scan(&estado, &entrou)
	if estado != "triado" {
		t.Errorf("estado = %q, queria triado", estado)
	}
	if !strings.HasPrefix(entrou, "2026-11-12") {
		t.Errorf("entrou_em = %q, queria 2026-11-12", entrou)
	}
	var ev int
	_ = db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'estado'`).Scan(&ev)
	if ev != 1 {
		t.Errorf("evento estado = %d, queria 1", ev)
	}
}
func TestParcialNaoMarcaAusencia(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	cheia := Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true,
		Linhas: []Linha{linha("990012345", map[string]any{"Numero": "990012345", "Envio": "2026-11-10T10:00:00Z"})}}
	aplicar(t, db, cheia)
	parcial := Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: false}
	if _, _, s := aplicar(t, db, parcial); s != 0 {
		t.Errorf("parcial marcou sairam=%d", s)
	}
	var aus sql.NullString
	_ = db.QueryRow(`SELECT ausente_desde FROM registro WHERE chave = '990012345'`).Scan(&aus)
	if aus.Valid {
		t.Errorf("parcial marcou ausente_desde=%q", aus.String)
	}
}

// Protocolos local (10.3): meu, do setor sem dono, e os que são só registro.
func TestProtocolosLocalRegras(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	esc := "local=APPA/COSIST;sit=T;tipo=D;ano="
	l := Leitura{Fonte: "eprotocolo", Lista: "protocolos_local", Escopo: esc, Completa: true, Linhas: []Linha{
		linha("990100001", map[string]any{"Numero": "990100001", "NumeroFmt": "99.010.000-1", "Detalhamento": "A", "Assunto": "A", "Interessado": "X", "AtribuidoPara": "Usuário Teste", "Situacao": "pendencia", "Envio": "2026-11-10T10:00:00Z"}),
		linha("990100005", map[string]any{"Numero": "990100005", "NumeroFmt": "99.010.000-5", "Detalhamento": "E", "Assunto": "E", "Interessado": "Y", "AtribuidoPara": "", "Situacao": "nao_analisado", "Envio": "2026-11-10T10:00:00Z"}),
		linha("990100003", map[string]any{"Numero": "990100003", "NumeroFmt": "99.010.000-3", "Detalhamento": "C", "Assunto": "C", "Interessado": "Z", "AtribuidoPara": "", "Situacao": "analisado_sem_pendencia", "Envio": "2026-11-10T10:00:00Z"}),
		linha("990100006", map[string]any{"Numero": "990100006", "NumeroFmt": "99.010.000-6", "Detalhamento": "F", "Assunto": "F", "Interessado": "W", "AtribuidoPara": "Outra Pessoa", "Situacao": "pendencia", "Envio": "2026-11-10T10:00:00Z"}),
	}}
	if n, _, _ := aplicar(t, db, l); n != 2 {
		t.Fatalf("novos = %d, queria 2 (meu + setor)", n)
	}
	var ds int
	_ = db.QueryRow(`SELECT do_setor FROM item WHERE chave_fonte = 'proto:990100005'`).Scan(&ds)
	if ds != 1 {
		t.Errorf("setor do_setor = %d, queria 1", ds)
	}
	for _, chave := range []string{"proto:990100003", "proto:990100006"} {
		var n int
		_ = db.QueryRow(`SELECT COUNT(*) FROM item WHERE chave_fonte = ?`, chave).Scan(&n)
		if n != 0 {
			t.Errorf("%s virou item, devia ser só registro", chave)
		}
	}
	// Item do setor que ganha dono de outra pessoa: marca saiu (10.3).
	l2 := Leitura{Fonte: "eprotocolo", Lista: "protocolos_local", Escopo: esc, Completa: true, Linhas: []Linha{
		linha("990100005", map[string]any{"Numero": "990100005", "NumeroFmt": "99.010.000-5", "Detalhamento": "E", "Assunto": "E", "Interessado": "Y", "AtribuidoPara": "Outra Pessoa", "Situacao": "pendencia", "Envio": "2026-11-10T10:00:00Z"}),
	}}
	aplicar(t, db, l2)
	var saiu sql.NullString
	_ = db.QueryRow(`SELECT saiu_da_fonte FROM item WHERE chave_fonte = 'proto:990100005'`).Scan(&saiu)
	if !saiu.Valid {
		t.Error("setor com dono alheio devia marcar saiu_da_fonte")
	}
}

// Assinaturas (10.2): cria por trâmite, com prazo; recaptura atualiza.
func TestAssinaturas(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	l := Leitura{Fonte: "eprotocolo", Lista: "assinaturas", Completa: true, Linhas: []Linha{
		linha("81000102", map[string]any{
			"Tramite": "81000102", "Identificacao": "3000102", "Documento": "CI 1/2026",
			"Detalhamento": "Aviso", "Solicitante": "Beltrana", "Arquivo": "a.pdf",
			"Criada": "2026-11-11T14:59:00Z", "Prazo": "2026-11-18",
		}),
	}}
	if n, _, _ := aplicar(t, db, l); n != 1 {
		t.Fatalf("novos = %d, queria 1", n)
	}
	var prazo sql.NullString
	_ = db.QueryRow(`SELECT prazo FROM item WHERE chave_fonte = 'assin:81000102'`).Scan(&prazo)
	if !prazo.Valid || !strings.HasPrefix(prazo.String, "2026-11-18") {
		t.Errorf("prazo = %q, queria 2026-11-18", prazo.String)
	}
	var tipo string
	_ = db.QueryRow(`SELECT tipo FROM item WHERE chave_fonte = 'assin:81000102'`).Scan(&tipo)
	if tipo != "assinatura" {
		t.Errorf("tipo = %q", tipo)
	}
}
func TestChamadosDonos(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	l := Leitura{Fonte: "workflow", Lista: "chamados", Completa: true, Linhas: []Linha{
		linha("1", map[string]any{"IID": "1", "Numero": "P-1", "Categoria": "Rede", "AtribuidoA": "Usuário Teste", "Data": "2026-10-06T10:00:00Z"}),
		linha("2", map[string]any{"IID": "2", "Numero": "P-2", "Categoria": "Rede", "FilaDoSetor": true, "Data": "2026-10-06T10:00:00Z"}),
		linha("3", map[string]any{"IID": "3", "Numero": "P-3", "Categoria": "Rede", "AtribuidoA": "Outra Pessoa", "Data": "2026-10-06T10:00:00Z"}),
	}}
	if n, _, _ := aplicar(t, db, l); n != 2 {
		t.Fatalf("novos = %d, queria 2 (meu + setor)", n)
	}
	var setor int
	_ = db.QueryRow(`SELECT do_setor FROM item WHERE chave_fonte = 'wf:2'`).Scan(&setor)
	if setor != 1 {
		t.Errorf("wf:2 do_setor = %d, queria 1", setor)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM item WHERE chave_fonte = 'wf:3'`).Scan(&n)
	if n != 0 {
		t.Error("chamado de outra pessoa virou item")
	}
}

// Detalhe calcula prazo pelo SLA pulando fim de semana e feriado (10.5):
// abertura terça 06/10/2026, sla.alta=5 -> 14/10 (pula 10, 11 e 12/10 feriado).
func TestDetalhePrazoSLA(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	aplicar(t, db, Leitura{Fonte: "workflow", Lista: "chamados", Completa: true, Linhas: []Linha{
		linha("90002", map[string]any{"IID": "90002", "Numero": "P-90002-15", "Categoria": "Rede", "AtribuidoA": "Usuário Teste", "Data": "2026-10-06T09:00:00Z"}),
	}})
	det := Leitura{Fonte: "workflow", Lista: "chamado_detalhe", Linhas: []Linha{
		linha("90002", map[string]any{
			"IID": "90002", "Numero": "P-90002-15", "Descricao": "Internet lenta",
			"Solicitante": "Fulano", "Area": "GXYZ", "Prioridade": "alta",
			"Data": "2026-10-06T09:00:00Z",
		}),
	}}
	if _, a, _ := aplicar(t, db, det); a != 1 {
		t.Fatalf("atualizados = %d, queria 1", a)
	}
	var prazo sql.NullString
	_ = db.QueryRow(`SELECT prazo FROM item WHERE chave_fonte = 'wf:90002'`).Scan(&prazo)
	if !prazo.Valid || !strings.HasPrefix(prazo.String, "2026-10-14") {
		t.Errorf("prazo = %q, queria 2026-10-14", prazo.String)
	}
}

// Prazo manual não é sobrescrito pelo detalhe (10.6).
func TestDetalhePreservaPrazoManual(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	aplicar(t, db, Leitura{Fonte: "workflow", Lista: "chamados", Completa: true, Linhas: []Linha{
		linha("90003", map[string]any{"IID": "90003", "Numero": "P-3", "Categoria": "Rede", "AtribuidoA": "Usuário Teste", "Data": "2026-10-06T09:00:00Z"}),
	}})
	manual := `{"prazo_manual":true}`
	if _, err := db.Exec(`UPDATE item SET prazo = '2026-12-31', extra = ? WHERE chave_fonte = 'wf:90003'`, manual); err != nil {
		t.Fatal(err)
	}
	aplicar(t, db, Leitura{Fonte: "workflow", Lista: "chamado_detalhe", Linhas: []Linha{
		linha("90003", map[string]any{"IID": "90003", "Numero": "P-3", "Descricao": "X", "Prioridade": "alta", "Data": "2026-10-06T09:00:00Z"}),
	}})
	var prazo string
	_ = db.QueryRow(`SELECT COALESCE(prazo,'') FROM item WHERE chave_fonte = 'wf:90003'`).Scan(&prazo)
	if prazo != "2026-12-31" {
		t.Errorf("prazo manual sobrescrito: %q", prazo)
	}
}

// Ramificações de risco: do_setor muda, saiu sem dono, SLA inválido.
func TestTrocaDonoSetor(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	esc := "local=APPA/COSIST;sit=T;tipo=D;ano="
	meu := map[string]any{"Numero": "990100007", "NumeroFmt": "99.010.000-7", "Detalhamento": "G", "Assunto": "G", "Interessado": "X", "AtribuidoPara": "", "Situacao": "nao_analisado", "Envio": "2026-11-10T10:00:00Z"}
	l := Leitura{Fonte: "eprotocolo", Lista: "protocolos_local", Escopo: esc, Completa: true, Linhas: []Linha{linha("990100007", meu)}}
	aplicar(t, db, l)
	// Virou meu: do_setor 1 -> 0, com evento campo_fonte.
	meu["AtribuidoPara"] = "Usuário Teste"
	if _, a, _ := aplicar(t, db, l); a != 1 {
		t.Fatalf("atualizados = %d, queria 1", a)
	}
	var ds int
	_ = db.QueryRow(`SELECT do_setor FROM item WHERE chave_fonte = 'proto:990100007'`).Scan(&ds)
	if ds != 0 {
		t.Errorf("do_setor = %d, queria 0", ds)
	}
	var ev int
	_ = db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'campo_fonte'`).Scan(&ev)
	if ev != 1 {
		t.Errorf("evento campo_fonte = %d, queria 1", ev)
	}
}

func TestSlaDias(t *testing.T) {
	cfg := map[string]string{"sla.urgencia": "2", "sla.alta": "5", "sla.media": "15", "sla.baixa": "30", "sla.emergencia": "0"}
	for prio, want := range map[string]int{"urgencia": 2, "URGENCIA": 2, "alta": 5, "media": 15, "baixa": 30, "emergencia": 0} {
		if n, ok := slaDias(cfg, prio); !ok || n != want {
			t.Errorf("slaDias(%q) = %d, %v; queria %d", prio, n, ok, want)
		}
	}
	if _, ok := slaDias(cfg, "inexistente"); ok {
		t.Error("prioridade inexistente devia dar false")
	}
	if _, ok := slaDias(map[string]string{}, "alta"); ok {
		t.Error("sem config devia dar false")
	}
}

func TestNumTipos(t *testing.T) {
	m := map[string]any{"f": float64(7), "i": 5, "s": "x"}
	if num(m, "f") != 7 || num(m, "i") != 5 || num(m, "s") != 0 || num(m, "falta") != 0 {
		t.Errorf("num = %d %d %d %d", num(m, "f"), num(m, "i"), num(m, "s"), num(m, "falta"))
	}
	if corta("abc", 5) != "abc" || corta("abcdef", 3) != "abc" {
		t.Error("corta")
	}
}

// Atualização de chamado existente: acompanha título provisório até o
// detalhe chegar; depois do detalhe, o título provisório é ignorado (10.4).
func TestChamadoAtualizaTituloProvisorio(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	base := Leitura{Fonte: "workflow", Lista: "chamados", Completa: true, Linhas: []Linha{
		linha("1", map[string]any{"IID": "1", "Numero": "P-1", "Categoria": "Rede", "AtribuidoA": "Usuário Teste", "Data": "2026-10-06T10:00:00Z"}),
	}}
	aplicar(t, db, base)
	mudou := Leitura{Fonte: "workflow", Lista: "chamados", Completa: true, Linhas: []Linha{
		linha("1", map[string]any{"IID": "1", "Numero": "P-1", "Categoria": "Telefonia", "AtribuidoA": "Usuário Teste", "Data": "2026-10-06T10:00:00Z"}),
	}}
	if _, a, _ := aplicar(t, db, mudou); a != 1 {
		t.Fatalf("atualizados = %d, queria 1", a)
	}
	// Detalhe chega: título vira o da descrição.
	aplicar(t, db, Leitura{Fonte: "workflow", Lista: "chamado_detalhe", Linhas: []Linha{
		linha("1", map[string]any{"IID": "1", "Numero": "P-1", "Descricao": "Internet lenta", "Prioridade": "", "Data": "2026-10-06T09:00:00Z"}),
	}})
	var titulo string
	_ = db.QueryRow(`SELECT titulo FROM item WHERE chave_fonte = 'wf:1'`).Scan(&titulo)
	if titulo != "P-1 · Internet lenta" {
		t.Fatalf("título = %q", titulo)
	}
	// Nova linha com categoria diferente: título do detalhe prevalece.
	if _, a, _ := aplicar(t, db, mudou); a != 0 {
		t.Errorf("com detalhe, provisório não devia atualizar: a=%d", a)
	}
}

// Assinatura recapturada com prazo novo atualiza; saiu volta (10.2/10.7).
func TestAssinaturaAtualizaEVoltou(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	campos := map[string]any{"Tramite": "81000102", "Identificacao": "3000102", "Documento": "CI 1/2026",
		"Detalhamento": "Aviso", "Solicitante": "Beltrana", "Arquivo": "a.pdf",
		"Criada": "2026-11-11T14:59:00Z", "Prazo": "2026-11-18"}
	l := Leitura{Fonte: "eprotocolo", Lista: "assinaturas", Completa: true, Linhas: []Linha{linha("81000102", campos)}}
	aplicar(t, db, l)
	campos["Prazo"] = "2026-11-20"
	if _, a, _ := aplicar(t, db, l); a != 1 {
		t.Errorf("atualizados = %d, queria 1", a)
	}
	// Saiu e voltou.
	if _, _, s := aplicar(t, db, Leitura{Fonte: "eprotocolo", Lista: "assinaturas", Completa: true}); s != 1 {
		t.Fatalf("sairam = %d, queria 1", s)
	}
	if _, _, s := aplicar(t, db, l); s != 0 {
		t.Errorf("sairam na volta = %d, queria 0", s)
	}
	var saiu sql.NullString
	_ = db.QueryRow(`SELECT saiu_da_fonte FROM item WHERE chave_fonte = 'assin:81000102'`).Scan(&saiu)
	if saiu.Valid {
		t.Error("voltou mas saiu continua marcado")
	}
}

// presentesProtocolosEu protege o item que está com dono=eu em outro local:
// minhas_pendencias sem a linha NÃO marca saiu se protocolos_local o tem (10.7).
func TestSaiuProtegidoPorOutroLocal(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	aplicar(t, db, Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true, Linhas: []Linha{
		linha("990012345", map[string]any{"Numero": "990012345", "NumeroFmt": "99.001.234-5", "Detalhamento": "A", "Assunto": "A", "Finalidade": "F", "Interessado": "X", "Envio": "2026-11-10T10:00:00Z"}),
	}})
	esc := "local=APPA/COSIST;sit=T;tipo=D;ano="
	aplicar(t, db, Leitura{Fonte: "eprotocolo", Lista: "protocolos_local", Escopo: esc, Completa: true, Linhas: []Linha{
		linha("990012345", map[string]any{"Numero": "990012345", "NumeroFmt": "99.001.234-5", "Detalhamento": "A", "Assunto": "A", "Interessado": "X", "AtribuidoPara": "Usuário Teste", "Situacao": "pendencia", "Envio": "2026-11-10T10:00:00Z"}),
	}})
	// minhas_pendencias esvazia: o protocolo continua com eu no local -> não sai.
	if _, _, s := aplicar(t, db, Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true}); s != 0 {
		t.Errorf("sairam = %d, queria 0 (protegido pelo local)", s)
	}
	var saiu sql.NullString
	_ = db.QueryRow(`SELECT saiu_da_fonte FROM item WHERE chave_fonte = 'proto:990012345'`).Scan(&saiu)
	if saiu.Valid {
		t.Error("protocolo com dono=eu no local não devia sair")
	}
}
