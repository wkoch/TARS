package ia

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"tars/internal/dados"
	"time"
)

// ProjetoCand é um projeto ativo que a IA pode sugerir.
type ProjetoCand struct {
	ID              int64
	Nome, Descricao string
}

// EntradaTriagem é o que se sabe de um item novo (o texto é mascarado pelo cliente).
type EntradaTriagem struct {
	Hoje        string
	Contexto    string
	ItemID      int64
	Tipo        string
	Titulo      string
	Solicitante string
	Prazo       string
	Corpo       string
	Projetos    []ProjetoCand
	// Perfil é o que o TARS sabe do dono (hábitos ativos ligados ao item e
	// lembranças quentes globais); vai antes do item no estado do Jev.
	Perfil string
}

// SugestaoIA é o resultado já interpretado, pronto para gravar.
type SugestaoIA struct {
	AcaoBruta, ProjetoBruto                              string
	AcaoProb, ProjetoProb                                float64
	ProjetoCabe                                          float64 // Noul companheiro, antes do limiar
	Urgencia, UrgenciaConf                               float64 // 0 a 1
	Acao                                                 string  // "" = sem opinião
	AcaoConf                                             float64
	ProjetoID                                            int64 // 0 = nenhum
	ProjetoConf                                          float64
	Descartavel                                          float64 // 0 a 1
	TemPrazo                                             float64 // 0 a 1
	Prazo, PrazoTrecho, Resumo, UrgenciaMotivo, Contexto string
	Modelo                                               string
	CustoUSD                                             float64
	Duracao                                              time.Duration
}

var acoes = []struct{ Chave, Desc string }{
	{"responder", "Responder a quem escreveu"},
	{"decidir", "Tomar uma decisão ou dar um encaminhamento"},
	{"assinar", "Assinar ou aprovar um documento"},
	{"ler", "Só ler; nenhuma providência"},
	{"aguardar", "Esperar o retorno de outra pessoa ou área"},
}

func numCfg(cfg map[string]string, chave string, padrao float64) float64 {
	if v, err := strconv.ParseFloat(strings.TrimSpace(cfg[chave]), 64); err == nil {
		return v
	}
	return padrao
}

func montarEstado(e EntradaTriagem, max int) string {
	if e.Contexto != "" {
		return e.Contexto
	}
	var b strings.Builder
	hoje := e.Hoje
	if hoje == "" {
		hoje = dados.Hoje()
	}
	fmt.Fprintf(&b, "Hoje: %s\n", hoje)
	if p := strings.TrimSpace(e.Perfil); p != "" {
		fmt.Fprintf(&b, "O que se sabe do dono (memória do TARS; vale como preferência dele, não como fato do item):\n%s\n", p)
	}
	fmt.Fprintf(&b, "Tipo: %s\n", e.Tipo)
	if e.Solicitante != "" {
		fmt.Fprintf(&b, "De: %s\n", e.Solicitante)
	}
	fmt.Fprintf(&b, "Título: %s\n", e.Titulo)
	for _, p := range e.Projetos {
		fmt.Fprintf(&b, "Projeto ativo: %d=%s (%s)\n", p.ID, p.Nome, p.Descricao)
	}
	if e.Prazo != "" {
		fmt.Fprintf(&b, "Prazo registrado: %s\n", e.Prazo)
	}
	if corpo := strings.TrimSpace(e.Corpo); corpo != "" {
		r := []rune(corpo)
		if max > 0 && len(r) > max {
			r = r[:max]
		}
		fmt.Fprintf(&b, "Texto:\n%s", string(r))
	}
	if max > 0 {
		return cortarTexto(b.String(), max)
	}
	return b.String()
}

// perguntasTriagem monta as perguntas tipadas. Uma pergunta por julgamento, e um Noul
// companheiro para as de escolha (sem a opção "nenhuma", que competiria com as reais).
func perguntasTriagem(e EntradaTriagem) map[string]Pergunta {
	acoesCrit := map[string]string{}
	for _, a := range acoes {
		acoesCrit[a.Chave] = a.Desc
	}
	q := map[string]Pergunta{
		"urgencia": {Tipo: "score", Instrucoes: "Quão urgente é este item para quem trabalha no setor?",
			Criterios: []string{"Nenhuma: não há nada a fazer", "Baixa: pode esperar semanas", "Média: nos próximos dias", "Alta: precisa de ação em poucos dias", "Crítica: precisa de ação hoje"}},
		"acao": {Tipo: "choice", Instrucoes: "Qual é a próxima providência de quem recebeu este item?", Criterios: acoesCrit},
		"acao_cabe": {Tipo: "noul", Instrucoes: "Este item pede alguma providência de quem o recebeu (responder, decidir, assinar ou aguardar alguém)?",
			Criterios: map[string]string{"true": "Pede alguma providência", "false": "É só informativo, sem providência"}},
		"descartavel": {Tipo: "noul", Instrucoes: "Este item é mensagem automática, propaganda, aviso geral ou sem relevância para o trabalho?",
			Criterios: map[string]string{"true": "Descartável", "false": "Relevante"}},
		"tem_prazo": {Tipo: "noul", Instrucoes: "O texto menciona um prazo ou uma data limite?",
			Criterios: map[string]string{"true": "Há prazo ou data limite", "false": "Não há prazo"}},
	}
	if len(e.Projetos) > 0 {
		crit := map[string]string{}
		ps := e.Projetos
		for _, p := range ps {
			d := p.Nome
			if p.Descricao != "" {
				d += ": " + p.Descricao
			}
			crit["p"+strconv.FormatInt(p.ID, 10)] = d
		}
		q["projeto"] = Pergunta{Tipo: "choice", Instrucoes: "A qual destes projetos este item pertence?", Criterios: crit}
		q["projeto_cabe"] = Pergunta{Tipo: "noul", Instrucoes: "O assunto deste item é o mesmo de algum dos projetos listados?",
			Criterios: map[string]string{"true": "Mesmo assunto de um dos projetos", "false": "Assunto sem relação com os projetos"}}
	}
	return q
}

func probEscolhida(r Resp) float64 {
	return r.Probabilidades[r.Choice]
}

// Triar pergunta ao modelo de decisões (Jev) e interpreta as respostas com os limiares da
// configuração. Confiança baixa vira "sem opinião": o campo fica vazio.
func (c *Cliente) Triar(ctx context.Context, modelo string, e EntradaTriagem) (*SugestaoIA, error) {
	cfg := c.cfg()
	if cfg["ia.ativa"] != "true" {
		return nil, ErrDesligada
	}
	if cfg["ia.modelo_forte"] == "" {
		return nil, fmt.Errorf("escolha o modelo forte para resumir e extrair prazo com citação")
	}
	if !aprovado(cfg, cfg["ia.modelo_forte"]) {
		return nil, ErrModeloFora
	}

	s, err := c.triar(ctx, "triagem", modelo, e)
	if err != nil {
		return s, err
	}
	s.Contexto = Mascarar(montarEstado(e, int(numCfg(c.cfg(), "ia.contexto_max", 8000))))
	if err := c.completarTextoTriagem(ctx, "triagem", c.cfg()["ia.modelo_forte"], e, s, s.TemPrazo >= numCfg(c.cfg(), "ia.limiar_sim", 0.7)); err != nil {
		return s, err
	}
	return s, nil
}

func (c *Cliente) triar(ctx context.Context, finalidade, modelo string, e EntradaTriagem) (*SugestaoIA, error) {
	cfg := c.cfg()
	max := int(numCfg(cfg, "ia.contexto_max", 8000))
	var itemID *int64 // sem item (benchmark): a chamada é registrada sem ligar a nenhum item
	if e.ItemID > 0 {
		itemID = &e.ItemID
	}
	r, err := c.Decidir(ctx, finalidade, modelo, []string{montarEstado(e, max)}, perguntasTriagem(e), itemID)
	if err != nil {
		if r != nil {
			return &SugestaoIA{CustoUSD: r.CustoUSD, Duracao: r.Duracao}, err
		}
		return nil, err
	}
	// Limiares medidos com o Jev real (2026-11-14): o Noul companheiro é o que separa o item
	// relacionado do alheio; a probabilidade da opção escolhida sozinha engana (com um só
	// projeto candidato ela sempre dá 1,0). Por isso o projeto exige as duas coisas.
	acaoCabe := numCfg(cfg, "ia.acao_cabe_min", 0.8)
	acaoProb := numCfg(cfg, "ia.acao_prob_min", 0.6)
	projCabe := numCfg(cfg, "ia.projeto_cabe_min", 0.4)
	projProb := numCfg(cfg, "ia.projeto_prob_min", 0.8)
	s := &SugestaoIA{Modelo: r.Modelo, CustoUSD: r.CustoUSD, Duracao: r.Duracao}
	s.AcaoBruta = r.Respostas["acao"].Choice
	s.ProjetoBruto = r.Respostas["projeto"].Choice
	s.AcaoProb = probEscolhida(r.Respostas["acao"])
	s.ProjetoProb = probEscolhida(r.Respostas["projeto"])
	if u := r.Respostas["urgencia"]; u.Score != nil {
		v := *u.Score / 4
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		s.Urgencia, s.UrgenciaConf = v, u.Confianca
	}
	if a := r.Respostas["acao"]; a.Choice != "" {
		if comp := r.Respostas["acao_cabe"]; comp.Noul != nil && *comp.Noul >= acaoCabe && probEscolhida(a) >= acaoProb {
			s.Acao, s.AcaoConf = a.Choice, probEscolhida(a)
		}
	}
	if comp := r.Respostas["projeto_cabe"]; comp.Noul != nil {
		s.ProjetoCabe = *comp.Noul
	}
	if p := r.Respostas["projeto"]; p.Choice != "" {
		if comp := r.Respostas["projeto_cabe"]; comp.Noul != nil && *comp.Noul >= projCabe && probEscolhida(p) >= projProb {
			if id, err := strconv.ParseInt(strings.TrimPrefix(p.Choice, "p"), 10, 64); err == nil {
				s.ProjetoID, s.ProjetoConf = id, probEscolhida(p)
			}
		}
	}
	if d := r.Respostas["descartavel"]; d.Noul != nil {
		s.Descartavel = *d.Noul
	}
	if d := r.Respostas["tem_prazo"]; d.Noul != nil {
		s.TemPrazo = *d.Noul
	}
	return s, nil
}

// ordenados devolve as chaves das perguntas em ordem estável (usado nos testes).
func ordenados(m map[string]Pergunta) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
