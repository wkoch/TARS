package imap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

const tamanhoMaxCorpo = 5 * 1024 * 1024

type Sincronizador struct {
	db        *sql.DB
	log       *slog.Logger
	mu        sync.Mutex
	conexaoMu sync.Mutex
	ativa     conexao
	cancelada bool
	discar    func(cfg map[string]string, senha string) (conexao, error)
}

func Novo(db *sql.DB, log *slog.Logger) *Sincronizador {
	if log == nil {
		log = slog.Default()
	}
	return &Sincronizador{db: db, log: log, discar: func(cfg map[string]string, senha string) (conexao, error) {
		return discar(cfg, senha)
	}}
}

func (s *Sincronizador) SincronizarAgora() error {
	return s.sincronizar(false)
}

// ConferirJanela também procura lacunas dentro do período configurado, inclusive
// ao ampliar os dias de leitura. O agendamento normal continua incremental.
func (s *Sincronizador) ConferirJanela() error {
	return s.sincronizar(true)
}

func (s *Sincronizador) sincronizar(conferirJanela bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conexaoMu.Lock()
	cancelada := s.cancelada
	s.conexaoMu.Unlock()
	if cancelada {
		return context.Canceled
	}
	cfg, err := dados.ObterConfig(s.db)
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg["imap.usuario"]) == "" {
		return s.falhar("configure o e-mail", fmt.Errorf("sem usuário"))
	}
	usuario := cfg["imap.usuario"]
	senha, err := lerSenha(usuario)
	if err != nil {
		return s.falhar("erro no cofre", err)
	}
	if senha == "" {
		return s.falhar("configure o e-mail", fmt.Errorf("sem senha no cofre"))
	}
	dial, err := s.discar(cfg, senha)
	if err != nil {
		return s.falhar("falha de conexão", err)
	}
	s.conexaoMu.Lock()
	if s.cancelada {
		s.conexaoMu.Unlock()
		dial.Fechar()
		return context.Canceled
	}
	s.ativa = dial
	s.conexaoMu.Unlock()
	defer func() { s.conexaoMu.Lock(); s.ativa = nil; s.conexaoMu.Unlock(); dial.Fechar() }()
	totalNovos := 0
	var falhas []error
	pastas := dividirPastas(cfg["imap.pastas"])
	if env := strings.TrimSpace(cfg["imap.enviados"]); env != "" {
		pastas = append(pastas, env)
	}
	for _, pasta := range pastas {
		novos, err := s.sincronizarPasta(dial, cfg, pasta, conferirJanela)
		if err != nil {
			s.log.Error("sincronizar pasta", "pasta", pasta, "erro", err)
			falhas = append(falhas, fmt.Errorf("%s: %w", pasta, err))
			continue
		}
		if env := strings.TrimSpace(cfg["imap.enviados"]); env != "" && pasta == env {
			if novos > 0 {
				// Respostas já guardadas podem ter passado a responder a um e-mail do dono.
				if err := itens.Novo(s.db).RecalcularTodos(); err != nil {
					s.log.Error("recalcular após enviados", "erro", err)
				}
			}
			continue
		}
		totalNovos += novos
	}
	if len(falhas) > 0 {
		return s.falhar("sincronização incompleta", errors.Join(falhas...))
	}
	return s.ok(totalNovos)
}

func dividirPastas(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{"INBOX"}
	}
	return out
}

func (s *Sincronizador) falhar(msg string, err error) error {
	agora := dados.Agora()
	_, _ = s.db.Exec(`UPDATE fonte SET ultimo_erro = ?, ultimo_erro_em = ? WHERE id = 'imap'`, msg+": "+err.Error(), agora)
	return fmt.Errorf("%s: %w", msg, err)
}

func (s *Sincronizador) ok(novos int) error {
	agora := dados.Agora()
	_, err := s.db.Exec(`UPDATE fonte SET ultima_sync = ?, ultimo_erro = NULL, ultimo_erro_em = NULL WHERE id = 'imap'`, agora)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := dados.RegistrarEvento(tx, "sync_ok", nil, nil, "", "", "imap", fmt.Sprintf(`{"novos":%d}`, novos)); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

type conexao interface {
	Selecionar(pasta string) (uidValidity uint32, err error)
	BuscarNovos(pasta string, desde time.Time, aposUID uint32) ([]uint32, error)
	BuscarTodos(pasta string) ([]uint32, error)
	BuscarMetadados(uids []uint32) ([]metaMsg, error)
	BuscarCorpo(pasta string, uid, tamanho uint32) ([]byte, error)
	BuscarFlags(uids []uint32) (map[uint32]string, error)
	Fechar() error
}

type metaMsg struct {
	UID          uint32
	Flags        string
	InternalDate time.Time
	Tamanho      uint32
}

func (s *Sincronizador) sincronizarPasta(dial conexao, cfg map[string]string, pasta string, conferirJanela bool) (novos int, err error) {
	uidValidity, err := dial.Selecionar(pasta)
	if err != nil {
		return 0, err
	}
	var ultimoUID, guardadoValidity uint32
	err = s.db.QueryRow(`SELECT uidvalidity, ultimo_uid FROM imap_estado WHERE pasta = ?`, pasta).Scan(&guardadoValidity, &ultimoUID)
	if err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	inicial := err == sql.ErrNoRows || guardadoValidity != uidValidity
	if inicial {
		ultimoUID = 0
	}
	var desde time.Time
	if inicial || conferirJanela {
		dias := 30
		fmt.Sscanf(cfg["imap.dias_iniciais"], "%d", &dias)
		desde = time.Now().AddDate(0, 0, -dias)
	}
	buscaDesde := time.Time{}
	if inicial {
		buscaDesde = desde
	}
	uids, err := dial.BuscarNovos(pasta, buscaDesde, ultimoUID)
	if err != nil {
		return 0, err
	}
	// Persiste apenas o prefixo processado. Uma falha nunca fica atrás do cursor.
	defer func() {
		_, e := s.db.Exec(`INSERT INTO imap_estado(pasta, uidvalidity, ultimo_uid) VALUES (?, ?, ?)
   ON CONFLICT(pasta) DO UPDATE SET uidvalidity=excluded.uidvalidity, ultimo_uid=excluded.ultimo_uid`, pasta, uidValidity, ultimoUID)
		if e != nil {
			err = errors.Join(err, fmt.Errorf("guardar cursor: %w", e))
		}
	}()
	filtrados := uids[:0]
	for _, u := range uids {
		if u > ultimoUID {
			filtrados = append(filtrados, u)
		}
	}
	uids = filtrados
	if conferirJanela && !inicial && ultimoUID > 0 {
		faltantes, e := s.lacunasNaJanela(dial, pasta, uidValidity, ultimoUID, desde)
		if e != nil {
			return 0, e
		}
		uids = append(uids, faltantes...)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	for i := 0; i < len(uids); i += 50 {
		fim := i + 50
		if fim > len(uids) {
			fim = len(uids)
		}
		lote := uids[i:fim]
		metas, e := dial.BuscarMetadados(lote)
		if e != nil {
			return novos, fmt.Errorf("buscar metadados: %w", e)
		}
		porUID := make(map[uint32]metaMsg, len(metas))
		for _, m := range metas {
			porUID[m.UID] = m
		}
		for _, uid := range lote {
			m, ok := porUID[uid]
			if !ok {
				// Pode ter sido expurgada entre SEARCH e FETCH. Só avança com ausência confirmada.
				vivos, e := dial.BuscarTodos(pasta)
				if e != nil {
					return novos, fmt.Errorf("conferir UID %d: %w", uid, e)
				}
				presente := false
				for _, v := range vivos {
					if v == uid {
						presente = true
						break
					}
				}
				if presente {
					return novos, fmt.Errorf("metadados ausentes para UID %d", uid)
				}
				ultimoUID = max(ultimoUID, uid)
				continue
			}
			tamanho := m.Tamanho
			if tamanho > tamanhoMaxCorpo {
				tamanho = 0
			}
			corpo, e := dial.BuscarCorpo(pasta, uid, tamanho)
			if e != nil {
				return novos, fmt.Errorf("buscar corpo UID %d: %w", uid, e)
			}
			historica := uid <= ultimoUID
			if e := s.processarMensagem(pasta, uidValidity, uid, m.Flags, m.InternalDate, int64(m.Tamanho), corpo, cfg, historica); e != nil {
				return novos, fmt.Errorf("processar UID %d: %w", uid, e)
			}
			novos++
			ultimoUID = max(ultimoUID, uid)
		}
	}
	if err := s.aplicarFlags(cfg, dial, pasta, uidValidity); err != nil {
		return novos, fmt.Errorf("conferir flags: %w", err)
	}
	if err := s.marcarRemovidos(cfg, dial, pasta, uidValidity); err != nil {
		return novos, fmt.Errorf("conferir removidos: %w", err)
	}
	return novos, nil
}

func (s *Sincronizador) lacunasNaJanela(dial conexao, pasta string, validade, ultimoUID uint32, desde time.Time) ([]uint32, error) {
	recentes, err := dial.BuscarNovos(pasta, desde, 0)
	if err != nil {
		return nil, err
	}
	faltam := make(map[uint32]bool)
	primeiro := ultimoUID
	for _, uid := range recentes {
		if uid > 0 && uid <= ultimoUID {
			faltam[uid] = true
			primeiro = min(primeiro, uid)
		}
	}
	if len(faltam) == 0 {
		return nil, nil
	}
	rows, err := s.db.Query(`SELECT uid FROM email WHERE pasta=? AND uidvalidity=? AND uid BETWEEN ? AND ?`, pasta, validade, primeiro, ultimoUID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid uint32
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		delete(faltam, uid)
	}
	var uids []uint32
	for uid := range faltam {
		uids = append(uids, uid)
	}
	return uids, rows.Err()
}

func (s *Sincronizador) processarMensagem(pasta string, uidValidity, uid uint32, flags string, internalDate time.Time, tamanho int64, corpo []byte, cfg map[string]string, historica bool) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	rollback := func(err error) error {
		tx.Rollback()
		return err
	}
	var jaExiste int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM email WHERE pasta = ? AND uidvalidity = ? AND uid = ?`, pasta, uidValidity, uid).Scan(&jaExiste); err != nil {
		return rollback(err)
	}
	if jaExiste > 0 {
		tx.Rollback()
		return nil
	}
	var campos Campos
	if tamanho > tamanhoMaxCorpo {
		h := lerCabecalho(corpo)
		campos = Campos{
			De:          h.de,
			DeEndereco:  "",
			Para:        h.para,
			CC:          h.cc,
			Assunto:     decodificar(h.assunto),
			MessageID:   strings.Trim(h.messageID, " \t<>"),
			InReplyTo:   strings.Trim(h.inReplyTo, " \t<>"),
			Referencias: h.referencias,
			Data:        internalDate.UTC(),
			Corpo:       "[mensagem grande, abra no Expresso]",
			Tamanho:     tamanho,
		}
	} else {
		campos = Extrair(corpo, tamanho, internalDate)
	}
	res, err := tx.Exec(`INSERT INTO email(pasta, uidvalidity, uid, message_id, in_reply_to, referencias, de, de_endereco, para, cc, assunto, data, corpo_texto, tamanho, flags, sincronizado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		pasta, uidValidity, uid, campos.MessageID, campos.InReplyTo, campos.Referencias,
		campos.De, campos.DeEndereco, campos.Para, campos.CC, campos.Assunto,
		campos.Data.Format(time.RFC3339), campos.Corpo, tamanho, flags, dados.Agora())
	if err != nil {
		return rollback(err)
	}
	emailID, _ := res.LastInsertId()

	if env := strings.TrimSpace(cfg["imap.enviados"]); env != "" && pasta == env {
		// Enviados só serve para reconhecer respostas a e-mails do dono.
		if _, err := tx.Exec(`UPDATE email SET ignorado = 1 WHERE id = ?`, emailID); err != nil {
			return rollback(err)
		}
		return tx.Commit()
	}
	if ehNota(campos, cfg) {
		if err := criarItemNota(tx, s.db, emailID, campos); err != nil {
			return rollback(err)
		}
		return tx.Commit()
	}
	ids := append([]string{campos.InReplyTo}, strings.Fields(campos.Referencias)...)
	itemID := buscarItemConversa(tx, ids)
	if historica && itemID == 0 && campos.MessageID != "" {
		// A resposta pode ter entrado na primeira leitura antes da mensagem original.
		err := tx.QueryRow(`SELECT ie.item_id FROM email e JOIN item_email ie ON ie.email_id=e.id
			JOIN item i ON i.id=ie.item_id WHERE i.tipo='email'
			AND (e.in_reply_to=? OR instr(' ' || e.referencias || ' ', ' ' || ? || ' ') > 0)
			ORDER BY e.data DESC,e.id DESC LIMIT 1`, campos.MessageID, campos.MessageID).Scan(&itemID)
		if err != nil && err != sql.ErrNoRows {
			return rollback(err)
		}
	}
	if itemID != 0 {
		if _, err := tx.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?) ON CONFLICT(email_id) DO NOTHING`, itemID, emailID); err != nil {
			return rollback(err)
		}
		if err := dados.RegistrarEvento(tx, "email_anexado", &itemID, nil, "", fmt.Sprintf("%d", emailID), "imap", "{}"); err != nil {
			return rollback(err)
		}
		if historica {
			return tx.Commit()
		}
		if _, err := tx.Exec(`UPDATE item SET ultimo_movimento = ?, atualizado_em = ? WHERE id = ?`, dados.Agora(), dados.Agora(), itemID); err != nil {
			return rollback(err)
		}
		var estado string
		_ = tx.QueryRow(`SELECT estado FROM item WHERE id = ?`, itemID).Scan(&estado)
		if estado == "aguardando" || estado == "concluido" {
			if err := itens.MudarEstado_tx(tx, s.db, itemID, "triado", "imap", "{}", "", ""); err != nil {
				return rollback(err)
			}
		} else {
			if err := recalcular(tx, itemID); err != nil {
				return rollback(err)
			}
		}
		return tx.Commit()
	}
	if casaFiltro(tx, "de", campos.De+" "+campos.DeEndereco) || casaFiltro(tx, "assunto", campos.Assunto) {
		if _, err := tx.Exec(`UPDATE email SET ignorado = 1 WHERE id = ?`, emailID); err != nil {
			return rollback(err)
		}
		return tx.Commit()
	}
	var chave string
	if campos.MessageID != "" {
		chave = "msg:" + campos.MessageID
	} else {
		chave = fmt.Sprintf("uid:%s:%d:%d", pasta, uidValidity, uid)
	}
	titulo := campos.Assunto
	if strings.TrimSpace(titulo) == "" {
		titulo = "(sem assunto)"
	}
	resumo := cortar(campos.Corpo, 300)
	res2, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, resumo, solicitante, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('email', 'imap', ?, ?, ?, ?, 'novo', ?, ?, ?, ?)`,
		chave, titulo, resumo, campos.De, campos.Data.Format(time.RFC3339), dados.Agora(), dados.Agora(), dados.Agora())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			var existente int64
			if err := tx.QueryRow(`SELECT id FROM item WHERE fonte = 'imap' AND chave_fonte = ?`, chave).Scan(&existente); err != nil {
				return rollback(err)
			}
			if _, err := tx.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?) ON CONFLICT(email_id) DO NOTHING`, existente, emailID); err != nil {
				return rollback(err)
			}
			return tx.Commit()
		}
		return rollback(err)
	}
	itemID, _ = res2.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, itemID, emailID); err != nil {
		return rollback(err)
	}
	if err := dados.RegistrarEvento(tx, "item_criado", &itemID, nil, "", titulo, "imap", "{}"); err != nil {
		return rollback(err)
	}
	if err := recalcular(tx, itemID); err != nil {
		return rollback(err)
	}
	return tx.Commit()
}

func ehNota(c Campos, cfg map[string]string) bool {
	marcador := cfg["notas.marcador"]
	if marcador == "" {
		marcador = "[TARS]"
	}
	return strings.Contains(strings.ToLower(c.Assunto), strings.ToLower(marcador))
}

func criarItemNota(tx *sql.Tx, db *sql.DB, emailID int64, c Campos) error {
	marcador := "[TARS]"
	titulo := c.Assunto
	for _, m := range []string{marcador, strings.ToLower(marcador)} {
		titulo = strings.ReplaceAll(titulo, m, "")
	}
	titulo = strings.TrimSpace(titulo)
	if titulo == "" {
		linhas := strings.SplitN(strings.TrimSpace(c.Corpo), "\n", 2)
		titulo = strings.TrimSpace(linhas[0])
		if titulo == "" {
			titulo = "(nota)"
		}
	}
	resumo := cortar(c.Corpo, 2000)
	var chave string
	if c.MessageID != "" {
		chave = "email:" + c.MessageID
	} else {
		chave = fmt.Sprintf("email:nota-%d", emailID)
	}
	res, err := tx.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, resumo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('nota', 'notas', ?, ?, ?, 'novo', ?, ?, ?, ?)`,
		chave, titulo, resumo, c.Data.Format(time.RFC3339), dados.Agora(), dados.Agora(), dados.Agora())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil
		}
		return err
	}
	itemID, _ := res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, itemID, emailID); err != nil {
		return err
	}
	if err := dados.RegistrarEvento(tx, "item_criado", &itemID, nil, "", titulo, "imap", "{}"); err != nil {
		return err
	}
	return recalcular(tx, itemID)
}

func buscarItemConversa(tx *sql.Tx, ids []string) int64 {
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		var itemID int64
		err := tx.QueryRow(`SELECT ie.item_id FROM email e JOIN item_email ie ON ie.email_id = e.id
			JOIN item i ON i.id = ie.item_id
			WHERE e.message_id = ? AND i.tipo = 'email' LIMIT 1`, id).Scan(&itemID)
		if err == nil {
			return itemID
		}
	}
	return 0
}

func casaFiltro(tx *sql.Tx, campo, valor string) bool {
	rows, err := tx.Query(`SELECT padrao FROM filtro_ignorar WHERE campo = ?`, campo)
	if err != nil {
		return false
	}
	defer rows.Close()
	v := strings.ToLower(valor)
	for rows.Next() {
		var p string
		rows.Scan(&p)
		if p != "" && strings.Contains(v, strings.ToLower(p)) {
			return true
		}
	}
	return false
}

func recalcular(tx *sql.Tx, itemID int64) error {
	return itens.RecalcularTx(tx, itemID)
}
func (s *Sincronizador) aplicarFlags(cfg map[string]string, dial conexao, pasta string, uidValidity uint32) error {
	if cfg["imap.respondido_conclui"] != "true" {
		return nil
	}
	rows, err := s.db.Query(`SELECT e.uid, e.flags, ie.item_id FROM email e JOIN item_email ie ON ie.email_id = e.id
		JOIN item i ON i.id = ie.item_id
		WHERE e.pasta = ? AND e.uidvalidity = ? AND e.removido = 0 `, pasta, uidValidity)
	if err != nil {
		return err
	}
	type pend struct {
		uid   uint32
		item  int64
		flags string
	}
	var pendentes []pend
	for rows.Next() {
		var p pend
		if err := rows.Scan(&p.uid, &p.flags, &p.item); err != nil {
			rows.Close()
			return err
		}
		pendentes = append(pendentes, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(pendentes) == 0 {
		return nil
	}
	for i := 0; i < len(pendentes); i += 200 {
		fim := i + 200
		if fim > len(pendentes) {
			fim = len(pendentes)
		}
		lote := pendentes[i:fim]
		var uids []uint32
		porUID := map[uint32]pend{}
		for _, p := range lote {
			uids = append(uids, p.uid)
			porUID[p.uid] = p
		}
		flags, err := dial.BuscarFlags(uids)
		if err != nil {
			return err
		}
		for uid, fl := range flags {
			p, ok := porUID[uid]
			if !ok {
				continue
			}
			itemID := p.item
			tx, err := s.db.Begin()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE email SET flags = ? WHERE pasta = ? AND uidvalidity = ? AND uid = ?`, fl, pasta, uidValidity, uid); err != nil {
				tx.Rollback()
				return err
			}
			var estado string
			if err := tx.QueryRow(`SELECT estado FROM item WHERE id=?`, itemID).Scan(&estado); err != nil {
				tx.Rollback()
				return err
			}
			if strings.Contains(fl, `\Answered`) && !strings.Contains(p.flags, `\Answered`) && itens.Aberto(estado) {
				if err := itens.MudarEstado_tx(tx, s.db, itemID, "concluido", "imap", `{"motivo":"respondido"}`, "", ""); err != nil {
					tx.Rollback()
					return err
				}
			}
			if err := tx.Commit(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Sincronizador) marcarRemovidos(cfg map[string]string, dial conexao, pasta string, uidValidity uint32) error {
	todos, err := dial.BuscarTodos(pasta)
	if err != nil {
		return err
	}
	vivos := map[uint32]bool{}
	for _, u := range todos {
		vivos[u] = true
	}
	rows, err := s.db.Query(`SELECT id, uid FROM email WHERE pasta = ? AND uidvalidity = ? AND removido = 0`, pasta, uidValidity)
	if err != nil {
		return err
	}
	type reg struct {
		id  int64
		uid uint32
	}
	var sumidos []reg
	for rows.Next() {
		var r reg
		if err := rows.Scan(&r.id, &r.uid); err != nil {
			rows.Close()
			return err
		}
		if !vivos[r.uid] {
			sumidos = append(sumidos, r)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, r := range sumidos {
		if _, err := s.db.Exec(`UPDATE email SET removido = 1 WHERE id = ?`, r.id); err != nil {
			return err
		}
	}
	if cfg["imap.removido_conclui"] != "true" {
		return nil
	}
	rows2, err := s.db.Query(`SELECT i.id FROM item i WHERE i.fonte = 'imap' AND i.estado IN ('novo','triado','no_foco','aguardando')
		AND NOT EXISTS (SELECT 1 FROM item_email ie JOIN email e ON e.id = ie.email_id WHERE ie.item_id = i.id AND e.removido = 0)`)
	if err != nil {
		return err
	}
	var concluir []int64
	for rows2.Next() {
		var id int64
		if err := rows2.Scan(&id); err != nil {
			rows2.Close()
			return err
		}
		concluir = append(concluir, id)
	}
	if err := rows2.Err(); err != nil {
		rows2.Close()
		return err
	}
	rows2.Close()
	for _, id := range concluir {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if err := itens.MudarEstado_tx(tx, s.db, id, "concluido", "imap", `{"motivo":"saiu_da_caixa"}`, "", ""); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Cancelar interrompe I/O pendente antes de fechar o banco; o sincronizador não é reutilizado.
func (s *Sincronizador) Cancelar() {
	s.conexaoMu.Lock()
	s.cancelada = true
	ativa := s.ativa
	s.conexaoMu.Unlock()
	if c, ok := ativa.(interface{ Interromper() error }); ok {
		_ = c.Interromper()
	}
}
