package ia

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
)

// PalavrasResumo é o teto do resumo rolante da conversa (spec de memória 3.4).
const PalavrasResumo = 120

// ErrTetoMemoria: a memória gastou o teto do dia dela; o resto da IA segue.
var ErrTetoMemoria = errors.New("a memória chegou ao teto do dia")

const sistemaResumo = `Você mantém o resumo de uma conversa entre o dono e o TARS, o assistente de trabalho dele.
Recebe o resumo anterior (pode estar vazio) e as mensagens que acabaram de sair da janela.
Escreva o resumo novo, em português, em no máximo 120 palavras, só com o que ainda importa para continuar a conversa:
pedidos em aberto, decisões, nomes, números de item, projeto ou documento citados, e preferências que o dono disse.
Não invente nada, não cumprimente, não use listas nem títulos. Responda só com o resumo.`

// ModeloMemoria é o modelo das tarefas de memória: ia.modelo_memoria, se
// aprovado; senão o mais barato que passou no benchmark de memória (80% dos
// casos); senão o modelo de texto aprovado mais barato; senão o forte.
func (c *Cliente) ModeloMemoria(ctx context.Context) string {
	cfg := c.cfg()
	if m := cfg["ia.modelo_memoria"]; m != "" && aprovado(cfg, m) {
		return m
	}
	if rows, err := c.db.Query(`SELECT modelo FROM memoria_benchmark WHERE rodada = (SELECT MAX(rodada) FROM memoria_benchmark)
		AND acertos * 5 >= casos * 4 ORDER BY custo_usd, modelo`); err == nil {
		var passou []string
		for rows.Next() {
			var m string
			if rows.Scan(&m) == nil {
				passou = append(passou, m)
			}
		}
		rows.Close()
		for _, m := range passou {
			if aprovado(cfg, m) {
				return m
			}
		}
	}
	ctxP, cancelar := context.WithTimeout(ctx, 5*time.Second)
	defer cancelar()
	if precos, err := c.Precos(ctxP); err == nil {
		var candidatos []string
		for _, m := range Aprovados(cfg) {
			if p, ok := precos[m]; ok && p.Entrada > 0 && !strings.Contains(m, "typesafe") {
				candidatos = append(candidatos, m)
			}
		}
		sort.Slice(candidatos, func(i, j int) bool {
			pi, pj := precos[candidatos[i]], precos[candidatos[j]]
			return pi.Entrada+pi.Saida < pj.Entrada+pj.Saida
		})
		if len(candidatos) > 0 {
			return candidatos[0]
		}
	}
	return cfg["ia.modelo_forte"]
}

// gastoMemoria soma o custo de hoje da finalidade memoria.
func (c *Cliente) gastoMemoria() (float64, error) {
	agora := c.agora().In(dados.Local())
	hoje := time.Date(agora.Year(), agora.Month(), agora.Day(), 0, 0, 0, 0, agora.Location())
	var v float64
	err := c.db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia WHERE finalidade = 'memoria' AND em >= ?`, inicioUTC(hoje)).Scan(&v)
	return v, err
}

// DentroDoTetoMemoria diz se a memória ainda pode gastar hoje.
func (c *Cliente) DentroDoTetoMemoria() bool {
	teto, err := strconv.ParseFloat(c.cfg()["memoria.teto_dia_usd"], 64)
	if err != nil || teto <= 0 {
		return true
	}
	gasto, err := c.gastoMemoria()
	return err == nil && gasto < teto
}

// ResumirConversa devolve o resumo novo: o anterior mais as mensagens que
// saíram da janela (só o delta vai ao modelo). O texto já volta mascarado.
func (c *Cliente) ResumirConversa(ctx context.Context, anterior string, saindo []Mensagem) (string, error) {
	if len(saindo) == 0 {
		return anterior, nil
	}
	cfg := c.cfg()
	if teto, err := strconv.ParseFloat(cfg["memoria.teto_dia_usd"], 64); err == nil && teto > 0 {
		gasto, err := c.gastoMemoria()
		if err != nil {
			return "", err
		}
		if gasto >= teto {
			return "", ErrTetoMemoria
		}
	}
	var b strings.Builder
	b.WriteString("Resumo anterior:\n")
	if strings.TrimSpace(anterior) == "" {
		b.WriteString("(vazio)\n")
	} else {
		b.WriteString(anterior + "\n")
	}
	b.WriteString("\nMensagens que saíram da janela:\n")
	for _, m := range saindo {
		quem := "Dono"
		if m["role"] == "assistant" {
			quem = "TARS"
		}
		txt, _ := m["content"].(string)
		r := []rune(strings.TrimSpace(txt))
		if len(r) > 1500 {
			r = append(r[:1500], []rune("…")...)
		}
		fmt.Fprintf(&b, "%s: %s\n", quem, string(r))
	}
	resp, err := c.Chat(ctx, Pedido{Finalidade: "memoria", Modelo: c.ModeloMemoria(ctx), Sistema: sistemaResumo, Usuario: b.String(), MaxTokens: 300, SemRaciocinio: true})
	if err != nil {
		return "", err
	}
	return CortarPalavras(Mascarar(strings.TrimSpace(resp.Texto)), PalavrasResumo), nil
}

// CortarPalavras limita o texto a n palavras.
func CortarPalavras(s string, n int) string {
	p := strings.Fields(s)
	if len(p) <= n {
		return strings.Join(p, " ")
	}
	return strings.Join(p[:n], " ") + "…"
}
