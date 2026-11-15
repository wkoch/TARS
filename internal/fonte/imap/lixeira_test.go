package imap

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"testing"

	gimap "github.com/emersion/go-imap/v2"

	"tars/internal/dados"
)

func TestDestinoLixeiraExpresso(t *testing.T) {
	padrao := []*gimap.ListData{{Mailbox: "INBOX"}, {Mailbox: "INBOX/Trash"}, {Mailbox: "INBOX/Lixeira"}}
	for _, c := range []struct {
		nome, configurada, destino string
		pastas                     []*gimap.ListData
	}{
		{"padrao confirmado", "", "INBOX/Lixeira", padrao},
		{"configuracao explicita", "INBOX/Trash", "INBOX/Trash", padrao},
		{"configuracao inexistente nao usa outra pasta", "INBOX/Ausente", "", padrao},
		{"padrao ausente nao adivinha Trash", "", "", []*gimap.ListData{{Mailbox: "INBOX/Trash"}}},
		{"atributo do servidor tem prioridade", "INBOX/Lixeira", "Lixeira especial", []*gimap.ListData{{Mailbox: "Lixeira especial", Attrs: []gimap.MailboxAttr{gimap.MailboxAttrTrash}}}},
		{"sem pastas", "", "", nil},
	} {
		t.Run(c.nome, func(t *testing.T) {
			destino, err := escolherPastaLixeira(c.pastas, c.configurada)
			if c.destino == "" {
				if err == nil || destino != "" {
					t.Fatalf("aceitou destino sem pasta confirmada: %q, %v", destino, err)
				}
			} else if err != nil || destino != c.destino {
				t.Fatalf("destino = %q, %v; esperado %q", destino, err, c.destino)
			}
		})
	}
}

type escritorFalso struct {
	move         bool
	lixeira      string
	erroLixeira  error
	uidvalidity  map[string]uint32
	movidos      map[string][]uint32 // pasta → uids
	selecionadas []string
	pastaAtual   string
	fechado      bool
	erroMover    error
	copyuid      bool            // o servidor informa o UID novo (UIDPLUS)
	origens      map[string]bool // pastas aceitas como destino ao desfazer
	proximo      uint32
	destinos     []string
}

func (e *escritorFalso) TemMove() (bool, error) { return e.move, nil }
func (e *escritorFalso) PastaLixeira(string) (string, error) {
	return e.lixeira, e.erroLixeira
}
func (e *escritorFalso) SelecionarParaMover(p string) (uint32, error) {
	e.selecionadas = append(e.selecionadas, p)
	e.pastaAtual = p
	return e.uidvalidity[p], nil
}
func (e *escritorFalso) Mover(uids []uint32, destino string) (Movidos, error) {
	if e.erroMover != nil {
		return Movidos{}, e.erroMover
	}
	if destino != e.lixeira && !e.origens[destino] {
		return Movidos{}, fmt.Errorf("destino errado: %s", destino)
	}
	if e.movidos == nil {
		e.movidos = map[string][]uint32{}
	}
	e.movidos[e.pastaAtual] = append(e.movidos[e.pastaAtual], uids...)
	e.destinos = append(e.destinos, destino)
	if !e.copyuid {
		return Movidos{}, nil
	}
	m := Movidos{UIDValidity: e.uidvalidity[destino], Novos: map[uint32]uint32{}}
	for _, u := range uids {
		e.proximo++
		m.Novos[u] = 1000 + e.proximo
	}
	return m, nil
}
func (e *escritorFalso) Fechar() error { e.fechado = true; return nil }

func usarEscritor(t *testing.T, e *escritorFalso) {
	t.Helper()
	antigo := abrirEscritor
	abrirEscritor = func(map[string]string) (Escritor, error) { return e, nil }
	t.Cleanup(func() { abrirEscritor = antigo })
}

func bancoLixeira(t *testing.T) *sql.DB {
	t.Helper()
	db := bancoMemoria(t)
	dados.GravarConfig(db, map[string]string{"imap.lixeira_ativa": "true"})
	return db
}

// novoEmail cria um item de e-mail com n mensagens na pasta, devolvendo o id do item.
func novoEmail(t *testing.T, db *sql.DB, pasta string, uidvalidity int, uids ...int) int64 {
	t.Helper()
	r, err := db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('email','imap',?,?, 'novo','x','x','x','x')`,
		fmt.Sprintf("k%d-%d", uidvalidity, uids[0]), "Newsletter")
	if err != nil {
		t.Fatal(err)
	}
	item, _ := r.LastInsertId()
	for _, u := range uids {
		re, err := db.Exec(`INSERT INTO email(pasta,uidvalidity,uid,data,sincronizado_em) VALUES (?,?,?,'2026-11-01T00:00:00Z','x')`, pasta, uidvalidity, u)
		if err != nil {
			t.Fatal(err)
		}
		eid, _ := re.LastInsertId()
		db.Exec(`INSERT INTO item_email(item_id,email_id) VALUES (?,?)`, item, eid)
	}
	return item
}

func TestLixeiraMoveSoParaALixeiraERegistra(t *testing.T) {
	db := bancoLixeira(t)
	a := novoEmail(t, db, "INBOX", 7, 11, 12)
	b := novoEmail(t, db, "INBOX", 7, 20)
	c := novoEmail(t, db, "Projetos", 3, 5)
	e := &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7, "Projetos": 3}}
	usarEscritor(t, e)
	res, err := moverItensConfirmados(context.Background(), db, nil, []int64{a, b, c})
	if err != nil {
		t.Fatal(err)
	}
	if res.Movidos != 4 || res.Itens != 3 || res.Destino != "Trash" || len(res.Falhas) != 0 {
		t.Fatalf("resultado: %+v", res)
	}
	if len(e.movidos["INBOX"]) != 3 || len(e.movidos["Projetos"]) != 1 || !e.fechado {
		t.Fatalf("movidos: %v fechado=%v", e.movidos, e.fechado)
	}
	var rem, desc int
	db.QueryRow(`SELECT COUNT(*) FROM email WHERE removido = 1`).Scan(&rem)
	db.QueryRow(`SELECT COUNT(*) FROM item WHERE estado = 'descartado'`).Scan(&desc)
	var ev int
	db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'email_lixeira'`).Scan(&ev)
	if rem != 4 || desc != 3 || ev != 4 {
		t.Fatalf("depois: removidos %d, descartados %d, eventos %d", rem, desc, ev)
	}
	// Repetir não move de novo (os itens já saíram da fila e as mensagens já foram).
	e2 := &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}}
	usarEscritor(t, e2)
	if _, err := moverItensConfirmados(context.Background(), db, nil, []int64{a}); err == nil || len(e2.movidos) != 0 {
		t.Fatalf("segunda vez devia recusar sem mover: %v %v", err, e2.movidos)
	}
}

func TestLixeiraRecusas(t *testing.T) {
	db := bancoLixeira(t)
	a := novoEmail(t, db, "INBOX", 7, 11)
	// Desligada por padrão.
	dados.GravarConfig(db, map[string]string{"imap.lixeira_ativa": "false"})
	e := &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}}
	usarEscritor(t, e)
	if _, err := moverItensConfirmados(context.Background(), db, nil, []int64{a}); err == nil || len(e.selecionadas) != 0 {
		t.Fatalf("desligada: %v", err)
	}
	dados.GravarConfig(db, map[string]string{"imap.lixeira_ativa": "true"})
	// Servidor sem MOVE: nada é movido, e a biblioteca nunca recebe o pedido.
	e = &escritorFalso{move: false, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}}
	usarEscritor(t, e)
	if _, err := moverItensConfirmados(context.Background(), db, nil, []int64{a}); err == nil || len(e.selecionadas) != 0 || len(e.movidos) != 0 {
		t.Fatalf("sem MOVE: %v", err)
	}
	// Sem lixeira conhecida.
	e = &escritorFalso{move: true, erroLixeira: fmt.Errorf("o servidor não indica qual é a lixeira"), uidvalidity: map[string]uint32{"INBOX": 7}}
	usarEscritor(t, e)
	if _, err := moverItensConfirmados(context.Background(), db, nil, []int64{a}); err == nil || len(e.movidos) != 0 {
		t.Fatalf("sem lixeira: %v", err)
	}
	// UIDVALIDITY mudou: recusa a pasta inteira, nada é movido, o item continua.
	e = &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 999}}
	usarEscritor(t, e)
	res, err := moverItensConfirmados(context.Background(), db, nil, []int64{a})
	if err != nil || res.Movidos != 0 || len(res.Falhas) != 1 || len(e.movidos) != 0 {
		t.Fatalf("UIDVALIDITY: %+v %v", res, err)
	}
	var estado string
	db.QueryRow(`SELECT estado FROM item WHERE id = ?`, a).Scan(&estado)
	if estado != "novo" {
		t.Fatalf("o item não pode sair da fila sem a mensagem ter sido movida: %s", estado)
	}
	// Erro do servidor ao mover: nada é marcado.
	e = &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7}, erroMover: fmt.Errorf("NO quota")}
	usarEscritor(t, e)
	res, _ = moverItensConfirmados(context.Background(), db, nil, []int64{a})
	var rem int
	db.QueryRow(`SELECT COUNT(*) FROM email WHERE removido = 1`).Scan(&rem)
	if res.Movidos != 0 || rem != 0 || len(res.Falhas) != 1 {
		t.Fatalf("erro ao mover: %+v removidos %d", res, rem)
	}
}

func TestLixeiraLimiteTiposEJaNaLixeira(t *testing.T) {
	db := bancoLixeira(t)
	var ids []int64
	for i := 0; i < MaxLote+1; i++ {
		ids = append(ids, novoEmail(t, db, "INBOX", 7, 1000+i))
	}
	e := &escritorFalso{move: true, lixeira: "Trash", uidvalidity: map[string]uint32{"INBOX": 7, "Trash": 1}}
	usarEscritor(t, e)
	if _, err := moverItensConfirmados(context.Background(), db, nil, ids); err == nil || len(e.selecionadas) != 0 {
		t.Fatalf("mais de %d mensagens: %v", MaxLote, err)
	}
	// Chamado não é e-mail: ignorado. Mensagem que já está na lixeira: ignorada.
	db.Exec(`INSERT INTO item(tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em) VALUES ('chamado','manual','z','Chamado','novo','x','x','x','x')`)
	var chamado int64
	db.QueryRow(`SELECT id FROM item WHERE tipo = 'chamado'`).Scan(&chamado)
	naLixeira := novoEmail(t, db, "Trash", 1, 5)
	um := ids[0]
	res, err := moverItensConfirmados(context.Background(), db, nil, []int64{um, chamado, naLixeira})
	if err != nil || res.Movidos != 1 || res.Ignorados != 2 {
		t.Fatalf("resultado: %+v %v", res, err)
	}
	if len(e.movidos["Trash"]) != 0 || len(e.movidos["INBOX"]) != 1 {
		t.Fatalf("movidos: %v", e.movidos)
	}
}

func TestTestarLixeiraNaoMoveNada(t *testing.T) {
	db := bancoLixeira(t)
	e := &escritorFalso{move: true, lixeira: "Lixeira"}
	usarEscritor(t, e)
	d, err := TestarLixeira(db)
	if err != nil || d != "Lixeira" || len(e.movidos) != 0 || len(e.selecionadas) != 0 || !e.fechado {
		t.Fatalf("testar: %q %v", d, err)
	}
	e = &escritorFalso{move: false}
	usarEscritor(t, e)
	if _, err := TestarLixeira(db); err == nil {
		t.Fatal("sem MOVE o teste devia avisar")
	}
}

func moverItensConfirmados(ctx context.Context, db *sql.DB, log *slog.Logger, ids []int64) (*Resultado, error) {
	lote, err := PrepararLote(db, ids)
	if err != nil {
		return nil, err
	}
	return MoverItens(ctx, db, log, ids, lote.Assinatura())
}

func TestLixeiraConfereLoteNovamenteAntesDaConexao(t *testing.T) {
	db := bancoLixeira(t)
	id := novoEmail(t, db, "INBOX", 7, 10)
	lote, err := PrepararLote(db, []int64{id})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`UPDATE email SET uid=11`)
	antiga := abrirEscritor
	defer func() { abrirEscritor = antiga }()
	abriu := false
	abrirEscritor = func(map[string]string) (Escritor, error) {
		abriu = true
		return nil, fmt.Errorf("não deveria conectar")
	}
	if _, err := MoverItens(context.Background(), db, nil, []int64{id}, lote.Assinatura()); err == nil || abriu {
		t.Fatalf("lote mudou: erro=%v abriu=%t", err, abriu)
	}
}
