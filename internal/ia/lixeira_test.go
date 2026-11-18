package ia

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"tars/internal/dados"
)

func emailParaAnalise(t *testing.T, db *sql.DB, itemID int64, uid int, pasta, corpo string) {
	t.Helper()
	r, err := db.Exec(`INSERT INTO email(pasta,uidvalidity,uid,de,assunto,corpo_texto,data,sincronizado_em)
		VALUES(?,7,?,'Contato <quem@example.org>','Boletim',?,'2026-11-01T10:00:00Z','x')`, pasta, uid, corpo)
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO item_email(item_id,email_id) VALUES (?,?)`, itemID, id); err != nil {
		t.Fatal(err)
	}
}

func TestAnaliseLixeiraManualRespeitaCaixaEEscolhas(t *testing.T) {
	triador, cli := triadorDe(t, &cenario{})
	if err := dados.GravarConfig(cli.db, map[string]string{"ia.triagem": "false", "ia.modelo_forte": "",
		"imap.pastas": "INBOX, Avisos Gerais", "silencio.inicio": "00:00", "silencio.fim": "23:59"}); err != nil {
		t.Fatal(err)
	}
	ids := criar(t, cli, "nota", 10)
	// A primeira conversa já foi triada pelo dono e tem uma sugestão aceita.
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := cli.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE item SET estado='triado' WHERE id=?`, ids[0])
	exec(`INSERT INTO sugestao(item_id,criada_em,modelo,estado,acao,descartavel) VALUES(?,'2026-01-01T00:00:00Z','original','aceita','responder',0.15),(?,'x','original','ignorada','ler',0.99)`, ids[0], ids[1])
	for i, id := range ids[:8] {
		emailParaAnalise(t, cli.db, id, i+1, "INBOX", "visível")
	}
	emailParaAnalise(t, cli.db, ids[8], 9, "Arquivo antigo", "fora da caixa")
	emailParaAnalise(t, cli.db, ids[9], 10, "Avisos Gerais", "visível")
	emailParaAnalise(t, cli.db, ids[0], 11, "INBOX", "conteúdo retirado")
	exec(`UPDATE email SET removido=1 WHERE uid IN (3,11)`)
	exec(`UPDATE email SET ignorado=1 WHERE uid=4`)
	exec(`UPDATE item SET estado='no_foco' WHERE id=?`, ids[4])
	exec(`UPDATE item SET estado='concluido' WHERE id=?`, ids[5])
	exec(`UPDATE item SET estado='descartado' WHERE id=?`, ids[6])
	exec(`UPDATE email SET uidvalidity=2 WHERE uid=8`)
	exec(`INSERT INTO imap_estado(pasta,uidvalidity,ultimo_uid) VALUES('INBOX',7,11)`)
	chamadas := 0
	cli.UsarTransporte(falso(func(r *http.Request) (*http.Response, error) {
		chamadas++
		var body struct {
			State     []string
			Questions map[string]any
			Provider  struct {
				ZDR            bool
				DataCollection string `json:"data_collection"`
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		estado := strings.Join(body.State, " ")
		if r.URL.Path != CaminhoDecisoes || len(body.Questions) != 1 || body.Questions["descartavel"] == nil ||
			!body.Provider.ZDR || body.Provider.DataCollection != "deny" || !strings.Contains(estado, "visível") ||
			strings.Contains(estado, "quem@example.org") || strings.Contains(estado, "retirado") || strings.Contains(estado, "fora da caixa") {
			t.Fatalf("pedido fora da análise de descarte: %#v", body)
		}
		return resp(200, `{"answers":{"descartavel":{"type":"noul","noul":0.99}},"usage":{"cost":0.01}}`), nil
	}))
	res, err := triador.AnalisarLixeira(t.Context(), nil)
	if err != nil || res.Analisadas != 2 || res.Pendentes != 0 || chamadas != 2 {
		t.Fatalf("resultado = %+v, %v, %d chamadas", res, err, chamadas)
	}
	var estado, acao string
	var original, manual float64
	if err := cli.db.QueryRow(`SELECT g.estado,g.acao,g.descartavel,c.descartavel FROM sugestao g JOIN caixa_lixeira c ON c.item_id=g.item_id WHERE g.item_id=?`, ids[0]).Scan(&estado, &acao, &original, &manual); err != nil || estado != "aceita" || acao != "responder" || original != 0.15 || manual != 0.99 {
		t.Fatalf("sugestão: %q %q %f %f, %v", estado, acao, original, manual, err)
	}
	var n int
	if err := cli.db.QueryRow(`SELECT COUNT(*) FROM sugestao`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("a análise criou uma triagem completa: %d, %v", n, err)
	}
}

func TestAnaliseLixeiraLotesRetomadaETeto(t *testing.T) {
	c := &cenario{desc: .9}
	triador, cli := triadorDe(t, c)
	ids := criar(t, cli, "nota", LoteAnaliseLixeira+2)
	for i, id := range ids {
		emailParaAnalise(t, cli.db, id, i+1, "INBOX", "boletim")
	}
	if err := dados.GravarConfig(cli.db, map[string]string{"ia.teto_dia_usd": "0.00001"}); err != nil {
		t.Fatal(err)
	}
	res, err := triador.AnalisarLixeira(t.Context(), nil)
	if !errors.Is(err, ErrTeto) || res.Analisadas != 1 || c.pedidos != 1 {
		t.Fatalf("teto: %+v, %v, %d chamadas", res, err, c.pedidos)
	}
	if err := dados.GravarConfig(cli.db, map[string]string{"ia.teto_dia_usd": "1"}); err != nil {
		t.Fatal(err)
	}
	for _, quer := range []ResultadoAnaliseLixeira{{LoteAnaliseLixeira, 1}, {1, 0}, {LoteAnaliseLixeira, 0}} {
		res, err = triador.AnalisarLixeira(t.Context(), nil)
		if err != nil || res != quer {
			t.Fatalf("rodada: %+v, %v; esperada %+v", res, err, quer)
		}
	}
	emailParaAnalise(t, cli.db, ids[0], 100, "INBOX", "resposta nova")
	res, err = triador.AnalisarLixeira(t.Context(), nil)
	if err != nil || res.Analisadas != 1 || res.Pendentes != 0 {
		t.Fatalf("nova mensagem: %+v, %v", res, err)
	}
}

func TestAnaliseLixeiraNaoAplicaResultadoDesatualizado(t *testing.T) {
	triador, cli := triadorDe(t, &cenario{})
	id := criar(t, cli, "nota", 1)[0]
	emailParaAnalise(t, cli.db, id, 1, "INBOX", "boletim")
	cli.UsarTransporte(falso(func(*http.Request) (*http.Response, error) {
		emailParaAnalise(t, cli.db, id, 2, "INBOX", "preciso de resposta")
		return resp(200, `{"answers":{"descartavel":{"type":"noul","noul":1}}}`), nil
	}))
	res, err := triador.AnalisarLixeira(t.Context(), nil)
	if err != nil || res.Analisadas != 0 || res.Pendentes != 1 {
		t.Fatalf("mudança na caixa: %+v, %v", res, err)
	}
	cli.UsarTransporte(falso(func(*http.Request) (*http.Response, error) {
		return resp(200, `{"answers":{"descartavel":{"type":"noul","noul":2}}}`), nil
	}))
	res, err = triador.AnalisarLixeira(t.Context(), nil)
	if err == nil || res.Analisadas != 0 || linhas(t, cli, "WHERE status='json_invalido'") != 1 {
		t.Fatalf("probabilidade inválida: %+v, %v", res, err)
	}
	cli.UsarTransporte(falso(func(*http.Request) (*http.Response, error) {
		_, err := cli.db.Exec(`INSERT INTO sugestao(item_id,criada_em,modelo,estado) VALUES(?,'x','modelo','ignorada')`, id)
		if err != nil {
			t.Fatal(err)
		}
		return resp(200, `{"answers":{"descartavel":{"type":"noul","noul":1}}}`), nil
	}))
	res, err = triador.AnalisarLixeira(context.Background(), nil)
	if err != nil || res.Analisadas != 0 || res.Pendentes != 0 {
		t.Fatalf("decisão do dono: %+v, %v", res, err)
	}
}
