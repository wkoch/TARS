package ia

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"tars/internal/dados"
	"tars/internal/itens"
)

type cenario struct {
	urgConf  float64
	acaoCabe float64
	desc     float64
	falha    bool
	pedidos  int
}

func (c *cenario) rt(t *testing.T) http.RoundTripper {
	return falso(func(r *http.Request) (*http.Response, error) {
		c.pedidos++
		if r.URL.Path == CaminhoChat {
			return resp(200, `{"choices":[{"message":{"content":"{\"prazo\":null,\"prazo_trecho\":\"\",\"resumo\":\"Resumo\",\"urgencia_motivo\":\"Prioridade\"}"}}],"usage":{"cost":0}}`), nil
		}
		if c.falha {
			return resp(400, `{"error":"quebrou"}`), nil
		}
		var corpo struct {
			Questions map[string]struct {
				Criteria json.RawMessage `json:"criteria"`
			} `json:"questions"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &corpo)
		resposta := map[string]any{}
		for id, q := range corpo.Questions {
			switch id {
			case "urgencia":
				resposta[id] = map[string]any{"type": "score", "score": 3.55, "probabilities": map[string]float64{"3": .45, "4": .55}, "confidence": c.urgConf}
			case "acao":
				resposta[id] = map[string]any{"type": "choice", "choice": "responder", "probabilities": map[string]float64{"responder": .6, "decidir": .3}, "confidence": .5}
			case "projeto":
				var crit map[string]string
				json.Unmarshal(q.Criteria, &crit)
				var chave string
				for k := range crit {
					chave = k
				}
				resposta[id] = map[string]any{"type": "choice", "choice": chave, "probabilities": map[string]float64{chave: .8}, "confidence": .6}
			case "acao_cabe":
				resposta[id] = map[string]any{"type": "noul", "noul": c.acaoCabe}
			case "projeto_cabe":
				resposta[id] = map[string]any{"type": "noul", "noul": .85}
			case "descartavel":
				resposta[id] = map[string]any{"type": "noul", "noul": c.desc}
			case "tem_prazo":
				resposta[id] = map[string]any{"type": "noul", "noul": .98}
			}
		}
		out, _ := json.Marshal(map[string]any{"answers": resposta, "provider": "TypeSafe", "model": "typesafe/jev-1.14",
			"usage": map[string]any{"input_tokens": 500, "output_tokens": 100, "cost": 0.00002}})
		return resp(200, string(out)), nil
	})
}

func triadorDe(t *testing.T, c *cenario) (*Triador, *Cliente) {
	t.Helper()
	cli := novo(t, c.rt(t))
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_triagem": "~typesafe/jev-latest", "ia.modelo_forte": modeloOK, "silencio.inicio": "", "silencio.fim": ""})
	return NovoTriador(cli.db, cli, slog.New(slog.NewTextHandler(io.Discard, nil))), cli
}

func criar(t *testing.T, cli *Cliente, tipo string, n int) []int64 {
	t.Helper()
	var ids []int64
	for i := 0; i < n; i++ {
		id, err := itens.Novo(cli.db).CriarManual(tipo, "Item "+tipo+" "+strconv.Itoa(i), nil)
		if err != nil {
			t.Fatal(err)
		}
		cli.db.Exec(`UPDATE item SET estado = 'novo' WHERE id = ?`, id)
		ids = append(ids, id)
	}
	return ids
}

func TestTriagemGravaSugestaoENaoAplicaNada(t *testing.T) {
	c := &cenario{urgConf: .62, acaoCabe: .9, desc: .05}
	tri, cli := triadorDe(t, c)
	cli.db.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Portal','','#2a55b8','ativo','x','x')`)
	cli.db.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Velho','','#2a55b8','pausado','x','x')`)
	ids := criar(t, cli, "chamado", 3)
	criar(t, cli, "tarefa", 1) // tipo fora da lista
	var antes float64
	cli.db.QueryRow(`SELECT score FROM item WHERE id = ?`, ids[0]).Scan(&antes)
	n, err := tri.Ciclo(context.Background())
	if err != nil || n != 3 {
		t.Fatalf("ciclo: %d %v", n, err)
	}
	if c.pedidos != 6 {
		t.Fatalf("decisão e extração por item, vieram %d", c.pedidos)
	}
	var acao string
	var urg, conf float64
	var projeto *int64
	cli.db.QueryRow(`SELECT acao, urgencia, urgencia_conf, projeto_id FROM sugestao WHERE item_id = ?`, ids[0]).Scan(&acao, &urg, &conf, &projeto)
	if acao != "responder" || urg < 0.88 || urg > 0.89 || projeto == nil {
		t.Fatalf("sugestão: %s %v %v %v", acao, urg, conf, projeto)
	}
	var nomeProj string
	cli.db.QueryRow(`SELECT nome FROM projeto WHERE id = ?`, *projeto).Scan(&nomeProj)
	if nomeProj != "Portal" {
		t.Fatalf("só projeto ativo pode ser sugerido, veio %q", nomeProj)
	}
	var itemProj *int64
	var score float64
	var det string
	cli.db.QueryRow(`SELECT projeto_id, score, score_detalhe FROM item WHERE id = ?`, ids[0]).Scan(&itemProj, &score, &det)
	if itemProj != nil {
		t.Fatal("a IA nunca liga o item a um projeto sozinha")
	}
	if score <= antes || !strings.Contains(det, "IA: urgência crítica") {
		t.Fatalf("a urgência da IA devia entrar no score: antes %v depois %v %s", antes, score, det)
	}
	// Já tem sugestão: não pede de novo. Tarefa e outros tipos ficam de fora.
	c.pedidos = 0
	if n, _ := tri.Ciclo(context.Background()); n != 0 || c.pedidos != 0 {
		t.Fatalf("não devia repetir: %d %d", n, c.pedidos)
	}
}

func TestTriagemConfiancaBaixaViraSemOpiniao(t *testing.T) {
	c := &cenario{urgConf: .2, acaoCabe: .3, desc: .9}
	tri, cli := triadorDe(t, c)
	ids := criar(t, cli, "email", 1)
	if _, err := tri.Ciclo(context.Background()); err != nil {
		t.Fatal(err)
	}
	var acao string
	var desc float64
	var det string
	cli.db.QueryRow(`SELECT acao, descartavel FROM sugestao WHERE item_id = ?`, ids[0]).Scan(&acao, &desc)
	cli.db.QueryRow(`SELECT score_detalhe FROM item WHERE id = ?`, ids[0]).Scan(&det)
	if acao != "" || desc != 0.9 {
		t.Fatalf("ação com companheiro baixo devia ficar vazia: %q %v", acao, desc)
	}
	if strings.Contains(det, "IA: urgência") {
		t.Fatalf("urgência com confiança 0,2 não entra no score: %s", det)
	}
}

func TestTriagemParaNoTetoEEmFalhasSeguidas(t *testing.T) {
	c := &cenario{urgConf: .6, acaoCabe: .9, desc: .1}
	tri, cli := triadorDe(t, c)
	criar(t, cli, "chamado", 5)
	dados.GravarConfig(cli.db, map[string]string{"ia.teto_dia_usd": "0.00001"})
	cli.registrar("teste", modeloOK, "x", usoResp{Cost: 0.5}, 0, "ok", "", nil, nil)
	c.pedidos = 0
	if n, err := tri.Ciclo(context.Background()); n != 0 || err != nil || c.pedidos != 0 {
		t.Fatalf("no teto nada é enviado: %d %v %d", n, err, c.pedidos)
	}
	dados.GravarConfig(cli.db, map[string]string{"ia.teto_dia_usd": "100"})
	c.falha = true
	if _, err := tri.Ciclo(context.Background()); err == nil || c.pedidos != 3 {
		t.Fatalf("3 falhas seguidas param o ciclo: err=%v pedidos=%d", err, c.pedidos)
	}
	c.pedidos = 0
	tri.Ciclo(context.Background())
	if c.pedidos > 2 {
		t.Fatalf("os itens que falharam esperam uma hora; vieram %d pedidos", c.pedidos)
	}
	if a := cli.Aviso(); a == nil || a.Tipo != "falha" {
		t.Fatalf("falha da triagem aparece na faixa: %+v", a)
	}
}

func TestTriagemDesligadaOuSemJevNaoFazNada(t *testing.T) {
	c := &cenario{urgConf: .6, acaoCabe: .9}
	tri, cli := triadorDe(t, c)
	criar(t, cli, "chamado", 2)
	dados.GravarConfig(cli.db, map[string]string{"ia.triagem": "false"})
	if n, _ := tri.Ciclo(context.Background()); n != 0 || c.pedidos != 0 {
		t.Fatal("triagem desligada")
	}
	dados.GravarConfig(cli.db, map[string]string{"ia.triagem": "true", "ia.modelo_triagem": "~anthropic/claude-haiku-latest"})
	if n, _ := tri.Ciclo(context.Background()); n != 0 || c.pedidos != 0 {
		t.Fatal("sem o Jev como modelo da triagem não pede nada")
	}
}

func TestCasosDeProjeto(t *testing.T) {
	c := &cenario{urgConf: .6, acaoCabe: .9, desc: .1}
	tri, cli := triadorDe(t, c)
	cli.db.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Portal','','#2a55b8','ativo','x','x')`)
	cli.db.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Outro','','#2a55b8','ativo','x','x')`)
	ids := criar(t, cli, "chamado", 2)
	// Só um projeto candidato por pergunta no cenário falso: força o sugerido em cada sugestão.
	tri.Ciclo(context.Background())
	cli.db.Exec(`UPDATE sugestao SET projeto_id = 1, projeto_estado = ''`)
	um, dois := int64(1), int64(2)
	RegistrarEscolhaProjeto(cli.db, ids[0], &um, false)   // igual: aceita
	RegistrarEscolhaProjeto(cli.db, ids[1], &dois, false) // outro: corrigida
	var e1, e2 string
	cli.db.QueryRow(`SELECT projeto_estado FROM sugestao WHERE item_id = ?`, ids[0]).Scan(&e1)
	cli.db.QueryRow(`SELECT projeto_estado FROM sugestao WHERE item_id = ?`, ids[1]).Scan(&e2)
	if e1 != "aceita" || e2 != "ignorada" {
		t.Fatalf("estados: %q %q", e1, e2)
	}
	var sug, esc string
	cli.db.QueryRow(`SELECT c.sugerido, c.escolhido FROM caso c JOIN sugestao s ON s.id = c.sugestao_id WHERE s.item_id = ?`, ids[1]).Scan(&sug, &esc)
	if sug != "1" || esc != "2" {
		t.Fatalf("o caso da correção: sugerido %q escolhido %q", sug, esc)
	}
	var n int
	cli.db.QueryRow(`SELECT COUNT(*) FROM caso`).Scan(&n)
	RegistrarEscolhaProjeto(cli.db, ids[0], &um, false) // já resolvida: não duplica
	var n2 int
	cli.db.QueryRow(`SELECT COUNT(*) FROM caso`).Scan(&n2)
	if n != 2 || n2 != 2 {
		t.Fatalf("casos: %d depois %d", n, n2)
	}
}

func TestPerguntasDeTriagemUsamCompanheiroSemOpcaoNenhuma(t *testing.T) {
	q := perguntasTriagem(EntradaTriagem{Projetos: []ProjetoCand{{ID: 7, Nome: "Portal", Descricao: "novo site"}}})
	for _, quer := range []string{"acao", "acao_cabe", "descartavel", "projeto", "projeto_cabe", "tem_prazo", "urgencia"} {
		if _, ok := q[quer]; !ok {
			t.Errorf("faltou a pergunta %s (têm %v)", quer, slices.Sorted(maps.Keys(q)))
		}
	}
	if _, ok := q["projeto"].Criterios.(map[string]string)["p7"]; !ok {
		t.Fatalf("o projeto entra como p<ID>")
	}
	for _, p := range []string{"acao", "projeto"} {
		for k := range q[p].Criterios.(map[string]string) {
			if k == "nenhuma" || k == "outro" || k == "none" {
				t.Errorf("Choice sem opção 'nenhuma': %s", k)
			}
		}
	}
	if q2 := perguntasTriagem(EntradaTriagem{}); q2["projeto"].Tipo != "" {
		t.Fatal("sem projetos ativos não se pergunta projeto")
	}
}
