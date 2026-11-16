package web

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
	"tars/internal/segredo"
)

var reModelo = regexp.MustCompile(`^~?[a-z0-9][a-z0-9._\-]*/[a-z0-9][a-z0-9._\-:]*$`)

func ehJev(modelo string) bool { return strings.Contains(modelo, "typesafe/jev") }

func (s *Servidor) dadosConfigIA(d map[string]any, cfg map[string]string) {
	chave := "nenhuma chave guardada"
	if k, _ := segredo.LerOpenRouter(); k != "" {
		chave = "guardada no cofre"
	}
	aprov := ia.Aprovados(cfg)
	d["IAChave"] = chave
	d["IAAprovados"] = aprov
	d["IAAprovadosTexto"] = strings.Join(aprov, "\n")
	d["IATestadoEm"] = cfg["ia.testado_em"]
}

// configIA salva a configuração da IA. Ligar exige chave e um teste bem-sucedido.
func (s *Servidor) configIA(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	var aprov []string
	vistos := map[string]bool{}
	for _, l := range strings.Split(r.FormValue("aprovados"), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || vistos[l] {
			continue
		}
		if !reModelo.MatchString(l) {
			s.status(w, "erro", "Modelo com formato estranho: "+l+". Use o id do OpenRouter, como ~anthropic/claude-haiku-latest.")
			return
		}
		vistos[l] = true
		aprov = append(aprov, l)
	}
	if len(aprov) == 0 || len(aprov) > 40 {
		s.status(w, "erro", "A lista de modelos aprovados precisa ter de 1 a 40 modelos.")
		return
	}
	triagem, forte := strings.TrimSpace(r.FormValue("modelo_triagem")), strings.TrimSpace(r.FormValue("modelo_forte"))
	for _, m := range []string{triagem, forte} {
		if m != "" && !vistos[m] {
			s.status(w, "erro", "O modelo "+m+" não está na lista aprovada.")
			return
		}
	}
	if triagem != "" && !ehJev(triagem) {
		s.status(w, "erro", "A triagem usa o Jev (modelo de decisões). Escolha ~typesafe/jev-latest.")
		return
	}
	if forte != "" && ehJev(forte) {
		s.status(w, "erro", "O Jev só responde perguntas tipadas: não serve de modelo forte (planos e textos).")
		return
	}
	teto := func(nome string) (string, bool) {
		v := strings.TrimSpace(strings.ReplaceAll(r.FormValue(nome), ",", "."))
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 1000 {
			return "", false
		}
		return strconv.FormatFloat(f, 'f', 2, 64), true
	}
	td, ok1 := teto("teto_dia")
	tm, ok2 := teto("teto_mes")
	if !ok1 || !ok2 {
		s.status(w, "erro", "Os tetos de gasto precisam ser números em dólar, como 1,00.")
		return
	}
	tb := "2.00"
	if strings.TrimSpace(r.FormValue("teto_benchmark")) != "" {
		v, ok := teto("teto_benchmark")
		if !ok {
			s.status(w, "erro", "O teto do benchmark precisa ser um número em dólar.")
			return
		}
		tb = v
	}
	reserva := strings.TrimSpace(r.FormValue("fallback_modelo"))
	if reserva != "" && (!vistos[reserva] || ehJev(reserva)) {
		s.status(w, "erro", "O modelo de reserva precisa estar na lista aprovada e ser de texto.")
		return
	}
	rac := r.FormValue("raciocinio")
	if rac != "" && rac != "minimal" && rac != "low" && rac != "medium" {
		http.Error(w, "Esforço de raciocínio não reconhecido. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if k := strings.TrimSpace(r.FormValue("chave")); k != "" {
		if !strings.HasPrefix(k, "sk-or-") {
			s.status(w, "erro", "Essa não parece uma chave do OpenRouter (começa com sk-or-).")
			return
		}
		if err := segredo.GuardarOpenRouter(k); err != nil {
			s.status(w, "erro", err.Error())
			return
		}
	}
	cfgAtual, _ := dados.ObterConfig(s.db)
	ativa := r.FormValue("ativa") == "true"
	if ativa {
		if k, _ := segredo.LerOpenRouter(); k == "" {
			s.status(w, "erro", "Guarde a chave do OpenRouter antes de ligar a IA.")
			return
		}
		if cfgAtual["ia.testado_em"] == "" {
			s.status(w, "erro", "Faça o teste de conexão antes de ligar a IA.")
			return
		}
		if triagem == "" && forte == "" {
			s.status(w, "erro", "Escolha pelo menos um modelo (triagem ou forte) antes de ligar.")
			return
		}
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"ia.ativa": strconv.FormatBool(ativa), "ia.modelos_aprovados": strings.Join(aprov, "\n"),
		"ia.modelo_triagem": triagem, "ia.modelo_forte": forte, "ia.teto_dia_usd": td, "ia.teto_mes_usd": tm,
		"ia.mascarar": "true", "ia.raciocinio": rac,
		"ia.triagem": strconv.FormatBool(r.FormValue("triagem") == "true"), "ia.teto_benchmark_usd": tb, "ia.fallback_modelo": reserva, "ia.fallback_mais_caro": strconv.FormatBool(r.FormValue("fallback_mais_caro") == "true"),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Salvo.")
}

// configIATestar faz um pedido curto e mostra modelo, provedor, custo e tempo.
func (s *Servidor) configIATestar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	cfg, _ := dados.ObterConfig(s.db)
	modelo := strings.TrimSpace(r.FormValue("modelo_teste"))
	if modelo == "" {
		modelo = cfg["ia.modelo_triagem"]
	}
	if modelo == "" {
		modelo = cfg["ia.modelo_forte"]
	}
	if modelo == "" {
		s.status(w, "erro", "Escolha um modelo para testar.")
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancelar()
	var texto string
	if ehJev(modelo) {
		resp, err := s.ia.Decidir(ctx, "teste", modelo, []string{"Teste de conexão do TARS."}, map[string]ia.Pergunta{
			"ok": {Tipo: "noul", Instrucoes: "O texto é um teste de conexão?", Criterios: map[string]string{"true": "É um teste", "false": "Não é um teste"}},
		}, nil)
		if err != nil {
			s.status(w, "erro", erroIA(err))
			return
		}
		texto = fmt.Sprintf("Jev respondeu (provedor %s), US$ %.6f, %d ms.", resp.Provedor, resp.CustoUSD, resp.Duracao.Milliseconds())
	} else {
		resp, err := s.ia.Chat(ctx, ia.Pedido{Finalidade: "teste", Modelo: modelo, Usuario: "Responda apenas: ok", MaxTokens: 200})
		if err != nil {
			s.status(w, "erro", erroIA(err))
			return
		}
		texto = fmt.Sprintf("%s respondeu “%s” (provedor %s), US$ %.6f, %d ms.", modelo, strings.TrimSpace(resp.Texto), resp.Provedor, resp.CustoUSD, resp.Duracao.Milliseconds())
	}
	_ = dados.GravarConfig(s.db, map[string]string{"ia.testado_em": dados.Agora()})
	s.status(w, "ok", texto+" Agora você pode ligar a IA.")
}

func erroIA(err error) string {
	return "O teste falhou: " + err.Error()
}

// iaTela é a tela de uso: custo, falhas e as últimas chamadas.
func (s *Servidor) iaTela(w http.ResponseWriter, r *http.Request) {
	cfg, _ := dados.ObterConfig(s.db)
	s.render(w, "ia.html", base{Titulo: "IA"}, map[string]any{
		"Uso": s.ia.Uso(), "IALigada": cfg["ia.ativa"] == "true",
		"ModeloTriagem": cfg["ia.modelo_triagem"], "ModeloForte": cfg["ia.modelo_forte"],
		"Grafico": s.graficoGastoIA(),
	})
}
