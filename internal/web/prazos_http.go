package web

import (
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	prazoCorpo    = 2 * time.Minute
	pausaCorpo    = time.Minute
	prazoResposta = 15 * time.Minute
	prazoBackup   = 24 * time.Hour
)

func iniciarPrazosHTTP(w http.ResponseWriter, r *http.Request) {
	controle := http.NewResponseController(w)
	agora := time.Now()
	leitura, resposta := prazoCorpo, prazoResposta
	caminho := r.URL.Path
	switch {
	case caminho == "/config/dados/importar":
		// O pacote pode ter até 64 GiB. Há tempo para recebê-lo e depois validá-lo.
		leitura, resposta = prazoBackup, prazoBackup
	case caminho == "/config/dados/exportar", caminho == "/config/dados/confirmar", strings.HasPrefix(caminho, "/config/dados/backup/"):
		resposta = prazoBackup
	}
	_ = controle.SetReadDeadline(agora.Add(pausaCorpo))
	_ = controle.SetWriteDeadline(agora.Add(leitura + resposta))
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = &corpoComPrazo{ReadCloser: r.Body, controle: controle, fim: agora.Add(leitura)}
	}
}

type corpoComPrazo struct {
	io.ReadCloser
	controle *http.ResponseController
	fim      time.Time
}

func (c *corpoComPrazo) Read(p []byte) (int, error) {
	proximo := time.Now().Add(pausaCorpo)
	if c.fim.Before(proximo) {
		proximo = c.fim
	}
	_ = c.controle.SetReadDeadline(proximo)
	return c.ReadCloser.Read(p)
}
