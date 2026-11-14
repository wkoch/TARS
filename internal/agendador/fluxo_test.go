package agendador

import (
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"tars/internal/dados"
)

func TestAgendadorBackupEVolta(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	db, err := dados.Abrir(dir + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE config SET valor = '1' WHERE chave = 'backup.manter'`); err != nil {
		t.Fatal(err)
	}
	a := Novo(db, nil, dir)
	a.backupSeDevido(a.cfg())
	a.backupSeDevido(a.cfg())
	// Meio-dia: dentro da janela "o dia todo" em qualquer hora de execução (antes o teste
	// usava time.Now() e falhava às 23:59, quando o fim da janela é exclusivo).
	agora := time.Date(2026, 1, 2, 12, 0, 0, 0, time.Local)
	if !EmSilencio(agora, "00:00", "23:59") {
		t.Fatal("o dia inteiro deveria ser silêncio")
	}
	a.voltarDeAguardando("2026-01-02")
	a.recalcularTudo("teste")
	a.verificar(time.Now())
}

func TestPartir(t *testing.T) {
	h, m := partir("09:30")
	if h != 9 || m != 30 {
		t.Fatalf("partir = %d:%d", h, m)
	}
	h, m = partir("invalido")
	if h != 0 || m != 0 {
		t.Fatalf("partir inválido = %d:%d", h, m)
	}
}

func TestSincronizarSemHost(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	db, err := dados.Abrir(dir + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := Novo(db, nil, dir)
	ultimaSync = time.Time{}
	a.sincronizarSeDevido(map[string]string{"imap.usuario": ""})
	_ = a.SincronizarAgora()
	a.sincronizarSeDevido(map[string]string{
		"imap.usuario": "u", "imap.intervalo_min": "5",
	})
	ultimaSync = time.Now()
	a.sincronizarSeDevido(map[string]string{"imap.usuario": "u"})
}

func TestSilencioBordas(t *testing.T) {
	loc := time.FixedZone("sp", -3*3600)
	meiaNoite := time.Date(2026, 11, 11, 0, 0, 0, 0, loc)
	if !EmSilencio(meiaNoite, "22:00", "07:00") {
		t.Fatal("meia-noite deveria ser silêncio")
	}
	if EmSilencio(meiaNoite, "08:00", "08:00") {
		t.Fatal("inicio==fim nunca é silêncio")
	}
}

func TestCicloVida(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	db, err := dados.Abrir(dir + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := Novo(db, nil, dir)
	a.Iniciar()
	a.Parar()
	if got := a.ultimoBackup(); got.IsZero() {
		t.Fatal("inicialização deveria ter criado backup")
	}
	if _, err := lerBackups("/nao/existe"); err == nil {
		t.Fatal("pasta some deveria falhar")
	}
}
