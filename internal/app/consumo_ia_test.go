package app

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tars/internal/openrouter"
)

func TestLimitesIAGlobaisIndividuaisEReservas(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	e, err := AbrirEquipe(ctx, base, "7878", "", base, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	executar := func(q string, args ...any) {
		t.Helper()
		if _, err := e.db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	executar(`INSERT INTO contas(id,usuario,nome,email,perfil,senha)
		VALUES('chefia-a','chefia-a','Primeira chefia','a@example.test','chefia',X'01'),
		('chefia-b','chefia-b','Segunda chefia','b@example.test','usuario',X'02')`)
	agora := time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC)
	if _, err := e.reservarIA(ctx, "chefia-a", 100, agora, "teste"); err != iaDesligada {
		t.Fatalf("a IA deve iniciar desligada: %v", err)
	}
	executar("UPDATE ia_config SET zdr_confirmado=1 WHERE id=1")
	executar("INSERT INTO ia_limites VALUES('',2,220),('chefia-a',0,100)")
	var n atomic.Int32
	var grupo sync.WaitGroup
	for range 8 {
		grupo.Go(func() {
			if _, err := e.reservarIA(ctx, "chefia-a", 60, agora, "teste"); err == nil {
				n.Add(1)
			}
		})
	}
	grupo.Wait()
	if n.Load() != 1 {
		t.Fatalf("reserva concorrente pulou o teto individual: %d", n.Load())
	}
	// A troca da chefia não apaga o gasto da conta anterior do total da equipe.
	executar("UPDATE contas SET removida=? WHERE id='chefia-a'", agora.Unix())
	executar("UPDATE contas SET perfil='chefia' WHERE id='chefia-b'")
	id, err := e.reservarIA(ctx, "chefia-b", 130, agora, "teste")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.reservarIA(ctx, "chefia-b", 40, agora, "teste"); err == nil {
		t.Fatal("teto global permitiu reserva excedente")
	}
	real := int64(120)
	if err = e.registrarIA(ctx, id, openrouter.Resultado{Custo: &real, ID: "gen-ficticia"}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.reservarIA(ctx, "chefia-b", 40, agora, "teste"); err != nil {
		t.Fatal(err)
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	usos, err := consumoIA(ctx, tx, "", comecosIA(agora))
	if err != nil || usos[2].Cobrado != 120 || usos[2].Reservado != 100 || usos[0].Limite != nil || *usos[2].Limite != 220 {
		t.Fatalf("uso: %+v %v", usos, err)
	}
}

func TestMigracaoIAERelogioDeBrasilia(t *testing.T) {
	d, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "antigo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err = d.Exec(esquemaEquipe + `INSERT INTO contas(id,usuario,nome,email,perfil)
		VALUES('local','admin','Admin','admin@example.test','admin'); PRAGMA user_version=1;`); err != nil {
		t.Fatal(err)
	}
	if err = migrarEquipe(d); err != nil {
		t.Fatal(err)
	}
	if err = migrarEquipe(d); err != nil {
		t.Fatal(err)
	}
	var usuario string
	if err = d.QueryRow("SELECT usuario FROM contas WHERE id='local'").Scan(&usuario); err != nil || usuario != "admin" {
		t.Fatalf("migração perdeu a conta: %s %v", usuario, err)
	}
	tardeDomingo := time.Date(2026, 12, 7, 1, 30, 0, 0, time.UTC)
	inicio := comecosIA(tardeDomingo)
	if got := time.Unix(inicio[0], 0).UTC().Format(time.RFC3339); got != "2026-12-06T03:00:00Z" {
		t.Fatalf("dia: %s", got)
	}
	if got := time.Unix(inicio[1], 0).UTC().Format(time.RFC3339); got != "2026-11-30T03:00:00Z" {
		t.Fatalf("semana: %s", got)
	}
	n, err := parseLimite("0,000000011")
	if err != nil || n == nil || *n != 11 {
		t.Fatalf("subcentavo: %v %v", n, err)
	}
	n, err = parseLimite("0")
	if err != nil || n == nil || *n != 0 {
		t.Fatal("zero precisa bloquear")
	}
	n, err = parseLimite("")
	if err != nil || n != nil {
		t.Fatal("vazio precisa deixar sem limite")
	}
}
