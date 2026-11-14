package imap

// Organização de e-mails após clique do dono. A sincronização continua EXAMINE/PEEK.
import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"

	gimap "github.com/emersion/go-imap/v2"
)

type organizadorEmail interface {
	PastaOrganizacao(acao, nome string) (string, error)
	MarcarLidos(uids []uint32) error
}

// OrganizarItens só aceita arquivo e spam, com a assinatura do lote aprovado.
func OrganizarItens(ctx context.Context, db *sql.DB, log *slog.Logger, ids []int64, assinatura, acao string) (*Resultado, error) {
	if acao != "arquivar" && acao != "spam" {
		return nil, fmt.Errorf("ação de e-mail inválida")
	}
	return moverItens(ctx, db, log, ids, assinatura, acao)
}
func (e *escritorReal) PastaOrganizacao(acao, nome string) (string, error) {
	lista, err := e.cl.c.List("", "*", &gimap.ListOptions{}).Collect()
	if err != nil {
		return "", fmt.Errorf("listar pastas: %w", err)
	}
	return escolherPastaOrganizacao(lista, acao, nome)
}
func escolherPastaOrganizacao(lista []*gimap.ListData, acao, nome string) (string, error) {
	nome = strings.TrimSpace(nome)
	switch acao {
	case "arquivar":
		if nome == "" {
			nome = "INBOX/Arquivo Geral"
		}
	case "spam":
		if nome == "" {
			nome = "INBOX/Spam"
		}
	default:
		return "", fmt.Errorf("ação inválida")
	}
	for _, m := range lista {
		if m.Mailbox == nome {
			return nome, nil
		}
	}
	return "", fmt.Errorf("a pasta %q não existe no servidor", nome)
}

// MarcarLidos é a única escrita de flags: apenas acrescenta Seen.
// Só arquivar chama este método, na conexão própria do lote aprovado pelo dono.
func (e *escritorReal) MarcarLidos(uids []uint32) error {
	var set gimap.UIDSet
	for _, u := range uids {
		set.AddNum(gimap.UID(u))
	}
	return e.cl.c.Store(set, &gimap.StoreFlags{Op: gimap.StoreFlagsAdd, Silent: true, Flags: []gimap.Flag{gimap.FlagSeen}}, nil).Close()
}
func flagsComLido(flags string) string {
	for _, f := range strings.Fields(flags) {
		if strings.EqualFold(f, string(gimap.FlagSeen)) {
			return flags
		}
	}
	return strings.TrimSpace(flags + " " + string(gimap.FlagSeen))
}
