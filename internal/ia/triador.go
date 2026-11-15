package ia

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"tars/internal/agendador"
	"tars/internal/dados"
	"tars/internal/itens"
)

// Triador pede ao Jev a sugestão de cada item novo e a grava. Só roda com a IA ligada.
type Triador struct {
	db     *sql.DB
	cli    *Cliente
	log    *slog.Logger
	mu     sync.Mutex
	falhou map[int64]time.Time // item que falhou: espera uma hora antes de tentar de novo
}

// NovoTriador cria o triador sobre o cliente da IA.
func NovoTriador(db *sql.DB, cli *Cliente, log *slog.Logger) *Triador {
	return &Triador{db: db, cli: cli, log: log, falhou: map[int64]time.Time{}}
}

// Iniciar roda um ciclo por minuto até o contexto acabar.
func (t *Triador) Iniciar(ctx context.Context) <-chan struct{} {
	pronto := make(chan struct{})
	go func() {
		defer close(pronto)
		espera := 20 * time.Second
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(espera):
			}
			espera = 10 * time.Minute
			if n, err := t.Ciclo(ctx); err != nil {
				t.log.Warn("triagem pela IA", "erro", err)
			} else if n > 0 {
				t.log.Info("triagem pela IA", "itens", n)
			}
		}
	}()
	return pronto
}

// modeloTriagem devolve o modelo de decisões configurado, ou "" se a triagem está desligada.
func (t *Triador) modeloTriagem(cfg map[string]string) string {
	if cfg["ia.ativa"] != "true" || cfg["ia.triagem"] != "true" {
		return ""
	}
	m := cfg["ia.modelo_triagem"]
	if !strings.Contains(m, "typesafe/jev") {
		return ""
	}
	return m
}

func (t *Triador) candidatos(cfg map[string]string, limite int) []int64 {
	tipos := strings.Split(cfg["ia.triagem_tipos"], ",")
	var marcas []string
	var args []any
	for _, x := range tipos {
		if x = strings.TrimSpace(x); x != "" {
			marcas = append(marcas, "?")
			args = append(args, x)
		}
	}
	if len(marcas) == 0 {
		return nil
	}
	args = append(args, limite*3)
	rows, err := t.db.Query(`SELECT i.id FROM item i LEFT JOIN sugestao s ON s.item_id = i.id
		WHERE i.estado = 'novo' AND s.id IS NULL AND (SELECT COUNT(*) FROM chamada_ia ci WHERE ci.item_id=i.id AND ci.status='json_invalido')<2 AND i.tipo IN (`+strings.Join(marcas, ",")+`) ORDER BY i.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int64
	t.mu.Lock()
	defer t.mu.Unlock()
	for rows.Next() {
		var id int64
		if rows.Scan(&id) != nil {
			continue
		}
		if ate, ok := t.falhou[id]; ok && time.Now().Before(ate) {
			continue
		}
		out = append(out, id)
		if len(out) >= limite {
			break
		}
	}
	return out
}

// Ciclo triagem até 10 itens novos. Para na primeira recusa que vale para todos (teto, chave,
// IA desligada) e depois de 3 falhas seguidas, para não gastar à toa.
func (t *Triador) Ciclo(ctx context.Context) (int, error) {
	cfg := t.cli.cfg()
	modelo := t.modeloTriagem(cfg)
	if modelo == "" || agendador.EmSilencio(t.cli.agora().In(dados.Local()), cfg["silencio.inicio"], cfg["silencio.fim"]) {
		return 0, nil
	}
	feitos, seguidas := 0, 0
	for _, id := range t.candidatos(cfg, 30) {
		err := t.TriarItem(ctx, id)
		if err == nil {
			feitos++
			seguidas = 0
			continue
		}
		if errors.Is(err, ErrTeto) || errors.Is(err, ErrDesligada) || errors.Is(err, ErrSemChave) || errors.Is(err, ErrModeloFora) {
			return feitos, nil
		}
		t.mu.Lock()
		t.falhou[id] = time.Now().Add(time.Hour)
		t.mu.Unlock()
		if seguidas++; seguidas >= 3 {
			return feitos, fmt.Errorf("3 falhas seguidas: %w", err)
		}
	}
	return feitos, nil
}

// TriarItem pede e grava a sugestão de um item (também usado pelo botão "Pedir sugestão").
func (t *Triador) TriarItem(ctx context.Context, itemID int64) error {
	cfg := t.cli.cfg()
	modelo := cfg["ia.modelo_triagem"]
	if cfg["ia.ativa"] != "true" {
		return ErrDesligada
	}
	if !strings.Contains(modelo, "typesafe/jev") {
		return errors.New("a triagem usa o Jev: escolha ~typesafe/jev-latest como modelo da triagem")
	}
	var e EntradaTriagem
	var resumo string
	if err := t.db.QueryRow(`SELECT tipo, titulo, solicitante, COALESCE(prazo,''), resumo FROM item WHERE id = ?`, itemID).
		Scan(&e.Tipo, &e.Titulo, &e.Solicitante, &e.Prazo, &resumo); err != nil {
		return fmt.Errorf("item não encontrado")
	}
	e.ItemID = itemID
	e.Corpo = resumo
	e.Hoje = t.cli.agora().In(dados.Local()).Format("2006-01-02")
	rows, err := t.db.Query(`SELECT e.corpo_texto, e.de FROM email e JOIN item_email ie ON ie.email_id=e.id WHERE ie.item_id=? ORDER BY e.data DESC,e.id DESC LIMIT 3`, itemID)
	if err != nil {
		return err
	}
	var corpos []string
	alvo := e.Solicitante + " " + e.Titulo
	for rows.Next() {
		var corpo, de string
		if err := rows.Scan(&corpo, &de); err != nil {
			rows.Close()
			return err
		}
		alvo += " " + de
		if strings.TrimSpace(corpo) != "" {
			corpos = append(corpos, corpo)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(corpos) > 0 {
		e.Corpo = strings.Join(corpos, "\n\n---\n\n")
	}
	rows, err = t.db.Query(`SELECT id,nome,descricao FROM projeto WHERE estado='ativo' ORDER BY nome`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var p ProjetoCand
		if err := rows.Scan(&p.ID, &p.Nome, &p.Descricao); err != nil {
			rows.Close()
			return err
		}
		e.Projetos = append(e.Projetos, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	// Triagem personalizada (spec-memoria-aprendizado.md 16): os hábitos
	// ativos e as lembranças quentes globais vão antes do item no estado.
	if t.cli.mem != nil {
		e.Perfil = t.cli.mem.Perfil(alvo)
	}
	s, err := t.cli.Triar(ctx, modelo, e)
	if err != nil {
		return err
	}
	return GravarSugestao(t.db, itemID, s)
}

// GravarSugestao guarda a sugestão atual do item (substitui a anterior) e recalcula o score.
func GravarSugestao(db *sql.DB, itemID int64, s *SugestaoIA) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var proj any
	if s.ProjetoID > 0 {
		var estado string
		if tx.QueryRow(`SELECT estado FROM projeto WHERE id = ?`, s.ProjetoID).Scan(&estado) == nil && estado == "ativo" {
			proj = s.ProjetoID
		}
	}
	if proj == nil {
		s.ProjetoConf = 0
	}
	if _, err := tx.Exec(`INSERT INTO sugestao(item_id, criada_em, modelo, urgencia, urgencia_conf, acao, acao_conf, projeto_id, projeto_conf, descartavel, tem_prazo)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(item_id) DO UPDATE SET criada_em=excluded.criada_em, modelo=excluded.modelo, urgencia=excluded.urgencia, urgencia_conf=excluded.urgencia_conf,
		 acao=excluded.acao, acao_conf=excluded.acao_conf, projeto_id=excluded.projeto_id, projeto_conf=excluded.projeto_conf,
		 descartavel=excluded.descartavel, tem_prazo=excluded.tem_prazo, estado='pendente', projeto_estado=''`,
		itemID, dados.Agora(), s.Modelo, s.Urgencia, s.UrgenciaConf, s.Acao, s.AcaoConf, proj, s.ProjetoConf, s.Descartavel, s.TemPrazo); err != nil {
		return fmt.Errorf("gravar sugestão: %w", err)
	}
	if _, err := tx.Exec(`UPDATE sugestao SET contexto=?,prazo=?,prazo_trecho=?,resumo=?,urgencia_motivo=?,prazo_estado='',projeto_bruto=?,projeto_prob=?,projeto_cabe=? WHERE item_id=?`,
		s.Contexto, s.Prazo, s.PrazoTrecho, s.Resumo, s.UrgenciaMotivo, s.ProjetoBruto, s.ProjetoProb, s.ProjetoCabe, itemID); err != nil {
		return err
	}
	if err := itens.RecalcularTx(tx, itemID); err != nil {
		return err
	}
	return tx.Commit()
}
