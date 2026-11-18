// Package captura recebe o HTML das listas lidas pela extensão, limpa,
// lê com os leitores (internal/fonte/...) e aplica via conciliador.
//
// A ligação final usa os leitores reais:
//   - eProtocolo (minhas_pendencias, assinaturas, protocolos_local):
//     pacote internal/fonte/eprotocolo (LerMinhasPendencias, LerAssinaturas,
//     LerProtocolosLocal), já existente.
//   - Workflow (chamados, chamado_detalhe): pacote internal/fonte/workflow,
//     ainda em criação pelo outro agente. Até lá, este pacote usa stubs
//     locais espelhando os campos da seção 8.4/8.5 da spec; a troca é só
//     apontar parseChamados/parseDetalhe para o leitor real.
package captura

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ParteLista devolve a lista de uma parte (5.2). Qualquer outra: 422 "parte desconhecida".
func ParteLista(fonte, parte string) (string, error) { return parteParaLista(fonte, parte) }

// Parte mapeia parte -> (fonte, lista). Qualquer outra: "parte desconhecida".
func parteParaLista(fonte, parte string) (lista string, err error) {
	switch fonte + "/" + parte {
	case "eprotocolo/tabela_minhas_pendencias_protocolos":
		return "minhas_pendencias", nil
	case "eprotocolo/tabela_pendencias_documentos_nao_protocolados":
		return "assinaturas", nil
	case "eprotocolo/tabela_protocolos_local":
		return "protocolos_local", nil
	case "workflow/table_elements_inbox":
		return "chamados", nil
	case "workflow/detalhe":
		return "chamado_detalhe", nil
	}
	return "", fmt.Errorf("parte desconhecida: %s", parte)
}

// LimparHTML remove <script>, <style>, <iframe>, <noscript>, comentários e
// todo atributo que comece com "on". Exceção (8.3): o número do trâmite da
// assinatura vive num onclick (recusarTramitePendencia('N')); antes de
// remover os on*, ele é copiado para data-tramite no <img> (só dígitos,
// sem código). Usado antes de ler e de guardar.
func LimparHTML(html string) string {
	s := html
	s = reComentario.ReplaceAllString(s, "")
	s = reScript.ReplaceAllString(s, "")
	s = reStyle.ReplaceAllString(s, "")
	s = reIframe.ReplaceAllString(s, "")
	s = reNoscript.ReplaceAllString(s, "")
	s = reOnAttr.ReplaceAllStringFunc(s, preservarTramite)
	return s
}

// preservarTramite troca um atributo on* por data-tramite="N" quando ele
// contém recusarTramitePendencia('N') (8.3); senão remove o atributo.
// Só dígitos vão para o data-tramite — nenhum código sobrevive.
func preservarTramite(attr string) string {
	if m := reTramiteNum.FindStringSubmatch(attr); m != nil {
		return ` data-tramite="` + m[1] + `"`
	}
	return ""
}

var (
	reComentario = regexp.MustCompile(`(?s)<!--.*?-->`)
	reScript     = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script\s*>`)
	reStyle      = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style\s*>`)
	reIframe     = regexp.MustCompile(`(?is)<iframe\b[^>]*>.*?</iframe\s*>`)
	reNoscript   = regexp.MustCompile(`(?is)<noscript\b[^>]*>.*?</noscript\s*>`)
	// atributo on*: espaço + on<nome> = "valor" | 'valor' | valor
	reOnAttr = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	// trâmite da assinatura (8.3): número dentro de
	// recusarTramitePendencia('N') num atributo on*.
	reTramiteNum = regexp.MustCompile(`recusarTramitePendencia\((?:'|&#39;)(\d+)(?:'|&#39;)\)`)
)

// Linha é uma linha lida de uma lista: chave + JSON dos campos (8.x).
type Linha struct {
	Chave string
	Dados map[string]any
}

// Leitura é o resultado da leitura de uma parte.
type Leitura struct {
	Fonte      string
	Lista      string
	Escopo     string
	Pagina     int
	Paginas    int
	Total      *int
	Linhas     []Linha
	Completa   bool
	Divergente bool
}

// Corpo é o JSON do POST /captura.
type Corpo struct {
	Fonte       string            `json:"fonte"`
	URL         string            `json:"url"`
	CapturadoEm string            `json:"capturado_em"`
	Partes      map[string]string `json:"partes"`
	Formulario  map[string]string `json:"formulario"`
}

// Resultado de uma parte processada.
type Resultado struct {
	Lista       string `json:"lista"`
	Linhas      int    `json:"linhas"`
	Novos       int    `json:"novos"`
	Atualizados int    `json:"atualizados"`
	Sairam      int    `json:"sairam"`
	Completa    bool   `json:"completa"`
	Divergente  bool   `json:"divergente"`
	Ignorada    bool   `json:"ignorada,omitempty"`
	Aviso       string `json:"aviso,omitempty"`
}

const toleranciaRelogio = 5 * time.Minute

// ProcessarParte limpa, lê e aplica uma parte numa transação.
// Ordem (5.5): limpar -> ler -> gravar captura+captura_html ->
// registro (9) -> itens (10) -> fonte.ultima_sync -> recalcular tocados.
// Erro de leitura: grava captura com erro, responde 422, nada é aplicado.
// Devolve também o número de itens tocados (para recalcular o score).
func ProcessarParte(db *sql.DB, corpo Corpo, parte, htmlBruto string, agora func() time.Time, aplicar func(tx *sql.Tx, l Leitura, capturadoEm string) (novos, atualizados, sairam int, tocados []int64, err error)) (Resultado, []int64, string, error) {
	if corpo.Formulario == nil {
		corpo.Formulario = map[string]string{}
	}
	lista, err := parteParaLista(corpo.Fonte, parte)
	if err != nil {
		return Resultado{}, nil, "", err
	}
	recebida := agora().UTC()
	recEm := recebida.Format(time.RFC3339)
	capturadoEm := strings.TrimSpace(corpo.CapturadoEm)
	if capturadoEm == "" {
		capturadoEm = recEm
	}
	instante, err := time.Parse(time.RFC3339Nano, capturadoEm)
	if err != nil {
		return Resultado{}, nil, "Data da captura inválida.", fmt.Errorf("capturado_em inválido: %w", err)
	}
	limpo := LimparHTML(htmlBruto)
	limite := recebida.Add(toleranciaRelogio)
	if instante.After(limite) {
		msg := "Data da captura no futuro. Confira o relógio do navegador e capture novamente."
		if err := gravarErro(db, corpo.Fonte, lista, escopoDe(corpo.Fonte, lista, corpo.Formulario), recEm, parte, limpo, msg, true); err != nil {
			return Resultado{}, nil, "", err
		}
		// A extensão antiga entende "ignorada" e pode continuar drenando a fila.
		return Resultado{Lista: lista, Ignorada: true, Aviso: msg}, nil, "", nil
	}
	leitura, err := LerParte(corpo.Fonte, parte, lista, limpo, corpo.URL, corpo.Formulario)
	if err != nil {
		msg := fmt.Sprintf("%s: %v", parte, err)
		if gravacao := gravarErro(db, corpo.Fonte, lista, escopoDe(corpo.Fonte, lista, corpo.Formulario), recEm, parte, limpo, corpo.Fonte+"/"+msg, false); gravacao != nil {
			return Resultado{}, nil, "", gravacao
		}
		return Resultado{}, nil, msg, err
	}
	capturadoEm = instante.UTC().Format(time.RFC3339Nano)
	tx, err := db.Begin()
	if err != nil {
		return Resultado{}, nil, "", err
	}
	defer tx.Rollback()
	chave := ""
	if lista == "chamado_detalhe" && len(leitura.Linhas) == 1 {
		chave = leitura.Linhas[0].Chave
	}
	var ultima string
	err = tx.QueryRow(`SELECT capturada_em FROM captura_versao WHERE fonte=? AND lista=? AND escopo=? AND chave=?`, leitura.Fonte, lista, leitura.Escopo, chave).Scan(&ultima)
	if err != nil && err != sql.ErrNoRows {
		return Resultado{}, nil, "", err
	}
	if err == nil {
		anterior, err := time.Parse(time.RFC3339Nano, ultima)
		if err != nil {
			return Resultado{}, nil, "", err
		}
		// Instalações antigas já podem conter um marcador futuro impossível.
		if !anterior.After(limite) && instante.Before(anterior) {
			return Resultado{Lista: lista, Linhas: len(leitura.Linhas), Completa: leitura.Completa, Divergente: leitura.Divergente, Ignorada: true}, nil, "", nil
		}
	}
	novos, atualizados, sairam, tocados, err := aplicar(tx, leitura, capturadoEm)
	if err != nil {
		tx.Rollback()
		return Resultado{}, nil, "", err
	}
	res, err := gravarCapturaTx(tx, leitura, parte, limpo, capturadoEm, recEm)
	if err != nil {
		tx.Rollback()
		return Resultado{}, nil, "", err
	}
	if _, err := tx.Exec(`INSERT INTO captura_versao(fonte,lista,escopo,chave,capturada_em) VALUES(?,?,?,?,?) ON CONFLICT(fonte,lista,escopo,chave) DO UPDATE SET capturada_em=excluded.capturada_em`, leitura.Fonte, lista, leitura.Escopo, chave, capturadoEm); err != nil {
		return Resultado{}, nil, "", err
	}
	res.Novos, res.Atualizados, res.Sairam = novos, atualizados, sairam
	if err := tx.Commit(); err != nil {
		return Resultado{}, nil, "", err
	}
	// HTML guardado por 7 dias: limpeza oportunista a cada gravação.
	_, _ = db.Exec(`DELETE FROM captura_html WHERE captura_id IN (SELECT id FROM captura WHERE recebida_em < ?)`, recebida.AddDate(0, 0, -7).Format(time.RFC3339))
	_, _ = db.Exec(`DELETE FROM captura WHERE erro IS NULL AND recebida_em < ? AND id NOT IN (SELECT captura_id FROM captura_html)`, recebida.AddDate(0, 0, -30).Format(time.RFC3339))
	return res, tocados, "", nil
}

func gravarErro(db *sql.DB, fonte, lista, escopo, agora, parte, limpo, msg string, preservarFrescor bool) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, total, linhas, completa, divergente, erro, recebida_em) VALUES (?, ?, ?, 1, 1, NULL, 0, 0, 0, ?, ?)`,
		fonte, lista, escopo, msg, agora)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO captura_html(captura_id, parte, html) VALUES (?, ?, ?)`, id, parte, limpo); err != nil {
		return err
	}
	var syncEm any
	if !preservarFrescor {
		syncEm = agora
	}
	if _, err := tx.Exec(`UPDATE fonte SET ultima_sync = COALESCE(?, ultima_sync), ultimo_erro = ?, ultimo_erro_em = ? WHERE id = ?`, syncEm, msg, agora, fonte); err != nil {
		return err
	}
	return tx.Commit()
}

func gravarCapturaTx(tx *sql.Tx, l Leitura, parte, limpo, capturadoEm, recEm string) (Resultado, error) {
	var total any
	if l.Total != nil {
		total = *l.Total
	}
	comp, div := 0, 0
	if l.Completa {
		comp = 1
	}
	if l.Divergente {
		div = 1
	}
	res, err := tx.Exec(`INSERT INTO captura(fonte, lista, escopo, pagina, paginas, total, linhas, completa, divergente, recebida_em) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.Fonte, l.Lista, l.Escopo, l.Pagina, l.Paginas, total, len(l.Linhas), comp, div, recEm)
	if err != nil {
		return Resultado{}, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO captura_html(captura_id, parte, html) VALUES (?, ?, ?)`, id, parte, limpo); err != nil {
		return Resultado{}, err
	}
	if _, err := tx.Exec(`UPDATE fonte SET ultima_sync = ?, ultimo_erro = NULL, ultimo_erro_em = NULL WHERE id = ?`, capturadoEm, l.Fonte); err != nil {
		return Resultado{}, err
	}
	return Resultado{Lista: l.Lista, Linhas: len(l.Linhas), Completa: l.Completa, Divergente: l.Divergente}, nil
}

func escopoDe(fonte, lista string, formulario map[string]string) string {
	if fonte == "eprotocolo" && lista == "protocolos_local" {
		return "local=" + formulario["codLocal"] + ";sit=" + formulario["indProcessoLocal"] + ";tipo=" + formulario["tipoProcessoLocal"] + ";ano=" + formulario["anoFiltro"]
	}
	return ""
}

// LerParte lê o HTML limpo de uma parte e devolve a leitura.
// Para o eProtocolo delega ao leitor real (internal/fonte/eprotocolo);
// para o Workflow usa os stubs locais (seção 8.4/8.5) até o pacote
// internal/fonte/workflow existir — a troca é apontar parseChamados e
// parseDetalhe para o leitor real.
func LerParte(fonte, parte, lista, htmlLimpo, url string, formulario map[string]string) (Leitura, error) {
	switch fonte + "/" + lista {
	case "eprotocolo/minhas_pendencias":
		return lerPendencias(htmlLimpo)
	case "eprotocolo/assinaturas":
		return lerAssinaturas(htmlLimpo)
	case "eprotocolo/protocolos_local":
		return lerProtocolosLocal(htmlLimpo, formulario)
	case "workflow/chamados":
		return parseChamados(htmlLimpo)
	case "workflow/chamado_detalhe":
		return parseDetalhe(htmlLimpo, url)
	}
	return Leitura{}, fmt.Errorf("parte desconhecida: %s", parte)
}
