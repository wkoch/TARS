package foco

import (
	"tars/internal/dados"
	"testing"
)

func TestAuditoriaConcluirItemResolveEscolha(t *testing.T) {
	foco, it := banco(t)
	id := criarAberto(t, it, "email")
	if err := foco.AbrirDia(dados.Hoje(), []int64{id}); err != nil {
		t.Fatal(err)
	}
	if err := it.MudarEstado(id, "concluido", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	var resultado string
	if err := it.DB().QueryRow(`SELECT COALESCE(resultado,'pendente') FROM escolha WHERE item_id=?`, id).Scan(&resultado); err != nil {
		t.Fatal(err)
	}
	if resultado != "feito" {
		t.Errorf("item concluido mas escolha=%s", resultado)
	}
	if err := foco.FecharDia(dados.Hoje()); err != nil {
		t.Errorf("fechar dia depois de concluir item: %v", err)
	}
}

func TestAuditoriaAbrirDiaEventoAtomico(t *testing.T) {
	foco, it := banco(t)
	id := criarAberto(t, it, "email")
	if _, err := it.DB().Exec(`CREATE TRIGGER falha_dia_aberto BEFORE INSERT ON evento WHEN NEW.tipo = 'dia_aberto' BEGIN SELECT RAISE(FAIL, 'falha simulada no evento'); END`); err != nil {
		t.Fatal(err)
	}
	err := foco.AbrirDia(dados.Hoje(), []int64{id})
	if err == nil {
		t.Fatal("esperava falha no evento")
	}
	var dias int
	if err := it.DB().QueryRow(`SELECT COUNT(*) FROM dia`).Scan(&dias); err != nil {
		t.Fatal(err)
	}
	if dias != 0 {
		t.Fatalf("AbrirDia retornou erro mas persistiu %d dia(s)", dias)
	}
}

func TestConclusaoReverteQuandoEscolhaFalha(t *testing.T) {
	f, it := banco(t)
	id := criarAberto(t, it, "email")
	if err := f.AbrirDia(dados.Hoje(), []int64{id}); err != nil {
		t.Fatal(err)
	}
	if _, err := it.DB().Exec(`CREATE TRIGGER falha_escolha BEFORE UPDATE OF resultado ON escolha BEGIN SELECT RAISE(FAIL,'falha'); END`); err != nil {
		t.Fatal(err)
	}
	if err := it.MudarEstado(id, "concluido", "usuario", "{}", "", ""); err == nil {
		t.Fatal("ignorou falha")
	}
	item, err := it.Obter(id)
	if err != nil || item.Estado != "no_foco" {
		t.Fatal(item, err)
	}
}
