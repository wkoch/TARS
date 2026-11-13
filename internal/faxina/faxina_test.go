package faxina

import (
	"testing"

	"tars/internal/dados"
)

func TestListarArquivoEEncaminhar(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/fx.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	escT := "local=APPA/COSIST;sit=T;tipo=D;ano="
	escO := "local=APPA/COSIST;sit=O;tipo=D;ano="
	for _, esc := range []string{escT, escO} {
		if _, err := db.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, linhas, completa, divergente, recebida_em) VALUES ('eprotocolo','protocolos_local',?,1,1,3,1,0,'2026-11-12T10:00:00Z')`, esc); err != nil {
			t.Fatal(err)
		}
	}
	ins := `INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo) VALUES ('eprotocolo','protocolos_local',?,?,?, '2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')`
	// Arquivo: sit=O + motivo de arquivamento.
	if _, err := db.Exec(ins, escO, "990200001", `{"NumeroFmt":"99.020.000-1","Assunto":"A","Motivo":"Aguardando arquivamento."}`); err != nil {
		t.Fatal(err)
	}
	// Outro motivo: não entra no lote.
	if _, err := db.Exec(ins, escO, "990200002", `{"NumeroFmt":"99.020.000-2","Assunto":"B","Motivo":"Outro motivo."}`); err != nil {
		t.Fatal(err)
	}
	// Encaminhar: sit=T + analisado_sem_pendencia + sem dono.
	if _, err := db.Exec(ins, escT, "990100003", `{"NumeroFmt":"99.010.000-3","Assunto":"C","Situacao":"analisado_sem_pendencia","AtribuidoPara":""}`); err != nil {
		t.Fatal(err)
	}
	// Com dono: não entra.
	if _, err := db.Exec(ins, escT, "990100004", `{"NumeroFmt":"99.010.000-4","Assunto":"D","Situacao":"analisado_sem_pendencia","AtribuidoPara":"Fulano"}`); err != nil {
		t.Fatal(err)
	}
	// Ausente: não entra (sumiu da última completa).
	if _, err := db.Exec(ins+` AND 1=0`, escT); err == nil {
		t.Fatal("esperava erro de args")
	}
	// Registro ausente de verdade:
	if _, err := db.Exec(`INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo, ausente_desde) VALUES ('eprotocolo','protocolos_local',?,'990100005',?, '2026-11-01T00:00:00Z','2026-11-01T00:00:00Z','2026-11-12T10:00:00Z')`,
		escT, `{"NumeroFmt":"99.010.000-5","Assunto":"E","Situacao":"analisado_sem_pendencia","AtribuidoPara":""}`); err != nil {
		t.Fatal(err)
	}
	lotes, err := Listar(db)
	if err != nil {
		t.Fatal(err)
	}
	porID := map[string]Lote{}
	for _, l := range lotes {
		porID[l.ID] = l
	}
	arq, ok := porID["arquivar:APPA/COSIST"]
	if !ok || arq.Contagem != 1 {
		t.Errorf("lote arquivar = %+v, queria 1 item", arq)
	}
	enc, ok := porID["encaminhar:APPA/COSIST"]
	if !ok || enc.Contagem != 1 {
		t.Errorf("lote encaminhar = %+v, queria 1 item", enc)
	}
}

// Descartar e-mails antigos age só no TARS (11): conclui sem tocar na fonte.
func TestDescartarEmailsAntigos(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/fx.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE config SET valor = '0' WHERE chave = 'faxina.email_dias'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em) VALUES
		('email','imap','email:velho','Velho','novo','2026-01-01','2026-01-01','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z'),
		('email','imap','email:novo','Novo','novo',date('now'),date('now'),'2026-11-12T00:00:00Z','2026-11-12T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	n, err := DescartarEmailsAntigos(db)
	if err != nil || n != 1 {
		t.Fatalf("descartados = %d, %v; queria 1", n, err)
	}
	var estado string
	_ = db.QueryRow(`SELECT estado FROM item WHERE chave_fonte = 'email:velho'`).Scan(&estado)
	if estado != "descartado" {
		t.Errorf("estado = %q, queria descartado", estado)
	}
	var ev int
	_ = db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'estado'`).Scan(&ev)
	if ev != 1 {
		t.Errorf("eventos estado = %d, queria 1", ev)
	}
}
func TestListarAntigos(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/fx.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE config SET valor = '0' WHERE chave IN ('faxina.chamado_dias','faxina.email_dias')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em) VALUES
		('chamado','workflow','wf:1','P-1','novo','2026-01-01','2026-01-01','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z'),
		('email','imap','email:x','Assunto velho','novo','2026-01-01','2026-01-01','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z'),
		('email','imap','email:y','Assunto novo','novo',date('now'),date('now'),'2026-11-12T00:00:00Z','2026-11-12T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	lotes, err := Listar(db)
	if err != nil {
		t.Fatal(err)
	}
	porID := map[string]Lote{}
	for _, l := range lotes {
		porID[l.ID] = l
	}
	if ch := porID["chamados_antigos"]; ch.Contagem != 1 {
		t.Errorf("chamados antigos = %d, queria 1", ch.Contagem)
	}
	em := porID["emails_antigos"]
	if em.Contagem != 1 || !em.Descartar {
		t.Errorf("emails antigos = %+v, queria 1 com Descartar", em)
	}
}

// Pôr no foco cria a tarefa, acompanha a contagem e conclui ao zerar.
func TestPonerNoFocoCiclo(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/fx.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	escO := "local=APPA/COSIST;sit=O;tipo=D;ano="
	if _, err := db.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, linhas, completa, divergente, recebida_em) VALUES ('eprotocolo','protocolos_local',?,1,1,1,1,0,'2026-11-12T10:00:00Z')`, escO); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo) VALUES ('eprotocolo','protocolos_local',?,'990200001',?, '2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')`,
		escO, `{"NumeroFmt":"99.020.000-1","Assunto":"A","Motivo":"Aguardando arquivamento."}`); err != nil {
		t.Fatal(err)
	}
	tid, err := PonerNoFoco(db, "arquivar:APPA/COSIST")
	if err != nil || tid == 0 {
		t.Fatalf("PonerNoFoco = %d, %v", tid, err)
	}
	var titulo string
	_ = db.QueryRow(`SELECT titulo FROM item WHERE id = ?`, tid).Scan(&titulo)
	if titulo == "" {
		t.Error("tarefa sem título")
	}
	// Reaproveita a mesma tarefa (faxina_lote).
	tid2, err := PonerNoFoco(db, "arquivar:APPA/COSIST")
	if err != nil || tid2 != tid {
		t.Errorf("segunda chamada devia reaproveitar: %d vs %d, %v", tid2, tid, err)
	}
	// Lote inexistente: erro, sem tarefa nova.
	if _, err := PonerNoFoco(db, "arquivar:LUGAR_NENHUM"); err == nil {
		t.Error("lote inexistente devia falhar")
	}
	// Zera o lote e atualiza: tarefa conclui.
	if _, err := db.Exec(`UPDATE registro SET ausente_desde = '2026-11-12T10:00:00Z' WHERE chave = '990200001'`); err != nil {
		t.Fatal(err)
	}
	if err := atualizarTitulo(db, "arquivar:APPA/COSIST"); err != nil {
		t.Fatal(err)
	}
	var estado string
	_ = db.QueryRow(`SELECT estado FROM item WHERE id = ?`, tid).Scan(&estado)
	if estado != "concluido" {
		t.Errorf("estado = %q, queria concluido ao zerar", estado)
	}
}

// AtualizarAposCaptura percorre os lotes com tarefa (chamado a cada captura).
// Tarefa já concluída e lote ainda com itens: nada muda.
func TestAtualizarAposCaptura(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/fx2.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := AtualizarAposCaptura(db); err != nil {
		t.Fatalf("vazio = %v", err)
	}
	escO := "local=APPA/COSIST;sit=O;tipo=D;ano="
	if _, err := db.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, linhas, completa, divergente, recebida_em) VALUES ('eprotocolo','protocolos_local',?,1,1,1,1,0,'2026-11-12T10:00:00Z')`, escO); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo) VALUES ('eprotocolo','protocolos_local',?,'990200001',?, '2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')`,
		escO, `{"NumeroFmt":"99.020.000-1","Assunto":"A","Motivo":"Aguardando arquivamento."}`); err != nil {
		t.Fatal(err)
	}
	tid, err := PonerNoFoco(db, "arquivar:APPA/COSIST")
	if err != nil {
		t.Fatal(err)
	}
	if err := AtualizarAposCaptura(db); err != nil {
		t.Fatalf("com lote = %v", err)
	}
	// Lote sem registro vinculado (id órfão): ignorado sem erro.
	if _, err := db.Exec(`INSERT INTO faxina_lote(id, tarefa_item_id, criado_em) VALUES ('arquivar:LUGAR_NENHUM', ?, '2026-11-12T10:00:00Z')`, tid); err != nil {
		t.Fatal(err)
	}
	if err := AtualizarAposCaptura(db); err != nil {
		t.Fatalf("com órfão = %v", err)
	}
}

// Título acompanha a contagem: novo protocolo no lote renomeia a tarefa.
func TestAtualizarTituloAcompanha(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/fx3.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	escO := "local=APPA/COSIST;sit=O;tipo=D;ano="
	if _, err := db.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, linhas, completa, divergente, recebida_em) VALUES ('eprotocolo','protocolos_local',?,1,1,1,1,0,'2026-11-12T10:00:00Z')`, escO); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo) VALUES ('eprotocolo','protocolos_local',?,'990200001',?, '2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')`,
		escO, `{"NumeroFmt":"99.020.000-1","Assunto":"A","Motivo":"Aguardando arquivamento."}`); err != nil {
		t.Fatal(err)
	}
	tid, err := PonerNoFoco(db, "arquivar:APPA/COSIST")
	if err != nil {
		t.Fatal(err)
	}
	// Segundo protocolo entra no lote: contagem 1 -> 2, título muda.
	if _, err := db.Exec(`INSERT INTO registro(fonte, lista, escopo, chave, dados, visto_primeiro, visto_ultimo) VALUES ('eprotocolo','protocolos_local',?,'990200002',?, '2026-11-01T00:00:00Z','2026-11-02T00:00:00Z')`,
		escO, `{"NumeroFmt":"99.020.000-2","Assunto":"B","Motivo":"Aguardando arquivamento."}`); err != nil {
		t.Fatal(err)
	}
	if err := atualizarTitulo(db, "arquivar:APPA/COSIST"); err != nil {
		t.Fatal(err)
	}
	var titulo string
	_ = db.QueryRow(`SELECT titulo FROM item WHERE id = ?`, tid).Scan(&titulo)
	if titulo != "Arquivar 2 protocolos (APPA/COSIST)" {
		t.Errorf("título = %q", titulo)
	}
	var ev int
	_ = db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'titulo'`).Scan(&ev)
	if ev != 1 {
		t.Errorf("evento título = %d, queria 1", ev)
	}
}
