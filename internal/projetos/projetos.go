package projetos

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

type Projeto struct {
	ID         int64
	Nome       string
	Descricao  string
	Cor        string
	Estado     string
	Prazo      string
	Progresso  int
	ProxTarefa string
	NTarefas   int
	Feitas     int
	Ligados    int // itens abertos (e-mails, chamados, protocolos…) ligados ao projeto, fora as tarefas
	// Envelhecimento (só projetos ativos): dias desde o último item de serviço
	// concluído e o nível (0 fresco, 1 a 3).
	DiasParado int
	Nivel      int
	// ConcluidoEm é a data (AAAA-MM-DD, hora local) da conclusão mais recente;
	// vazia se o projeto não está concluído.
	ConcluidoEm string
}

// Cores dos projetos, fora dos tons de sinal (azul de foco, vermelho de prazo,
// ocre de aviso, verde de fonte em dia). A primeira é a padrão.
var Cores = []string{"#5f6d7d", "#727645", "#807262", "#a2567c", "#7a62a9", "#227982"}

// coresAntigas leva as cores de antes de 16/11/2026 às novas: um formulário
// aberto antes da troca ou um backup antigo ainda podem mandar o valor velho.
var coresAntigas = map[string]string{"#2a55b8": "#5f6d7d", "#22643e": "#727645", "#8f4d08": "#807262",
	"#a3221b": "#a2567c", "#6d28a8": "#7a62a9", "#0e7482": "#227982"}

// NormalizarCor devolve a cor atual equivalente a uma cor antiga; as demais passam como vieram.
func NormalizarCor(cor string) string {
	if nova, ok := coresAntigas[strings.ToLower(strings.TrimSpace(cor))]; ok {
		return nova
	}
	return cor
}

var estadosValidos = map[string]bool{"ativo": true, "pausado": true, "concluido": true}

func corValida(cor string) bool {
	for _, c := range Cores {
		if strings.EqualFold(c, cor) {
			return true
		}
	}
	return false
}

type Repositorio struct {
	db *sql.DB
}

func Novo(db *sql.DB) *Repositorio {
	return &Repositorio{db: db}
}

func (r *Repositorio) Criar(nome, descricao, cor, prazo string) (int64, error) {
	nome = strings.TrimSpace(nome)
	if nome == "" {
		return 0, fmt.Errorf("nome do projeto é obrigatório")
	}
	if cor == "" {
		cor = Cores[0]
	}
	cor = NormalizarCor(cor)
	if !corValida(cor) {
		return 0, fmt.Errorf("cor inválida")
	}
	agora := dados.Agora()
	tx, err := r.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("criar projeto: %w", err)
	}
	res, err := tx.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, prazo, criado_em, atualizado_em) VALUES (?, ?, ?, 'ativo', NULLIF(?, ''), ?, ?)`,
		nome, descricao, cor, prazo, agora, agora)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("criar projeto: %w", err)
	}
	id, _ := res.LastInsertId()
	if err := dados.RegistrarEvento(tx, "projeto_criado", nil, &id, "", nome, "usuario", "{}"); err != nil {
		tx.Rollback()
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("criar projeto: %w", err)
	}
	return id, nil
}

func (r *Repositorio) Obter(id int64) (*Projeto, error) {
	p := &Projeto{}
	var prazo sql.NullString
	var concl string
	err := r.db.QueryRow(`SELECT id, nome, descricao, cor, estado, prazo, `+colConcluido+` FROM projeto WHERE id = ?`, id).
		Scan(&p.ID, &p.Nome, &p.Descricao, &p.Cor, &p.Estado, &prazo, &concl)
	if err == sql.ErrNoRows {
		return nil, ErrProjetoNaoEncontrado
	}
	if err != nil {
		return nil, fmt.Errorf("ler projeto: %w", err)
	}
	if prazo.Valid {
		p.Prazo = prazo.String
	}
	if p.Estado == "concluido" {
		p.ConcluidoEm = diaLocal(concl)
	}
	return p, nil
}

// colConcluido é quando o projeto foi concluído pela última vez (o evento
// projeto_estado → concluido); sem evento, a última atualização.
const colConcluido = `COALESCE((SELECT MAX(e.em) FROM evento e WHERE e.tipo = 'projeto_estado' AND e.para = 'concluido' AND e.projeto_id = projeto.id), atualizado_em)`

func diaLocal(rfc string) string {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return ""
	}
	return t.In(dados.Local()).Format("2006-01-02")
}

func (r *Repositorio) Listar() ([]Projeto, error) {
	rows, err := r.db.Query(`SELECT id, nome, descricao, cor, estado, COALESCE(prazo,''), ` + colConcluido + ` AS concl FROM projeto ORDER BY estado, CASE WHEN estado = 'concluido' THEN concl END DESC, nome`)
	if err != nil {
		return nil, fmt.Errorf("listar projetos: %w", err)
	}
	defer rows.Close()
	var lista []Projeto
	for rows.Next() {
		var p Projeto
		var concl string
		if err := rows.Scan(&p.ID, &p.Nome, &p.Descricao, &p.Cor, &p.Estado, &p.Prazo, &concl); err != nil {
			return nil, fmt.Errorf("listar projetos: %w", err)
		}
		if p.Estado == "concluido" {
			p.ConcluidoEm = diaLocal(concl)
		}
		lista = append(lista, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar projetos: %w", err)
	}
	for i := range lista {
		prox, total, feitas, err := r.progresso(lista[i].ID)
		if err != nil {
			return nil, err
		}
		lista[i].ProxTarefa = prox
		lista[i].NTarefas = total
		lista[i].Feitas = feitas
		_ = r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id = ? AND tipo <> 'tarefa' AND estado IN ('novo','triado','no_foco','aguardando')`, lista[i].ID).Scan(&lista[i].Ligados)
		lista[i].Progresso = progressoPct(total, feitas)
	}
	return lista, nil
}

func progressoPct(total, feitas int) int {
	if total == 0 {
		return 0
	}
	return feitas * 100 / total
}

func (r *Repositorio) progresso(projetoID int64) (prox string, total, feitas int, err error) {
	err = r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id = ? AND tipo = 'tarefa' AND estado != 'descartado'`, projetoID).Scan(&total)
	if err != nil {
		err = fmt.Errorf("progresso: %w", err)
		return
	}
	err = r.db.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id = ? AND tipo = 'tarefa' AND estado = 'concluido'`, projetoID).Scan(&feitas)
	if err != nil {
		err = fmt.Errorf("progresso: %w", err)
		return
	}
	_ = r.db.QueryRow(`SELECT titulo FROM item WHERE projeto_id = ? AND tipo = 'tarefa' AND estado IN ('novo','triado','no_foco','aguardando') AND (SELECT estado FROM projeto WHERE id = ?) = 'ativo' ORDER BY ordem LIMIT 1`, projetoID, projetoID).Scan(&prox)
	if err != nil && err != sql.ErrNoRows {
		err = fmt.Errorf("progresso: %w", err)
		return
	}
	err = nil
	return prox, total, feitas, nil
}

func (r *Repositorio) Atualizar(id int64, nome, descricao, cor, estado, prazo string) error {
	return r.Editar(id, Edicao{Nome: &nome, Descricao: &descricao, Cor: &cor, Estado: &estado, Prazo: &prazo}, "usuario")
}

func (r *Repositorio) ConcluirComDescarte(id int64, descartar bool) error {
	estado := "concluido"
	return r.Editar(id, Edicao{Estado: &estado, Descartar: descartar}, "usuario")
}

// Edicao preserva os campos ausentes. Descrição e prazo vazios limpam o campo.
type Edicao struct {
	Nome, Descricao, Cor, Estado, Prazo *string
	Descartar                           bool
}

var ErrProjetoNaoEncontrado = errors.New("projeto não encontrado")

func (r *Repositorio) Editar(id int64, e Edicao, origem string) error {
	if e.Nome != nil {
		nome := strings.TrimSpace(*e.Nome)
		if nome == "" {
			return fmt.Errorf("nome do projeto é obrigatório")
		}
		e.Nome = &nome
	}
	if e.Cor != nil {
		cor := NormalizarCor(*e.Cor)
		if !corValida(cor) {
			return fmt.Errorf("cor inválida")
		}
		e.Cor = &cor
	}
	if e.Prazo != nil && *e.Prazo != "" {
		if _, err := time.Parse(time.DateOnly, *e.Prazo); err != nil {
			return fmt.Errorf("prazo inválido (AAAA-MM-DD)")
		}
	}
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("atualizar projeto: %w", err)
	}
	defer tx.Rollback()
	var anterior string
	if err := tx.QueryRow(`SELECT estado FROM projeto WHERE id = ?`, id).Scan(&anterior); err != nil {
		if err == sql.ErrNoRows {
			return ErrProjetoNaoEncontrado
		}
		return err
	}
	estado := anterior
	if e.Estado != nil {
		estado = *e.Estado
		if !estadosValidos[estado] {
			return fmt.Errorf("estado inválido")
		}
	}
	if estado == anterior && e.Nome == nil && e.Descricao == nil && e.Cor == nil && e.Prazo == nil {
		return nil
	}
	if estado == "concluido" && anterior != estado {
		if err := r.conferirTarefasParaConcluir(tx, id, e.Descartar, origem); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE projeto SET nome = COALESCE(?, nome), descricao = COALESCE(?, descricao),
		cor = COALESCE(?, cor), estado = ?, prazo = CASE WHEN ? IS NULL THEN prazo ELSE NULLIF(?, '') END,
		atualizado_em = ? WHERE id = ?`, e.Nome, e.Descricao, e.Cor, estado, e.Prazo, e.Prazo, dados.Agora(), id); err != nil {
		return fmt.Errorf("atualizar projeto: %w", err)
	}
	if anterior != estado {
		if err := dados.RegistrarEvento(tx, "projeto_estado", nil, &id, anterior, estado, origem, "{}"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repositorio) conferirTarefasParaConcluir(tx *sql.Tx, id int64, descartar bool, origem string) error {
	if descartar {
		rows, err := tx.Query(`SELECT id, estado FROM item WHERE projeto_id = ? AND tipo = 'tarefa' AND estado IN ('novo','triado','no_foco','aguardando')`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		var tarefas []int64
		for rows.Next() {
			var itemID int64
			var estado string
			if err := rows.Scan(&itemID, &estado); err != nil {
				return err
			}
			if estado == "no_foco" {
				return fmt.Errorf("há tarefa no foco; resolva ou troque a escolha antes de descartar")
			}
			tarefas = append(tarefas, itemID)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, itemID := range tarefas {
			if err := itens.MudarEstado_tx(tx, r.db, itemID, "descartado", origem, `{"motivo":"projeto_concluido"}`, "", ""); err != nil {
				return err
			}
		}
	} else {
		var abertas int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id = ? AND tipo = 'tarefa' AND estado IN ('novo','triado','no_foco','aguardando')`, id).Scan(&abertas); err != nil {
			return fmt.Errorf("concluir projeto: %w", err)
		}
		if abertas > 0 {
			return fmt.Errorf("há %d tarefas abertas; descarte ou cancele", abertas)
		}
	}
	return nil
}

// ultimaAtividade é quando o projeto teve serviço de verdade: o último item
// concluído (e-mail, chamado, protocolo, assinatura, reunião ou tarefa).
// Notas, arquivos e edições do projeto não contam. Sem nenhum, vale a criação.
func (r *Repositorio) ultimaAtividade(projetoID int64) time.Time {
	var em string
	_ = r.db.QueryRow(`SELECT COALESCE(MAX(e.em), '') FROM evento e JOIN item i ON i.id = e.item_id
		WHERE e.tipo = 'estado' AND e.para = 'concluido' AND i.projeto_id = ? AND i.tipo <> 'nota' AND i.estado = 'concluido'`, projetoID).Scan(&em)
	if em == "" {
		_ = r.db.QueryRow(`SELECT criado_em FROM projeto WHERE id = ?`, projetoID).Scan(&em)
	}
	t, err := time.Parse(time.RFC3339, em)
	if err != nil {
		return time.Now()
	}
	return t
}

// Envelhecer preenche DiasParado e Nivel dos projetos ativos, com os limites
// em dias (projeto.envelhece_1, _2 e _3).
func (r *Repositorio) Envelhecer(lista []Projeto, limites [3]int, agora time.Time) {
	for i := range lista {
		if lista[i].Estado != "ativo" {
			continue
		}
		d := int(agora.Sub(r.ultimaAtividade(lista[i].ID)).Hours() / 24)
		if d < 0 {
			d = 0
		}
		lista[i].DiasParado = d
		for n := 2; n >= 0; n-- {
			if limites[n] > 0 && d >= limites[n] {
				lista[i].Nivel = n + 1
				break
			}
		}
	}
}
