package memoria

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
)

// Habito é uma linha da tabela habito, pronta para a tela.
type Habito struct {
	ID                        int64
	Sinal, Campo, Valor       string
	Resultado, Estado         string
	N, K                      int
	Limite, Efeito            float64
	DecididoEm, AdiadoAte     string
	UltimaEvidencia           string
	Contrarias                int
	Aviso                     bool
	Texto, Evidencia, Acao    string // frases para a tela
	ProjetoNome, ResultadoTxt string
	Nome                      string // o solicitante como aparece nos itens
}

// AcaoSe é o efeito dito como condição, para a proposta.
func (h Habito) AcaoSe() string {
	if h.Acao == "" {
		return ""
	}
	r := []rune(h.Acao)
	return "Se aplicar sempre, " + strings.ToLower(string(r[0])) + string(r[1:])
}

const colunas = `h.id, h.sinal, h.campo, h.valor, h.resultado, h.estado, h.n, h.k, h.limite_inferior, h.efeito,
	COALESCE(h.decidido_em,''), COALESCE(h.adiado_ate,''), h.ultima_evidencia, h.contrarias, h.aviso,
	COALESCE((SELECT nome FROM projeto p WHERE h.campo = 'projeto' AND p.id = CAST(h.valor AS INTEGER)),''),
	COALESCE((SELECT nome FROM projeto p WHERE h.sinal = 'projeto' AND p.id = CAST(h.resultado AS INTEGER)),''),
	COALESCE((SELECT i.solicitante FROM item i WHERE h.campo = 'solicitante' AND lower(trim(i.solicitante)) = h.valor ORDER BY i.id DESC LIMIT 1), '')`

func escanear(rows *sql.Rows) ([]Habito, error) {
	var out []Habito
	for rows.Next() {
		var h Habito
		var aviso int
		if err := rows.Scan(&h.ID, &h.Sinal, &h.Campo, &h.Valor, &h.Resultado, &h.Estado, &h.N, &h.K, &h.Limite, &h.Efeito,
			&h.DecididoEm, &h.AdiadoAte, &h.UltimaEvidencia, &h.Contrarias, &aviso, &h.ProjetoNome, &h.ResultadoTxt, &h.Nome); err != nil {
			return nil, err
		}
		h.Aviso = aviso == 1
		descrever(&h)
		out = append(out, h)
	}
	return out, rows.Err()
}

func buscar(q consulta, onde string, args ...any) ([]Habito, error) {
	rows, err := q.Query(`SELECT `+colunas+` FROM habito h WHERE `+onde, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return escanear(rows)
}

func ativos(q consulta, sinal string) ([]Habito, error) {
	return buscar(q, `h.sinal = ? AND h.estado = 'ativo' ORDER BY h.id`, sinal)
}

// Lista traz tudo o que a aba Hábitos mostra (o que ainda está só sendo
// observado fica de fora).
func Lista(db *sql.DB) ([]Habito, error) {
	return buscar(db, `h.estado <> 'observando' ORDER BY CASE h.estado WHEN 'proposto' THEN 0 WHEN 'ativo' THEN 1 WHEN 'pausado' THEN 2 ELSE 3 END, h.limite_inferior DESC, h.id`)
}

// Obter devolve um hábito pelo id.
func Obter(db *sql.DB, id int64) (*Habito, error) {
	hs, err := buscar(db, `h.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(hs) == 0 {
		return nil, fmt.Errorf("hábito não encontrado")
	}
	return &hs[0], nil
}

// Observando conta quantas chaves o TARS acompanha, para a tela.
func Observando(db *sql.DB) int {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM (SELECT 1 FROM habito_conta GROUP BY sinal, campo, valor)`).Scan(&n)
	return n
}

var verbos = map[string]string{"lixeira": "manda à lixeira", "spam": "marca como spam", "arquivo": "arquiva", "descartado": "descarta"}
var acoesTxt = map[string]string{"responder": "responder", "decidir": "decidir", "assinar": "assinar", "ler": "só ler", "aguardar": "aguardar"}

func alvo(h *Habito) string {
	switch h.Campo {
	case "remetente":
		return "os e-mails de " + h.Valor
	case "dominio":
		return "os e-mails de @" + h.Valor
	case "descartavel":
		return "os e-mails que a triagem acha descartáveis"
	case "acao":
		return "os e-mails que a triagem marca como “" + acoesTxt[h.Valor] + "”"
	case "solicitante":
		if h.Nome != "" {
			return "os pedidos de " + strings.TrimSpace(h.Nome)
		}
		return "os pedidos de " + h.Valor
	case "tipo":
		return "os itens do tipo " + nomeTipo(h.Valor)
	case "projeto":
		if h.ProjetoNome != "" {
			return "os itens do projeto " + h.ProjetoNome
		}
		return "os itens de um projeto"
	}
	return h.Valor
}

func nomeTipo(t string) string {
	m := map[string]string{"email": "e-mail", "reuniao": "reunião"}
	if v, ok := m[t]; ok {
		return v
	}
	return t
}

func descrever(h *Habito) {
	h.Evidencia = fmt.Sprintf("%d de %d", h.K, h.N)
	switch h.Sinal {
	case "destino":
		h.Texto = "Você " + verbos[h.Resultado] + " " + alvo(h) + "."
		if h.Resultado == "lixeira" {
			h.Acao = "Entram direto na Lixeira proposta. Mover continua sendo com o seu clique."
		} else {
			h.Acao = "Chegam à Entrada com “" + rotuloAcao(h.Resultado) + "” sugerido. Agir continua sendo com o seu clique."
		}
	case "projeto":
		nome := h.ResultadoTxt
		if nome == "" {
			nome = "um projeto"
		}
		h.Texto = "Você liga " + alvo(h) + " ao projeto " + nome + "."
		h.Acao = "Os novos já chegam ligados a " + nome + ". Dá para trocar no item."
	case "prioridade":
		if h.Resultado == "mais" {
			h.Texto = "Você põe no dia " + alvo(h) + " antes de itens com score maior."
		} else {
			h.Texto = "Você deixa para depois " + alvo(h) + ", mesmo com score maior."
		}
		h.Evidencia = fmt.Sprintf("%d de %d escolhas", h.K, h.N)
		sinal := "+"
		v := h.Efeito
		if v < 0 {
			sinal, v = "−", -v
		}
		num := strings.TrimSuffix(strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), ".", ",", 1), ",0")
		h.Acao = "Soma " + sinal + num + " pontos no score, mostrado no porquê."
	}
}

// RotuloAcao é o nome do botão que o hábito sugere na Entrada.
func rotuloAcao(r string) string {
	return map[string]string{"lixeira": "Apagar", "spam": "Spam", "arquivo": "Arquivar", "descartado": "Descartar"}[r]
}

// ChaveBotao liga o resultado de um hábito de destino ao botão da Entrada.
func ChaveBotao(r string) string {
	return map[string]string{"lixeira": "lixeira", "spam": "spam", "arquivo": "arquivar", "descartado": "descartado"}[r]
}

// Adiado diz se a proposta está suspensa por "Agora não" e a data ainda não chegou.
func (h Habito) Adiado() bool { return h.Estado == "proposto" && !vigente(h, time.Now()) }

func vigente(h Habito, agora time.Time) bool {
	if h.AdiadoAte == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, h.AdiadoAte)
	return err != nil || agora.After(t)
}

// ParaItem devolve, para a Entrada, o hábito ativo que se aplica ao item e a
// proposta (uma só) que pode aparecer nele.
func ParaItem(db *sql.DB, itemID int64) (ativo, proposta *Habito) {
	if Pausada(db) {
		return nil, nil
	}
	chaves, err := ChavesEmail(db, itemID)
	if err != nil || len(chaves) == 0 {
		return nil, nil
	}
	for _, sinal := range []string{"destino", "projeto"} {
		hs, err := buscar(db, `h.sinal = ? AND h.estado IN ('ativo','proposto') ORDER BY h.limite_inferior DESC`, sinal)
		if err != nil {
			continue
		}
		var at, pr []Habito
		for _, h := range hs {
			if h.Estado == "ativo" {
				at = append(at, h)
			} else if vigente(h, time.Now()) {
				pr = append(pr, h)
			}
		}
		if sinal == "destino" && ativo == nil {
			ativo = casar(at, chaves)
		}
		if proposta == nil {
			proposta = casar(pr, chaves)
			// Uma proposta que só repete a regra que já vale não aparece.
			if proposta != nil && ativo != nil && proposta.Sinal == ativo.Sinal && proposta.Resultado == ativo.Resultado {
				proposta = nil
			}
		}
	}
	return ativo, proposta
}

// PropostaPrioridade é a proposta de prioridade que aparece em Hoje.
func PropostaPrioridade(db *sql.DB) *Habito {
	if Pausada(db) {
		return nil
	}
	hs, err := buscar(db, `h.sinal = 'prioridade' AND h.estado = 'proposto' ORDER BY h.limite_inferior DESC`)
	if err != nil {
		return nil
	}
	for _, h := range hs {
		if vigente(h, time.Now()) {
			return &h
		}
	}
	return nil
}

// AvisoPausa é o hábito que acabou de ser pausado sozinho, para avisar uma vez.
func AvisoPausa(db *sql.DB) *Habito {
	hs, err := buscar(db, `h.estado = 'pausado' AND h.aviso = 1 ORDER BY h.id LIMIT 1`)
	if err != nil || len(hs) == 0 {
		return nil
	}
	return &hs[0]
}

// ItemLixeira é um e-mail que vai à Lixeira proposta por hábito.
type ItemLixeira struct {
	ItemID int64
	Motivo string
}

// Lixeira lista os e-mails abertos, ainda na caixa, que casam com um hábito
// ativo de mandar à lixeira. Não move nada: só os propõe.
func Lixeira(db *sql.DB) []ItemLixeira {
	if Pausada(db) {
		return nil
	}
	regras, err := ativos(db, "destino")
	if err != nil {
		return nil
	}
	var lix []Habito
	for _, h := range regras {
		if h.Resultado == "lixeira" {
			lix = append(lix, h)
		}
	}
	if len(lix) == 0 {
		return nil
	}
	rows, err := db.Query(`SELECT i.id,
			(SELECT e.de FROM email e JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = i.id AND e.removido = 0 ORDER BY e.data DESC LIMIT 1),
			COALESCE(g.descartavel,0), COALESCE(g.acao,''), COALESCE(g.acao_conf,0)
		FROM item i LEFT JOIN sugestao g ON g.item_id = i.id AND g.estado <> 'ignorada'
		WHERE i.tipo IN ('email','nota') AND i.estado IN ('novo','triado','aguardando')
		AND EXISTS (SELECT 1 FROM email e JOIN item_email ie ON ie.email_id = e.id WHERE ie.item_id = i.id AND e.removido = 0)
		ORDER BY i.id DESC LIMIT 500`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ItemLixeira
	for rows.Next() {
		var id int64
		var de, acao string
		var desc, conf float64
		if rows.Scan(&id, &de, &desc, &acao, &conf) != nil {
			continue
		}
		if h := casar(lix, chavesDe(de, desc, acao, conf)); h != nil {
			out = append(out, ItemLixeira{ItemID: id, Motivo: "Hábito: " + strings.TrimSuffix(h.Texto, ".") + " (" + h.Evidencia + ")"})
		}
	}
	return out
}

// LigadoPorHabito diz se o projeto atual do item veio de um hábito.
func LigadoPorHabito(db *sql.DB, itemID int64) bool {
	var origem string
	err := db.QueryRow(`SELECT origem FROM evento WHERE item_id = ? AND tipo = 'projeto' ORDER BY id DESC LIMIT 1`, itemID).Scan(&origem)
	return err == nil && origem == "habito"
}

// Decisões do dono sobre um hábito.
const (
	Aplicar  = "aplicar"  // proposto → ativo
	Recusar  = "nao"      // proposto → recusado
	Adiar    = "depois"   // proposto, some por 7 dias
	Pausar   = "pausar"   // ativo → pausado
	Desfazer = "desfazer" // ativo → recusado
	Reativar = "reativar" // pausado ou recusado → ativo
	Visto    = "visto"    // apaga o aviso da pausa automática
)

// Decidir aplica a decisão do dono. Devolve o hábito como ficou.
func Decidir(db *sql.DB, id int64, decisao string) (*Habito, error) {
	h, err := Obter(db, id)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	agora := dados.Agora()
	novo := h.Estado
	tipoEv := ""
	switch {
	case decisao == Aplicar && h.Estado == "proposto":
		novo, tipoEv = "ativo", "habito_aceito"
	case decisao == Recusar && h.Estado == "proposto":
		novo, tipoEv = "recusado", "habito_recusado"
	case decisao == Adiar && h.Estado == "proposto":
		ate := time.Now().Add(DiasAdiar * 24 * time.Hour).UTC().Format(time.RFC3339)
		if _, err := tx.Exec(`UPDATE habito SET adiado_ate = ? WHERE id = ?`, ate, id); err != nil {
			return nil, err
		}
		tipoEv = "habito_adiado"
	case decisao == Pausar && h.Estado == "ativo":
		novo, tipoEv = "pausado", "habito_pausado"
	case decisao == Desfazer && h.Estado == "ativo":
		novo, tipoEv = "recusado", "habito_desfeito"
	case decisao == Reativar && (h.Estado == "pausado" || h.Estado == "recusado"):
		novo, tipoEv = "ativo", "habito_reativado"
	case decisao == Visto:
		if _, err := tx.Exec(`UPDATE habito SET aviso = 0 WHERE id = ?`, id); err != nil {
			return nil, err
		}
		return h, tx.Commit()
	default:
		return nil, fmt.Errorf("não dá para %s um hábito %s", decisao, h.Estado)
	}
	if novo != h.Estado {
		if _, err := tx.Exec(`UPDATE habito SET estado = ?, decidido_em = ?, n_decisao = n, recentes = '', contrarias = 0, aviso = 0, adiado_ate = NULL WHERE id = ?`, novo, agora, id); err != nil {
			return nil, err
		}
	}
	if err := dados.RegistrarEvento(tx, tipoEv, nil, nil, h.Estado, novo, "usuario", fmt.Sprintf(`{"habito":%d,"sinal":%q}`, id, h.Sinal)); err != nil {
		return nil, err
	}
	if tipoEv == "habito_aceito" || tipoEv == "habito_recusado" {
		if err := ajustarLimiar(tx, h.Sinal); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if h.Sinal == "prioridade" && (novo == "ativo" || h.Estado == "ativo") {
		if err := itens.Novo(db).RecalcularTodos(); err != nil {
			return nil, err
		}
	}
	return Obter(db, id)
}

// DefinirPausa liga ou desliga a memória e o aprendizado inteiros.
func DefinirPausa(db *sql.DB, pausar bool) error {
	v := "0"
	if pausar {
		v = "1"
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := gravarConfig(tx, "memoria.pausada", v); err != nil {
		return err
	}
	if err := dados.RegistrarEvento(tx, "memoria_pausa", nil, nil, "", v, "usuario", "{}"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return itens.Novo(db).RecalcularTodos()
}

// Propostas são as propostas de hábito que estão esperando o dono (não
// adiadas). O sino só aponta para elas; quem decide é a tela de cada uma.
func Propostas(db *sql.DB) []Habito {
	if Pausada(db) {
		return nil
	}
	hs, err := buscar(db, `h.estado = 'proposto' ORDER BY h.id`)
	if err != nil {
		return nil
	}
	var out []Habito
	agora := time.Now()
	for _, h := range hs {
		if vigente(h, agora) {
			out = append(out, h)
		}
	}
	return out
}
