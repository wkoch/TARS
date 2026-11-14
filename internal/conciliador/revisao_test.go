package conciliador

import (
	"testing"
)

func TestAuditoriaReaberturaProtocoloNoMesmoDia(t *testing.T) {
	db := bancoTeste(t, "Usuário Teste")
	base := map[string]any{"Numero": "990012345", "NumeroFmt": "99.001.234-5", "Detalhamento": "Sintético", "Envio": "2026-11-14T10:00:00Z"}
	aplicar(t, db, Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true, Linhas: []Linha{linha("990012345", base)}})
	if _, err := db.Exec(`UPDATE item SET estado='concluido'`); err != nil {
		t.Fatal(err)
	}
	base["Envio"] = "2026-11-14T15:00:00Z"
	aplicar(t, db, Leitura{Fonte: "eprotocolo", Lista: "minhas_pendencias", Completa: true, Linhas: []Linha{linha("990012345", base)}})
	var estado string
	if err := db.QueryRow(`SELECT estado FROM item LIMIT 1`).Scan(&estado); err != nil {
		t.Fatal(err)
	}
	if estado != "triado" {
		t.Fatalf("protocolo retornou no mesmo dia: estado=%s; deveria triado", estado)
	}
}
