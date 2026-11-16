package ia

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"tars/internal/biblioteca"
	"tars/internal/dados"
	"tars/internal/itens"
	"testing"
)

func TestPrazoCitadoAceiteEProtecaoDaFonte(t *testing.T) {
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		return resp(200, `{"choices":[{"message":{"content":"{\"prazo\":\"2026-11-20\",\"prazo_trecho\":\"até 20/11/2026\",\"resumo\":\"Entrega\",\"urgencia_motivo\":\"Prazo claro\"}"}}],"usage":{"cost":0.01}}`), nil
	}))
	s := &SugestaoIA{}
	e := EntradaTriagem{Hoje: "2026-11-14", Corpo: "Entregar até 20/11/2026."}
	if err := cli.completarPrazo(context.Background(), "triagem", modeloOK, e, s); err != nil {
		t.Fatal(err)
	}
	id, err := itens.Novo(cli.db).CriarManual("nota", "Entrega", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Contexto = Mascarar(montarEstado(e, 8000))
	if err := GravarSugestao(cli.db, id, s); err != nil {
		t.Fatal(err)
	}
	var prazo string
	cli.db.QueryRow(`SELECT COALESCE(prazo,'') FROM item WHERE id=?`, id).Scan(&prazo)
	if prazo != "" {
		t.Fatal("sugestão alterou item antes do aceite")
	}
	if err := AceitarPrazo(cli.db, id); err != nil {
		t.Fatal(err)
	}
	var extra string
	cli.db.QueryRow(`SELECT prazo,extra FROM item WHERE id=?`, id).Scan(&prazo, &extra)
	if prazo != "2026-11-20" || !strings.Contains(extra, `"prazo_manual":true`) {
		t.Fatal(prazo, extra)
	}
	var n int
	cli.db.QueryRow(`SELECT count(*) FROM evento WHERE item_id=? AND tipo='prazo' AND origem='ia'`, id).Scan(&n)
	if n != 1 {
		t.Fatal("evento do aceite", n)
	}
}
func TestPrazoInventadoRecusadoECobrado(t *testing.T) {
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		return resp(200, `{"choices":[{"message":{"content":"{\"prazo\":\"2026-11-20\",\"prazo_trecho\":\"citação inventada\",\"resumo\":\"Entrega\",\"urgencia_motivo\":\"Prazo\"}"}}],"usage":{"cost":0.01}}`), nil
	}))
	s := &SugestaoIA{}
	if err := cli.completarPrazo(context.Background(), "triagem", modeloOK, EntradaTriagem{Hoje: "2026-11-14", Corpo: "até sexta-feira"}, s); err != nil {
		t.Fatal("prazo duvidoso não é falha da chamada:", err)
	}
	if s.Prazo != "" || s.Resumo != "Entrega" {
		t.Fatalf("o prazo sem citação sai e o resumo fica: %+v", s)
	}
	if s.CustoUSD != .01 {
		t.Fatal("custo perdido")
	}
	if linhas(t, cli, `WHERE status='ok' AND erro LIKE 'prazo descartado%'`) != 1 {
		t.Fatal("o descarte do prazo devia ficar anotado na chamada, sem virar falha")
	}
}

// A citação vale mesmo com aspas curvas, quebras de linha e maiúsculas
// diferentes; sem o trecho no texto, não.
func TestCitacaoTolerante(t *testing.T) {
	texto := "Texto:\nO relatório deve ser entregue\n  até \"sexta-feira\", dia 20."
	for trecho, quer := range map[string]bool{
		"o relatório deve ser entregue até “sexta-feira”": true,
		"“até sexta-feira, dia 20”":                       false,
		"Até \"Sexta-feira\", dia 20.":                    true,
		"até segunda":                                     false,
		"  ":                                              false,
	} {
		if citacaoNoTexto(texto, trecho) != quer {
			t.Errorf("%q: queria %v", trecho, quer)
		}
	}
}
func TestPerguntaMascaraESalvaNotaUmaVez(t *testing.T) {
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "teste@example.com") || !strings.Contains(string(b), "[1]") {
			t.Fatalf("contexto sem máscara ou sem fontes: %s", b)
		}
		return resp(200, `{"choices":[{"message":{"content":"A entrega é sexta-feira [1]."}}],"usage":{"cost":0.01}}`), nil
	}))
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_forte": modeloOK})
	repo := biblioteca.Novo(cli.db, t.TempDir())
	if _, err := repo.Enviar(context.Background(), 0, biblioteca.Metadados{}, "contrato.md", "", []byte("# Contrato\nA entrega é sexta-feira; fale com teste@example.com.")); err != nil {
		t.Fatal(err)
	}
	out, err := cli.PerguntarBiblioteca(context.Background(), "entrega", "")
	if err != nil {
		t.Fatal(err)
	}
	if out.ChamadaID == 0 || len(out.Fontes) != 1 {
		t.Fatal(out)
	}
	id, err := SalvarPergunta(cli.db, out.ChamadaID)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := SalvarPergunta(cli.db, out.ChamadaID)
	if err != nil || id != id2 {
		t.Fatal(id, id2, err)
	}
	it, err := itens.Novo(cli.db).Obter(id)
	if err != nil || it.Fonte != "ia" || !strings.Contains(it.Resumo, "Fontes:") {
		t.Fatal(it, err)
	}
}
func TestAvaliarUsaContextoSemAlterarSugestao(t *testing.T) {
	cli := novo(t, jevFalso(t, .001))
	id, err := itens.Novo(cli.db).CriarManual("nota", "Teste", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := GravarSugestao(cli.db, id, &SugestaoIA{Contexto: "Hoje: 2026-11-14\nTexto sintético", Acao: "responder"}); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.db.Exec(`INSERT INTO caso(sugestao_id,criado_em,campo,sugerido,escolhido,contexto) SELECT id,?,'acao','responder','responder',contexto FROM sugestao WHERE item_id=?`, dados.Agora(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.db.Exec(`UPDATE sugestao SET contexto='Nova sugestão: contexto posterior' WHERE item_id=?`, id); err != nil {
		t.Fatal(err)
	}
	var enviado string
	base := jevFalso(t, .001)
	cli.UsarTransporte(falso(func(r *http.Request) (*http.Response, error) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		var corpo struct {
			State []string `json:"state"`
		}
		if err := json.Unmarshal(b, &corpo); err != nil {
			return nil, err
		}
		enviado = strings.Join(corpo.State, "\n")
		r.Body = io.NopCloser(strings.NewReader(string(b)))
		return base.RoundTrip(r)
	}))
	antes, _ := json.Marshal(sugestaoTeste(t, cli, id))
	rs, err := cli.AvaliarCasos(context.Background(), "~typesafe/jev-latest", 50)
	if err != nil || len(rs) != 1 {
		t.Fatal(rs, err)
	}
	if !strings.Contains(enviado, "Texto sintético") || strings.Contains(enviado, "contexto posterior") {
		t.Fatal("avaliação usou o contexto de outra sugestão", enviado)
	}
	depois, _ := json.Marshal(sugestaoTeste(t, cli, id))
	if string(antes) != string(depois) {
		t.Fatal("avaliação alterou sugestão")
	}
}
func sugestaoTeste(t *testing.T, c *Cliente, id int64) map[string]any {
	t.Helper()
	var estado, contexto string
	var urg float64
	if err := c.db.QueryRow(`SELECT estado,contexto,urgencia FROM sugestao WHERE item_id=?`, id).Scan(&estado, &contexto, &urg); err != nil {
		t.Fatal(err)
	}
	return map[string]any{"estado": estado, "contexto": contexto, "urgencia": urg}
}

func TestPerguntaProjetoNaoEnviaTrechosDeOutrasBibliotecas(t *testing.T) {
	chamadas := 0
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		chamadas++
		b, _ := io.ReadAll(r.Body)
		texto := string(b)
		if !strings.Contains(texto, "SEGREDOAURORA") || strings.Contains(texto, "SEGREDOHORIZONTE") || strings.Contains(texto, "PRINCIPALGERAL") {
			t.Fatal("contexto cruzou bibliotecas", texto)
		}
		return resp(200, `{"choices":[{"message":{"content":"Resposta do projeto [1]."}}],"usage":{"cost":0.01}}`), nil
	}))
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_forte": modeloOK})
	if _, err := cli.db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES(1,'Aurora','x','x'),(2,'Horizonte','x','x')`); err != nil {
		t.Fatal(err)
	}
	repo := biblioteca.Novo(cli.db, t.TempDir())
	for i, txt := range []string{"PRINCIPALGERAL", "SEGREDOAURORA", "SEGREDOHORIZONTE"} {
		if _, e := repo.Enviar(context.Background(), 0, biblioteca.Metadados{ProjetoID: int64(i)}, "manual.md", "", []byte("# Manual\nEntrega "+txt)); e != nil {
			t.Fatal(e)
		}
	}
	if out, err := cli.PerguntarBibliotecaProjeto(context.Background(), "entrega", "", 1); err != nil || len(out.Fontes) != 1 {
		t.Fatal(out, err)
	}
	if _, err := cli.PerguntarBibliotecaProjeto(context.Background(), "palavraausente", "", 1); err != nil {
		t.Fatal(err)
	}
	if chamadas != 1 {
		t.Fatal("chamou IA sem fontes", chamadas)
	}
}

func TestPerguntaProjetoAtualizaOrigemAntesDoRAG(t *testing.T) {
	chamadas := 0
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		chamadas++
		return resp(200, `{"choices":[{"message":{"content":"Resposta com fonte [1]."}}],"usage":{"cost":0.01}}`), nil
	}))
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_forte": modeloOK})
	cli.db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES(1,'Aurora','x','x')`)
	dir := t.TempDir()
	raiz := t.TempDir()
	repo := biblioteca.Novo(cli.db, dir)
	cli.UsarBiblioteca(dir)
	os.WriteFile(filepath.Join(raiz, "manual.md"), []byte("Manual de nebulosidade. Guia sintético."), 0600)
	if e := repo.ConfigurarOrigem(1, raiz, true); e != nil {
		t.Fatal(e)
	}
	out, e := cli.PerguntarBibliotecaProjeto(context.Background(), "nebulosidade", "", 1)
	if e != nil || len(out.Fontes) == 0 || chamadas != 1 {
		t.Fatal(out, e, chamadas)
	}
	// Nova consulta dentro da hora usa a cópia e não lê novamente a origem.
	os.Remove(filepath.Join(raiz, "manual.md"))
	out, e = cli.PerguntarBibliotecaProjeto(context.Background(), "nebulosidade", "", 1)
	if e != nil || len(out.Fontes) == 0 {
		t.Fatal(out, e)
	}
	if e := repo.AtualizarProjeto(context.Background(), 1, true); e != nil {
		t.Fatal(e)
	}
	out, e = cli.PerguntarBibliotecaProjeto(context.Background(), "nebulosidade", "", 1)
	if e != nil || len(out.Fontes) != 0 || chamadas != 2 {
		t.Fatal(out, e, chamadas)
	}
}
