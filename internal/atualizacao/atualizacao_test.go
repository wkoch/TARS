package atualizacao

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"tars/internal/dados"
)

func TestMaisNova(t *testing.T) {
	casos := []struct {
		atual, nova string
		quer        bool
	}{
		{"v0.2", "v0.2.1", true}, {"v0.2.1", "v0.2.1", false}, {"v0.2.1", "v0.2", false},
		{"v0.9.0", "v0.10.0", true}, {"v1.0.0", "v0.99.9", false}, {"0.2.0", "v0.3.0", true},
		{"v0.2.1", "v0.3.0-rc1", true}, {"dev", "v0.3.0", false}, {"v0.2", "lixo", false}, {"v0.2", "", false},
	}
	for _, c := range casos {
		if got := MaisNova(c.atual, c.nova); got != c.quer {
			t.Errorf("MaisNova(%q, %q) = %v", c.atual, c.nova, got)
		}
	}
}

type falso struct {
	srv      *httptest.Server
	binario  []byte
	tag      string
	digest   string
	draft    bool
	semAtivo bool
	arqHash  string
}

func novoFalso(t *testing.T, tag string) *falso {
	t.Helper()
	f := &falso{tag: tag, binario: []byte(strings.Repeat("TARS-NOVO-", 300))}
	soma := sha256.Sum256(f.binario)
	f.digest = "sha256:" + hex.EncodeToString(soma[:])
	nome := nomesDoAtivo()[0]
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/wkoch/TARS/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		ativos := ""
		if !f.semAtivo {
			dig := ""
			if f.digest != "" {
				dig = `,"digest":"` + f.digest + `"`
			}
			ativos = fmt.Sprintf(`{"name":%q,"browser_download_url":"%s/baixar/%s","size":%d%s}`, nome, f.srv.URL, nome, len(f.binario), dig)
			if f.arqHash != "" {
				ativos += fmt.Sprintf(`,{"name":"%s.sha256","browser_download_url":"%s/baixar/hash","size":80}`, nome, f.srv.URL)
			}
		}
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://github.com/wkoch/TARS/releases/tag/%s","draft":%v,"prerelease":false,"assets":[%s]}`, f.tag, f.tag, f.draft, ativos)
	})
	mux.HandleFunc("/baixar/hash", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, f.arqHash) })
	mux.HandleFunc("/baixar/"+nome, func(w http.ResponseWriter, r *http.Request) { w.Write(f.binario) })
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func atualizador(t *testing.T, f *falso, versao string) (*Atualizador, string) {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a := Novo(db, slog.New(slog.NewTextHandler(io.Discard, nil)), versao, "wkoch/TARS")
	a.baseAPI = f.srv.URL
	a.hostsOK = append(a.hostsOK, "127.0.0.1")
	exe := filepath.Join(t.TempDir(), "tars")
	if err := os.WriteFile(exe, []byte("VERSAO-ANTIGA"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.executavel = func() (string, error) { return exe, nil }
	return a, exe
}

func lerExe(t *testing.T, exe string) string {
	t.Helper()
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestVerificaEInstalaComHashConferido(t *testing.T) {
	f := novoFalso(t, "v0.3.0")
	a, exe := atualizador(t, f, "v0.2.1")
	if err := a.Verificar(context.Background()); err != nil {
		t.Fatal(err)
	}
	e := a.Estado()
	if e.Nova != "v0.3.0" || !e.PodeInstalar || e.Erro != "" || e.VerificadoEm == "" || !strings.HasPrefix(e.Notas, "https://github.com/") {
		t.Fatalf("estado: %+v", e)
	}
	if err := a.Instalar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if lerExe(t, exe) != string(f.binario) {
		t.Fatal("o executável não foi trocado")
	}
	if lerExe(t, exe+".antigo") != "VERSAO-ANTIGA" {
		t.Fatal("o executável antigo devia ficar de reserva")
	}
	if !a.Estado().Pronta {
		t.Fatal("depois de instalar devia estar pronta para reiniciar")
	}
	info, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Fatal("o executável novo precisa ser executável")
	}
}

func TestNaoInstalaComHashErradoOuSemHash(t *testing.T) {
	f := novoFalso(t, "v0.3.0")
	f.digest = "sha256:" + strings.Repeat("ab", 32)
	a, exe := atualizador(t, f, "v0.2.1")
	_ = a.Verificar(context.Background())
	if err := a.Instalar(context.Background()); err == nil || !strings.Contains(err.Error(), "não confere") {
		t.Fatalf("hash errado devia recusar: %v", err)
	}
	if lerExe(t, exe) != "VERSAO-ANTIGA" || a.Estado().Pronta || a.Estado().Erro == "" {
		t.Fatal("nada devia ter sido instalado")
	}

	f2 := novoFalso(t, "v0.3.0")
	f2.digest = ""
	a2, exe2 := atualizador(t, f2, "v0.2.1")
	_ = a2.Verificar(context.Background())
	if e := a2.Estado(); e.Nova == "" || e.PodeInstalar || !strings.Contains(e.Motivo, "SHA-256") {
		t.Fatalf("sem hash não pode instalar sozinho: %+v", e)
	}
	if err := a2.Instalar(context.Background()); err == nil {
		t.Fatal("sem hash devia recusar")
	}
	if lerExe(t, exe2) != "VERSAO-ANTIGA" {
		t.Fatal("nada devia ter sido instalado")
	}
}

func TestHashEmArquivoSeparado(t *testing.T) {
	f := novoFalso(t, "v0.3.0")
	soma := sha256.Sum256(f.binario)
	f.digest = ""
	f.arqHash = hex.EncodeToString(soma[:]) + "  " + nomesDoAtivo()[0] + "\n"
	a, exe := atualizador(t, f, "v0.2.1")
	_ = a.Verificar(context.Background())
	if !a.Estado().PodeInstalar {
		t.Fatalf("com arquivo de hash devia poder instalar: %+v", a.Estado())
	}
	if err := a.Instalar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if lerExe(t, exe) != string(f.binario) {
		t.Fatal("não trocou")
	}
}

func TestSemVersaoNovaRascunhoEDev(t *testing.T) {
	f := novoFalso(t, "v0.2.1")
	a, _ := atualizador(t, f, "v0.2.1")
	_ = a.Verificar(context.Background())
	if e := a.Estado(); e.Nova != "" || e.VerificadoEm == "" {
		t.Fatalf("mesma versão: %+v", e)
	}
	if err := a.Instalar(context.Background()); err == nil {
		t.Fatal("sem versão nova não há o que instalar")
	}
	f.tag, f.draft = "v9.0.0", true
	_ = a.Verificar(context.Background())
	if a.Estado().Nova != "" {
		t.Fatal("rascunho não conta")
	}
	f.draft = false
	ad, _ := atualizador(t, f, "dev")
	_ = ad.Verificar(context.Background())
	if e := ad.Estado(); e.Nova != "" || !strings.Contains(e.Motivo, "desenvolvimento") {
		t.Fatalf("versão dev não se atualiza: %+v", e)
	}
	f.semAtivo = true
	f.tag = "v1.0.0"
	a3, _ := atualizador(t, f, "v0.2.1")
	_ = a3.Verificar(context.Background())
	if e := a3.Estado(); e.Nova != "v1.0.0" || e.PodeInstalar {
		t.Fatalf("release sem arquivo da plataforma: %+v", e)
	}
}

func TestRecusaDownloadForaDoGitHub(t *testing.T) {
	db, _ := dados.Abrir(t.TempDir() + "/a.db")
	defer db.Close()
	a := Novo(db, slog.New(slog.NewTextHandler(io.Discard, nil)), "v0.2.1", "wkoch/TARS")
	for _, u := range []string{"http://github.com/x", "https://evil.example/tars", "https://github.com.evil.example/tars", "http://127.0.0.1:1/x", "ftp://github.com/x"} {
		if a.hostPermitido(u) {
			t.Errorf("devia recusar %q", u)
		}
	}
	for _, u := range []string{"https://github.com/wkoch/TARS/releases/download/v1/tars", "https://objects.githubusercontent.com/abc"} {
		if !a.hostPermitido(u) {
			t.Errorf("devia aceitar %q", u)
		}
	}
}

func TestTrocarRestauraSeFalhar(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "tars")
	os.WriteFile(exe, []byte("ANTIGO"), 0o755)
	if err := Trocar(exe, []byte("pequeno")); err == nil {
		t.Fatal("arquivo minúsculo devia ser recusado")
	}
	if lerExe(t, exe) != "ANTIGO" {
		t.Fatal("o original não pode mudar")
	}
	if err := Trocar(filepath.Join(dir, "sumiu"), []byte(strings.Repeat("x", 2000))); err == nil {
		t.Fatal("sem executável original devia falhar")
	}
	if _, err := os.Stat(filepath.Join(dir, "sumiu.novo")); err == nil {
		t.Fatal("não pode sobrar arquivo temporário")
	}
}

func TestInstalacoesSimultaneasPreservamExecutavelAnterior(t *testing.T) {
	db, err := dados.Abrir(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exe := filepath.Join(t.TempDir(), "tars")
	if err := os.WriteFile(exe, []byte("versão anterior"), 0700); err != nil {
		t.Fatal(err)
	}
	a := Novo(db, slog.New(slog.NewTextHandler(io.Discard, nil)), "v1.0.0", "exemplo/tars")
	a.executavel = func() (string, error) { return exe, nil }
	conteudo := strings.Repeat("binário fictício", 100)
	tag := "v1.1.0"
	var downloads atomic.Int32
	a.cliente.Transport = transporteAuditoria(func(r *http.Request) (*http.Response, error) {
		corpo := conteudo
		if r.URL.Host == "api.github.com" {
			corpo = fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":"https://github.com/exemplo/tars/binario","digest":"sha256:%x"}]}`,
				tag, nomesDoAtivo()[0], sha256.Sum256([]byte(conteudo)))
		} else {
			downloads.Add(1)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(corpo)), Request: r}, nil
	})
	if err := a.Verificar(context.Background()); err != nil {
		t.Fatal(err)
	}
	resultados := make(chan error, 2)
	for range 2 {
		go func() { resultados <- a.Instalar(context.Background()) }()
	}
	for range 2 {
		if err := <-resultados; err != nil {
			t.Error(err)
		}
	}
	if downloads.Load() != 1 || !a.Estado().Pronta || lerExe(t, exe) != conteudo || lerExe(t, exe+".antigo") != "versão anterior" {
		t.Fatal("repetir a instalação alterou a cópia de recuperação ou o binário")
	}
	// No Linux o processo em uso já pode aparecer com o nome da reserva.
	a.executavel = func() (string, error) { return exe + ".antigo", nil }
	tag, conteudo = "v1.2.0", strings.Repeat("segunda versão", 150)
	if err := a.Verificar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := a.Instalar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !a.Estado().Pronta || lerExe(t, exe) != conteudo || lerExe(t, exe+".antigo") != "versão anterior" {
		t.Fatal("uma nova release antes do reinício deve preservar a reserva original")
	}
}
