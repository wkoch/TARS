package demonstracao

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/faxina"
	"tars/internal/ia"
	"tars/internal/transferencia"
)

func TestDemonstracaoCompletaImportavel(t *testing.T) {
	dir := t.TempDir()
	hoje := time.Now()
	ctx := context.Background()
	if err := Criar(ctx, dir, hoje); err != nil {
		t.Fatal(err)
	}
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tabela := range []string{"item", "email", "evento", "dia", "escolha", "projeto", "prompt", "execucao", "sugestao", "caso", "chamada_ia", "plano", "plano_acao", "avaliacao", "captura", "registro", "documento", "versao", "tag", "documento_tag", "trecho", "imap_estado", "pergunta_biblioteca"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + tabela).Scan(&n); err != nil || n == 0 {
			t.Fatalf("%s vazia ou inválida: %d %v", tabela, n, err)
		}
	}
	cfg, err := dados.ObterConfig(db)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["ia.ativa"] != "false" || cfg["painel.ativo"] != "false" || cfg["imap.usuario"] != "" || cfg["atualizacao.modo"] != "desligado" {
		t.Fatal("integração ligada na demonstração")
	}
	var dias float64
	db.QueryRow(`SELECT julianday(MAX(data))-julianday(MIN(data)) FROM dia`).Scan(&dias)
	if dias < 40 {
		t.Fatal("histórico menor que um mês", dias)
	}
	lotes, err := faxina.Listar(db)
	if err != nil || len(lotes) < 3 {
		t.Fatal("Faxina sem variedade", lotes, err)
	}
	rows, err := db.Query(`SELECT ferramenta,argumentos FROM plano_acao`)
	if err != nil {
		t.Fatal(err)
	}
	type acao struct {
		f string
		a map[string]any
	}
	var acoes []acao
	for rows.Next() {
		var a acao
		var args string
		rows.Scan(&a.f, &args)
		json.Unmarshal([]byte(args), &a.a)
		acoes = append(acoes, a)
	}
	rows.Close()
	for _, a := range acoes {
		if _, _, err = ia.ValidarAcao(db, a.f, a.a, map[string]string{}); err != nil {
			t.Fatal("plano fictício inválido", a, err)
		}
	}
	arquivo := filepath.Join(t.TempDir(), "demo.zip")
	if _, err = transferencia.Exportar(ctx, db, dir, arquivo); err != nil {
		t.Fatal(err)
	}
	if _, err = transferencia.Preparar(ctx, t.TempDir(), arquivo); err != nil {
		t.Fatal(err)
	}
	if err = Criar(ctx, dir, hoje); err == nil {
		t.Fatal("sobrescreveu pasta existente")
	}
}
