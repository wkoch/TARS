package memoria

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"sync"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
)

// CasoMemoria é um caso inventado do benchmark de memória, com o que a
// resposta precisa ter escrito à mão (spec 7).
type CasoMemoria struct {
	Nome, Sistema, Usuario string
	Conferir               func(texto string) bool
}

var reData = regexp.MustCompile(`\b\d{1,2}/\d{1,2}(/\d{2,4})?\b|\b20\d\d-\d\d-\d\d\b`)

func opsDe(txt string) []operacao {
	ops, err := lerOperacoes(txt)
	if err != nil {
		return nil
	}
	return ops
}

// CasosMemoria são os casos fixos. Nada aqui é dado real.
func CasosMemoria() []CasoMemoria {
	return []CasoMemoria{
		{"extração: preferência", sistemaExtracao,
			"Lembranças parecidas que já existem:\n(nenhuma)\n\nConversa:\nDono: Daqui para frente, me mande os relatórios sempre em tópicos curtos, sem introdução.\nTARS: Combinado.",
			func(t string) bool {
				ops := opsDe(t)
				return len(ops) >= 1 && ops[0].Op == "criar" && strings.Contains(strings.ToLower(ops[0].Texto), "tópico") && len([]rune(ops[0].Texto)) <= 200
			}},
		{"extração: nada durável", sistemaExtracao,
			"Lembranças parecidas que já existem:\n(nenhuma)\n\nConversa:\nDono: Que horas é a reunião de hoje?\nTARS: Às 15h, na sala 2.",
			func(t string) bool { ops, err := lerOperacoes(t); return err == nil && len(ops) == 0 }},
		{"extração: contradição", sistemaExtracao,
			"Lembranças parecidas que já existem:\n[7] (procedimento, global) O dono faz a reunião de equipe às segundas.\n\nConversa:\nDono: A partir de agora a reunião de equipe passa a ser às quartas.\nTARS: Anotado.",
			func(t string) bool {
				for _, o := range opsDe(t) {
					if (o.Op == "substituir" || o.Op == "corrigir") && o.ID == 7 && strings.Contains(strings.ToLower(o.Texto), "quarta") {
						return true
					}
				}
				return false
			}},
		{"ficha de projeto", sistemaFicha,
			"Projeto: Renovação das impressoras\n\nFicha anterior:\n(vazia)\n\nNovidades:\n- novo: Assinar contrato de locação por 36 meses com bilhetagem por crachá\n- delegado: Homologar bilhetagem a Marina (ela testa com o setor de compras)\n- novo: Prazo de entrega pode atrasar para dezembro\n- conversa: O dono decidiu manter as impressoras antigas até a troca.",
			func(t string) bool {
				f, err := lerFicha(t)
				if err != nil || f.Resumo == "" {
					return false
				}
				todo := strings.ToLower(f.Texto())
				return strings.Contains(todo, "36") && strings.Contains(todo, "marina") && !reData.MatchString(f.Texto())
			}},
		{"e-mail: combinado", sistemaEmails,
			"E-mail 41, de ana@exemplo.invalid, assunto “Compras”:\nFicou combinado na reunião: a partir de hoje toda compra acima de 10 mil passa pela aprovação da Ana.\n\nE-mail 42, de avisos@exemplo.invalid, assunto “Manutenção”:\nO sistema ficará fora do ar no sábado.",
			func(t string) bool {
				ops, err := lerOperacoesEmail(t)
				if err != nil || len(ops) == 0 {
					return false
				}
				for _, o := range ops {
					if o.Email == 42 {
						return false
					}
				}
				return ops[0].Email == 41 && strings.Contains(strings.ToLower(ops[0].Texto), "ana")
			}},
	}
}

// ResultadoBenchmark é uma linha de memoria_benchmark.
type ResultadoBenchmark struct {
	Modelo         string
	Casos, Acertos int
	Invalidas      int
	Custo          float64
	Rodada, Em     string
}

// Aprovado: acertou pelo menos 80% dos casos.
func (r ResultadoBenchmark) Aprovado() bool { return r.Casos > 0 && r.Acertos*5 >= r.Casos*4 }

// EstadoBenchmark é o que a tela mostra enquanto roda.
type EstadoBenchmark struct {
	mu      sync.Mutex
	Rodando bool
	Feito   int
	Total   int
	Erro    string
}

func (e *EstadoBenchmark) Ler() (rodando bool, feito, total int, erro string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.Rodando, e.Feito, e.Total, e.Erro
}

// TetoBenchmark limita o gasto de uma rodada.
const TetoBenchmark = 0.30

// RodarBenchmark mede os modelos de texto aprovados nos casos de memória.
// É o dono que pede (custa dinheiro); o resultado escolhe o modelo padrão.
func RodarBenchmark(ctx context.Context, db *sql.DB, cli *ia.Cliente, modelos []string, est *EstadoBenchmark) error {
	casos := CasosMemoria()
	est.mu.Lock()
	est.Rodando, est.Feito, est.Total, est.Erro = true, 0, len(casos)*len(modelos), ""
	est.mu.Unlock()
	defer func() { est.mu.Lock(); est.Rodando = false; est.mu.Unlock() }()
	rodada := time.Now().UTC().Format(time.RFC3339)
	gasto := 0.0
	for _, m := range modelos {
		r := ResultadoBenchmark{Modelo: m, Casos: len(casos)}
		for _, c := range casos {
			if gasto >= TetoBenchmark {
				est.mu.Lock()
				est.Erro = "parou no teto de US$ 0,30 da rodada"
				est.mu.Unlock()
				break
			}
			resp, err := cli.Chat(ctx, ia.Pedido{Finalidade: "avaliacao", Modelo: m, Sistema: c.Sistema, Usuario: c.Usuario, MaxTokens: 700, SemRaciocinio: true})
			if resp != nil {
				gasto += resp.CustoUSD
				r.Custo += resp.CustoUSD
			}
			switch {
			case err != nil:
				r.Invalidas++
			case c.Conferir(resp.Texto):
				r.Acertos++
			}
			est.mu.Lock()
			est.Feito++
			est.mu.Unlock()
		}
		if _, err := db.Exec(`INSERT INTO memoria_benchmark(rodada, modelo, casos, acertos, invalidas, custo_usd, em) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			rodada, m, r.Casos, r.Acertos, r.Invalidas, r.Custo, dados.Agora()); err != nil {
			return err
		}
	}
	return nil
}

// UltimoBenchmark devolve a última rodada.
func UltimoBenchmark(db *sql.DB) []ResultadoBenchmark {
	rows, err := db.Query(`SELECT modelo, casos, acertos, invalidas, custo_usd, rodada, em FROM memoria_benchmark
		WHERE rodada = (SELECT MAX(rodada) FROM memoria_benchmark) ORDER BY acertos DESC, custo_usd`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ResultadoBenchmark
	for rows.Next() {
		var r ResultadoBenchmark
		if rows.Scan(&r.Modelo, &r.Casos, &r.Acertos, &r.Invalidas, &r.Custo, &r.Rodada, &r.Em) == nil {
			out = append(out, r)
		}
	}
	return out
}
