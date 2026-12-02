package foco

import (
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

func banco(t *testing.T) (*Repositorio, *itens.Repositorio) {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/foco.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return Novo(db), itens.Novo(db)
}

func criarAberto(t *testing.T, it *itens.Repositorio, tipo string) int64 {
	t.Helper()
	id, err := it.CriarManual(tipo, "t-"+tipo, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAbrirCom7Falha(t *testing.T) {
	r, it := banco(t)
	var ids []int64
	for i := 0; i < 7; i++ {
		ids = append(ids, criarAberto(t, it, "email"))
	}
	if err := r.AbrirDia("2026-11-11", ids); err == nil {
		t.Fatal("abrir com 7 deveria falhar")
	}
}

func TestAbrirTrocarFechar(t *testing.T) {
	r, it := banco(t)
	var ids []int64
	for i := 0; i < 6; i++ {
		ids = append(ids, criarAberto(t, it, "email"))
	}
	if err := r.AbrirDia("2026-11-11", ids); err != nil {
		t.Fatal(err)
	}
	esc, err := r.EscolhasDoDia("2026-11-11")
	if err != nil || len(esc) != 6 {
		t.Fatalf("escolhas=%d err=%v", len(esc), err)
	}
	novo := criarAberto(t, it, "tarefa")
	if err := r.Trocar(esc[0].ID, novo); err != nil {
		t.Fatal(err)
	}
	esc2, _ := r.EscolhasDoDia("2026-11-11")
	ativas := 0
	for _, e := range esc2 {
		if e.Resultado == "" {
			ativas++
		}
	}
	if ativas != 6 {
		t.Fatalf("ativas=%d, queria 6", ativas)
	}
	for _, e := range esc2 {
		if e.Resultado != "" {
			continue
		}
		if err := r.Resolver(e.ID, "feito", nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	pend, _ := r.Pendencias("2026-11-11")
	if len(pend) != 0 {
		t.Fatalf("pend=%d", len(pend))
	}
	if err := r.FecharDia("2026-11-11"); err != nil {
		t.Fatal(err)
	}
}

func TestFecharExigeTodasResolvidas(t *testing.T) {
	r, it := banco(t)
	ids := []int64{criarAberto(t, it, "email")}
	if err := r.AbrirDia("2026-11-11", ids); err != nil {
		t.Fatal(err)
	}
	if err := r.FecharDia("2026-11-11"); err == nil {
		t.Fatal("fechar com pendência deveria falhar")
	}
}

func TestNaoFeitoExigeCategoria(t *testing.T) {
	r, it := banco(t)
	ids := []int64{criarAberto(t, it, "email")}
	if err := r.AbrirDia("2026-11-11", ids); err != nil {
		t.Fatal(err)
	}
	esc, _ := r.EscolhasDoDia("2026-11-11")
	if err := r.Resolver(esc[0].ID, "nao_feito", nil, ""); err == nil {
		t.Fatal("não feito sem categoria deveria falhar")
	}
}

func TestTrocarGravaEntrouUrgente(t *testing.T) {
	r, it := banco(t)
	ids := []int64{criarAberto(t, it, "email")}
	if err := r.AbrirDia("2026-11-11", ids); err != nil {
		t.Fatal(err)
	}
	esc, _ := r.EscolhasDoDia("2026-11-11")
	novo := criarAberto(t, it, "email")
	if err := r.Trocar(esc[0].ID, novo); err != nil {
		t.Fatal(err)
	}
	db := r.db
	var resultado string
	var catNome string
	_ = db.QueryRow(`SELECT e.resultado, c.nome FROM escolha e JOIN categoria_justificativa c ON c.id = e.categoria_id WHERE e.id = ?`, esc[0].ID).Scan(&resultado, &catNome)
	if resultado != "trocado" || catNome != "Entrou urgente" {
		t.Fatalf("resultado=%s categoria=%s", resultado, catNome)
	}
}

func TestConsultasDia(t *testing.T) {
	r, it := banco(t)
	if r.DiaAberto("2026-11-11") {
		t.Fatal("dia não deveria estar aberto")
	}
	if r.DiaFechado("2026-11-11") {
		t.Fatal("dia some não é fechado")
	}
	if p := r.FechamentoPendente("2026-11-12"); p != "" {
		t.Fatalf("sem pendência, veio %q", p)
	}
	ids := []int64{criarAberto(t, it, "email"), criarAberto(t, it, "tarefa")}
	sug, err := r.Sugestao("2026-11-11", 12)
	if err != nil || len(sug) == 0 {
		t.Fatalf("sugestão = %d, %v", len(sug), err)
	}
	if err := r.AbrirDia("2026-11-11", ids); err != nil {
		t.Fatal(err)
	}
	if !r.DiaAberto("2026-11-11") {
		t.Fatal("dia deveria estar aberto")
	}
	if r.DiaFechado("2026-11-11") {
		t.Fatal("dia aberto não é fechado")
	}
	if p := r.FechamentoPendente("2026-11-11"); p != "" {
		t.Fatalf("o próprio dia ainda não é pendência, veio %q", p)
	}
	if p := r.FechamentoPendente("2026-11-12"); p != "2026-11-11" {
		t.Fatalf("pendente = %q", p)
	}
	esc, _ := r.EscolhasDoDia("2026-11-11")
	if err := r.MarcarFeito(esc[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := r.MarcarFeito(esc[0].ID); err == nil {
		t.Fatal("feito duas vezes deveria falhar")
	}
	if err := r.MarcarFeito(9999); err == nil {
		t.Fatal("feito some deveria falhar")
	}
	extra := criarAberto(t, it, "email")
	if err := r.Adicionar("2026-11-11", extra); err != nil {
		t.Fatal(err)
	}
	if err := r.Adicionar("2026-11-11", 9999); err == nil {
		t.Fatal("adicionar some deveria falhar")
	}
	concluido := criarAberto(t, it, "email")
	r.db.Exec(`UPDATE item SET estado = 'concluido' WHERE id = ?`, concluido)
	if err := r.Adicionar("2026-11-11", concluido); err == nil {
		t.Fatal("adicionar concluído deveria falhar")
	}
}

func TestAbrirDiaErros(t *testing.T) {
	r, it := banco(t)
	if err := r.AbrirDia("2026-11-11", nil); err == nil {
		t.Fatal("abrir vazio deveria falhar")
	}
	a := criarAberto(t, it, "email")
	if err := r.AbrirDia("2026-11-11", []int64{a, a}); err == nil {
		t.Fatal("abrir repetido deveria falhar")
	}
	if err := r.AbrirDia("2026-11-11", []int64{9999}); err == nil {
		t.Fatal("abrir some deveria falhar")
	}
	r.db.Exec(`UPDATE item SET estado = 'concluido' WHERE id = ?`, a)
	if err := r.AbrirDia("2026-11-12", []int64{a}); err == nil {
		t.Fatal("abrir concluído deveria falhar")
	}
	if _, err := r.Pendencias("2026-11-11"); err != nil {
		t.Fatal(err)
	}
	if err := r.Resolver(9999, "feito", nil, ""); err == nil {
		t.Fatal("resolver some deveria falhar")
	}
	if err := r.Resolver(9999, "x", nil, ""); err == nil {
		t.Fatal("resultado inválido deveria falhar")
	}
	if err := r.Resolver(9999, "feito", nil, string(make([]byte, 501))); err == nil {
		t.Fatal("justificativa longa deveria falhar")
	}
	a2 := criarAberto(t, it, "email")
	if err := r.AbrirDia("2026-11-11", []int64{a2}); err != nil {
		t.Fatal(err)
	}
	esc2, _ := r.EscolhasDoDia("2026-11-11")
	if err := r.Resolver(esc2[0].ID, "feito", nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.FecharDia("2026-11-11"); err != nil {
		t.Fatal(err)
	}
	if !r.DiaFechado("2026-11-11") {
		t.Fatal("dia deveria estar fechado")
	}
}

func TestFocoComplementar(t *testing.T) {
	r, it := banco(t)
	db := r.db
	db.Exec(`INSERT INTO projeto(nome, estado, criado_em, atualizado_em) VALUES ('PA', 'ativo', ?, ?)`, "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z")
	var pid int64
	_ = db.QueryRow(`SELECT id FROM projeto`).Scan(&pid)
	tarefa, _ := it.CriarTarefa(pid, "PT", "", "")
	_ = tarefa
	sug, err := r.Sugestao("2026-11-11", 12)
	if err != nil || len(sug) == 0 {
		t.Fatalf("sugestão com projeto = %d, %v", len(sug), err)
	}
	if _, err := r.Sugestao("2026-11-11", 0); err != nil {
		t.Fatal(err)
	}

	var ids []int64
	for i := 0; i < 6; i++ {
		ids = append(ids, criarAberto(t, it, "email"))
	}
	if err := r.AbrirDia("2026-11-11", ids); err != nil {
		t.Fatal(err)
	}
	if err := r.Adicionar("2026-11-11", criarAberto(t, it, "email")); err == nil {
		t.Fatal("adicionar com 6 ativas deveria falhar")
	}
	esc, _ := r.EscolhasDoDia("2026-11-11")
	if err := r.FecharDia("2026-11-11"); err == nil {
		t.Fatal("fechar com pendências deveria falhar")
	}
	if err := r.Trocar(9999, ids[0]); err == nil {
		t.Fatal("trocar some deveria falhar")
	}
	if err := r.Trocar(esc[0].ID, 9999); err == nil {
		t.Fatal("trocar para some deveria falhar")
	}
	conc := criarAberto(t, it, "email")
	db.Exec(`UPDATE item SET estado = 'concluido' WHERE id = ?`, conc)
	if err := r.Trocar(esc[0].ID, conc); err == nil {
		t.Fatal("trocar para concluído deveria falhar")
	}
	if err := r.Resolver(esc[0].ID, "nao_feito", nil, ""); err == nil {
		t.Fatal("não feito sem categoria deveria falhar")
	}
	var catOff int64
	db.Exec(`INSERT INTO categoria_justificativa(nome, ativa) VALUES ('Inativa', 0)`)
	_ = db.QueryRow(`SELECT id FROM categoria_justificativa WHERE nome = 'Inativa'`).Scan(&catOff)
	if err := r.Resolver(esc[0].ID, "nao_feito", &catOff, ""); err == nil {
		t.Fatal("categoria inativa deveria falhar")
	}
}

// Esqueceu de fechar: a folha antiga é pendência mesmo com todas as linhas resolvidas,
// a mais antiga vem primeiro, e fechar libera a seguinte.
func TestFechamentoPendenteDiasEsquecidos(t *testing.T) {
	r, it := banco(t)
	a := criarAberto(t, it, "email")
	b := criarAberto(t, it, "tarefa")
	if err := r.AbrirDia("2026-11-06", []int64{a}); err != nil {
		t.Fatal(err)
	}
	if err := r.AbrirDia("2026-11-09", []int64{b}); err != nil {
		t.Fatal(err)
	}
	if p := r.FechamentoPendente("2026-11-12"); p != "2026-11-06" {
		t.Fatalf("a mais antiga primeiro, veio %q", p)
	}
	esc, _ := r.EscolhasDoDia("2026-11-06")
	if err := r.MarcarFeito(esc[0].ID); err != nil {
		t.Fatal(err)
	}
	if p := r.FechamentoPendente("2026-11-12"); p != "2026-11-06" {
		t.Fatalf("tudo resolvido mas sem fechar continua pendente, veio %q", p)
	}
	if err := r.FecharDia("2026-11-06"); err != nil {
		t.Fatal(err)
	}
	if p := r.FechamentoPendente("2026-11-12"); p != "2026-11-09" {
		t.Fatalf("depois de fechar vem a seguinte, veio %q", p)
	}
}

func TestReabrirNaoFeito(t *testing.T) {
	r, it := banco(t)
	ids := []int64{criarAberto(t, it, "email")}
	if err := r.AbrirDia("2026-11-11", ids); err != nil {
		t.Fatal(err)
	}
	esc, _ := r.EscolhasDoDia("2026-11-11")
	cat := int64(2)
	if err := r.Resolver(esc[0].ID, "nao_feito", &cat, "texto"); err != nil {
		t.Fatal(err)
	}
	if err := r.Reabrir(esc[0].ID); err != nil {
		t.Fatal(err)
	}
	esc, _ = r.EscolhasDoDia("2026-11-11")
	if esc[0].Resultado != "" || esc[0].CategoriaID != nil {
		t.Fatalf("depois de reabrir: %q %v", esc[0].Resultado, esc[0].CategoriaID)
	}
	var estado string
	r.db.QueryRow(`SELECT estado FROM item WHERE id = ?`, ids[0]).Scan(&estado)
	if estado != "no_foco" {
		t.Fatalf("item = %q, queria no_foco", estado)
	}
	// Depois de fechar o dia, não reabre mais.
	r.Resolver(esc[0].ID, "nao_feito", &cat, "")
	if err := r.FecharDia("2026-11-11"); err != nil {
		t.Fatal(err)
	}
	if err := r.Reabrir(esc[0].ID); err == nil {
		t.Fatal("reabriu um dia fechado")
	}
}

// A bolinha de Feito alterna enquanto o dia está aberto (decisão de 16/11/2026):
// a linha volta a ficar em aberto e o item volta para o foco, pela máquina de estados.
func TestDesmarcarFeito(t *testing.T) {
	r, it := banco(t)
	a, b := criarAberto(t, it, "email"), criarAberto(t, it, "email")
	if err := r.AbrirDia("2026-11-11", []int64{a, b}); err != nil {
		t.Fatal(err)
	}
	esc, _ := r.EscolhasDoDia("2026-11-11")
	if err := r.DesmarcarFeito(esc[0].ID); err == nil {
		t.Fatal("desmarcar linha que não está feita deveria falhar")
	}
	if err := r.MarcarFeito(esc[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := r.DesmarcarFeito(esc[0].ID); err != nil {
		t.Fatal(err)
	}
	esc, _ = r.EscolhasDoDia("2026-11-11")
	if esc[0].Resultado != "" {
		t.Fatalf("linha devia voltar a ficar em aberto, veio %q", esc[0].Resultado)
	}
	item, _ := it.Obter(esc[0].ItemID)
	if item.Estado != "no_foco" {
		t.Fatalf("item devia voltar ao foco, veio %q", item.Estado)
	}
	if err := r.MarcarFeito(esc[0].ID); err != nil {
		t.Fatalf("depois de desmarcar, marcar de novo: %v", err)
	}
	// O item mudou depois do Feito: não volta por aqui.
	if err := it.MudarEstado(esc[0].ItemID, "triado", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.DesmarcarFeito(esc[0].ID); err == nil {
		t.Fatal("item que mudou depois do Feito não devia ser desmarcado")
	}
	// Dia fechado: a linha fica feita.
	if err := r.MarcarFeito(esc[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := r.FecharDia("2026-11-11"); err != nil {
		t.Fatal(err)
	}
	if err := r.DesmarcarFeito(esc[1].ID); err == nil {
		t.Fatal("dia fechado não deveria deixar desmarcar")
	}
}

// Abrir o dia sugere primeiro os e-mails diretos recentes, hoje antes de ontem.
func TestSugestaoDiretosPrimeiro(t *testing.T) {
	db, err := dados.Abrir(t.TempDir() + "/foco.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	rep := itens.Novo(db)
	if err := dados.GravarConfig(db, map[string]string{"usuario.enderecos": "eu@ex.com"}); err != nil {
		t.Fatal(err)
	}
	cria := func(chave, tipo string, diasAtras int, para string) int64 {
		data := time.Now().UTC().AddDate(0, 0, -diasAtras).Format(time.RFC3339)
		var id int64
		if err := db.QueryRow(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em, score)
			VALUES (?, 'imap', ?, ?, 'novo', ?, ?, ?, ?, ?) RETURNING id`, tipo, chave, chave, data, data, data, data, 50).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if tipo == "email" {
			var em int64
			if err := db.QueryRow(`INSERT INTO email(pasta, uidvalidity, uid, message_id, de, de_endereco, para, assunto, data, sincronizado_em)
				VALUES ('INBOX',1,?,?,'x@ex.com','x@ex.com',?,?,?,?) RETURNING id`, id, chave, para, chave, data, data).Scan(&em); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, id, em); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	chamado := cria("chamado", "chamado", 0, "")
	ontem := cria("ontem", "email", 1, "eu@ex.com")
	hoje := cria("hoje", "email", 0, "eu@ex.com")
	if err := rep.RecalcularTodos(); err != nil {
		t.Fatal(err)
	}
	out, err := Novo(db).Sugestao(dados.Hoje(), 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 3 || out[0].ID != hoje || out[1].ID != ontem || out[2].ID != chamado {
		t.Fatalf("ordem inesperada: %+v", out)
	}
}
