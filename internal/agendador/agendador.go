package agendador

import (
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"tars/internal/dados"
	imapfonte "tars/internal/fonte/imap"
	"tars/internal/itens"
	"tars/internal/transferencia"
)

type Agendador struct {
	db       *sql.DB
	log      *slog.Logger
	dir      string
	sync     *imapfonte.Sincronizador
	mu       sync.Mutex
	parar    chan struct{}
	pronto   chan struct{}
	encerrar sync.Once
	ultDia   string
	// aprenderFn é o ciclo dos hábitos, ligado no main.
	aprenderFn func(time.Time) (bool, error)
}

func Novo(db *sql.DB, log *slog.Logger, dir string) *Agendador {
	return &Agendador{
		db: db, log: log, dir: dir,
		sync:   imapfonte.Novo(db, log),
		parar:  make(chan struct{}),
		pronto: make(chan struct{}),
		ultDia: dados.Hoje(),
	}
}

func (a *Agendador) Iniciar() {
	go a.laco()
}

func (a *Agendador) Parar() {
	a.encerrar.Do(func() { close(a.parar); a.sync.Cancelar() })
	<-a.pronto
	// Inclui uma sincronização manual que já estava no handler HTTP.
	a.mu.Lock()
	a.mu.Unlock()
}

func (a *Agendador) laco() {
	defer close(a.pronto)
	a.inicial()
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-a.parar:
			return
		case agora := <-t.C:
			a.verificar(agora)
		}
	}
}

func (a *Agendador) inicial() {
	a.verificar(time.Now())
}

func EmSilencio(agora time.Time, inicio, fim string) bool {
	hi, mi := partir(inicio)
	hf, mf := partir(fim)
	min := agora.Hour()*60 + agora.Minute()
	ini := hi*60 + mi
	end := hf*60 + mf
	if ini == end {
		return false
	}
	if ini < end {
		return min >= ini && min < end
	}
	return min >= ini || min < end
}

func partir(hm string) (int, int) {
	var h, m int
	fmt.Sscanf(hm, "%d:%d", &h, &m)
	return h, m
}

func (a *Agendador) cfg() map[string]string {
	cfg, err := dados.ObterConfig(a.db)
	if err != nil {
		return map[string]string{}
	}
	return cfg
}

func (a *Agendador) verificar(agora time.Time) {
	cfg := a.cfg()
	hoje := agora.In(dados.Local()).Format("2006-01-02")
	if hoje != a.ultDia {
		a.ultDia = hoje
		if err := transferencia.LimparPrevias(a.dir, a.db, agora, false); err != nil {
			a.log.Warn("limpar prévias de backup", "erro", err)
		}
		a.recalcularTudo("virada do dia")
	}
	a.voltarDeAguardando(hoje)
	a.aprender(agora)
	a.backupSeDevido(cfg)
	if !EmSilencio(agora.In(dados.Local()), cfg["silencio.inicio"], cfg["silencio.fim"]) {
		a.sincronizarSeDevido(cfg)
	}
}

var ultimaSync = time.Time{}

func (a *Agendador) sincronizarSeDevido(cfg map[string]string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	intervalo := 5
	if v, err := strconv.Atoi(cfg["imap.intervalo_min"]); err == nil && v > 0 {
		intervalo = v
	}
	if time.Since(ultimaSync) < time.Duration(intervalo)*time.Minute && !ultimaSync.IsZero() {
		return
	}
	ultimaSync = time.Now()
	if strings.TrimSpace(cfg["imap.usuario"]) == "" {
		return
	}
	if err := a.sync.SincronizarAgora(); err != nil {
		a.log.Error("sync automática", "erro", err)
		return
	}
	a.recalcularTudo("pós-sync")
}

func (a *Agendador) SincronizarAgora() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.sync.ConferirJanela(); err != nil {
		return err
	}
	ultimaSync = time.Now()
	a.recalcularTudo("manual")
	return nil
}

// UsarAprendizado liga o batimento dos hábitos (internal/memoria.Ciclo). A
// função devolve true quando o score de todos precisa ser recalculado. Fica
// como função para o agendador não depender da memória (que usa a IA).
func (a *Agendador) UsarAprendizado(fn func(time.Time) (bool, error)) { a.aprenderFn = fn }

// aprender é o batimento da memória: conta os eventos novos e reavalia os
// hábitos. Sem evento novo, quase não custa nada.
func (a *Agendador) aprender(agora time.Time) {
	if a.aprenderFn == nil {
		return
	}
	recalcular, err := a.aprenderFn(agora)
	if err != nil {
		a.log.Error("hábitos", "erro", err)
		return
	}
	if recalcular {
		a.recalcularTudo("hábitos")
	}
}

func (a *Agendador) recalcularTudo(motivo string) {
	rep := itens.Novo(a.db)
	if err := rep.RecalcularTodos(); err != nil {
		a.log.Error("recalcular", "motivo", motivo, "erro", err)
	}
}

func (a *Agendador) voltarDeAguardando(hoje string) {
	rows, err := a.db.Query(`SELECT id FROM item WHERE estado = 'aguardando' AND aguardando_ate < ?`, hoje)
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		tx, err := a.db.Begin()
		if err != nil {
			continue
		}
		var ate, quem string
		_ = tx.QueryRow(`SELECT COALESCE(aguardando_ate,''), COALESCE(aguardando_quem,'') FROM item WHERE id = ?`, id).Scan(&ate, &quem)
		if _, err := tx.Exec(`UPDATE item SET estado = 'triado', aguardando_ate = NULL, aguardando_quem = '', ultimo_movimento = ?, atualizado_em = ? WHERE id = ?`,
			dados.Agora(), dados.Agora(), id); err != nil {
			tx.Rollback()
			continue
		}
		dj := fmt.Sprintf(`{"aguardando_ate":%q,"aguardando_quem":%q}`, ate, quem)
		if err := dados.RegistrarEvento(tx, "voltou_de_aguardando", &id, nil, "aguardando", "triado", "agendador", dj); err != nil {
			tx.Rollback()
			continue
		}
		tx.Commit()
	}
}

func (a *Agendador) backupSeDevido(cfg map[string]string) {
	manter := 14
	if v, err := strconv.Atoi(cfg["backup.manter"]); err == nil && v > 0 {
		manter = v
	}
	ultimo := a.ultimoBackup()
	if time.Since(ultimo) < 20*time.Hour {
		return
	}
	if err := dados.Backup(a.db, a.dir, manter); err != nil {
		a.log.Error("backup", "erro", err)
	}
}

func (a *Agendador) ultimoBackup() time.Time {
	entradas, err := lerBackups(a.dir)
	if err != nil || len(entradas) == 0 {
		return time.Time{}
	}
	return entradas[len(entradas)-1]
}
