package captura

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"tars/internal/dados"
)

func TestAuditoriaCapturaFuturaNaoBloqueiaAtual(t *testing.T) {
	db, err := dados.Abrir(filepath.Join(t.TempDir(), "captura.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	agora := func() time.Time { return time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC) }
	aplicar := func(*sql.Tx, Leitura, string) (int, int, int, []int64, error) { return 0, 0, 0, nil, nil }
	corpo := Corpo{Fonte: "workflow"}
	const parte = "table_elements_inbox"
	html := `<table id="table_elements_inbox"></table>`
	for _, caso := range []struct {
		data    time.Time
		ignorar bool
		avisar  bool
	}{
		{agora().Add(-time.Hour), false, false}, // fila offline ainda em ordem
		{agora().Add(6 * time.Minute), true, true},
		{agora(), false, false},
		{agora().Add(-time.Minute), true, false}, // fila offline atrasada
		{agora().Add(5 * time.Minute).In(time.FixedZone("BRT", -3*3600)), false, false},
		{agora().Add(5 * time.Minute), false, false}, // mesmo instante em outro fuso
	} {
		corpo.CapturadoEm = caso.data.Format(time.RFC3339)
		r, _, _, err := ProcessarParte(db, corpo, parte, html, agora, aplicar)
		if err != nil || r.Ignorada != caso.ignorar || (r.Aviso != "") != caso.avisar {
			t.Fatalf("data=%v: %+v, erro=%v", caso.data, r, err)
		}
		if caso.avisar {
			var ultimo, aviso string
			if err := db.QueryRow(`SELECT ultima_sync, ultimo_erro FROM fonte WHERE id='workflow'`).Scan(&ultimo, &aviso); err != nil || ultimo != agora().Add(-time.Hour).Format(time.RFC3339) || aviso != r.Aviso {
				t.Fatalf("diagnóstico ou frescor: %q %q, erro=%v", ultimo, aviso, err)
			}
		}
	}
	// Simula o marcador deixado por uma instalação anterior.
	if _, err := db.Exec(`UPDATE captura_versao SET capturada_em='2099-01-01T00:00:00Z' WHERE fonte='workflow'`); err != nil {
		t.Fatal(err)
	}
	corpo.CapturadoEm = agora().Format(time.RFC3339)
	r, _, _, err := ProcessarParte(db, corpo, parte, html, agora, aplicar)
	if err != nil || r.Ignorada {
		t.Fatalf("marcador legado bloqueou captura atual: %+v, erro=%v", r, err)
	}
	var carimbo string
	if err := db.QueryRow(`SELECT capturada_em FROM captura_versao WHERE fonte='workflow'`).Scan(&carimbo); err != nil || carimbo != corpo.CapturadoEm {
		t.Fatalf("marcador não recuperado: %q, erro=%v", carimbo, err)
	}
}
