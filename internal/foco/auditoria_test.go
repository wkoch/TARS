package foco

import (
	"errors"
	"strings"
	"testing"
)

func TestAuditoriaFechamentoEInclusaoConcorrentes(t *testing.T) {
	r, it := banco(t)
	const data = "2026-11-17"
	if err := r.FecharDia(data); !errors.Is(err, ErrDiaNaoAberto) {
		t.Fatalf("dia inexistente: %v", err)
	}
	if err := r.AbrirDia(data, []int64{criarAberto(t, it, "nota")}); err != nil {
		t.Fatal(err)
	}
	escolhas, err := r.EscolhasDoDia(data)
	if err != nil || len(escolhas) != 1 {
		t.Fatalf("escolhas: %v, erro=%v", escolhas, err)
	}
	if err := r.MarcarFeito(escolhas[0].ID); err != nil {
		t.Fatal(err)
	}
	proximo := criarAberto(t, it, "nota")
	inicio, fechamentos, inclusao := make(chan struct{}), make(chan error, 2), make(chan error, 1)
	for range 2 {
		go func() { <-inicio; fechamentos <- r.FecharDia(data) }()
	}
	go func() { <-inicio; inclusao <- r.Adicionar(data, proximo) }()
	close(inicio)
	errAdd := <-inclusao
	for range 2 {
		if err := <-fechamentos; (err == nil) == (errAdd == nil) {
			t.Fatalf("fechar=%v e adicionar=%v deviam ser mutuamente exclusivos", err, errAdd)
		}
	}
	pend, err := r.Pendencias(data)
	if err != nil || r.DiaFechado(data) == (len(pend) != 0) {
		t.Fatalf("folha inconsistente: pendências=%v, erro=%v", pend, err)
	}
	if len(pend) == 1 {
		if err := r.MarcarFeito(pend[0].EscolhaID); err != nil {
			t.Fatal(err)
		}
		if err := r.FecharDia(data); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo='dia_fechado'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("eventos de fechamento: %d, erro=%v", n, err)
	}
}

func TestAuditoriaJustificativaContaPontosDeCodigo(t *testing.T) {
	for nome, caractere := range map[string]string{"ASCII": "a", "acento": "é", "emoji": "😀"} {
		t.Run(nome, func(t *testing.T) {
			r, it := banco(t)
			const data = "2026-11-17"
			id := criarAberto(t, it, "nota")
			if err := r.AbrirDia(data, []int64{id}); err != nil {
				t.Fatal(err)
			}
			escolhas, err := r.EscolhasDoDia(data)
			if err != nil || len(escolhas) != 1 {
				t.Fatalf("escolhas: %v, erro=%v", escolhas, err)
			}
			var cat int64
			if err := r.db.QueryRow(`SELECT id FROM categoria_justificativa WHERE ativa=1 LIMIT 1`).Scan(&cat); err != nil {
				t.Fatal(err)
			}
			escolha := escolhas[0].ID
			if err := r.Resolver(escolha, "nao_feito", &cat, strings.Repeat(caractere, 501)); err == nil {
				t.Fatal("justificativa acima do limite foi aceita")
			}
			var resultado, estado string
			var eventos int
			if err := r.db.QueryRow(`SELECT COALESCE(e.resultado,''), i.estado,
				(SELECT COUNT(*) FROM evento WHERE tipo='escolha_resultado')
				FROM escolha e JOIN item i ON i.id=e.item_id WHERE e.id=?`, escolha).Scan(&resultado, &estado, &eventos); err != nil || resultado != "" || estado != "no_foco" || eventos != 0 {
				t.Fatalf("entrada recusada alterou a folha: %q %q %d, erro=%v", resultado, estado, eventos, err)
			}
			texto := strings.Repeat(caractere, 500)
			if err := r.Resolver(escolha, "nao_feito", &cat, texto); err != nil {
				t.Fatal(err)
			}
			var salvo string
			if err := r.db.QueryRow(`SELECT justificativa FROM escolha WHERE id=?`, escolha).Scan(&salvo); err != nil || salvo != texto {
				t.Fatalf("justificativa foi alterada, erro=%v", err)
			}
		})
	}
}
