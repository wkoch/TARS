package cron

import (
	"testing"
	"time"
)

func em(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, fuso)
	if err != nil {
		panic(err)
	}
	return t
}

func TestProxima(t *testing.T) {
	casos := []struct {
		expr, depois, quer string
	}{
		{"0 8 * * 1", "2026-11-12 10:00", "2026-11-16 08:00"}, // segunda depois de quinta
		{"*/15 * * * *", "2026-11-12 10:07", "2026-11-12 10:15"},
		{"*/15 * * * *", "2026-11-12 10:45", "2026-11-12 11:00"},
		{"0 8 31 * *", "2026-11-01 00:00", "2026-12-31 08:00"},  // novembro não tem dia 31
		{"0 8 * * 1-5", "2026-11-13 09:00", "2026-11-16 08:00"}, // sexta 09:00 → segunda
		{"0 8 * * *", "2026-11-12 08:00", "2026-11-13 08:00"},   // estritamente depois
		{"30 17 * * 5", "2026-11-13 17:30", "2026-11-20 17:30"},
		{"0 9 1,15 * *", "2026-11-02 00:00", "2026-11-15 09:00"},
		{"0 8 29 2 *", "2026-11-01 00:00", "2028-02-29 08:00"}, // ano bissexto
		{"0 8 13 * 5", "2026-11-01 00:00", "2026-11-06 08:00"}, // dia 13 OU sexta: vale o que vier primeiro
		{"@uma 2026-11-20T08:00", "2026-11-12 10:00", "2026-11-20 08:00"},
	}
	for _, c := range casos {
		got, err := Proxima(c.expr, em(c.depois))
		if err != nil {
			t.Errorf("%q: %v", c.expr, err)
			continue
		}
		if !got.Equal(em(c.quer)) {
			t.Errorf("Proxima(%q, %s) = %s, queria %s", c.expr, c.depois, got.Format("2006-01-02 15:04"), c.quer)
		}
	}
}

func TestProximaErros(t *testing.T) {
	if _, err := Proxima("@uma 2020-01-01T08:00", em("2026-11-12 10:00")); err == nil || err.Error() != "data já passou" {
		t.Fatalf("@uma no passado: %v", err)
	}
	for _, ruim := range []string{"", "* * * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "* * * 13 *", "* * * * 7", "a b c d e", "*/0 * * * *", "5-2 * * * *", "@uma ontem"} {
		if err := Validar(ruim); err == nil {
			t.Errorf("%q devia ser recusada", ruim)
		}
	}
	if _, err := Proxima("0 0 31 2 *", em("2026-01-01 00:00")); err == nil {
		t.Fatal("31 de fevereiro nunca acontece")
	}
}

func TestDescrever(t *testing.T) {
	casos := map[string]string{
		"@uma 2026-11-20T08:00": "Uma vez em 20/11/2026 às 08:00",
		"0 8 * * *":             "Todo dia às 08:00",
		"0 8 * * 1-5":           "Dias úteis às 08:00",
		"0 8 * * 1,4":           "Toda segunda e quinta às 08:00",
		"0 8 * * 1":             "Toda segunda às 08:00",
		"30 17 5 * *":           "Todo mês no dia 5 às 17:30",
		"*/15 * * * *":          "*/15 * * * *",
		"0 8 1,15 * *":          "0 8 1,15 * *",
		"isso não é cron":       "isso não é cron",
	}
	for expr, quer := range casos {
		if got := Descrever(expr); got != quer {
			t.Errorf("Descrever(%q) = %q, queria %q", expr, got, quer)
		}
	}
}

func TestHorarioDeVerao(t *testing.T) {
	// O Brasil não tem horário de verão desde 2019: 08:00 é sempre 08:00 em São Paulo.
	a, _ := Proxima("0 8 * * *", em("2026-10-31 09:00"))
	b, _ := Proxima("0 8 * * *", em("2026-11-01 09:00"))
	if a.Hour() != 8 || b.Hour() != 8 || b.Sub(a) != 24*time.Hour {
		t.Fatalf("%s %s", a, b)
	}
}
