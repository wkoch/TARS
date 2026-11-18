package prompts

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/ia"
)

type rt func(r *http.Request) (*http.Response, error)

func (f rt) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func resp(status int, corpo string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(corpo)), Header: http.Header{}}
}

type cena struct {
	ex      *Executor
	db      *sql.DB
	pedidos []string
	falha   bool
}

func nova(t *testing.T) *cena {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/p.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dados.GravarConfig(db, map[string]string{"ia.ativa": "true", "ia.modelo_forte": "~anthropic/claude-sonnet-latest", "silencio.inicio": "22:00", "silencio.fim": "07:00"})
	c := &cena{db: db}
	cli := ia.Novo(db, func() (string, error) { return "chave", nil })
	cli.UsarTransporte(rt(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		c.pedidos = append(c.pedidos, string(b))
		if c.falha {
			return resp(400, `{"error":"ruim"}`), nil
		}
		return resp(200, `{"choices":[{"message":{"content":"Resumo da semana: tudo calmo."}}],"provider":"Amazon Bedrock","usage":{"prompt_tokens":50,"completion_tokens":10,"cost":0.0004}}`), nil
	}))
	c.ex = NovoExecutor(db, cli, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return c
}

func (c *cena) agoraEm(s string) {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, dados.Local())
	if err != nil {
		panic(err)
	}
	c.ex.UsarRelogio(func() time.Time { return t })
}

func (c *cena) prompt(t *testing.T, nome, rec, ctx, proxima string) int64 {
	t.Helper()
	r, err := c.db.Exec(`INSERT INTO prompt(nome, texto, recorrencia, contexto, proxima, criado_em, atualizado_em) VALUES (?,?,?,?,?,'x','x')`,
		nome, "Resuma a semana.", rec, ctx, proxima)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

func utc(s string) string {
	t, _ := time.ParseInLocation("2006-01-02 15:04", s, dados.Local())
	return t.UTC().Format(time.RFC3339)
}

func TestPromptVencidoRodaUmaVezEViraNota(t *testing.T) {
	c := nova(t)
	c.agoraEm("2026-11-16 08:01") // segunda
	id := c.prompt(t, "Resumo da semana", "0 8 * * 1", "nenhum", utc("2026-11-16 08:00"))
	n, err := c.ex.Ciclo(context.Background())
	if err != nil || n != 1 || len(c.pedidos) != 1 {
		t.Fatalf("ciclo: %d %v %d pedidos", n, err, len(c.pedidos))
	}
	var tipo, fonte, titulo, resumo, estado string
	c.db.QueryRow(`SELECT tipo, fonte, titulo, resumo, estado FROM item WHERE fonte = 'ia'`).Scan(&tipo, &fonte, &titulo, &resumo, &estado)
	if tipo != "nota" || estado != "novo" || !strings.HasPrefix(titulo, "Resumo da semana · ") || resumo != "Resumo da semana: tudo calmo." {
		t.Fatalf("nota: %s %s %q %q", tipo, estado, titulo, resumo)
	}
	var status string
	var item *int64
	c.db.QueryRow(`SELECT status, item_id FROM execucao WHERE prompt_id = ?`, id).Scan(&status, &item)
	if status != "ok" || item == nil {
		t.Fatalf("execução: %s", status)
	}
	var proxima string
	c.db.QueryRow(`SELECT proxima FROM prompt WHERE id = ?`, id).Scan(&proxima)
	if proxima != utc("2026-11-23 08:00") {
		t.Fatalf("próxima: %s", proxima)
	}
	// Um minuto depois não roda de novo.
	c.agoraEm("2026-11-16 08:02")
	if n, _ := c.ex.Ciclo(context.Background()); n != 0 || len(c.pedidos) != 1 {
		t.Fatal("não devia repetir")
	}
	// O custo entra em chamada_ia com finalidade prompt.
	var nchamadas int
	c.db.QueryRow(`SELECT COUNT(*) FROM chamada_ia WHERE finalidade = 'prompt' AND prompt_id = ?`, id).Scan(&nchamadas)
	if nchamadas != 1 {
		t.Fatalf("chamada registrada: %d", nchamadas)
	}
}

func TestSilencioPerdidaEDesativado(t *testing.T) {
	c := nova(t)
	// Dentro do silêncio: não roda.
	c.agoraEm("2026-11-16 23:00")
	c.prompt(t, "Noturno", "0 22 * * *", "nenhum", utc("2026-11-16 22:00"))
	if n, _ := c.ex.Ciclo(context.Background()); n != 0 || len(c.pedidos) != 0 {
		t.Fatal("no silêncio não roda")
	}
	// Quando o silêncio acaba, roda uma vez.
	c.agoraEm("2026-11-17 07:05")
	if n, _ := c.ex.Ciclo(context.Background()); n != 1 {
		t.Fatalf("depois do silêncio devia rodar: %d", n)
	}
	// Perdida há 30 h: pulada, sem chamar a IA.
	c.pedidos = nil
	c.agoraEm("2026-11-20 12:00")
	id := c.prompt(t, "Antigo", "0 8 * * *", "nenhum", utc("2026-11-19 06:00"))
	if n, _ := c.ex.Ciclo(context.Background()); len(c.pedidos) != 0 {
		t.Fatalf("perdida há 30 h não roda (%d)", n)
	}
	var status string
	c.db.QueryRow(`SELECT status FROM execucao WHERE prompt_id = ?`, id).Scan(&status)
	if status != "pulada" {
		t.Fatalf("status = %s", status)
	}
	// Inativo não roda; "uma vez" cumprida desativa.
	c.db.Exec(`UPDATE prompt SET ativo = 0 WHERE id = ?`, id)
	uma := c.prompt(t, "Única", "@uma 2026-11-20T11:00", "nenhum", utc("2026-11-20 11:00"))
	c.ex.Ciclo(context.Background())
	var ativo int
	var prox *string
	c.db.QueryRow(`SELECT ativo, proxima FROM prompt WHERE id = ?`, uma).Scan(&ativo, &prox)
	if ativo != 0 || prox != nil || len(c.pedidos) != 1 {
		t.Fatalf("uma vez: ativo %d, próxima %v, pedidos %d", ativo, prox, len(c.pedidos))
	}
}

func TestFalhaRegistraEReagendaSemRepetir(t *testing.T) {
	c := nova(t)
	c.falha = true
	c.agoraEm("2026-11-16 08:01")
	id := c.prompt(t, "Vai falhar", "0 8 * * 1", "nenhum", utc("2026-11-16 08:00"))
	c.ex.Ciclo(context.Background())
	var status, erro string
	c.db.QueryRow(`SELECT status, erro FROM execucao WHERE prompt_id = ?`, id).Scan(&status, &erro)
	if status != "erro" || !strings.Contains(erro, "400") {
		t.Fatalf("execução: %s %q", status, erro)
	}
	n := len(c.pedidos)
	c.agoraEm("2026-11-16 08:02")
	c.ex.Ciclo(context.Background())
	if len(c.pedidos) != n {
		t.Fatal("falha não repete a cada minuto")
	}
	var items int
	c.db.QueryRow(`SELECT COUNT(*) FROM item WHERE fonte = 'ia'`).Scan(&items)
	if items != 0 {
		t.Fatal("falha não cria nota")
	}
}

func TestAgendaReservaAntesDeChamarIA(t *testing.T) {
	c := nova(t)
	c.agoraEm("2026-11-16 08:01")
	prevista := utc("2026-11-16 08:00")
	id := c.prompt(t, "Resumo fictício", "0 8 * * 1", "nenhum", prevista)
	if _, err := c.db.Exec(`CREATE TRIGGER pausa BEFORE INSERT ON execucao BEGIN SELECT RAISE(ABORT,'pausa simulada'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ex.Ciclo(context.Background()); err == nil || len(c.pedidos) != 0 {
		t.Fatal("a agenda devia informar a falha antes da chamada")
	}
	var proxima string
	if err := c.db.QueryRow(`SELECT proxima FROM prompt WHERE id=?`, id).Scan(&proxima); err != nil || proxima != prevista {
		t.Fatalf("a ocorrência se perdeu: %q, %v", proxima, err)
	}
	if _, err := c.db.Exec(`DROP TRIGGER pausa`); err != nil {
		t.Fatal(err)
	}
	resultado := make(chan error, 2)
	for range 2 {
		go func() { _, err := c.ex.Ciclo(context.Background()); resultado <- err }()
	}
	for range 2 {
		if err := <-resultado; err != nil {
			t.Fatal(err)
		}
	}
	var execucoes int
	if err := c.db.QueryRow(`SELECT COUNT(*) FROM execucao WHERE prompt_id=? AND status='ok'`, id).Scan(&execucoes); err != nil || execucoes != 1 || len(c.pedidos) != 1 {
		t.Fatalf("execuções %d, pedidos %d, erro %v", execucoes, len(c.pedidos), err)
	}
}

func TestNotaEHistoricoDoPromptSaoAtomicos(t *testing.T) {
	c := nova(t)
	id := c.prompt(t, "Nota sintética", "0 8 * * 1", "nenhum", utc("2026-11-16 08:00"))
	if _, err := c.db.Exec(`CREATE TRIGGER pausa BEFORE UPDATE OF status ON execucao WHEN NEW.status='ok' BEGIN SELECT RAISE(ABORT,'pausa simulada'); END`); err != nil {
		t.Fatal(err)
	}
	if item, err := c.ex.RodarAgora(context.Background(), id); err == nil || item != 0 {
		t.Fatal("informou sucesso sem concluir o histórico")
	}
	var status string
	var notas, eventos int
	if err := c.db.QueryRow(`SELECT status,(SELECT COUNT(*) FROM item WHERE fonte='ia'),(SELECT COUNT(*) FROM evento WHERE tipo='item_criado') FROM execucao WHERE prompt_id=?`, id).Scan(&status, &notas, &eventos); err != nil {
		t.Fatal(err)
	}
	if status != "erro" || notas != 0 || eventos != 0 {
		t.Fatalf("estado parcial: %q, %d notas, %d eventos", status, notas, eventos)
	}
}

func TestContextosEMascaramento(t *testing.T) {
	c := nova(t)
	c.db.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Portal','troca do portal','#2a55b8','ativo','x','x')`)
	c.db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,solicitante,resumo,estado,projeto_id,ordem,entrou_em,ultimo_movimento,criado_em,atualizado_em)
		VALUES ('tarefa','manual','t1','Levantar requisitos','','', 'novo',1,1,'x','x','x','x')`)
	c.db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,solicitante,resumo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em,referencia)
		VALUES ('chamado','manual','c1','Portal fora do ar','maria@x.org','CPF 123.456.789-09','novo','x','x',?,'x','984')`, dados.Agora())
	fila, err := Contexto(c.db, "fila")
	if err != nil || !strings.Contains(fila, "Portal fora do ar") || !strings.Contains(fila, "984") {
		t.Fatalf("fila: %q %v", fila, err)
	}
	novos, _ := Contexto(c.db, "novos_24h")
	if !strings.Contains(novos, "maria@x.org") || !strings.Contains(novos, "Portal fora do ar") {
		t.Fatalf("novos: %q", novos)
	}
	proj, _ := Contexto(c.db, "projeto:1")
	if !strings.Contains(proj, "Portal") || !strings.Contains(proj, "Levantar requisitos") {
		t.Fatalf("projeto: %q", proj)
	}
	if err := ValidarContexto(c.db, "projeto:99"); err == nil {
		t.Fatal("projeto inexistente")
	}
	if err := ValidarContexto(c.db, "biblioteca:x"); err == nil {
		t.Fatal("contexto desconhecido")
	}
	// Quando roda, o que sai para a rede está mascarado.
	c.agoraEm("2026-11-16 08:01")
	c.prompt(t, "Novos", "0 8 * * 1", "novos_24h", utc("2026-11-16 08:00"))
	c.ex.Ciclo(context.Background())
	if len(c.pedidos) != 1 || strings.Contains(c.pedidos[0], "maria@x.org") || strings.Contains(c.pedidos[0], "123.456.789-09") || !strings.Contains(c.pedidos[0], "[EMAIL]") {
		t.Fatalf("o pedido devia ir mascarado: %s", c.pedidos)
	}
}

func TestRodarAgora(t *testing.T) {
	c := nova(t)
	c.agoraEm("2026-11-16 15:00")
	id := c.prompt(t, "Sob demanda", "0 8 * * 1", "nenhum", utc("2026-11-23 08:00"))
	item, err := c.ex.RodarAgora(context.Background(), id)
	if err != nil || item == 0 {
		t.Fatalf("rodar agora: %d %v", item, err)
	}
	var proxima string
	c.db.QueryRow(`SELECT proxima FROM prompt WHERE id = ?`, id).Scan(&proxima)
	if proxima != utc("2026-11-23 08:00") {
		t.Fatal("rodar agora não muda a agenda")
	}
	if _, err := c.ex.RodarAgora(context.Background(), 999); err == nil {
		t.Fatal("prompt inexistente")
	}
}

func TestContextoBibliotecaBuscaPeloTextoDoPrompt(t *testing.T) {
	c := nova(t)
	repo := biblioteca.Novo(c.db, t.TempDir())
	if _, err := repo.Enviar(context.Background(), 0, biblioteca.Metadados{Tags: []string{"Normas"}}, "manual.txt", "", []byte("Entrega deve ser sexta-feira.")); err != nil {
		t.Fatal(err)
	}
	if err := ValidarContexto(c.db, "biblioteca:Normas"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(`INSERT INTO prompt(nome,texto,recorrencia,contexto,criado_em,atualizado_em) VALUES ('Resumo','Entrega','0 8 * * *','biblioteca:Normas','x','x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ex.RodarAgora(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if len(c.pedidos) != 1 || !strings.Contains(c.pedidos[0], "[1]") || !strings.Contains(c.pedidos[0], "sexta-feira") {
		t.Fatal(c.pedidos)
	}
}
