package painel

import (
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

// Dados inventados. O que for "SEGREDO" nunca pode aparecer nas páginas.
func banco(t *testing.T) (*sql.DB, *Painel) {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/p.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	p, err := Novo(db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	agora := time.Date(2026, 11, 13, 15, 0, 0, 0, fuso) // sexta-feira
	p.agora = func() time.Time { return agora }
	exec := func(q string, a ...any) {
		if _, err := db.Exec(q, a...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	ts := agora.UTC().Format(time.RFC3339)
	exec(`INSERT INTO fonte(id) VALUES ('manual') ON CONFLICT DO NOTHING`)
	exec(`UPDATE config SET valor = 'Chefe Teste' WHERE chave = 'usuario.nome'`)
	exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Portal novo','Descrição do portal','#2a55b8','ativo',?,?)`, ts, ts)
	item := func(tipo, titulo, estado, prazo, solicitante, ref string, projeto any, ordem any) int64 {
		r, err := db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,resumo,solicitante,estado,prazo,projeto_id,ordem,entrou_em,ultimo_movimento,criado_em,atualizado_em,referencia)
			VALUES (?,?,?,?,?,?,?,NULLIF(?,''),?,?,?,?,?,?,?)`,
			tipo, "manual", titulo+estado, titulo, "RESUMO-SEGREDO", solicitante, estado, prazo, projeto, ordem, ts, ts, ts, ts, ref)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	item("tarefa", "Levantar requisitos", "concluido", "2026-11-05", "", "", 1, 1)
	item("tarefa", "Montar protótipo", "triado", "2026-11-10", "", "", 1, 2)
	item("tarefa", "Publicar", "novo", "2026-12-01", "", "", 1, 3)
	item("email", "ASSUNTO-SEGREDO", "novo", "2026-11-01", "fulano-SEGREDO@x.org", "", nil, nil)
	item("chamado", "984 · Acesso ao sistema TITULO-CHAMADO", "novo", "2026-11-09", "SOLICITANTE-SEGREDO", "984", nil, nil)
	item("protocolo", "12.345.678-9 · Pedido de compra", "triado", "2026-12-20", "", "12.345.678-9", nil, nil)
	exec(`INSERT INTO evento(item_id, tipo, de, para, origem, dados, em) VALUES (1,'estado','triado','concluido','usuario','{}',?)`, ts)
	exec(`INSERT INTO dia(data, aberto_em, fechado_em) VALUES ('2026-11-12', ?, ?), ('2026-11-13', ?, NULL)`, ts, ts, ts)
	var cat int64
	_ = db.QueryRow(`SELECT id FROM categoria_justificativa WHERE sistema = 0 LIMIT 1`).Scan(&cat)
	if cat == 0 {
		_ = db.QueryRow(`SELECT id FROM categoria_justificativa LIMIT 1`).Scan(&cat)
	}
	exec(`INSERT INTO escolha(data, posicao, item_id, resultado, categoria_id, justificativa, criado_em) VALUES
		('2026-11-12',1,1,'feito',NULL,'',?), ('2026-11-12',2,2,'nao_feito',?,'JUSTIFICATIVA-SEGREDO',?),
		('2026-11-13',1,3,NULL,NULL,'',?)`, ts, cat, ts, ts)
	return db, p
}

func get(p *Painel, alvo string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", alvo, nil)
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, r)
	return w
}

func TestPainelPaginasAbremSemLogin(t *testing.T) {
	_, p := banco(t)
	for _, alvo := range []string{"/", "/projetos", "/projetos/1", "/foco", "/foco?periodo=mes", "/foco?periodo=semana&ref=2026-11-06", "/pendencias", "/static/tars.css"} {
		w := get(p, alvo)
		if w.Code != 200 {
			t.Errorf("GET %s = %d", alvo, w.Code)
		}
	}
	corpo := get(p, "/").Body.String()
	for _, quer := range []string{"Andamento da semana", "Chefe Teste", "Atrasados", "Portal novo", "Foco da semana", "Protocolos"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("a visão geral devia conter %q", quer)
		}
	}
	proj := get(p, "/projetos/1").Body.String()
	for _, quer := range []string{"Levantar requisitos", "Montar protótipo", "atrasada", "1 de 3 tarefas"} {
		if !strings.Contains(proj, quer) {
			t.Errorf("o projeto devia conter %q", quer)
		}
	}
	foco := get(p, "/foco").Body.String()
	if !strings.Contains(foco, "<svg") || !strings.Contains(foco, "Por que não foram feitas") {
		t.Errorf("o foco devia ter o gráfico e as categorias")
	}
}

func TestPainelProjetosMostraProgressoPrioridadesEPrazos(t *testing.T) {
	db, p := banco(t)
	for _, q := range []string{
		`UPDATE projeto SET prazo = '2026-11-13' WHERE id = 1`,
		`UPDATE item SET prazo = '2026-11-19', score = 90 WHERE titulo = 'Publicar'`,
		`UPDATE item SET prazo = '2026-11-14' WHERE titulo = 'Levantar requisitos'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, alvo := range []string{"/", "/projetos"} {
		corpo := get(p, alvo).Body.String()
		for _, texto := range []string{"1 de 3 tarefas concluídas", "1 conclusão nesta semana", "1 tarefa atrasada", "Tarefas prioritárias"} {
			if !strings.Contains(corpo, texto) {
				t.Errorf("%s: faltou %q", alvo, texto)
			}
		}
		publicar, montar := strings.Index(corpo, "Publicar"), strings.Index(corpo, "Montar protótipo")
		if publicar < 0 || montar < publicar {
			t.Errorf("%s: a tarefa de maior score deveria aparecer primeiro", alvo)
		}
	}
	prazos, err := p.prazosProximos(p.hoje(), p.hoje().AddDate(0, 0, 6))
	if err != nil || len(prazos) != 2 {
		t.Fatalf("prazos: %+v, erro: %v", prazos, err)
	}
	if prazos[0].Projeto != "Portal novo" || prazos[0].Tarefa != "" || prazos[0].Prazo != "2026-11-13" ||
		prazos[1].Tarefa != "Publicar" || prazos[1].Prazo != "2026-11-19" {
		t.Errorf("prazos fora da ordem ou do período: %+v", prazos)
	}
	if corpo := get(p, "/").Body.String(); !strings.Contains(corpo, "Próximos 7 dias") || !strings.Contains(corpo, "Prazo do projeto") {
		t.Error("a visão geral deveria mostrar os prazos próximos")
	}
}

func TestPainelNuncaMostraConteudoSigiloso(t *testing.T) {
	_, p := banco(t)
	for _, alvo := range []string{"/", "/projetos", "/projetos/1", "/foco", "/foco?periodo=mes", "/pendencias"} {
		corpo := get(p, alvo).Body.String()
		for _, proibido := range []string{"SEGREDO", "TITULO-CHAMADO", "Pedido de compra", "984", "12.345.678-9"} {
			if strings.Contains(corpo, proibido) {
				t.Errorf("GET %s vazou %q com painel.mostrar_titulos desligado", alvo, proibido)
			}
		}
	}
	// Ligando os títulos, só protocolos e chamados aparecem; e-mail, solicitante e justificativa nunca.
	if _, err := p.db.Exec(`UPDATE config SET valor = 'true' WHERE chave = 'painel.mostrar_titulos'`); err != nil {
		t.Fatal(err)
	}
	pend := get(p, "/pendencias").Body.String()
	for _, quer := range []string{"Acesso ao sistema", "Pedido de compra", "984", "12.345.678-9", "atrasado"} {
		if !strings.Contains(pend, quer) {
			t.Errorf("com títulos ligados a pendência devia mostrar %q", quer)
		}
	}
	for _, alvo := range []string{"/", "/projetos", "/projetos/1", "/foco", "/foco?periodo=mes", "/pendencias", "/pendencias?atrasados=1&tipo=chamado"} {
		corpo := get(p, alvo).Body.String()
		for _, proibido := range []string{"SEGREDO", "fulano", "SOLICITANTE"} {
			if strings.Contains(corpo, proibido) {
				t.Errorf("GET %s vazou %q", alvo, proibido)
			}
		}
	}
}

func TestPainelSoLeitura(t *testing.T) {
	_, p := banco(t)
	for _, m := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		for _, alvo := range []string{"/", "/projetos", "/config", "/dia/abrir"} {
			r := httptest.NewRequest(m, alvo, strings.NewReader("x=1"))
			w := httptest.NewRecorder()
			p.Handler().ServeHTTP(w, r)
			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s = %d, queria 405", m, alvo, w.Code)
			}
		}
	}
	// Rotas do TARS que não existem no painel.
	for _, alvo := range []string{"/triagem", "/config", "/item/1", "/faxina", "/trabalho", "/static/htmx.min.js", "/projetos/999", "/projetos/abc"} {
		if w := get(p, alvo); w.Code != 404 {
			t.Errorf("GET %s = %d, queria 404", alvo, w.Code)
		}
	}
	w := get(p, "/")
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'none'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP fraca: %q", csp)
	}
}

func TestPainelConexaoSomenteLeituraNaoGrava(t *testing.T) {
	db, _ := banco(t)
	var caminho string
	if err := db.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&caminho); err != nil {
		t.Fatal(err)
	}
	ro, err := Abrir(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if _, err := ro.Exec(`INSERT INTO feriado(data, nome) VALUES ('2030-01-01','x')`); err == nil {
		t.Fatal("a conexão do painel conseguiu gravar")
	}
	var n int
	if err := ro.QueryRow(`SELECT COUNT(*) FROM item`).Scan(&n); err != nil || n == 0 {
		t.Fatalf("leitura falhou: %v %d", err, n)
	}
}

func TestBancoPainelEBackupUsamOCaminhoLiteral(t *testing.T) {
	pastas := []string{"Equipe #1", "Projetos%20Ativos"}
	if runtime.GOOS != "windows" {
		pastas = append(pastas, "Revisão?local")
	}
	for _, pasta := range pastas {
		t.Run(pasta, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), pasta)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			caminho := filepath.Join(dir, "tars.db")
			db, err := dados.Abrir(caminho)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := dados.GravarConfig(db, map[string]string{"usuario.nome": "Nome fictício"}); err != nil {
				t.Fatal(err)
			}
			ro, err := Abrir(caminho)
			if err != nil {
				t.Fatal(err)
			}
			defer ro.Close()
			var usado, valor string
			if err := ro.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&usado); err != nil {
				t.Fatal(err)
			}
			real, err := os.Stat(usado)
			if err != nil {
				t.Fatal(err)
			}
			literal, err := os.Stat(caminho)
			if err != nil || !os.SameFile(real, literal) {
				t.Fatal("o painel abriu outro arquivo", err)
			}
			if err := ro.QueryRow(`SELECT valor FROM config WHERE chave='usuario.nome'`).Scan(&valor); err != nil || valor != "Nome fictício" {
				t.Fatal("o painel não leu o banco esperado", err)
			}
			if _, err := ro.Exec(`UPDATE config SET valor='mudou' WHERE chave='usuario.nome'`); err == nil {
				t.Fatal("a conexão do painel permitiu escrita")
			}
			if err := dados.Backup(db, dir, 1); err != nil {
				t.Fatal(err)
			}
			arquivos, err := filepath.Glob(filepath.Join(dir, "backups", "tars-*.db"))
			if err != nil || len(arquivos) != 1 {
				t.Fatal(arquivos, err)
			}
			copia, err := Abrir(arquivos[0])
			if err != nil {
				t.Fatal(err)
			}
			defer copia.Close()
			if err := copia.QueryRow(`SELECT valor FROM config WHERE chave='usuario.nome'`).Scan(&valor); err != nil || valor != "Nome fictício" {
				t.Fatal("o backup não preservou o banco indicado", err)
			}
		})
	}
}

func TestPainelAplicarLigaEDesliga(t *testing.T) {
	_, p := banco(t)
	if _, err := p.db.Exec(`UPDATE config SET valor = '127.0.0.1' WHERE chave = 'painel.endereco'`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec(`UPDATE config SET valor = '47879' WHERE chave = 'painel.porta'`); err != nil {
		t.Fatal(err)
	}
	p.Aplicar()
	e := p.Estado()
	if !e.Escutando || e.Erro != "" {
		t.Fatalf("devia estar no ar: %+v", e)
	}
	resp, err := http.Get("http://127.0.0.1:47879/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET / = %d", resp.StatusCode)
	}
	if !strings.HasSuffix(p.URL(), ":47879") {
		t.Fatalf("URL = %q", p.URL())
	}
	// Segunda instância na mesma porta: erro no estado, sem derrubar nada.
	_, p2 := banco(t)
	p2.db.Exec(`UPDATE config SET valor = '127.0.0.1' WHERE chave = 'painel.endereco'`)
	p2.db.Exec(`UPDATE config SET valor = '47879' WHERE chave = 'painel.porta'`)
	p2.Aplicar()
	if e2 := p2.Estado(); e2.Escutando || e2.Erro == "" {
		t.Fatalf("porta ocupada devia dar erro: %+v", e2)
	}
	p.db.Exec(`UPDATE config SET valor = 'false' WHERE chave = 'painel.ativo'`)
	p.Aplicar()
	if p.Estado().Escutando || p.URL() != "" {
		t.Fatal("desligado não devia escutar")
	}
	p.Parar()
}

// A faixa de cima do painel só tem a marca e os itens de menu que levam a algum lugar.
func TestPainelFaixaSemRotuloSolto(t *testing.T) {
	_, p := banco(t)
	corpo := get(p, "/").Body.String()
	i := strings.Index(corpo, `<header class="topo">`)
	j := strings.Index(corpo, `</header>`)
	faixa := corpo[i:j]
	if strings.Contains(faixa, "painel") || strings.Contains(faixa, "Chefe Teste") {
		t.Fatalf("a faixa não devia ter rótulo que parece item de menu: %s", faixa)
	}
}
