package ia

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"tars/internal/biblioteca"
	"tars/internal/dados"
)

// jevRota responde as perguntas do roteador com a rota e as probabilidades dadas.
type jevRota struct {
	rota, consulta, tipo string
	prob, direta         float64
	pedidos, chats       int
	estado               []string
}

func (j *jevRota) rt() http.RoundTripper {
	return falso(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == CaminhoChat {
			j.chats++
			return resp(200, respChat), nil
		}
		j.pedidos++
		var corpo struct {
			State []string `json:"state"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &corpo)
		j.estado = corpo.State
		if j.tipo == "" {
			j.tipo = "fato"
		}
		if j.consulta == "" {
			j.consulta = "vence"
		}
		out, _ := json.Marshal(map[string]any{"answers": map[string]any{
			"rota":     map[string]any{"type": "choice", "choice": j.rota, "probabilities": map[string]float64{j.rota: j.prob}},
			"direta":   map[string]any{"type": "noul", "noul": j.direta},
			"consulta": map[string]any{"type": "choice", "choice": j.consulta, "probabilities": map[string]float64{j.consulta: .9}},
			"tipo":     map[string]any{"type": "choice", "choice": j.tipo, "probabilities": map[string]float64{j.tipo: .9}},
		}, "model": "typesafe/jev-1.14", "usage": map[string]any{"input_tokens": 80, "output_tokens": 0, "cost": 0.000004}})
		return resp(200, string(out)), nil
	})
}

func clienteRota(t *testing.T, j *jevRota) *Cliente {
	t.Helper()
	cli := novo(t, j.rt())
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_triagem": "~typesafe/jev-latest", "ia.modelo_forte": modeloOK})
	return cli
}

func TestRoteadorConsultaDiretaENota(t *testing.T) {
	j := &jevRota{rota: "consulta", consulta: "vence", prob: .93, direta: .91}
	cli := clienteRota(t, j)
	if r := cli.Rotear(context.Background(), "O que vence esta semana?", ""); r.Tipo != "consulta" || r.Consulta != "vence" {
		t.Fatalf("consulta direta: %+v", r)
	}
	if j.chats != 0 {
		t.Fatal("o roteador nunca chama o modelo de texto")
	}
	// Com dúvida (rota abaixo do limiar ou "direta" baixo), segue ao agente.
	j.prob = .6
	if r := cli.Rotear(context.Background(), "O que vence esta semana?", ""); r.Tipo != "" {
		t.Fatalf("rota incerta devia seguir ao agente: %+v", r)
	}
	j.prob, j.direta = .93, .4
	if r := cli.Rotear(context.Background(), "O que vence e o que você acha?", ""); r.Tipo != "" {
		t.Fatalf("sem resposta direta devia seguir ao agente: %+v", r)
	}
	// A resposta anterior vai no estado, para a continuação virar conversa.
	cli.Rotear(context.Background(), "e o segundo?", "1. Ofício\n2. Parecer")
	if len(j.estado) != 2 || !strings.Contains(j.estado[0], "Parecer") {
		t.Fatalf("estado sem a resposta anterior: %q", j.estado)
	}
	// "Lembre que…" vira nota; sem o começo explícito, não.
	j.rota, j.tipo = "lembrar", "preferencia"
	if r := cli.Rotear(context.Background(), "Lembre que prefiro reuniões curtas", ""); r.Tipo != "memorizar" || r.Nota != "Prefiro reuniões curtas" || r.TipoLembranca != "preferencia" {
		t.Fatalf("nota: %+v", r)
	}
	if r := cli.Rotear(context.Background(), "Lembre-me de ligar para a Ana amanhã", ""); r.Tipo != "" {
		t.Fatalf("lembrete não é nota: %+v", r)
	}
	// Pedido longo nem pergunta ao Jev.
	antes := j.pedidos
	if r := cli.Rotear(context.Background(), strings.Repeat("palavra ", 60), ""); r.Tipo != "" || j.pedidos != antes {
		t.Fatal("pedido longo é conversa")
	}
}

func TestRoteadorSemJevNaoPergunta(t *testing.T) {
	j := &jevRota{rota: "consulta", consulta: "vence", prob: .99, direta: .99}
	cli := clienteRota(t, j)
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_triagem": modeloOK})
	if r := cli.Rotear(context.Background(), "O que vence?", ""); r.Tipo != "" || j.pedidos != 0 {
		t.Fatal("sem o Jev, o roteador não decide nada")
	}
}

func TestNotaDoPedido(t *testing.T) {
	for in, quer := range map[string]string{
		"lembre que a Dra. Helena assina às terças": "A Dra. Helena assina às terças",
		"Anote que o prazo do TCE é sempre dia 10":  "O prazo do TCE é sempre dia 10",
		"Lembre-se de que odeio reunião às 8h":      "Odeio reunião às 8h",
		"o que vence hoje?":                         "",
		"lembre que " + strings.Repeat("x", 201):    "",
	} {
		if got := NotaDoPedido(in); got != quer {
			t.Errorf("%q: %q, queria %q", in, got, quer)
		}
	}
}

func TestTriagemLevaPerfilDoDono(t *testing.T) {
	c := &cenario{urgConf: .62, acaoCabe: .9, desc: .05}
	var estados []string
	base := c.rt(t)
	rt := falso(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != CaminhoChat {
			b, _ := io.ReadAll(r.Body)
			var corpo struct {
				State []string `json:"state"`
			}
			json.Unmarshal(b, &corpo)
			estados = append(estados, strings.Join(corpo.State, "\n"))
			r.Body = io.NopCloser(strings.NewReader(string(b)))
		}
		return base.RoundTrip(r)
	})
	cli := novo(t, rt)
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_triagem": "~typesafe/jev-latest", "ia.modelo_forte": modeloOK, "silencio.inicio": "", "silencio.fim": ""})
	mem := &memoriaFalsa{perfil: "- Hábito do dono: pedidos da Diretoria vão ao dia (12 de 13)."}
	cli.mem = mem
	tri := NovoTriador(cli.db, cli, nil)
	ids := criar(t, cli, "chamado", 1)
	if err := tri.TriarItem(context.Background(), ids[0]); err != nil {
		t.Fatal(err)
	}
	if len(estados) != 1 || !strings.Contains(estados[0], "pedidos da Diretoria") || !strings.Contains(estados[0], "O que se sabe do dono") {
		t.Fatalf("o perfil devia ir no estado do Jev: %q", estados)
	}
	if strings.Index(estados[0], "pedidos da Diretoria") > strings.Index(estados[0], "Título:") {
		t.Fatal("o perfil vai antes do item")
	}
}

// O Jev dá nota a cada trecho e só os melhores vão ao modelo forte; sem o Jev
// valem os 8 primeiros do FTS.
func TestBibliotecaReordenaTrechosPeloJev(t *testing.T) {
	var contexto string
	chamadasJev := 0
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == CaminhoChat {
			contexto = string(b)
			return resp(200, `{"choices":[{"message":{"content":"Resposta [1]."}}],"usage":{"cost":0.01}}`), nil
		}
		chamadasJev++
		var corpo struct {
			State     []string       `json:"state"`
			Questions map[string]any `json:"questions"`
		}
		json.Unmarshal(b, &corpo)
		ans := map[string]any{}
		for i := range corpo.Questions {
			ans[i] = map[string]any{"type": "score", "score": 0.0}
		}
		// Só o trecho que fala do RESPOSTACERTA ajuda.
		for n, s := range corpo.State[1:] {
			if strings.Contains(s, "RESPOSTACERTA") {
				ans[fmt.Sprintf("t%d", n+1)] = map[string]any{"type": "score", "score": 3.0}
			}
		}
		out, _ := json.Marshal(map[string]any{"answers": ans, "model": "typesafe/jev-1.14", "usage": map[string]any{"cost": 0.00001}})
		return resp(200, string(out)), nil
	}))
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_forte": modeloOK})
	repo := biblioteca.Novo(cli.db, t.TempDir())
	for i := 0; i < 10; i++ {
		txt := fmt.Sprintf("# Manual %d\nA entrega do relatório segue o rito %d.", i, i)
		if i == 9 {
			txt = "# Manual 9\nA entrega do relatório RESPOSTACERTA."
		}
		if _, err := repo.Enviar(context.Background(), 0, biblioteca.Metadados{}, fmt.Sprintf("m%d.md", i), "", []byte(txt)); err != nil {
			t.Fatal(err)
		}
	}
	sem, err := cli.PerguntarBiblioteca(context.Background(), "entrega relatório", "")
	if err != nil || len(sem.Fontes) != 8 || chamadasJev != 0 {
		t.Fatalf("sem o Jev: %d fontes, %d chamadas, %v", len(sem.Fontes), chamadasJev, err)
	}
	dados.GravarConfig(cli.db, map[string]string{"ia.modelo_triagem": "~typesafe/jev-latest"})
	com, err := cli.PerguntarBiblioteca(context.Background(), "entrega relatório", "")
	if err != nil || chamadasJev != 1 {
		t.Fatal(err, chamadasJev)
	}
	if len(com.Fontes) != trechosMinimo || !strings.Contains(com.Fontes[0].Texto, "RESPOSTACERTA") {
		t.Fatalf("o trecho certo devia vir primeiro e os fracos sair: %d fontes, primeiro %q", len(com.Fontes), com.Fontes[0].Texto)
	}
	if !strings.Contains(contexto, `[1] m9 — Manual 9`) {
		t.Fatalf("o modelo forte devia receber o trecho certo como [1]: %s", contexto)
	}
}

// As extrações curtas mandam o raciocínio desligado; o resto segue a configuração.
func TestSemRaciocinioNoPedido(t *testing.T) {
	var corpos []string
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		corpos = append(corpos, string(b))
		return resp(200, respChat), nil
	}))
	dados.GravarConfig(cli.db, map[string]string{"ia.raciocinio": "high"})
	cli.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "x", SemRaciocinio: true})
	cli.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "x"})
	if len(corpos) != 2 || !strings.Contains(corpos[0], `"reasoning":{"enabled":false}`) || !strings.Contains(corpos[1], `"reasoning":{"effort":"high"}`) {
		t.Fatalf("raciocínio no pedido: %q", corpos)
	}
}

// Modelo que exige raciocínio: uma nova tentativa com esforço baixo e o triplo de saída.
func TestSemRaciocinioTentaDeNovoQuandoObrigatorio(t *testing.T) {
	var corpos []string
	cli := novo(t, falso(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		corpos = append(corpos, string(b))
		if len(corpos) == 1 {
			return resp(400, `{"error":{"message":"Reasoning is mandatory for this endpoint and cannot be disabled.","code":400}}`), nil
		}
		return resp(200, respChat), nil
	}))
	r, err := cli.Chat(context.Background(), Pedido{Finalidade: "teste", Modelo: modeloOK, Usuario: "x", MaxTokens: 100, SemRaciocinio: true})
	if err != nil || r.Texto != "ok" || len(corpos) != 2 {
		t.Fatalf("%v %+v %d", err, r, len(corpos))
	}
	if !strings.Contains(corpos[1], `"reasoning":{"effort":"low"}`) || !strings.Contains(corpos[1], `"max_tokens":300`) {
		t.Fatalf("segunda tentativa: %s", corpos[1])
	}
	if linhas(t, cli, `WHERE status='ok'`) != 1 {
		t.Fatal("as duas tentativas são uma chamada só no registro")
	}
}
