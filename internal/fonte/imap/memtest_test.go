package imap

import (
	"database/sql"
	"testing"

	"tars/internal/dados"
)

func bancoMemoria(t *testing.T) *sql.DB {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/imap.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func agora() string {
	return dados.Agora()
}

func nilTx(t *testing.T, db *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	return tx
}
