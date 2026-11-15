package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
	"tars/internal/memoria"
)

// O roteador responde a consulta direta com SQL e guarda o "lembre que…"
// sem chamar o modelo forte (spec-memoria-aprendizado.md 14).
func TestRoteadorRespondeSemModeloForte(t *testing.T) {
	rota := "consulta"
	consulta := "vence"
	chats := 0
	s := servidorIA(t, func(r *http.Request) *http.Response {
		if r.URL.Path == ia.CaminhoChat {
			chats++
			return respHTTP(200, `{"choices":[{"message":{"content":"resposta do modelo forte"}}],"usage":{"cost":0.0002}}`)
		}
		if r.Body == nil || r.URL.Path != ia.CaminhoDecisoes {
			return respHTTP(200, `{"data":[]}`)
		}
		io.Copy(io.Discard, r.Body)
		out, _ := json.Marshal(map[string]any{"answers": map[string]any{
			"rota":     map[string]any{"type": "choice", "choice": rota, "probabilities": map[string]float64{rota: .95}},
			"direta":   map[string]any{"type": "noul", "noul": .93},
			"consulta": map[string]any{"type": "choice", "choice": consulta, "probabilities": map[string]float64{consulta: .9}},
			"tipo":     map[string]any{"type": "choice", "choice": "preferencia", "probabilities": map[string]float64{"preferencia": .9}},
		}, "model": "typesafe/jev-1.14", "usage": map[string]any{"cost": 0.000004}})
		return respHTTP(200, string(out))
	})
	ligarIAForte(s)
	dados.GravarConfig(s.db, map[string]string{"ia.modelo_triagem": "~typesafe/jev-latest"})
	ids := criarItens(t, s, 3, "chamado")
	hoje := time.Now().In(dados.Local())
	s.db.Exec(`UPDATE item SET prazo = ? WHERE id = ?`, hoje.AddDate(0, 0, 2).Format("2006-01-02"), ids[0])
	s.db.Exec(`UPDATE item SET prazo = ? WHERE id = ?`, hoje.AddDate(0, 0, -1).Format("2006-01-02"), ids[1])
	s.db.Exec(`UPDATE item SET prazo = ? WHERE id = ?`, hoje.AddDate(0, 0, 30).Format("2006-01-02"), ids[2])

	b := chama(t, s, "POST", "/assistente", url.Values{"texto": {"o que vence esta semana?"}}, true).Body.String()
	if chats != 0 {
		t.Fatal("a consulta direta não devia chamar o modelo forte")
	}
	for _, quer := range []string{"Atrasados:", "Item chamado 001", "Vencem até", "Item chamado 000", "Resposta direta dos dados"} {
		if !strings.Contains(b, quer) {
			t.Errorf("resposta sem %q: %s", quer, b)
		}
	}
	if strings.Contains(b, "Item chamado 002") {
		t.Error("prazo daqui a 30 dias não vence esta semana")
	}

	consulta = "falta"
	if b := chama(t, s, "POST", "/assistente", url.Values{"texto": {"o que falta hoje?"}}, true).Body.String(); !strings.Contains(b, "ainda não foi aberto") {
		t.Errorf("falta sem dia aberto: %s", b)
	}

	rota = "lembrar"
	b = chama(t, s, "POST", "/assistente", url.Values{"texto": {"lembre que prefiro reuniões curtas"}}, true).Body.String()
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM lembranca WHERE texto = 'Prefiro reuniões curtas' AND tipo = 'preferencia' AND origem_tipo = 'dono'`).Scan(&n)
	if n != 1 || !strings.Contains(b, "Guardei") || chats != 0 {
		t.Fatalf("nota direta: %d lembranças, %d chamadas ao modelo forte: %s", n, chats, b)
	}

	// Na dúvida, segue para o agente como antes.
	rota = "conversa"
	chama(t, s, "POST", "/assistente", url.Values{"texto": {"me ajude a pensar no portal"}}, true)
	if chats == 0 {
		t.Fatal("conversa devia ir ao modelo forte")
	}
	// O Diário conta as diretas e as refeitas: cada uma aqui foi seguida de
	// outra mensagem do dono no mesmo minuto.
	m := memoria.CalcularMetricas(s.db, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if m.Diretas != 3 || m.DiretasRefeitas != 3 || m.AcertoDiretas() != 0 {
		t.Fatalf("métrica do roteador: %+v", m)
	}
}
