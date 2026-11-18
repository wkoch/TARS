package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/demonstracao"
	"tars/internal/transferencia"
)

// TARS_DEMO_TESTE_ZIP permite exercitar o mesmo percurso com a demonstração
// produzida por uma versão publicada. O teste sempre restaura numa pasta nova.
func TestPaginasComDemonstracaoRestaurada(t *testing.T) {
	ctx := context.Background()
	zip := os.Getenv("TARS_DEMO_TESTE_ZIP")
	if zip == "" {
		origem := t.TempDir()
		data := time.Date(2026, 11, 17, 12, 0, 0, 0, dados.Local())
		if err := demonstracao.Criar(ctx, origem, data); err != nil {
			t.Fatal(err)
		}
		db, err := dados.Abrir(filepath.Join(origem, "tars.db"))
		if err != nil {
			t.Fatal(err)
		}
		zip = filepath.Join(t.TempDir(), "demo.zip")
		_, err = transferencia.Exportar(ctx, db, origem, zip)
		db.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	p, err := transferencia.Preparar(ctx, dir, zip)
	if err != nil {
		t.Fatal(err)
	}
	if err := transferencia.Agendar(dir, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := transferencia.AplicarPendente(ctx, dir); err != nil {
		t.Fatal(err)
	}
	db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	atual, err := transferencia.Exportar(ctx, db, dir, filepath.Join(t.TempDir(), "conferencia.zip"))
	if err != nil || atual.Quantidades != p.Manifesto.Quantidades {
		t.Fatalf("reexportação da demonstração: %+v / %+v, %v", atual.Quantidades, p.Manifesto.Quantidades, err)
	}
	for nome, meta := range p.Manifesto.Arquivos {
		if nome != "tars.db" && meta != atual.Arquivos[nome] {
			t.Fatalf("arquivo da Biblioteca mudou na restauração: %s", nome)
		}
	}
	s, err := Novo(slog.New(slog.NewTextHandler(io.Discard, nil)), 7878, db)
	if err != nil {
		t.Fatal(err)
	}
	s.UsarBiblioteca(dir)
	s.acesso.UsarIteracoes(1000)
	c := cookieDe(pede(s, "POST", "/entrar", url.Values{"senha": {"senha de demonstração"}, "confirmacao": {"senha de demonstração"}}, nil, false))
	if c == nil {
		t.Fatal("a instalação restaurada deve permitir criar a senha do dono")
	}
	for _, rota := range []string{"/", "/triagem", "/triagem/lixeira", "/fila", "/projetos", "/delegados", "/faxina", "/biblioteca", "/config?aba=dados", "/config?aba=fontes", "/ia/prompts", "/ia/benchmark", "/memoria"} {
		w := pede(s, "GET", rota, nil, c, false)
		if rota == "/" && w.Code == http.StatusSeeOther && strings.HasPrefix(w.Header().Get("Location"), "/fechamento?data=") {
			w = pede(s, "GET", w.Header().Get("Location"), nil, c, false)
		}
		if w.Code != http.StatusOK {
			t.Errorf("%s: HTTP %d, destino %q", rota, w.Code, w.Header().Get("Location"))
		}
	}
}
