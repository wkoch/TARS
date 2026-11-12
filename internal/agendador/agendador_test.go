package agendador

import (
	"database/sql"
	"testing"
	"time"

	"tars/internal/dados"
)

func abrirBanco(caminho string) (*sql.DB, error) {
	return dados.Abrir(caminho)
}

func agoraStr() string {
	return dados.Agora()
}

func TestEmSilencio(t *testing.T) {
	loc := time.FixedZone("sp", -3*3600)
	hora := func(h, m int) time.Time {
		return time.Date(2026, 11, 11, h, m, 0, 0, loc)
	}
	casos := []struct {
		h, m   int
		inicio string
		fim    string
		quer   bool
	}{
		{23, 30, "22:00", "07:00", true},
		{6, 59, "22:00", "07:00", true},
		{7, 0, "22:00", "07:00", false},
		{21, 59, "22:00", "07:00", false},
		{12, 30, "12:00", "13:00", true},
		{13, 0, "12:00", "13:00", false},
		{11, 59, "12:00", "13:00", false},
	}
	for _, c := range casos {
		if got := EmSilencio(hora(c.h, c.m), c.inicio, c.fim); got != c.quer {
			t.Errorf("%02d:%02d em %s-%s = %v, queria %v", c.h, c.m, c.inicio, c.fim, got, c.quer)
		}
	}
}

func TestVoltarDeAguardando(t *testing.T) {
	db, err := abrirBanco(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, aguardando_ate, aguardando_quem, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('email','manual','x','t','aguardando','2026-11-10','fulano',?,?,?,?)`,
		agoraStr(), agoraStr(), agoraStr(), agoraStr())
	if err != nil {
		t.Fatal(err)
	}
	a := &Agendador{db: db}
	a.voltarDeAguardando("2026-11-11")
	var estado string
	_ = db.QueryRow(`SELECT estado FROM item`).Scan(&estado)
	if estado != "triado" {
		t.Fatalf("estado=%s, queria triado", estado)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'voltou_de_aguardando'`).Scan(&n)
	if n != 1 {
		t.Fatalf("sem evento voltou_de_aguardando")
	}
}
