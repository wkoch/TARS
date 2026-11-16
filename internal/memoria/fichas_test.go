package memoria

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

func projetoTeste(t *testing.T, db *sql.DB, nome string) int64 {
	t.Helper()
	r, err := db.Exec(`INSERT INTO projeto(nome, criado_em, atualizado_em) VALUES (?, ?, ?)`, nome, dados.Agora(), dados.Agora())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

func itemNoProjeto(t *testing.T, db *sql.DB, projeto int64, titulo, solicitante string) int64 {
	t.Helper()
	seq++
	agora := dados.Agora()
	r, err := db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, projeto_id, solicitante, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('tarefa', 'manual', ?, ?, 'triado', ?, ?, ?, ?, ?, ?)`, fmt.Sprintf("f%d", seq), titulo, projeto, solicitante, agora, agora, agora, agora)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	tx, _ := db.Begin()
	dados.RegistrarEvento(tx, "item_criado", &id, &projeto, "", "", "usuario", "{}")
	tx.Commit()
	return id
}

const fichaJSON = `{"resumo":"Troca do portal de serviços por uma versão nova.","decisoes":["Hospedar no datacenter próprio"],"riscos":[],"pessoas":[{"nome":"Ana","papel":"homologa"}],"vocabulario":["PSV"]}`

// A ficha só nasce com 5 eventos, recebe só o delta e cada versão fica.
func TestFichaIncrementalComVersoes(t *testing.T) {
	s := &simulada{texto: fichaJSON, decidir: func(q map[string]any) map[string]any {
		return map[string]any{"muda": map[string]any{"type": "noul", "noul": 0.9}}
	}}
	m, db := motorSimulado(t, s)
	p := projetoTeste(t, db, "Portal")
	for i := 0; i < 4; i++ {
		itemNoProjeto(t, db, p, fmt.Sprintf("Tarefa antiga %d", i), "Ana")
	}
	if n, _ := m.AtualizarFichas(context.Background(), time.Now()); n != 0 || s.chats != 0 {
		t.Fatal("reescreveu com menos de 5 eventos")
	}
	itemNoProjeto(t, db, p, "Tarefa antiga 4", "Ana")
	if n, err := m.AtualizarFichas(context.Background(), time.Now()); err != nil || n != 1 {
		t.Fatalf("primeira ficha: n=%d err=%v", n, err)
	}
	if s.decisoes != 0 {
		t.Fatal("sem ficha anterior não há o que o Jev comparar")
	}
	for i := 0; i < 5; i++ {
		itemNoProjeto(t, db, p, fmt.Sprintf("Tarefa nova %d", i), "Ana")
	}
	s.texto = strings.Replace(fichaJSON, "Hospedar no datacenter próprio", "Hospedar na nuvem do estado", 1)
	if n, _ := m.AtualizarFichas(context.Background(), time.Now()); n != 1 {
		t.Fatal("a segunda versão não saiu")
	}
	vs, _ := Versoes(db, p)
	if len(vs) != 2 || vs[0].Versao != 2 || !strings.Contains(vs[1].Ficha.Decisoes[0], "datacenter") {
		t.Fatalf("versões: %+v", vs)
	}
	// O "não muda" do Jev pula o modelo de texto e não relê os eventos.
	s.decidir = func(q map[string]any) map[string]any {
		return map[string]any{"muda": map[string]any{"type": "noul", "noul": 0.1}}
	}
	for i := 0; i < 5; i++ {
		itemNoProjeto(t, db, p, fmt.Sprintf("Mais uma %d", i), "Ana")
	}
	chats := s.chats
	if n, _ := m.AtualizarFichas(context.Background(), time.Now()); n != 0 || s.chats != chats {
		t.Fatal("reescreveu mesmo com o Jev dizendo que nada mudou")
	}
	if n, _ := m.AtualizarFichas(context.Background(), time.Now()); n != 0 || s.decisoes != 2 {
		t.Fatalf("releu os mesmos eventos (decisões %d)", s.decisoes)
	}
	// Voltar a uma versão cria outra, igual à antiga.
	if v, err := VoltarVersao(db, p, 1); err != nil || v != 3 {
		t.Fatalf("voltar: %d %v", v, err)
	}
	if f := FichaAtual(db, p); f.Origem != "volta" || !strings.Contains(f.Ficha.Decisoes[0], "datacenter") {
		t.Fatalf("depois de voltar: %+v", f)
	}
	// A ficha entra no bloco quando o dono está na tela do projeto.
	bloco, _ := m.Bloco(context.Background(), "o que falta?", fmt.Sprintf("tela /projetos/%d", p))
	if !strings.Contains(bloco, "Ficha do projeto Portal") || !strings.Contains(bloco, "datacenter") {
		t.Fatalf("bloco: %s", bloco)
	}
	var f map[string]any
	json.Unmarshal([]byte(m.FichaProjeto(p)), &f)
	if f["versao"] != float64(3) {
		t.Fatalf("ferramenta: %v", f)
	}
}

func TestMapaLigaPorPessoaECitacao(t *testing.T) {
	db := banco(t)
	a := projetoTeste(t, db, "Portal")
	b := projetoTeste(t, db, "Rede nova")
	c := projetoTeste(t, db, "Isolado")
	itemNoProjeto(t, db, a, "Homologar login", "Ana Lima")
	itemNoProjeto(t, db, b, "Cabear o anexo", "ana lima")
	itemNoProjeto(t, db, b, "Ligar o portal na rede nova", "Bruno")
	itemNoProjeto(t, db, c, "Outra coisa", "Zé")
	nos, err := Mapa(db)
	if err != nil {
		t.Fatal(err)
	}
	por := map[int64]NoMapa{}
	for _, n := range nos {
		por[n.ProjetoID] = n
	}
	if len(por[a].Ligacoes) != 1 || por[a].Ligacoes[0].ProjetoID != b {
		t.Fatalf("ligações do Portal: %+v", por[a].Ligacoes)
	}
	mot := por[a].Ligacoes[0].Motivo
	if !strings.Contains(mot, "2 itens de Ana Lima nos dois") || !strings.Contains(mot, "“Portal” em 1 item de Rede nova") {
		t.Fatalf("motivo: %s", mot)
	}
	if len(por[c].Ligacoes) != 0 {
		t.Fatal("ligou um projeto sem nada em comum")
	}
}

func TestLimparEmail(t *testing.T) {
	corpo := "Combinado: a Ana assina os termos.\n\n> mensagem antiga citada\nAbraço\n-- \nFulano de Tal\nRamal 1234"
	if l := LimparEmail(corpo); l != "Combinado: a Ana assina os termos. Abraço" {
		t.Fatalf("%q", l)
	}
	if l := LimparEmail(strings.Repeat("a", 2000)); len([]rune(l)) > CharsEmail {
		t.Fatal("não cortou")
	}
}

// Só os e-mails que o Jev marca vão ao modelo; cada um é lido uma vez.
func TestLembrancasDeEmail(t *testing.T) {
	s := &simulada{}
	m, db := motorSimulado(t, s)
	p := projetoTeste(t, db, "Compras")
	var ids []int64
	for i, corpo := range []string{"Ficou combinado que a Ana aprova todas as compras acima de 10 mil.", "Lembrete: reunião amanhã."} {
		it := itemNoProjeto(t, db, p, fmt.Sprintf("Compra %d", i), "Ana")
		db.Exec(`UPDATE item SET estado = 'concluido' WHERE id = ?`, it)
		r, _ := db.Exec(`INSERT INTO email(pasta, uidvalidity, uid, de, assunto, data, sincronizado_em, corpo_texto) VALUES ('INBOX', 1, ?, 'Ana <ana@exemplo.invalid>', 'Compras', ?, ?, ?)`, 500+i, dados.Agora(), dados.Agora(), corpo)
		eid, _ := r.LastInsertId()
		db.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, it, eid)
		ids = append(ids, eid)
	}
	s.decidir = func(q map[string]any) map[string]any {
		out := map[string]any{}
		for k := range q {
			nota := 0.1
			if k == fmt.Sprintf("e%d", ids[0]) {
				nota = 0.9
			}
			out[k] = map[string]any{"type": "noul", "noul": nota}
		}
		return out
	}
	ops, _ := json.Marshal(map[string]any{"operacoes": []map[string]any{
		{"op": "criar", "email": ids[0], "texto": "A Ana aprova as compras acima de 10 mil.", "tipo": "pessoa"},
		{"op": "criar", "email": ids[1], "texto": "Este e-mail não foi escolhido pelo Jev.", "tipo": "fato"},
	}})
	s.texto = string(ops)
	n, err := m.LerEmails(context.Background())
	if err != nil || n != 1 || s.chats != 1 {
		t.Fatalf("n=%d err=%v chats=%d", n, err, s.chats)
	}
	var origem, escopo string
	var oid int64
	db.QueryRow(`SELECT origem_tipo, origem_id, escopo FROM lembranca`).Scan(&origem, &oid, &escopo)
	if origem != "email" || oid != ids[0] || escopo != fmt.Sprintf("projeto:%d", p) {
		t.Fatalf("lembrança: %s %d %s", origem, oid, escopo)
	}
	if n, _ := m.LerEmails(context.Background()); n != 0 || s.chats != 1 {
		t.Fatal("leu de novo os mesmos e-mails")
	}
}

// Uma pessoa em quase todos os projetos não liga nenhum deles.
func TestMapaIgnoraQuemEstaEmTudo(t *testing.T) {
	db := banco(t)
	var ps []int64
	for i := 0; i < 4; i++ {
		p := projetoTeste(t, db, fmt.Sprintf("Projeto %c", 'A'+i))
		itemNoProjeto(t, db, p, "Algo", "Equipe")
		ps = append(ps, p)
	}
	itemNoProjeto(t, db, ps[0], "Outra", "Carla")
	itemNoProjeto(t, db, ps[1], "Mais uma", "Carla")
	nos, _ := Mapa(db)
	for _, n := range nos {
		for _, l := range n.Ligacoes {
			if strings.Contains(l.Motivo, "Equipe") {
				t.Fatalf("ligou pela pessoa que está em tudo: %s", l.Motivo)
			}
		}
		if n.ProjetoID == ps[0] && (len(n.Ligacoes) != 1 || !strings.Contains(n.Ligacoes[0].Motivo, "Carla")) {
			t.Fatalf("A: %+v", n.Ligacoes)
		}
	}
}

// Um projeto concluído aparece como ligação marcada, sem cartão próprio.
func TestMapaMostraLigacaoComConcluido(t *testing.T) {
	db := banco(t)
	a := projetoTeste(t, db, "Portal")
	velho := projetoTeste(t, db, "Portal antigo")
	itemNoProjeto(t, db, a, "Homologar login", "Ana Lima")
	itemNoProjeto(t, db, velho, "Migrar contas", "Ana Lima")
	db.Exec(`UPDATE projeto SET estado = 'concluido' WHERE id = ?`, velho)
	nos, err := Mapa(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(nos) != 1 || nos[0].ProjetoID != a {
		t.Fatalf("só os abertos têm cartão: %+v", nos)
	}
	if len(nos[0].Ligacoes) != 1 || nos[0].Ligacoes[0].ProjetoID != velho || !nos[0].Ligacoes[0].Concluido {
		t.Fatalf("a ligação com o concluído devia vir marcada: %+v", nos[0].Ligacoes)
	}
}

// O tamanho segue a posição do grau, não a diferença: 1, 2, 3 e 5 relações
// viram os níveis 0, 1, 2 e 3; graus iguais, mesmo nível.
func TestGrafoNivelPorPosicaoDoGrau(t *testing.T) {
	lig := func(ids ...int64) []Ligacao {
		var l []Ligacao
		for _, id := range ids {
			l = append(l, Ligacao{ProjetoID: id, Peso: 1})
		}
		return l
	}
	// Arestas: 1-2, 1-3, 1-4, 1-5, 1-6, 2-3, 2-4, 3-4 → graus 1:5, 2:3, 3:3, 4:3, 5:1, 6:1, 7:0
	nos := []NoMapa{
		{ProjetoID: 1, Ligacoes: lig(2, 3, 4, 5, 6)}, {ProjetoID: 2, Ligacoes: lig(1, 3, 4)}, {ProjetoID: 3, Ligacoes: lig(1, 2, 4)},
		{ProjetoID: 4, Ligacoes: lig(1, 2, 3)}, {ProjetoID: 5, Ligacoes: lig(1)}, {ProjetoID: 6, Ligacoes: lig(1)}, {ProjetoID: 7},
	}
	g := Grafo(nos)
	if len(g.Arestas) != 8 {
		t.Fatalf("arestas sem repetição: %d", len(g.Arestas))
	}
	nivel := map[int64]int{}
	for _, n := range g.Nos {
		nivel[n.ID] = n.Nivel
	}
	quer := map[int64]int{7: 0, 5: 1, 6: 1, 2: 2, 3: 2, 4: 2, 1: 3}
	for id, q := range quer {
		if nivel[id] != q {
			t.Errorf("projeto %d: nível %d, queria %d", id, nivel[id], q)
		}
	}
	if g.Niveis != 4 {
		t.Fatalf("níveis: %d", g.Niveis)
	}
}
