package web

import (
	"net/url"
	"strings"
	"testing"

	"tars/internal/dados"
)

// Auditoria de uso de 16/11/2026 (docs/relatorios/ui-2026-11-16): problemas
// 03, 06, 07, 08 e 10, conferidos pelo estado gravado e não só pela resposta.

func prazoGravado(t *testing.T, s *Servidor, id string) string {
	t.Helper()
	var p string
	if err := s.db.QueryRow(`SELECT COALESCE(prazo,'') FROM item WHERE id = ?`, id).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAtalhoDePrazoValeSobreOCampoDeData(t *testing.T) {
	s := servidorFluxo(t)
	id := criarItens(t, s, 1, "chamado")[0]
	if w := chama(t, s, "POST", "/item/"+id+"/prazo", url.Values{"prazo": {"2026-12-10"}}, true); w.Code != 200 {
		t.Fatalf("salvar prazo = %d", w.Code)
	}
	// O formulário manda o campo de data com o valor antigo e o atalho clicado.
	if w := chama(t, s, "POST", "/item/"+id+"/prazo", url.Values{"prazo": {"2026-12-10"}, "atalho": {"2026-11-20"}}, true); w.Code != 200 {
		t.Fatalf("atalho = %d", w.Code)
	}
	if p := prazoGravado(t, s, id); p != "2026-11-20" {
		t.Fatalf("o atalho devia valer: prazo = %q", p)
	}
	if w := chama(t, s, "POST", "/item/"+id+"/prazo", url.Values{"prazo": {"2026-11-20"}, "atalho": {""}}, true); w.Code != 200 {
		t.Fatalf("tirar = %d", w.Code)
	}
	if p := prazoGravado(t, s, id); p != "" {
		t.Fatalf("Tirar o prazo devia limpar: prazo = %q", p)
	}
	corpo := chama(t, s, "GET", "/item/"+id, nil, false).Body.String()
	if strings.Contains(corpo, `type="submit" name="prazo"`) {
		t.Errorf("botões de prazo não podem repetir o nome do campo de data")
	}
}

func TestPesoNaoFinitoERecusado(t *testing.T) {
	s := servidorFluxo(t)
	for _, v := range []string{"NaN", "Inf", "-inf", "1e400"} {
		w := chama(t, s, "POST", "/config/pesos", url.Values{"peso_prazo": {v}}, true)
		if !strings.Contains(w.Body.String(), "erro") {
			t.Errorf("peso %q devia ser recusado: %s", v, w.Body.String())
		}
	}
	cfg, _ := dados.ObterConfig(s.db)
	if p := cfg["peso.prazo"]; strings.Contains(strings.ToLower(p), "nan") || strings.Contains(strings.ToLower(p), "inf") {
		t.Errorf("peso gravado = %q", p)
	}
}

func TestLembreteRecusaHoraImpossivel(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "POST", "/config/foco", url.Values{"abrir": {"99:99"}, "fechar": {"17:00"}}, true)
	if !strings.Contains(w.Body.String(), "erro") {
		t.Fatalf("99:99 devia ser recusado: %s", w.Body.String())
	}
	cfg, _ := dados.ObterConfig(s.db)
	if cfg["foco.lembrete_abrir"] == "99:99" {
		t.Fatalf("hora impossível foi gravada")
	}
	chama(t, s, "POST", "/config/foco", url.Values{"abrir": {"9:05"}, "fechar": {""}}, true)
	cfg, _ = dados.ObterConfig(s.db)
	if cfg["foco.lembrete_abrir"] != "09:05" || cfg["foco.lembrete_fechar"] != "" {
		t.Fatalf("lembretes = %q %q", cfg["foco.lembrete_abrir"], cfg["foco.lembrete_fechar"])
	}
}

func TestNovoJaNoDiaExplicaQuandoNaoEntra(t *testing.T) {
	s := servidorFluxo(t)
	w := chama(t, s, "POST", "/item/novo", url.Values{"titulo": {"Sem dia aberto"}, "tipo": {"reuniao"}, "por_no_dia": {"1"}}, false)
	if loc := w.Header().Get("Location"); !strings.Contains(loc, "fora_do_dia=sem_dia") {
		t.Fatalf("sem dia aberto: %q", loc)
	} else if !strings.Contains(chama(t, s, "GET", loc, nil, false).Body.String(), "ainda não foi aberto") {
		t.Fatalf("a página do item devia dizer que o dia não foi aberto")
	}
	if _, err := s.db.Exec(`INSERT INTO dia(data, aberto_em, fechado_em) VALUES (?, 'x', 'x')`, hojeLocal()); err != nil {
		t.Fatal(err)
	}
	w = chama(t, s, "POST", "/item/novo", url.Values{"titulo": {"Ligar para o fornecedor"}, "tipo": {"reuniao"}, "por_no_dia": {"1"}}, false)
	loc := w.Header().Get("Location")
	if w.Code != 303 || !strings.Contains(loc, "fora_do_dia=fechado") {
		t.Fatalf("criar = %d %q", w.Code, loc)
	}
	corpo := chama(t, s, "GET", loc, nil, false).Body.String()
	if !strings.Contains(corpo, "não entrou no dia") {
		t.Fatalf("a página do item devia explicar por que não entrou no dia")
	}
}

func TestEditorDePromptVoltaAosControlesSimples(t *testing.T) {
	casos := []struct {
		cron, quando, hora, diaMes string
		dias                       []int
	}{
		{"45 13 * * 3,5", "semana", "13:45", "", []int{3, 5}},
		{"45 13 21 * *", "mes", "13:45", "21", nil},
		{"0 8 * * *", "dia", "08:00", "", nil},
		{"30 7 * * 1-5", "uteis", "07:30", "", nil},
		{"*/5 * * * *", "avancado", "08:00", "", nil},
		{"0 8 * * 5,3", "avancado", "08:00", "", nil},
	}
	for _, c := range casos {
		a := agendaAtual(&linhaPrompt{Recorrencia: c.cron})
		if a.Quando != c.quando || a.Hora != c.hora || a.DiaMes != c.diaMes || a.Cron != c.cron {
			t.Errorf("%q: %+v", c.cron, a)
		}
		for _, d := range c.dias {
			if !a.Dias[d] {
				t.Errorf("%q: dia %d devia vir marcado", c.cron, d)
			}
		}
		if len(c.dias) > 0 && len(a.Dias) != len(c.dias) {
			t.Errorf("%q: dias = %v", c.cron, a.Dias)
		}
	}
}
