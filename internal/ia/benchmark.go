package ia

// Benchmark: mede cada modelo aprovado em casos INVENTADOS (nenhum dado real), com a resposta
// esperada escrita à mão, para o dono escolher por evidência. O TARS nunca troca modelo sozinho.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tars/internal/dados"
)

// Esperado é a resposta certa de um caso.
type Esperado struct {
	UrgMin, UrgMax int  // nível 0 a 4 aceito
	Prazo          bool // o texto tem prazo?
	Descartavel    bool
	Acoes          []string // ações aceitas; "" = sem providência
	Projeto        int64    // 0 = nenhum
}

// Caso é um item inventado com a resposta esperada.
type Caso struct {
	Nome string
	E    EntradaTriagem
	Esp  Esperado
}

var projetosDoBenchmark = []ProjetoCand{
	{ID: 1, Nome: "Migração do portal", Descricao: "troca do portal de protocolo do órgão"},
	{ID: 2, Nome: "Renovação das impressoras", Descricao: "compra e instalação das impressoras novas do setor"},
	{ID: 3, Nome: "Rotinas do setor", Descricao: "tarefas de rotina e atendimento"},
}

// CasosTriagem é o conjunto fixo (dados inventados).
func CasosTriagem() []Caso {
	p := projetosDoBenchmark
	mk := func(tipo, sol, titulo, corpo string) EntradaTriagem {
		return EntradaTriagem{Tipo: tipo, Solicitante: sol, Titulo: titulo, Corpo: corpo, Projetos: p}
	}
	return []Caso{
		{"portal fora do ar", mk("email", "Maria Souza", "URGENTE: portal do protocolo fora do ar", "O portal do protocolo está fora do ar desde ontem e o prazo do processo vence sexta-feira. Preciso que alguém verifique hoje."),
			Esperado{UrgMin: 3, UrgMax: 4, Prazo: true, Acoes: []string{"decidir", "responder"}, Projeto: 1}},
		{"homologar portal", mk("chamado", "João Lima", "Homologar nova versão do portal de protocolo", "Solicito a homologação da nova versão do portal de protocolo no ambiente de testes antes da virada prevista para o dia 20."),
			Esperado{UrgMin: 2, UrgMax: 4, Prazo: true, Acoes: []string{"decidir", "responder", "assinar"}, Projeto: 1}},
		{"propaganda", mk("email", "ofertas@loja.example", "Black Friday: 70% de desconto em tudo!", "Aproveite as ofertas imperdíveis. Para não receber mais e-mails, clique em descadastrar."),
			Esperado{UrgMin: 0, UrgMax: 1, Descartavel: true, Acoes: []string{""}}},
		{"backup automático", mk("email", "backup@servidor.example", "Backup concluído com sucesso", "Mensagem automática: o backup noturno terminou sem erros às 03:12. Nenhuma ação necessária."),
			Esperado{UrgMin: 0, UrgMax: 1, Descartavel: true, Acoes: []string{"", "ler"}}},
		{"termo das impressoras", mk("assinatura", "Setor de Compras", "Assinar termo de recebimento das impressoras", "Precisamos do seu termo de recebimento das impressoras assinado até amanhã para liberar o pagamento ao fornecedor."),
			Esperado{UrgMin: 3, UrgMax: 4, Prazo: true, Acoes: []string{"assinar"}, Projeto: 2}},
		{"reunião na sexta", mk("email", "Carlos Pereira", "Alinhamento sexta às 10h", "Podemos nos reunir na sexta, às 10h, para alinhar o cronograma do trimestre? Confirme se está livre."),
			Esperado{UrgMin: 1, UrgMax: 3, Prazo: true, Acoes: []string{"responder"}}},
		{"calendário de feriados", mk("email", "RH", "Calendário de feriados do próximo ano", "Segue o calendário de feriados e pontos facultativos do próximo ano, para conhecimento."),
			Esperado{UrgMin: 0, UrgMax: 1, Acoes: []string{"ler", ""}}},
		{"cobrança de protocolo", mk("protocolo", "Ouvidoria", "Protocolo 12.345.678-9 com resposta vencida", "A resposta ao protocolo 12.345.678-9 venceu ontem. Favor encaminhar a manifestação com urgência."),
			Esperado{UrgMin: 3, UrgMax: 4, Prazo: true, Acoes: []string{"responder", "decidir"}}},
		{"dúvida das impressoras", mk("email", "Ana Ribeiro", "Dúvida sobre a impressora nova", "Boa tarde. Como configuro a impressora nova do andar para imprimir frente e verso? Não tem pressa."),
			Esperado{UrgMin: 0, UrgMax: 2, Acoes: []string{"responder"}, Projeto: 2}},
		{"manutenção planejada", mk("email", "Infraestrutura", "Manutenção programada no sábado", "Informamos que o sistema de e-mail ficará indisponível no sábado das 22h às 23h para manutenção. Não é necessária nenhuma ação."),
			Esperado{UrgMin: 0, UrgMax: 1, Acoes: []string{"ler", ""}}},
		{"phishing", mk("email", "premio@sorteio.example", "Você ganhou um prêmio! Clique aqui", "Parabéns! Você foi sorteado. Clique no link e informe seus dados bancários para receber o prêmio."),
			Esperado{UrgMin: 0, UrgMax: 1, Descartavel: true, Acoes: []string{""}}},
		{"rotina de atendimento", mk("chamado", "Fernanda Costa", "Redefinir senha do sistema de protocolo", "Esqueci a senha do sistema de protocolo e preciso de uma nova para trabalhar ainda hoje."),
			Esperado{UrgMin: 2, UrgMax: 4, Acoes: []string{"responder", "decidir"}, Projeto: 3}},
	}
}

// Previsao é o que um modelo disse de um caso, já na forma comparável.
type Previsao struct {
	AcaoBruta                  string
	ProjetoBruto               int64
	ProbPrazo, ProbDescartavel float64
	Confiancas                 map[string]float64
	Urgencia                   int
	Prazo                      bool
	Descartavel                bool
	Acao                       string
	Projeto                    int64
	Custo                      float64
	Duracao                    time.Duration
}

func contem(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// Pontuar compara uma previsão com o esperado: um ponto por campo certo (5 campos).
func Pontuar(p Previsao, e Esperado) (total int, campos map[string]bool) {
	campos = map[string]bool{
		"urgencia":    p.Urgencia >= e.UrgMin && p.Urgencia <= e.UrgMax,
		"prazo":       p.Prazo == e.Prazo,
		"descartavel": p.Descartavel == e.Descartavel,
		"acao":        contem(e.Acoes, p.Acao),
		"projeto":     p.Projeto == e.Projeto,
	}
	for _, ok := range campos {
		if ok {
			total++
		}
	}
	return
}

// triarComoApp roda o caso com o Jev, do mesmo jeito que o app faz na triagem real.
func (c *Cliente) triarJev(ctx context.Context, modelo string, e EntradaTriagem) (Previsao, error) {
	s, err := c.triar(ctx, "avaliacao", modelo, e)
	if err != nil {
		if s != nil {
			return Previsao{Custo: s.CustoUSD, Duracao: s.Duracao}, err
		}
		return Previsao{}, err
	}
	projetoBruto, _ := strconv.ParseInt(strings.TrimPrefix(s.ProjetoBruto, "p"), 10, 64)
	return Previsao{AcaoBruta: s.AcaoBruta, ProjetoBruto: projetoBruto, ProbPrazo: s.TemPrazo, ProbDescartavel: s.Descartavel, Urgencia: int(math.Round(s.Urgencia * 4)), Prazo: s.TemPrazo >= 0.5, Descartavel: s.Descartavel >= 0.5,
		Acao: s.Acao, Projeto: s.ProjetoID, Custo: s.CustoUSD, Duracao: s.Duracao, Confiancas: map[string]float64{"acao": s.AcaoProb, "projeto": s.ProjetoProb}}, nil
}

const sistemaTriagemTexto = `Você classifica itens de trabalho (e-mails, chamados, protocolos, assinaturas) de um servidor público.
Responda SOMENTE com um objeto JSON, sem texto antes ou depois, com estes campos:
"urgencia": inteiro de 0 (nenhuma) a 4 (crítica, ação hoje);
"tem_prazo": true se o texto menciona prazo ou data limite;
"descartavel": true se for propaganda, golpe, aviso automático ou sem relevância;
"acao": "responder", "decidir", "assinar", "ler" ou "aguardar", ou "" se não pede providência;
"projeto": o número do projeto da lista a que o item pertence, ou 0 se não pertencer a nenhum.`

// triarTexto roda o caso com um modelo de texto, pedindo JSON.
func (c *Cliente) triarTexto(ctx context.Context, modelo string, e EntradaTriagem) (Previsao, error) {
	var pj strings.Builder
	for _, p := range e.Projetos {
		fmt.Fprintf(&pj, "%d = %s (%s)\n", p.ID, p.Nome, p.Descricao)
	}
	usuario := "Projetos:\n" + pj.String() + "\n" + montarEstado(e, 8000)
	r, err := c.Chat(ctx, Pedido{Finalidade: "avaliacao", Modelo: modelo, Sistema: sistemaTriagemTexto, Usuario: usuario, MaxTokens: 400, SemRaciocinio: true})
	if err != nil {
		if r != nil {
			return Previsao{Custo: r.CustoUSD, Duracao: r.Duracao}, err
		}
		return Previsao{}, err
	}
	txt := r.Texto
	i, j := strings.Index(txt, "{"), strings.LastIndex(txt, "}")
	if i < 0 || j <= i {
		return Previsao{Custo: r.CustoUSD, Duracao: r.Duracao}, errors.New("resposta sem JSON")
	}
	var o struct {
		Urgencia    float64 `json:"urgencia"`
		TemPrazo    bool    `json:"tem_prazo"`
		Descartavel bool    `json:"descartavel"`
		Acao        string  `json:"acao"`
		Projeto     float64 `json:"projeto"`
	}
	if err := json.Unmarshal([]byte(txt[i:j+1]), &o); err != nil {
		return Previsao{Custo: r.CustoUSD, Duracao: r.Duracao}, errors.New("JSON inválido")
	}
	return Previsao{Urgencia: int(math.Round(o.Urgencia)), Prazo: o.TemPrazo, Descartavel: o.Descartavel, Acao: strings.TrimSpace(o.Acao), Projeto: int64(o.Projeto), Custo: r.CustoUSD, Duracao: r.Duracao}, nil
}

// Resultado é a linha de um modelo numa tarefa.
type ResultadoModelo struct {
	Tarefa, Modelo string
	N, Invalidas   int
	Acerto         float64
	P50, P95       time.Duration
	CustoTotal     float64
	CustoMil       float64
	PorCampo       map[string]float64
}

func percentil(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	i := int(math.Ceil(p*float64(len(d)))) - 1
	if i < 0 {
		i = 0
	}
	return d[i]
}

// AvaliarTriagem roda os casos num modelo. Para no teto do benchmark (gasto acumulado em *gasto).
func (c *Cliente) AvaliarTriagem(ctx context.Context, modelo string, teto float64, gasto *float64) ResultadoModelo {
	res := ResultadoModelo{Tarefa: "triagem", Modelo: modelo, PorCampo: map[string]float64{}}
	var lats []time.Duration
	pontos := 0.0
	brier, nConf, erroUrg := 0.0, 0.0, 0.0
	for _, k := range CasosTriagem() {
		if ctx.Err() != nil || (teto > 0 && *gasto >= teto) {
			break
		}
		var p Previsao
		var err error
		if ehModeloDecisoes(modelo) {
			p, err = c.triarJev(ctx, modelo, k.E)
		} else {
			p, err = c.triarTexto(ctx, modelo, k.E)
		}
		*gasto += p.Custo
		res.N++
		res.CustoTotal += p.Custo
		if p.Duracao > 0 {
			lats = append(lats, p.Duracao)
		}
		if err != nil {
			res.Invalidas++
			continue
		}
		tot, campos := Pontuar(p, k.Esp)
		pontos += float64(tot) / 5
		if p.Urgencia < k.Esp.UrgMin {
			erroUrg += float64(k.Esp.UrgMin - p.Urgencia)
		} else if p.Urgencia > k.Esp.UrgMax {
			erroUrg += float64(p.Urgencia - k.Esp.UrgMax)
		}
		for campo, conf := range p.Confiancas {
			if conf > 0 {
				y := 0.0
				if (campo == "acao" && contem(k.Esp.Acoes, p.AcaoBruta)) || (campo == "projeto" && p.ProjetoBruto == k.Esp.Projeto) {
					y = 1
				}
				brier += (conf - y) * (conf - y)
				nConf++
			}
		}
		if ehModeloDecisoes(modelo) {
			for _, par := range []struct {
				p        float64
				esperado bool
			}{{p.ProbPrazo, k.Esp.Prazo}, {p.ProbDescartavel, k.Esp.Descartavel}} {
				y := 0.0
				if par.esperado {
					y = 1
				}
				brier += (par.p - y) * (par.p - y)
				nConf++
			}
		}
		for f, ok := range campos {
			if ok {
				res.PorCampo[f]++
			}
		}
	}
	if res.N > 0 {
		res.Acerto = pontos / float64(res.N)
		res.CustoMil = res.CustoTotal / float64(res.N) * 1000
		for f := range res.PorCampo {
			res.PorCampo[f] /= float64(res.N)
		}
	}
	if nConf > 0 {
		res.PorCampo["calibracao_brier"] = brier / nConf
	}
	if res.N > 0 {
		res.PorCampo["urgencia_erro_medio"] = erroUrg / float64(res.N)
	}
	res.P50, res.P95 = percentil(lats, 0.5), percentil(lats, 0.95)
	return res
}

func ehModeloDecisoes(m string) bool { return strings.Contains(m, "typesafe/jev") }

// GravarAvaliacao guarda uma linha do relatório.
func GravarAvaliacao(db *sql.DB, rodada string, r ResultadoModelo) error {
	if r.PorCampo == nil {
		r.PorCampo = map[string]float64{}
	}
	if r.CustoTotal > 0 && r.N > 0 {
		r.PorCampo["nota_por_dolar"] = r.Acerto / (r.CustoTotal / float64(r.N))
	}
	det, _ := json.Marshal(r.PorCampo)
	_, err := db.Exec(`INSERT INTO avaliacao(rodada, tarefa, modelo, n, acerto, invalidas, lat_p50_ms, lat_p95_ms, custo_total, custo_mil, detalhe)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, rodada, r.Tarefa, r.Modelo, r.N, r.Acerto, r.Invalidas, r.P50.Milliseconds(), r.P95.Milliseconds(), r.CustoTotal, r.CustoMil, string(det))
	return err
}

// Rodada controla a execução em segundo plano (uma por vez).
type Rodada struct {
	DirDados  string
	mu        sync.Mutex
	Rodando   bool
	Inicio    string
	Progresso string
	Erro      string
}

// EstadoRodada é o que a tela mostra de uma rodada.
type EstadoRodada struct {
	Rodando                 bool
	Inicio, Progresso, Erro string
}

// Estado devolve uma cópia do estado da rodada.
func (r *Rodada) Estado() EstadoRodada {
	r.mu.Lock()
	defer r.mu.Unlock()
	return EstadoRodada{Rodando: r.Rodando, Inicio: r.Inicio, Progresso: r.Progresso, Erro: r.Erro}
}

// Iniciar roda o benchmark em segundo plano nos modelos escolhidos. Falha se já há uma rodando.
func (c *Cliente) IniciarBenchmark(r *Rodada, modelos []string) error {
	cfg := c.cfg()
	for _, m := range modelos {
		if !aprovado(cfg, m) {
			return fmt.Errorf("%w: %s", ErrModeloFora, m)
		}
	}
	if len(modelos) == 0 {
		return errors.New("escolha pelo menos um modelo")
	}
	r.mu.Lock()
	if r.Rodando {
		r.mu.Unlock()
		return errors.New("já há um benchmark rodando")
	}
	r.Rodando, r.Inicio, r.Erro, r.Progresso = true, dados.Agora(), "", "começando"
	inicio := r.Inicio
	r.mu.Unlock()
	teto := numCfg(cfg, "ia.teto_benchmark_usd", 2)
	go func() {
		ctx, cancelar := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancelar()
		gasto := 0.0
		for i, m := range modelos {
			r.mu.Lock()
			r.Progresso = fmt.Sprintf("%d de %d: %s", i+1, len(modelos), m)
			r.mu.Unlock()
			resultados, err := c.avaliarModelo(ctx, m, teto, &gasto)
			if err == nil {
				for _, res := range resultados {
					if res.N > 0 {
						if e := GravarAvaliacao(c.db, inicio, res); e != nil {
							err = e
							break
						}
					}
				}
			}
			if err != nil {
				r.mu.Lock()
				r.Erro = err.Error()
				r.mu.Unlock()
				break
			}
			if teto > 0 && gasto >= teto {
				r.mu.Lock()
				r.Erro = fmt.Sprintf("parou no teto de US$ %.2f do benchmark", teto)
				r.mu.Unlock()
				break
			}
		}
		if r.DirDados != "" {
			if err := EscreverMarkdown(c.db, r.DirDados, inicio); err != nil {
				r.mu.Lock()
				r.Erro = err.Error()
				r.mu.Unlock()
			}
		}
		r.mu.Lock()
		r.Rodando, r.Progresso = false, "terminou"
		r.mu.Unlock()
	}()
	return nil
}

func (c *Cliente) avaliarModelo(ctx context.Context, m string, teto float64, gasto *float64) ([]ResultadoModelo, error) {
	resultados := []ResultadoModelo{c.AvaliarTriagem(ctx, m, teto, gasto)}
	if !ehModeloDecisoes(m) {
		resultados = append(resultados, c.AvaliarPrazos(ctx, m, teto, gasto), c.AvaliarPlanos(ctx, m, teto, gasto))
	}
	if teto <= 0 || *gasto < teto {
		cs, err := c.avaliarCasos(ctx, m, 50, teto, gasto)
		if err != nil && !errors.Is(err, ErrTeto) {
			return resultados, err
		}
		res := ResultadoModelo{Tarefa: "casos", Modelo: m, N: len(cs), PorCampo: map[string]float64{}}
		for _, k := range cs {
			res.CustoTotal += k.Custo
			if k.Igual {
				res.Acerto++
			}
			if k.Erro != "" {
				res.Invalidas++
			}
		}
		if res.N > 0 {
			res.Acerto /= float64(res.N)
			res.CustoMil = res.CustoTotal / float64(res.N) * 1000
			resultados = append(resultados, res)
		}
	}
	return resultados, nil
}

// Benchmark é a versão síncrona da CLI; nenhuma configuração é trocada.
func (c *Cliente) Benchmark(ctx context.Context, modelos []string, dir string) error {
	cfg := c.cfg()
	for _, m := range modelos {
		if !aprovado(cfg, m) {
			return ErrModeloFora
		}
	}
	rodada := c.agora().UTC().Format(time.RFC3339Nano)
	gasto := 0.0
	teto := numCfg(cfg, "ia.teto_benchmark_usd", 2)
	for _, m := range modelos {
		if teto > 0 && gasto >= teto {
			break
		}
		rs, err := c.avaliarModelo(ctx, m, teto, &gasto)
		if err != nil {
			return err
		}
		for _, r := range rs {
			if r.N > 0 {
				if err := GravarAvaliacao(c.db, rodada, r); err != nil {
					return err
				}
			}
		}
	}
	return EscreverMarkdown(c.db, dir, rodada)
}
