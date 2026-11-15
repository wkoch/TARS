package memoria

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

// O perfil da triagem leva o hábito deste remetente e as lembranças quentes
// globais; o hábito de outro remetente e a lembrança de projeto ficam fora.
func TestPerfilDaTriagem(t *testing.T) {
	m, db := motorSimulado(t, &simulada{})
	for _, de := range []string{"c@exemplo.invalid", "d@outro.invalid"} {
		for i := 0; i < 12; i++ {
			id := emailDe(t, db, de)
			tx, _ := db.Begin()
			dados.RegistrarEvento(tx, "email_lixeira", &id, nil, "INBOX", "Lixeira", "usuario", "{}")
			tx.Commit()
			db.Exec(`UPDATE email SET removido = 1 WHERE id IN (SELECT email_id FROM item_email WHERE item_id = ?)`, id)
		}
	}
	depois(t, db)
	for _, de := range []string{"c@exemplo.invalid", "d@outro.invalid"} {
		if h := habitoDe(t, db, "destino", "remetente", de); h != nil {
			Decidir(db, h.ID, Aplicar)
		}
	}
	global, _, _ := m.criar("Pedidos da Diretoria são urgentes para o dono.", "preferencia", "global", "dono", 0)
	projeto := projetoTeste(t, db, "Portal")
	local, _, _ := m.criar("No Portal, o dono revisa tudo às sextas.", "procedimento", "projeto:"+strconv.FormatInt(projeto, 10), "dono", 0)
	m.usar([]int64{global, local}, UsoEdicao)
	if err := m.RecalcularCalor(time.Now()); err != nil {
		t.Fatal(err)
	}
	p := m.Perfil("Boletim C <c@exemplo.invalid>")
	if !strings.Contains(p, "c@exemplo.invalid") || strings.Contains(p, "d@outro.invalid") {
		t.Fatalf("hábito errado no perfil: %s", p)
	}
	if !strings.Contains(p, "Diretoria") || strings.Contains(p, "sextas") {
		t.Fatalf("só as quentes globais: %s", p)
	}
	if tokens(p) > TetoPerfil {
		t.Fatal("perfil passou do teto")
	}
	DefinirPausa(db, true)
	if m.Perfil("c@exemplo.invalid") != "" {
		t.Fatal("com a memória pausada, o perfil veio")
	}
}
