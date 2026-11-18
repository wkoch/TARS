package memoria

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestAuditoriaExtracaoReverteLoteECheckpoint(t *testing.T) {
	for _, caso := range []struct{ nome, trigger string }{
		{"lembrança", `BEFORE INSERT ON lembranca WHEN NEW.texto = 'O dono prefere relatórios curtos.'`},
		{"evento", `BEFORE INSERT ON evento WHEN NEW.tipo = 'memoria_substituida'`},
		{"checkpoint", `BEFORE UPDATE OF extraida_ate ON conversa`},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			s := &simulada{decidir: func(map[string]any) map[string]any {
				return map[string]any{"duravel": map[string]any{"type": "noul", "noul": 0.9}}
			}}
			m, db := motorSimulado(t, s)
			antiga, _, err := m.criar("A reunião do setor ocorre na segunda-feira.", "fato", "global", "dono", 0)
			if err != nil {
				t.Fatal(err)
			}
			conv := conversaCom(t, db, "A reunião do setor ocorre na quarta-feira. Prefiro relatórios curtos.")
			s.texto = fmt.Sprintf(`{"operacoes":[
				{"op":"corrigir","id":%d,"texto":"Reunião do setor na segunda-feira."},
				{"op":"substituir","id":%d,"texto":"A reunião do setor ocorre na quarta-feira."},
				{"op":"criar","texto":"O dono prefere relatórios curtos."}]}`, antiga, antiga)
			if _, err := db.Exec(`CREATE TRIGGER falha_extracao ` + caso.trigger + ` BEGIN SELECT RAISE(ABORT, 'falha simulada'); END`); err != nil {
				t.Fatal(err)
			}
			if n, err := m.Consolidar(context.Background(), time.Now()); err == nil || n != 0 {
				t.Fatalf("falha de gravação: n=%d erro=%v", n, err)
			}
			var checkpoint int64
			if err := db.QueryRow(`SELECT extraida_ate FROM conversa WHERE id=?`, conv).Scan(&checkpoint); err != nil || checkpoint != 0 {
				t.Fatalf("checkpoint avançou: %d, erro=%v", checkpoint, err)
			}
			var n int
			if err := db.QueryRow(`SELECT COUNT(*) FROM lembranca`).Scan(&n); err != nil || n != 1 {
				t.Fatalf("lote parcial: %d, erro=%v", n, err)
			}
			var texto, estado string
			if err := db.QueryRow(`SELECT texto, estado FROM lembranca WHERE id=?`, antiga).Scan(&texto, &estado); err != nil || estado != "morna" || texto != "A reunião do setor ocorre na segunda-feira." {
				t.Fatalf("lembrança anterior alterada: texto=%q estado=%q, erro=%v", texto, estado, err)
			}
			if err := db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo IN ('memoria_corrigida','memoria_substituida')`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("eventos parciais: %d, erro=%v", n, err)
			}
			if _, err := db.Exec(`DROP TRIGGER falha_extracao`); err != nil {
				t.Fatal(err)
			}
			if n, err := m.Consolidar(context.Background(), time.Now()); err != nil || n != 3 {
				t.Fatalf("retry: n=%d, erro=%v", n, err)
			}
			if n, err := m.Consolidar(context.Background(), time.Now()); err != nil || n != 0 {
				t.Fatalf("trecho duplicado: n=%d, erro=%v", n, err)
			}
			if err := db.QueryRow(`SELECT COUNT(*) FROM lembranca`).Scan(&n); err != nil || n != 3 {
				t.Fatalf("total após retry: %d, erro=%v", n, err)
			}
		})
	}
}
