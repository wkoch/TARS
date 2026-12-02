package dados

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
	"tars/internal/sqliteuri"
)

//go:embed migracoes/*.sql
var migracoesFS embed.FS

const localFuso = "America/Sao_Paulo"

func Local() *time.Location {
	loc, err := time.LoadLocation(localFuso)
	if err != nil {
		return time.Local
	}
	return loc
}

func Hoje() string {
	return time.Now().In(Local()).Format("2006-01-02")
}

func Agora() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func Abrir(caminho string) (*sql.DB, error) {
	uri, err := sqliteuri.Arquivo(caminho)
	if err != nil {
		return nil, err
	}
	if caminho != ":memory:" {
		if err := conferirCaminhoLegado(caminho); err != nil {
			return nil, fmt.Errorf("conferir local do banco: %w", err)
		}
		f, err := os.OpenFile(caminho, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, fmt.Errorf("preparar banco: %w", err)
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
		if err := RestringirArquivo(caminho); err != nil {
			return nil, err
		}
		for _, sufixo := range []string{"-wal", "-shm"} {
			p := caminho + sufixo
			if _, err := os.Stat(p); err == nil {
				if err := RestringirArquivo(p); err != nil {
					return nil, err
				}
			} else if !os.IsNotExist(err) {
				return nil, err
			}
		}
	}

	dsn := uri + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("abrir banco: %w", err)
	}
	if err := migrar(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := garantirConfig(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrar(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migracao(versao INTEGER PRIMARY KEY, aplicada_em TEXT NOT NULL)`); err != nil {
		return fmt.Errorf("criar controle de migração: %w", err)
	}
	aplicadas := map[int]bool{}
	rows, err := db.Query(`SELECT versao FROM schema_migracao`)
	if err != nil {
		return fmt.Errorf("ler migrações aplicadas: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return fmt.Errorf("ler migrações aplicadas: %w", err)
		}
		aplicadas[v] = true
	}
	rows.Close()

	arquivos, err := migracoesFS.ReadDir("migracoes")
	if err != nil {
		return fmt.Errorf("listar migrações: %w", err)
	}
	nomes := make([]string, 0, len(arquivos))
	for _, a := range arquivos {
		if strings.HasSuffix(a.Name(), ".sql") {
			nomes = append(nomes, a.Name())
		}
	}
	sort.Strings(nomes)
	for _, nome := range nomes {
		var versao int
		if _, err := fmt.Sscanf(nome, "%4d_", &versao); err != nil {
			return fmt.Errorf("nome de migração inválido %q: %w", nome, err)
		}
		if aplicadas[versao] {
			continue
		}
		sqlBytes, err := migracoesFS.ReadFile("migracoes/" + nome)
		if err != nil {
			return fmt.Errorf("ler migração %s: %w", nome, err)
		}
		if strings.HasPrefix(string(sqlBytes), marcaSemChaves) {
			if err := migrarSemChaves(db, nome, versao, string(sqlBytes)); err != nil {
				return err
			}
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("migração %s: %w", nome, err)
		}
		// O driver SQLite interpreta o script inteiro, inclusive triggers com ponto e vírgula.
		if _, err := tx.Exec(string(sqlBytes)); err != nil {
			tx.Rollback()
			return fmt.Errorf("aplicar migração %s: %w", nome, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migracao(versao, aplicada_em) VALUES (?, ?)`, versao, Agora()); err != nil {
			tx.Rollback()
			return fmt.Errorf("registrar migração %s: %w", nome, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("confirmar migração %s: %w", nome, err)
		}
	}
	return nil
}

// marcaSemChaves abre a migração que reconstrói uma tabela (o SQLite não
// altera CHECK). Ela roda numa conexão própria com as chaves estrangeiras
// desligadas, como manda a documentação do SQLite, e só é confirmada se
// foreign_key_check vier vazio.
const marcaSemChaves = "-- tars:sem-chaves-estrangeiras"

func migrarSemChaves(db *sql.DB, nome string, versao int, script string) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migração %s: %w", nome, err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("migração %s: %w", nome, err)
	}
	defer conn.ExecContext(ctx, `PRAGMA foreign_keys = ON`)
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("migração %s: %w", nome, err)
	}
	if _, err := tx.Exec(script); err != nil {
		tx.Rollback()
		return fmt.Errorf("aplicar migração %s: %w", nome, err)
	}
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("conferir chaves da migração %s: %w", nome, err)
	}
	ruim := rows.Next()
	rows.Close()
	if ruim {
		tx.Rollback()
		return fmt.Errorf("migração %s deixaria chaves estrangeiras quebradas", nome)
	}
	if _, err := tx.Exec(`INSERT INTO schema_migracao(versao, aplicada_em) VALUES (?, ?)`, versao, Agora()); err != nil {
		tx.Rollback()
		return fmt.Errorf("registrar migração %s: %w", nome, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmar migração %s: %w", nome, err)
	}
	return nil
}

var configPadrao = [][2]string{
	{"imap.host", "expresso.pr.gov.br"},
	{"imap.porta", "993"},
	{"imap.tls", "implicito"},
	{"imap.usuario", ""},
	{"imap.pastas", "INBOX"},
	// Pasta de enviados (opcional): lida só para reconhecer respostas a
	// e-mails do dono; nunca gera item.
	{"imap.enviados", ""},
	{"usuario.enderecos", ""},
	{"prioridade.direta_dias", "5"},
	{"imap.dias_iniciais", "30"},
	{"imap.intervalo_min", "5"},
	{"imap.respondido_conclui", "true"},
	{"imap.removido_conclui", "true"},
	{"notas.remetente", ""},
	{"notas.marcador", "[TARS]"},
	{"peso.prazo", "30"},
	{"peso.solicitante", "25"},
	{"peso.parado", "20"},
	{"peso.tipo", "10"},
	{"peso.sinal_ia", "15"},
	{"tipo.assinatura", "1.0"},
	{"tipo.reuniao", "0.8"},
	{"tipo.chamado", "0.7"},
	{"tipo.protocolo", "0.6"},
	{"tipo.tarefa", "0.6"},
	{"tipo.email", "0.4"},
	{"tipo.nota", "0.3"},
	{"parado.dias_cheio", "30"},
	{"encalhado.dias", "90"},
	{"frescor.verde_h", "4"},
	// Envelhecimento dos projetos ativos, em dias sem item de serviço
	// concluído (decisão do dono, 15/11/2026).
	{"projeto.envelhece_1", "3"},
	{"projeto.envelhece_2", "14"},
	{"projeto.envelhece_3", "30"},
	{"frescor.ambar_h", "24"},
	{"workflow.detalhe_ativo", "true"},
	{"faxina.chamado_dias", "30"},
	{"faxina.email_dias", "30"},
	{"sla.urgencia", "2"},
	{"sla.alta", "5"},
	{"sla.media", "15"},
	{"sla.baixa", "30"},
	{"sla.emergencia", "0"},
	{"usuario.nome", ""},
	{"foco.lembrete_abrir", "09:30"},
	{"foco.lembrete_fechar", "17:00"},
	{"backup.manter", "14"},
	{"silencio.inicio", "22:00"},
	{"silencio.fim", "07:00"},
	{"imap.lixeira_ativa", "false"},
	{"imap.lixeira", ""},
	{"painel.ativo", "true"},
	{"painel.endereco", "0.0.0.0"},
	{"painel.porta", "7879"},
	{"painel.mostrar_titulos", "false"},
	{"atualizacao.modo", "automatico"},
	{"ia.ativa", "false"},
	{"ia.modelo_triagem", ""},
	{"ia.modelo_forte", ""},
	{"ia.modelos_aprovados", "~typesafe/jev-latest\n~anthropic/claude-haiku-latest\n~anthropic/claude-sonnet-latest\n~anthropic/claude-opus-latest\n~openai/gpt-luna-latest\n~openai/gpt-sol-latest\n~openai/gpt-terra-latest\nmoonshotai/kimi-k3.1-pro\ngoogle/gemini-4-argon\ngoogle/gemini-4-carbon\ngoogle/gemini-4-hydrogen\ngoogle/gemini-3.8-flash"},
	{"ia.teto_dia_usd", "1.00"},
	{"ia.teto_mes_usd", "20.00"},
	{"ia.mascarar", "true"},
	{"ia.raciocinio", ""},
	{"ia.testado_em", ""},
	{"ia.triagem", "true"},
	{"ia.triagem_tipos", "email,nota,protocolo,assinatura,chamado"},
	{"ia.acao_cabe_min", "0.8"},
	{"ia.acao_prob_min", "0.6"},
	{"ia.projeto_cabe_min", "0.4"},
	{"ia.projeto_prob_min", "0.8"},
	{"ia.confianca_min", "0.3"},
	{"ia.contexto_max", "8000"},
	{"ia.fallback_modelo", ""},
	{"ia.fallback_mais_caro", "false"},
	{"ia.teto_benchmark_usd", "2.00"},
}

func fatiar(sql string) []string {
	var out []string
	var atual strings.Builder
	for _, linha := range strings.Split(sql, "\n") {
		t := strings.TrimSpace(linha)
		if t == "" || strings.HasPrefix(t, "--") {
			continue
		}
		atual.WriteString(linha + "\n")
		if strings.HasSuffix(t, ";") {
			out = append(out, atual.String())
			atual.Reset()
		}
	}
	if resto := strings.TrimSpace(atual.String()); resto != "" {
		out = append(out, resto)
	}
	return out
}

func garantirConfig(db *sql.DB) error {
	for _, kv := range configPadrao {
		if _, err := db.Exec(`INSERT INTO config(chave, valor) VALUES (?, ?) ON CONFLICT(chave) DO NOTHING`, kv[0], kv[1]); err != nil {
			return fmt.Errorf("config padrão %s: %w", kv[0], err)
		}
	}
	return nil
}

func ObterConfig(db *sql.DB) (map[string]string, error) {
	cfg := map[string]string{}
	rows, err := db.Query(`SELECT chave, valor FROM config`)
	if err != nil {
		return nil, fmt.Errorf("ler config: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("ler config: %w", err)
		}
		cfg[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ler config: %w", err)
	}
	return cfg, nil
}

func GravarConfig(db *sql.DB, valores map[string]string) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("salvar config: %w", err)
	}
	for k, v := range valores {
		if _, err := tx.Exec(`INSERT INTO config(chave, valor) VALUES (?, ?) ON CONFLICT(chave) DO UPDATE SET valor=excluded.valor`, k, v); err != nil {
			tx.Rollback()
			return fmt.Errorf("salvar config %s: %w", k, err)
		}
	}
	return tx.Commit()
}

func RegistrarEvento(tx *sql.Tx, tipo string, itemID, projetoID *int64, de, para, origem, dados string) error {
	if tx == nil {
		return fmt.Errorf("evento %s: transação obrigatória", tipo)
	}
	var item, proj any
	if itemID != nil {
		item = *itemID
	}
	if projetoID != nil {
		proj = *projetoID
	}
	var deV, paraV any
	if de != "" {
		deV = de
	}
	if para != "" {
		paraV = para
	}
	if dados == "" {
		dados = "{}"
	}
	_, err := tx.Exec(`INSERT INTO evento(em, tipo, item_id, projeto_id, de, para, origem, dados) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		Agora(), tipo, item, proj, deV, paraV, origem, dados)
	if err != nil {
		return fmt.Errorf("registrar evento %s: %w", tipo, err)
	}
	return nil
}

func SomarDiasUteis(inicio string, n int, feriados map[string]bool) string {
	if n <= 0 {
		return inicio
	}
	dia, err := time.Parse("2006-01-02", inicio)
	if err != nil {
		return inicio
	}
	restam := n
	for restam > 0 {
		dia = dia.AddDate(0, 0, 1)
		dow := dia.Weekday()
		if dow == time.Saturday || dow == time.Sunday {
			continue
		}
		if feriados[dia.Format("2006-01-02")] {
			continue
		}
		restam--
	}
	return dia.Format("2006-01-02")
}

func CarregarFeriados(db *sql.DB) (map[string]bool, error) {
	out := map[string]bool{}
	rows, err := db.Query(`SELECT data FROM feriado`)
	if err != nil {
		return out, fmt.Errorf("ler feriados: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return out, fmt.Errorf("ler feriados: %w", err)
		}
		out[d] = true
	}
	return out, rows.Err()
}
