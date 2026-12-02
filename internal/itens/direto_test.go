package itens

import (
	"fmt"
	"testing"
	"time"

	"tars/internal/dados"
)

// email cria um e-mail (pasta INBOX, salvo se dita) ligado a um item novo.
func emailDireto(t *testing.T, r *Repositorio, chave, de, para, assunto, corpo, msgID, resp string, diasAtras int) int64 {
	t.Helper()
	data := time.Now().UTC().AddDate(0, 0, -diasAtras).Format(time.RFC3339)
	var item int64
	if err := r.db.QueryRow(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('email','imap',?,?, 'novo', ?, ?, ?, ?) RETURNING id`, chave, assunto, data, data, data, data).Scan(&item); err != nil {
		t.Fatal(err)
	}
	var em int64
	if err := r.db.QueryRow(`INSERT INTO email(pasta, uidvalidity, uid, message_id, in_reply_to, de, de_endereco, para, assunto, data, corpo_texto, sincronizado_em)
		VALUES ('INBOX',1,?,?,?,?,?,?,?,?,?,?) RETURNING id`, item, msgID, resp, de, de, para, assunto, data, corpo, data).Scan(&em); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, item, em); err != nil {
		t.Fatal(err)
	}
	return item
}

func config(t *testing.T, r *Repositorio, kv map[string]string) {
	t.Helper()
	if err := dados.GravarConfig(r.db, kv); err != nil {
		t.Fatal(err)
	}
}

func diretoDia(t *testing.T, r *Repositorio, id int64) string {
	t.Helper()
	var d *string
	if err := r.db.QueryRow(`SELECT direto_dia FROM item WHERE id = ?`, id).Scan(&d); err != nil {
		t.Fatal(err)
	}
	if d == nil {
		return ""
	}
	return *d
}

func TestIdentidadeDe(t *testing.T) {
	id := IdentidadeDe(map[string]string{"imap.usuario": "fulano", "usuario.enderecos": "Ana@Ex.com; b@ex.com", "usuario.nome": "Ana Maria Souza"})
	if len(id.Enderecos) != 2 || id.Enderecos[0] != "ana@ex.com" {
		t.Fatalf("endereços: %v", id.Enderecos)
	}
	if len(id.Nomes) != 2 || id.Nomes[1] != "ana" {
		t.Fatalf("nomes: %v", id.Nomes)
	}
	if !id.cita("Oi, Ana, pode ver?") || id.cita("banana e Anabela") {
		t.Fatal("menção deve ser por palavra inteira")
	}
	if !IdentidadeDe(map[string]string{"usuario.nome": "João"}).cita("falar com JOAO amanhã") {
		t.Fatal("deve ignorar acento e caixa")
	}
}

func TestDiretoParaNomeResposta(t *testing.T) {
	r := bancoFila(t)
	config(t, r, map[string]string{"usuario.enderecos": "eu@ex.com", "usuario.nome": "Zélia Prado", "imap.enviados": "Enviados"})
	para := emailDireto(t, r, "a", "x@ex.com", "Eu <eu@ex.com>", "Pedido", "texto", "m1", "", 0)
	cc := emailDireto(t, r, "b", "x@ex.com", "outro@ex.com", "Lista", "texto", "m2", "", 0)
	nome := emailDireto(t, r, "c", "x@ex.com", "lista@ex.com", "Reunião", "Zélia, pode confirmar?", "m3", "", 1)
	// mensagem minha, na pasta Enviados, e a resposta a ela.
	if _, err := r.db.Exec(`INSERT INTO email(pasta, uidvalidity, uid, message_id, de, de_endereco, data, sincronizado_em, ignorado)
		VALUES ('Enviados',1,1,'meu1','eu@ex.com','eu@ex.com','2026-11-01T00:00:00Z','2026-11-01T00:00:00Z',1)`); err != nil {
		t.Fatal(err)
	}
	resp := emailDireto(t, r, "d", "y@ex.com", "lista@ex.com", "Re: algo", "sem nome", "m4", "meu1", 2)
	propria := emailDireto(t, r, "e", "eu@ex.com", "eu@ex.com", "lembrete", "texto", "m5", "", 0)
	if err := r.RecalcularTodos(); err != nil {
		t.Fatal(err)
	}
	hoje := time.Now().In(dados.Local()).Format("2006-01-02")
	if d := diretoDia(t, r, para); d != hoje {
		t.Errorf("para: %q", d)
	}
	if d := diretoDia(t, r, cc); d != "" {
		t.Errorf("cc/lista não é direto: %q", d)
	}
	if d := diretoDia(t, r, nome); d == "" {
		t.Error("menção ao nome deve ser direta")
	}
	if d := diretoDia(t, r, resp); d == "" {
		t.Error("resposta a e-mail meu deve ser direta")
	}
	if d := diretoDia(t, r, propria); d != "" {
		t.Errorf("e-mail meu não conta: %q", d)
	}
}

func TestEntradaDiretosPrimeiroPorDiaDecrescente(t *testing.T) {
	r := bancoFila(t)
	config(t, r, map[string]string{"usuario.enderecos": "eu@ex.com"})
	velhoDireto := emailDireto(t, r, "v", "x@ex.com", "eu@ex.com", "velho", "t", "v1", "", 9)
	ontem := emailDireto(t, r, "o", "x@ex.com", "eu@ex.com", "ontem", "t", "o1", "", 1)
	hoje := emailDireto(t, r, "h", "x@ex.com", "eu@ex.com", "hoje", "t", "h1", "", 0)
	comum := emailDireto(t, r, "c", "x@ex.com", "lista@ex.com", "comum", "t", "c1", "", 0)
	chamado := inserirFila(t, r, "chamado", "novo", 0, "")
	// o chamado e o e-mail comum têm o maior score; mesmo assim ficam depois.
	for _, id := range []int64{chamado, comum} {
		if _, err := r.db.Exec(`UPDATE item SET score = 90 WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.RecalcularTodos(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`UPDATE item SET score = 90 WHERE id IN (?, ?)`, chamado, comum); err != nil {
		t.Fatal(err)
	}
	for _, aba := range []string{"novos", "fila"} {
		lista, _, err := r.ListarFiltrado(Filtro{Aba: aba})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, l := range lista {
			ids = append(ids, l.ID)
		}
		esperado := []int64{hoje, ontem}
		if len(ids) != 5 || fmt.Sprint(ids[:2]) != fmt.Sprint(esperado) {
			t.Fatalf("%s: começo da lista %v, esperado %v primeiro", aba, ids, esperado)
		}
		if ids[2] != chamado && ids[2] != comum {
			t.Fatalf("%s: depois dos diretos vêm os demais por score: %v", aba, ids)
		}
		if ids[4] != velhoDireto && ids[3] != velhoDireto {
			t.Fatalf("%s: direto velho (9 dias) cai na ordem comum: %v", aba, ids)
		}
	}
	d, err := r.ListarDiretos()
	if err != nil || len(d) != 2 || d[0].ID != hoje || d[1].ID != ontem {
		t.Fatalf("ListarDiretos: %v %v", d, err)
	}
}
