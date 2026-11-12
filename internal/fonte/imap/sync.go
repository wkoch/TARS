package imap

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

const tamanhoMaxCorpo = 5 * 1024 * 1024

type Sincronizador struct {
	db     *sql.DB
	log    *slog.Logger
	mu     sync.Mutex
	discar func(cfg map[string]string, senha string) (conexao, error)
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
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := dados.ObterConfig(s.db)
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg["imap.host"]) == "" {
		return s.falhar("configure o e-mail", fmt.Errorf("sem host"))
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
	defer dial.Fechar()
	totalNovos := 0
	pastas := dividirPastas(cfg["imap.pastas"])
	for _, pasta := range pastas {
		novos, err := s.sincronizarPasta(dial, cfg, pasta)
		if err != nil {
			s.log.Error("sincronizar pasta", "pasta", pasta, "erro", err)
			continue
		}
		totalNovos += novos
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

func (s *Sincronizador) sincronizarPasta(dial conexao, cfg map[string]string, pasta string) (int, error) {
	uidValidity, err := dial.Selecionar(pasta)
	if err != nil {
		return 0, err
	}
	var ultimoUID uint32
	var guardadoValidity uint32
	var existe bool
	err = s.db.QueryRow(`SELECT uidvalidity, ultimo_uid FROM imap_estado WHERE pasta = ?`, pasta).Scan(&guardadoValidity, &ultimoUID)
	if err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	existe = err == nil
	var uids []uint32
	if !existe || guardadoValidity != uidValidity {
		dias := 30
		fmt.Sscanf(cfg["imap.dias_iniciais"], "%d", &dias)
		uids, err = dial.BuscarNovos(pasta, time.Now().AddDate(0, 0, -dias), 0)
	} else {
		uids, err = dial.BuscarNovos(pasta, time.Time{}, ultimoUID)
	}
	if err != nil {
		return 0, err
	}
	filtrados := uids[:0]
	for _, u := range uids {
		if u > ultimoUID || !existe || guardadoValidity != uidValidity {
			filtrados = append(filtrados, u)
		}
	}
	uids = filtrados
	novos := 0
	for i := 0; i < len(uids); i += 50 {
		fim := i + 50
		if fim > len(uids) {
			fim = len(uids)
		}
		lote := uids[i:fim]
		metas, err := dial.BuscarMetadados(lote)
		if err != nil {
			s.log.Error("buscar metadados", "erro", err)
			continue
		}
		for _, m := range metas {
			var corpo []byte
			if m.Tamanho > tamanhoMaxCorpo {
				h, err := dial.BuscarCorpo(pasta, m.UID, 0)
				if err != nil {
					s.log.Error("buscar cabeçalho", "uid", m.UID, "erro", err)
					continue
				}
				corpo = h
			} else {
				b, err := dial.BuscarCorpo(pasta, m.UID, m.Tamanho)
				if err != nil {
					s.log.Error("buscar corpo", "uid", m.UID, "erro", err)
					continue
				}
				corpo = b
			}
			if err := s.processarMensagem(pasta, uidValidity, m.UID, m.Flags, m.InternalDate, int64(m.Tamanho), corpo, cfg); err != nil {
				s.log.Error("processar mensagem", "uid", m.UID, "erro", err)
				continue
			}
			novos++
			if m.UID > ultimoUID {
				ultimoUID = m.UID
			}
		}
	}
	s.aplicarFlags(cfg, dial, pasta, uidValidity)
	s.marcarRemovidos(cfg, dial, pasta, uidValidity)
	_, _ = s.db.Exec(`INSERT INTO imap_estado(pasta, uidvalidity, ultimo_uid) VALUES (?, ?, ?)
		ON CONFLICT(pasta) DO UPDATE SET uidvalidity=excluded.uidvalidity, ultimo_uid=excluded.ultimo_uid`,
		pasta, uidValidity, ultimoUID)
	return novos, nil
}

func (s *Sincronizador) processarMensagem(pasta string, uidValidity, uid uint32, flags string, internalDate time.Time, tamanho int64, corpo []byte, cfg map[string]string) error {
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

	if ehNota(campos, cfg) {
		if err := criarItemNota(tx, s.db, emailID, campos); err != nil {
			return rollback(err)
		}
		return tx.Commit()
	}
	ids := append([]string{campos.InReplyTo}, strings.Fields(campos.Referencias)...)
	if itemID := buscarItemConversa(tx, ids); itemID != 0 {
		if _, err := tx.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?) ON CONFLICT(email_id) DO NOTHING`, itemID, emailID); err != nil {
			return rollback(err)
		}
		if _, err := tx.Exec(`UPDATE item SET ultimo_movimento = ?, atualizado_em = ? WHERE id = ?`, dados.Agora(), dados.Agora(), itemID); err != nil {
			return rollback(err)
		}
		if err := dados.RegistrarEvento(tx, "email_anexado", &itemID, nil, "", fmt.Sprintf("%d", emailID), "imap", "{}"); err != nil {
			return rollback(err)
		}
		var estado string
		_ = tx.QueryRow(`SELECT estado FROM item WHERE id = ?`, itemID).Scan(&estado)
		if estado == "aguardando" || estado == "concluido" {
			if err := itens.MudarEstado_tx(tx, s.db, itemID, "triado", "imap", "{}", "", ""); err != nil {
				return rollback(err)
			}
		} else {
			if err := recalcular(tx, s.db, itemID); err != nil {
				return rollback(err)
			}
		}
		s.concluirEscolhaNoFoco(tx, itemID)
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
	resumo := campos.Corpo
	if len(resumo) > 300 {
		resumo = resumo[:300]
	}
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
	itemID, _ := res2.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO item_email(item_id, email_id) VALUES (?, ?)`, itemID, emailID); err != nil {
		return rollback(err)
	}
	if err := dados.RegistrarEvento(tx, "item_criado", &itemID, nil, "", titulo, "imap", "{}"); err != nil {
		return rollback(err)
	}
	if err := recalcular(tx, s.db, itemID); err != nil {
		return rollback(err)
	}
	return tx.Commit()
}

func ehNota(c Campos, cfg map[string]string) bool {
	marcador := cfg["notas.marcador"]
	if marcador == "" {
		marcador = "[TARS]"
	}
	remetente := strings.ToLower(strings.TrimSpace(cfg["notas.remetente"]))
	if remetente == "" {
		return false
	}
	return strings.Contains(strings.ToLower(c.Assunto), strings.ToLower(marcador)) && strings.ToLower(c.DeEndereco) == remetente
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
	resumo := c.Corpo
	if len(resumo) > 2000 {
		resumo = resumo[:2000]
	}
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
	return recalcular(tx, db, itemID)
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

func carregarCfg(tx *sql.Tx) (map[string]string, error) {
	cfg := map[string]string{}
	rows, err := tx.Query(`SELECT chave, valor FROM config`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		rows.Scan(&k, &v)
		cfg[k] = v
	}
	return cfg, rows.Err()
}

func paraCfg(cfg map[string]string) itens.ConfigScore {
	pf := func(chave string, padrao float64) float64 {
		var v float64
		if _, err := fmt.Sscanf(cfg[chave], "%f", &v); err != nil {
			return padrao
		}
		return v
	}
	return itens.ConfigScore{
		Pesos: map[string]float64{
			"prazo": pf("peso.prazo", 30), "solicitante": pf("peso.solicitante", 25),
			"parado": pf("peso.parado", 20), "tipo": pf("peso.tipo", 10), "sinal_ia": pf("peso.sinal_ia", 15),
		},
		Tipos: map[string]float64{
			"assinatura": pf("tipo.assinatura", 1.0), "reuniao": pf("tipo.reuniao", 0.8),
			"chamado": pf("tipo.chamado", 0.7), "protocolo": pf("tipo.protocolo", 0.6),
			"tarefa": pf("tipo.tarefa", 0.6), "email": pf("tipo.email", 0.4), "nota": pf("tipo.nota", 0.3),
		},
		ParadoCheio: pf("parado.dias_cheio", 30),
	}
}

func recalcular(tx *sql.Tx, db *sql.DB, itemID int64) error {
	cfg, err := carregarCfg(tx)
	if err != nil {
		return err
	}
	var tipo, prazoN, solicitante, mov string
	var prazo sql.NullString
	err = tx.QueryRow(`SELECT tipo, prazo, solicitante, ultimo_movimento FROM item WHERE id = ?`, itemID).
		Scan(&tipo, &prazo, &solicitante, &mov)
	if err != nil {
		return fmt.Errorf("recalcular score: %w", err)
	}
	prazoN = ""
	if prazo.Valid {
		prazoN = prazo.String
	}
	score, detalhe := itens.Calcular(tipo, prazoN, solicitante, mov, paraCfg(cfg), dados.Hoje())
	b, _ := json.Marshal(detalhe)
	if _, err := tx.Exec(`UPDATE item SET score = ?, score_detalhe = ? WHERE id = ?`, score, string(b), itemID); err != nil {
		return fmt.Errorf("recalcular score: %w", err)
	}
	return nil
}
func (s *Sincronizador) aplicarFlags(cfg map[string]string, dial conexao, pasta string, uidValidity uint32) {
	if cfg["imap.respondido_conclui"] != "true" {
		return
	}
	rows, err := s.db.Query(`SELECT e.uid, e.flags, ie.item_id FROM email e JOIN item_email ie ON ie.email_id = e.id
		JOIN item i ON i.id = ie.item_id
		WHERE e.pasta = ? AND e.uidvalidity = ? AND e.removido = 0 AND i.estado IN ('novo','triado','no_foco','aguardando')`, pasta, uidValidity)
	if err != nil {
		return
	}
	type pend struct {
		uid  uint32
		item int64
	}
	var pendentes []pend
	for rows.Next() {
		var p pend
		var fl string
		rows.Scan(&p.uid, &fl, &p.item)
		pendentes = append(pendentes, p)
	}
	rows.Close()
	if len(pendentes) == 0 {
		return
	}
	for i := 0; i < len(pendentes); i += 200 {
		fim := i + 200
		if fim > len(pendentes) {
			fim = len(pendentes)
		}
		lote := pendentes[i:fim]
		var uids []uint32
		porUID := map[uint32]int64{}
		for _, p := range lote {
			uids = append(uids, p.uid)
			porUID[p.uid] = p.item
		}
		flags, err := dial.BuscarFlags(uids)
		if err != nil {
			continue
		}
		for uid, fl := range flags {
			if !strings.Contains(fl, `\Answered`) {
				continue
			}
			itemID := porUID[uid]
			tx, err := s.db.Begin()
			if err != nil {
				continue
			}
			if err := itens.MudarEstado_tx(tx, s.db, itemID, "concluido", "imap", `{"motivo":"respondido"}`, "", ""); err != nil {
				tx.Rollback()
				continue
			}
			if _, err := tx.Exec(`UPDATE email SET flags = ? WHERE pasta = ? AND uidvalidity = ? AND uid = ?`, fl, pasta, uidValidity, uid); err != nil {
				tx.Rollback()
				continue
			}
			tx.Commit()
			s.concluirEscolhaNoFoco(nil, itemID)
		}
	}
}

func (s *Sincronizador) marcarRemovidos(cfg map[string]string, dial conexao, pasta string, uidValidity uint32) {
	todos, err := dial.BuscarTodos(pasta)
	if err != nil {
		return
	}
	vivos := map[uint32]bool{}
	for _, u := range todos {
		vivos[u] = true
	}
	rows, err := s.db.Query(`SELECT id, uid FROM email WHERE pasta = ? AND uidvalidity = ? AND removido = 0`, pasta, uidValidity)
	if err != nil {
		return
	}
	type reg struct {
		id  int64
		uid uint32
	}
	var sumidos []reg
	for rows.Next() {
		var r reg
		rows.Scan(&r.id, &r.uid)
		if !vivos[r.uid] {
			sumidos = append(sumidos, r)
		}
	}
	rows.Close()
	for _, r := range sumidos {
		_, _ = s.db.Exec(`UPDATE email SET removido = 1 WHERE id = ?`, r.id)
	}
	if cfg["imap.removido_conclui"] != "true" {
		return
	}
	rows2, err := s.db.Query(`SELECT i.id FROM item i WHERE i.fonte = 'imap' AND i.estado IN ('novo','triado','no_foco','aguardando')
		AND NOT EXISTS (SELECT 1 FROM item_email ie JOIN email e ON e.id = ie.email_id WHERE ie.item_id = i.id AND e.removido = 0)`)
	if err != nil {
		return
	}
	var concluir []int64
	for rows2.Next() {
		var id int64
		rows2.Scan(&id)
		concluir = append(concluir, id)
	}
	rows2.Close()
	for _, id := range concluir {
		tx, err := s.db.Begin()
		if err != nil {
			continue
		}
		if err := itens.MudarEstado_tx(tx, s.db, id, "concluido", "imap", `{"motivo":"saiu_da_caixa"}`, "", ""); err != nil {
			tx.Rollback()
			continue
		}
		tx.Commit()
		s.concluirEscolhaNoFoco(nil, id)
	}
}

func (s *Sincronizador) concluirEscolhaNoFoco(tx *sql.Tx, itemID int64) {
	db := s.db
	if tx != nil {
		_, _ = tx.Exec(`UPDATE escolha SET resultado = 'feito', resolvido_em = ? WHERE item_id = ? AND resultado IS NULL`, dados.Agora(), itemID)
		return
	}
	_, _ = db.Exec(`UPDATE escolha SET resultado = 'feito', resolvido_em = ? WHERE item_id = ? AND resultado IS NULL`, dados.Agora(), itemID)
}
