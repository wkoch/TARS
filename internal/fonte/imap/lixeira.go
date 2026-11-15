package imap

// Movimentos autorizados pela regra 2 do AGENTS.md: lixeira, arquivo e spam.
//
// Move apenas as mensagens aprovadas pelo dono, numa conexão própria
// (nunca a da sincronização). Arquivar acrescenta Seen em arquivo.go antes do MOVE.
// Sem expurgo, cópia, criação ou renomeação de pastas.
// Se o servidor não oferece MOVE, o lote é recusado: a biblioteca tem um plano B que usaria
// cópia, marca e expurgo, e ele nunca pode rodar aqui.

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	gimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"tars/internal/dados"
	"tars/internal/itens"
	"tars/internal/segredo"
)

// MaxLote é o máximo de mensagens movidas de uma vez.
const MaxLote = 50

// Pasta padrão do Expresso, confirmada pelo dono no servidor em 14/11/2026.
const pastaLixeiraPadrao = "INBOX/Lixeira"

// Escritor é a conexão de escrita, aberta só durante o lote.
type Escritor interface {
	TemMove() (bool, error)
	PastaLixeira(nomeConfigurado string) (string, error)
	SelecionarParaMover(pasta string) (uidValidity uint32, err error)
	Mover(uids []uint32, destino string) (Movidos, error)
	Fechar() error
}

// Movidos é o que o servidor informou sobre um MOVE (COPYUID, com UIDPLUS):
// a UIDVALIDITY do destino e o UID novo de cada mensagem. Vazio quando o
// servidor não informa; aí o desfazer não é oferecido.
type Movidos struct {
	UIDValidity uint32
	Novos       map[uint32]uint32 // UID na origem → UID no destino
}

// abrirEscritor abre a conexão de escrita; os testes a trocam por uma falsa.
var abrirEscritor = func(cfg map[string]string) (Escritor, error) {
	senha, err := lerSenha(cfg["imap.usuario"])
	if err != nil {
		return nil, err
	}
	if senha == "" {
		return nil, fmt.Errorf("sem senha no cofre; salve a senha em Configuração → E-mail")
	}
	cl, err := discar(cfg, senha)
	if err != nil {
		return nil, err
	}
	return &escritorReal{cl: cl}, nil
}

type escritorReal struct{ cl *clienteReal }

func (e *escritorReal) TemMove() (bool, error) {
	caps, err := e.cl.c.Capability().Wait()
	if err != nil {
		return false, err
	}
	return caps.Has(gimap.CapMove) || caps.Has(gimap.CapIMAP4rev2), nil
}

func (e *escritorReal) PastaLixeira(nome string) (string, error) {
	lista, err := e.cl.c.List("", "*", &gimap.ListOptions{}).Collect()
	if err != nil {
		return "", fmt.Errorf("listar pastas: %w", err)
	}
	return escolherPastaLixeira(lista, nome)
}

func escolherPastaLixeira(lista []*gimap.ListData, nome string) (string, error) {
	for _, m := range lista {
		for _, a := range m.Attrs {
			if a == gimap.MailboxAttrTrash {
				return m.Mailbox, nil
			}
		}
	}
	if nome == "" {
		nome = pastaLixeiraPadrao
	}
	for _, m := range lista {
		if m.Mailbox == nome {
			return m.Mailbox, nil
		}
	}
	return "", fmt.Errorf("a pasta %q não existe no servidor; informe o nome da lixeira em Configuração → E-mail", nome)
}

func (e *escritorReal) SelecionarParaMover(pasta string) (uint32, error) {
	d, err := e.cl.c.Select(pasta, &gimap.SelectOptions{ReadOnly: false}).Wait()
	if err != nil {
		return 0, fmt.Errorf("selecionar %s: %w", pasta, err)
	}
	return d.UIDValidity, nil
}

func (e *escritorReal) Mover(uids []uint32, destino string) (Movidos, error) {
	var set gimap.UIDSet
	for _, u := range uids {
		set.AddNum(gimap.UID(u))
	}
	d, err := e.cl.c.Move(set, destino).Wait()
	if err != nil {
		return Movidos{}, fmt.Errorf("mover: %w", err)
	}
	return movidosDe(d), nil
}

// movidosDe casa origem e destino na ordem do COPYUID (RFC 4315).
func movidosDe(d *imapclient.MoveData) Movidos {
	if d == nil || d.SourceUIDs == nil || d.DestUIDs == nil {
		return Movidos{}
	}
	orig, ok1 := d.SourceUIDs.(gimap.UIDSet)
	dest, ok2 := d.DestUIDs.(gimap.UIDSet)
	if !ok1 || !ok2 {
		return Movidos{}
	}
	o, ok1 := orig.Nums()
	n, ok2 := dest.Nums()
	if !ok1 || !ok2 || len(o) != len(n) || len(o) == 0 {
		return Movidos{}
	}
	m := Movidos{UIDValidity: d.UIDValidity, Novos: map[uint32]uint32{}}
	for i := range o {
		m.Novos[uint32(o[i])] = uint32(n[i])
	}
	return m
}

func (e *escritorReal) Fechar() error { return e.cl.Fechar() }

// Resultado resume um lote.
type Resultado struct {
	Destino   string
	Movidos   int
	Itens     int
	Ignorados int
	Falhas    []string
	// Operacoes são os registros que podem ser desfeitos (o servidor informou
	// para onde cada mensagem foi).
	Operacoes []int64
}

type msgAlvo struct {
	EmailID, ItemID int64
	Pasta           string
	UIDValidity     uint32
	UID             uint32
}

// Ativa diz se o dono liberou o uso da lixeira (desligado por padrão).
func Ativa(cfg map[string]string) bool { return cfg["imap.lixeira_ativa"] == "true" }

// TestarLixeira confere, sem mover nada, se o servidor oferece MOVE e qual é a lixeira.
func TestarLixeira(db *sql.DB) (string, error) {
	cfg, err := dados.ObterConfig(db)
	if err != nil {
		return "", err
	}
	e, err := abrirEscritor(cfg)
	if err != nil {
		return "", err
	}
	defer e.Fechar()
	ok, err := e.TemMove()
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("o servidor não oferece o comando MOVE; o TARS não move e-mails sem ele")
	}
	destino, err := e.PastaLixeira(strings.TrimSpace(cfg["imap.lixeira"]))
	if err != nil {
		return "", err
	}
	return destino, nil
}

// MoverItens move para a lixeira todas as mensagens ainda na caixa dos itens indicados.
// Só e-mails e notas por e-mail; no máximo MaxLote mensagens; para na primeira recusa do servidor.
func MoverItens(ctx context.Context, db *sql.DB, log *slog.Logger, itemIDs []int64, assinatura string) (*Resultado, error) {
	return moverItens(ctx, db, log, itemIDs, assinatura, "lixeira")
}

var movimentacaoMu sync.Mutex

func moverItens(ctx context.Context, db *sql.DB, log *slog.Logger, itemIDs []int64, assinatura, acao string) (*Resultado, error) {
	movimentacaoMu.Lock()
	defer movimentacaoMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg, err := dados.ObterConfig(db)
	if err != nil {
		return nil, err
	}
	if !Ativa(cfg) {
		return nil, fmt.Errorf("as ações de e-mail estão desligadas em Configuração → E-mail")
	}
	if err := ReconciliarLixeira(db); err != nil {
		return nil, err
	}
	var pendentes int
	if err := db.QueryRow(`SELECT COUNT(*) FROM lixeira_operacao WHERE estado IN ('preparada','movida')`).Scan(&pendentes); err != nil {
		return nil, err
	}
	if pendentes > 0 {
		return nil, fmt.Errorf("há operação de lixeira com resultado incerto; confira o Expresso antes de outro lote")
	}
	alvos, ignorados, err := alvosDe(db, itemIDs)
	if err != nil {
		return nil, err
	}
	if len(alvos) == 0 {
		return &Resultado{Ignorados: ignorados}, fmt.Errorf("nenhuma mensagem dos itens marcados está na caixa")
	}
	if assinatura == "" || subtle.ConstantTimeCompare([]byte(assinatura), []byte(assinaturaAlvos(alvos))) != 1 {
		return nil, fmt.Errorf("o lote mudou desde a confirmação; revise os e-mails e confirme de novo")
	}
	if len(alvos) > MaxLote {
		return nil, fmt.Errorf("são %d mensagens; o máximo por vez é %d", len(alvos), MaxLote)
	}
	e, err := abrirEscritor(cfg)
	if err != nil {
		return nil, err
	}
	defer e.Fechar()
	ok, err := e.TemMove()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("o servidor não oferece o comando MOVE; nada foi movido")
	}
	var destino string
	var organizador organizadorEmail
	if acao == "lixeira" {
		destino, err = e.PastaLixeira(strings.TrimSpace(cfg["imap.lixeira"]))
	} else {
		var ok bool
		organizador, ok = e.(organizadorEmail)
		if !ok {
			return nil, fmt.Errorf("conexão não permite organizar e-mails")
		}
		chave := "imap.arquivo"
		if acao == "spam" {
			chave = "imap.spam"
		}
		destino, err = organizador.PastaOrganizacao(acao, cfg[chave])
	}
	if err != nil {
		return nil, err
	}
	res := &Resultado{Destino: destino, Ignorados: ignorados}
	porPasta := map[string][]msgAlvo{}
	var ordem []string
	for _, a := range alvos {
		if _, ok := porPasta[a.Pasta]; !ok {
			ordem = append(ordem, a.Pasta)
		}
		porPasta[a.Pasta] = append(porPasta[a.Pasta], a)
	}
	for _, pasta := range ordem {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		msgs := porPasta[pasta]
		if pasta == destino {
			res.Ignorados += len(msgs)
			continue
		}
		uv, err := e.SelecionarParaMover(pasta)
		if err != nil {
			res.Falhas = append(res.Falhas, err.Error())
			continue
		}
		var uids []uint32
		for _, m := range msgs {
			if m.UIDValidity != uv {
				res.Falhas = append(res.Falhas, fmt.Sprintf("%s: a numeração da caixa mudou (UIDVALIDITY); sincronize e tente de novo", pasta))
				uids = nil
				break
			}
			uids = append(uids, m.UID)
		}
		if len(uids) == 0 {
			continue
		}
		alvoJSON, err := json.Marshal(msgs)
		if err != nil {
			return res, err
		}
		registro, err := db.Exec(`INSERT INTO lixeira_operacao(alvos,destino,estado,criado_em,acao) VALUES (?,?,'preparada',?,?)`, string(alvoJSON), destino, dados.Agora(), acao)
		if err != nil {
			return res, fmt.Errorf("registrar intenção: %w", err)
		}
		opID, err := registro.LastInsertId()
		if err != nil {
			return res, err
		}
		if acao == "arquivar" {
			if err := organizador.MarcarLidos(uids); err != nil {
				res.Falhas = append(res.Falhas, "Não foi possível confirmar a marcação como lido. Confira o Expresso antes de repetir. "+err.Error())
				return res, nil
			}
			if _, err := db.Exec(`UPDATE lixeira_operacao SET lido=1 WHERE id=?`, opID); err != nil {
				return res, fmt.Errorf("mensagens marcadas como lidas; registro local incompleto: %w", err)
			}
		}
		mv, err := e.Mover(uids, destino)
		if err != nil {
			mensagem := "Resultado do MOVE incerto; confira o Expresso. "
			if acao == "arquivar" {
				mensagem = "Mensagens marcadas como lidas. " + mensagem
			}
			res.Falhas = append(res.Falhas, mensagem+err.Error())
			return res, nil
		}
		volta := voltaDe(msgs, mv)
		if _, err := db.Exec(`UPDATE lixeira_operacao SET estado='movida', volta=? WHERE id=?`, volta, opID); err != nil {
			res.Falhas = append(res.Falhas, "Servidor alterado; registro local incompleto. Confira o Expresso antes de repetir.")
			return res, err
		}
		n, err := registrarMovidas(db, opID, msgs, destino)
		if err != nil {
			res.Falhas = append(res.Falhas, "Servidor alterado; registro local incompleto. A próxima reconciliação apenas completa o banco, sem repetir MOVE.")
			return res, err
		}
		res.Movidos += len(msgs)
		res.Itens += n
		if volta != "" {
			res.Operacoes = append(res.Operacoes, opID)
		}
	}
	if log != nil {
		log.Info("lixeira", "movidos", res.Movidos, "itens", res.Itens, "destino", destino, "falhas", len(res.Falhas))
	}
	return res, nil
}

// ReconciliarLixeira conclui apenas registros de MOVE com sucesso confirmado.
// Uma intenção interrompida antes da confirmação exige conferência do dono.
func ReconciliarLixeira(db *sql.DB) error {
	rows, err := db.Query(`SELECT id,alvos,destino FROM lixeira_operacao WHERE estado='movida' ORDER BY id`)
	if err != nil {
		return err
	}
	type registro struct {
		id             int64
		alvos, destino string
	}
	var registros []registro
	for rows.Next() {
		var r registro
		if err := rows.Scan(&r.id, &r.alvos, &r.destino); err != nil {
			rows.Close()
			return err
		}
		registros = append(registros, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, r := range registros {
		var alvos []msgAlvo
		if err := json.Unmarshal([]byte(r.alvos), &alvos); err != nil {
			return err
		}
		if _, err := registrarMovidas(db, r.id, alvos, r.destino); err != nil {
			return err
		}
	}
	return nil
}
func registrarMovidas(db *sql.DB, opID int64, msgs []msgAlvo, destino string) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var estadoOp, acao string
	var lido bool
	if err := tx.QueryRow(`SELECT estado,acao,lido FROM lixeira_operacao WHERE id=?`, opID).Scan(&estadoOp, &acao, &lido); err != nil {
		return 0, err
	}
	if estadoOp == "concluida" {
		return 0, nil
	}
	if estadoOp != "movida" {
		return 0, fmt.Errorf("MOVE sem confirmação")
	}
	tipoEvento, estadoItem := "email_lixeira", "descartado"
	switch acao {
	case "arquivar":
		tipoEvento, estadoItem = "email_arquivado", "concluido"
	case "spam":
		tipoEvento = "email_spam"
	case "lixeira":
	default:
		return 0, fmt.Errorf("ação persistida inválida")
	}
	tocados := map[int64]bool{}
	for _, m := range msgs {
		if _, err := tx.Exec(`UPDATE email SET removido=1 WHERE id=?`, m.EmailID); err != nil {
			return 0, err
		}
		b, _ := json.Marshal(map[string]any{"pasta": m.Pasta, "uid": m.UID, "destino": destino})
		if lido {
			var flags string
			if err := tx.QueryRow(`SELECT flags FROM email WHERE id=?`, m.EmailID).Scan(&flags); err != nil {
				return 0, err
			}
			novas := flagsComLido(flags)
			if novas != flags {
				if _, err := tx.Exec(`UPDATE email SET flags=? WHERE id=?`, novas, m.EmailID); err != nil {
					return 0, err
				}
				if err := dados.RegistrarEvento(tx, "email_lido", &m.ItemID, nil, flags, novas, "usuario", string(b)); err != nil {
					return 0, err
				}
			}
		}
		if err := dados.RegistrarEvento(tx, tipoEvento, &m.ItemID, nil, m.Pasta, destino, "usuario", string(b)); err != nil {
			return 0, err
		}
		tocados[m.ItemID] = true
	}
	n := 0
	for id := range tocados {
		var restantes int
		var estado string
		if err := tx.QueryRow(`SELECT COUNT(*) FROM item_email ie JOIN email e ON e.id=ie.email_id WHERE ie.item_id=? AND e.removido=0`, id).Scan(&restantes); err != nil {
			return 0, err
		}
		if err := tx.QueryRow(`SELECT estado FROM item WHERE id=?`, id).Scan(&estado); err != nil {
			return 0, err
		}
		if restantes == 0 && itens.Aberto(estado) {
			if err := itens.MudarEstado_tx(tx, db, id, estadoItem, "usuario", fmt.Sprintf(`{"motivo":%q}`, acao), "", ""); err != nil {
				return 0, err
			}
			n++
		}
	}
	if _, err := tx.Exec(`UPDATE lixeira_operacao SET estado='concluida' WHERE id=?`, opID); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// alvosDe lista as mensagens ainda na caixa dos itens abertos indicados (só e-mail e nota).
func alvosDe(db *sql.DB, itemIDs []int64) ([]msgAlvo, int, error) {
	var out []msgAlvo
	ignorados := 0
	for _, id := range itemIDs {
		var tipo, estado string
		err := db.QueryRow(`SELECT tipo, estado FROM item WHERE id = ?`, id).Scan(&tipo, &estado)
		if err == sql.ErrNoRows {
			ignorados++
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if estado == "no_foco" {
			return nil, 0, fmt.Errorf("item no foco; resolva ou troque a escolha antes de mover para a lixeira")
		}
		if (tipo != "email" && tipo != "nota") || !itens.Aberto(estado) {
			ignorados++
			continue
		}
		rows, err := db.Query(`SELECT e.id, e.pasta, e.uidvalidity, e.uid FROM email e JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = ? AND e.removido = 0`, id)
		if err != nil {
			return nil, 0, err
		}
		achou := false
		for rows.Next() {
			var m msgAlvo
			m.ItemID = id
			if err := rows.Scan(&m.EmailID, &m.Pasta, &m.UIDValidity, &m.UID); err != nil {
				rows.Close()
				return nil, 0, err
			}
			out = append(out, m)
			achou = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		rows.Close()
		if !achou {
			ignorados++
		}
	}
	return out, ignorados, nil
}

var _ = segredo.Servico

// LoteLixeira fixa as mensagens vistas na confirmação. Nunca resolve novos UIDs na execução.
type LoteLixeira struct{ Alvos []msgAlvo }

func PrepararLote(db *sql.DB, ids []int64) (*LoteLixeira, error) {
	alvos, _, err := alvosDe(db, ids)
	if err != nil {
		return nil, err
	}
	return &LoteLixeira{Alvos: alvos}, nil
}
func (l *LoteLixeira) Assinatura() string { return assinaturaAlvos(l.Alvos) }
func assinaturaAlvos(alvos []msgAlvo) string {
	ordenados := append([]msgAlvo(nil), alvos...)
	sort.Slice(ordenados, func(i, j int) bool {
		if ordenados[i].EmailID == ordenados[j].EmailID {
			return ordenados[i].ItemID < ordenados[j].ItemID
		}
		return ordenados[i].EmailID < ordenados[j].EmailID
	})
	b, _ := json.Marshal(ordenados)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// OperacaoLixeira é uma intenção incompleta. A conferência é do dono no Expresso.
type OperacaoLixeira struct {
	ID              int64
	Destino, Estado string
	Mensagens       int
}

func OperacoesLixeira(db *sql.DB) ([]OperacaoLixeira, error) {
	rows, err := db.Query(`SELECT id,destino,estado,alvos FROM lixeira_operacao WHERE estado IN ('preparada','movida') ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OperacaoLixeira
	for rows.Next() {
		var o OperacaoLixeira
		var b string
		if err := rows.Scan(&o.ID, &o.Destino, &o.Estado, &b); err != nil {
			return nil, err
		}
		var ms []msgAlvo
		if err := json.Unmarshal([]byte(b), &ms); err != nil {
			return nil, err
		}
		o.Mensagens = len(ms)
		out = append(out, o)
	}
	return out, rows.Err()
}

// ConfirmarResultadoLixeira só altera o banco após a conferência explícita do dono.
func ConfirmarResultadoLixeira(db *sql.DB, id int64, movida bool, contagem int) error {
	var b, estado string
	if err := db.QueryRow(`SELECT alvos,estado FROM lixeira_operacao WHERE id=?`, id).Scan(&b, &estado); err != nil {
		return err
	}
	if estado != "preparada" {
		return fmt.Errorf("operação não está aguardando conferência")
	}
	var alvos []msgAlvo
	if err := json.Unmarshal([]byte(b), &alvos); err != nil {
		return err
	}
	if contagem != len(alvos) {
		return fmt.Errorf("confira a contagem das mensagens")
	}
	novo := "cancelada"
	if movida {
		novo = "movida"
	}
	res, err := db.Exec(`UPDATE lixeira_operacao SET estado=? WHERE id=? AND estado='preparada'`, novo, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("operação já conferida")
	}
	if movida {
		return ReconciliarLixeira(db)
	}
	return nil
}

// voltaOp guarda, por mensagem, o UID que ela ganhou no destino do MOVE.
type voltaOp struct {
	UIDValidity uint32            `json:"uidvalidity"`
	UIDs        map[string]uint32 `json:"uids"` // id do e-mail → UID no destino
}

// voltaDe só devolve algo quando o servidor informou o destino de todas.
func voltaDe(msgs []msgAlvo, mv Movidos) string {
	if mv.UIDValidity == 0 || len(mv.Novos) == 0 {
		return ""
	}
	v := voltaOp{UIDValidity: mv.UIDValidity, UIDs: map[string]uint32{}}
	for _, m := range msgs {
		n, ok := mv.Novos[m.UID]
		if !ok {
			return ""
		}
		v.UIDs[strconv.FormatInt(m.EmailID, 10)] = n
	}
	b, _ := json.Marshal(v)
	return string(b)
}

type opDesfazer struct {
	id                    int64
	destino, acao, criado string
	alvos                 []msgAlvo
	volta                 voltaOp
}

// DesfazerMovimento devolve à pasta de origem as mensagens de operações
// recentes (decisão do dono em 15/11/2026). Só operações concluídas há menos
// de itens.JanelaDesfazer, ainda não desfeitas e com o UID de destino de cada
// mensagem guardado. O destino do MOVE é sempre a pasta de onde a mensagem
// saiu, registrada na operação. O \Seen acrescentado ao arquivar continua:
// nenhuma flag é retirada.
func DesfazerMovimento(ctx context.Context, db *sql.DB, log *slog.Logger, ops []int64) (*Resultado, error) {
	movimentacaoMu.Lock()
	defer movimentacaoMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg, err := dados.ObterConfig(db)
	if err != nil {
		return nil, err
	}
	if !Ativa(cfg) {
		return nil, fmt.Errorf("as ações de e-mail estão desligadas em Configuração → E-mail")
	}
	var lista []opDesfazer
	for _, id := range ops {
		var o opDesfazer
		var alvos, volta, estado string
		var desfeita int
		o.id = id
		err := db.QueryRow(`SELECT destino, acao, criado_em, alvos, volta, estado, desfeita FROM lixeira_operacao WHERE id=?`, id).
			Scan(&o.destino, &o.acao, &o.criado, &alvos, &volta, &estado, &desfeita)
		if err != nil {
			return nil, fmt.Errorf("ação de e-mail não encontrada")
		}
		if estado != "concluida" || desfeita == 1 || volta == "" {
			return nil, fmt.Errorf("essa ação de e-mail não pode mais ser desfeita")
		}
		quando, err := time.Parse(time.RFC3339, o.criado)
		if err != nil || time.Since(quando) > itens.JanelaDesfazer {
			return nil, fmt.Errorf("passou o tempo de desfazer")
		}
		if json.Unmarshal([]byte(alvos), &o.alvos) != nil || json.Unmarshal([]byte(volta), &o.volta) != nil || len(o.alvos) == 0 {
			return nil, fmt.Errorf("registro da ação incompleto")
		}
		for _, a := range o.alvos {
			if _, ok := o.volta.UIDs[strconv.FormatInt(a.EmailID, 10)]; !ok || a.Pasta != o.alvos[0].Pasta {
				return nil, fmt.Errorf("registro da ação incompleto")
			}
		}
		lista = append(lista, o)
	}
	if len(lista) == 0 {
		return nil, fmt.Errorf("nada para desfazer")
	}
	e, err := abrirEscritor(cfg)
	if err != nil {
		return nil, err
	}
	defer e.Fechar()
	ok, err := e.TemMove()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("o servidor não oferece o comando MOVE; nada foi movido")
	}
	res := &Resultado{}
	for _, o := range lista {
		pastaOrigem := o.alvos[0].Pasta
		res.Destino = pastaOrigem
		uv, err := e.SelecionarParaMover(o.destino)
		if err != nil {
			res.Falhas = append(res.Falhas, err.Error())
			continue
		}
		if uv != o.volta.UIDValidity {
			res.Falhas = append(res.Falhas, fmt.Sprintf("%s: a numeração da pasta mudou; devolva a mensagem pelo Expresso", o.destino))
			continue
		}
		uids := make([]uint32, 0, len(o.alvos))
		for _, a := range o.alvos {
			uids = append(uids, o.volta.UIDs[strconv.FormatInt(a.EmailID, 10)])
		}
		marca, err := db.Exec(`UPDATE lixeira_operacao SET desfeita=1 WHERE id=? AND desfeita=0`, o.id)
		if err != nil {
			return res, err
		}
		if n, _ := marca.RowsAffected(); n != 1 {
			continue
		}
		mv, err := e.Mover(uids, pastaOrigem)
		if err != nil {
			res.Falhas = append(res.Falhas, "Resultado da devolução incerto; confira o Expresso. "+err.Error())
			return res, nil
		}
		n, aviso, err := registrarDevolvidas(db, o, uids, mv)
		if err != nil {
			res.Falhas = append(res.Falhas, "Mensagens devolvidas; registro local incompleto. A próxima sincronização traz a conversa de volta.")
			return res, err
		}
		if aviso != "" {
			res.Falhas = append(res.Falhas, aviso)
		}
		res.Movidos += len(o.alvos)
		res.Itens += n
	}
	if log != nil {
		log.Info("desfazer e-mail", "devolvidos", res.Movidos, "itens", res.Itens, "falhas", len(res.Falhas))
	}
	return res, nil
}

// registrarDevolvidas reabre os e-mails com o UID novo na pasta de origem e
// desfaz a mudança de estado que a ação provocou no item.
func registrarDevolvidas(db *sql.DB, o opDesfazer, uidsDestino []uint32, mv Movidos) (int, string, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback()
	aviso := ""
	tocados := map[int64]bool{}
	for i, a := range o.alvos {
		novo, ok := mv.Novos[uidsDestino[i]]
		b, _ := json.Marshal(map[string]any{"pasta": a.Pasta, "de": o.destino, "op": o.id})
		if !ok || mv.UIDValidity == 0 {
			// Sem o número novo, a sincronização traz a mensagem como nova.
			aviso = "O servidor não informou o novo número da mensagem; ela volta na próxima sincronização."
		} else if _, err := tx.Exec(`UPDATE email SET uidvalidity=?, uid=?, removido=0 WHERE id=?`, mv.UIDValidity, novo, a.EmailID); err != nil {
			return 0, "", err
		}
		if err := dados.RegistrarEvento(tx, "email_devolvido", &a.ItemID, nil, o.destino, a.Pasta, "usuario", string(b)); err != nil {
			return 0, "", err
		}
		tocados[a.ItemID] = true
	}
	n := 0
	for id := range tocados {
		var ev int64
		var origem, dadosEv, em string
		err := tx.QueryRow(`SELECT id, origem, dados, em FROM evento WHERE item_id=? AND tipo='estado' ORDER BY id DESC LIMIT 1`, id).Scan(&ev, &origem, &dadosEv, &em)
		if err != nil || origem != "usuario" || em < o.criado {
			continue
		}
		var info map[string]any
		if json.Unmarshal([]byte(dadosEv), &info) != nil || info["motivo"] != o.acao {
			continue
		}
		if err := itens.DesfazerTx(tx, db, id, ev); err == nil {
			n++
		}
	}
	return n, aviso, tx.Commit()
}
