// Package atualizacao confere se há uma release mais nova do TARS no GitHub e,
// se o dono permitir, baixa, confere o hash SHA-256 e troca o executável.
//
// A única coisa que sai do PC é um GET público às releases do projeto: nenhum
// dado do usuário vai junto. O arquivo só é instalado se o SHA-256 publicado
// bater com o do arquivo baixado; sem hash publicado, não instala sozinho.
package atualizacao

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"tars/internal/arquivolocal"
	"tars/internal/dados"
)

// Versao é a versão deste código. Uma release a troca com
// -ldflags "-X tars/internal/atualizacao.Versao=vX.Y.Z".
var Versao = "v0.10.0"

// Repositorio é o "dono/nome" no GitHub de onde saem as releases.
const Repositorio = "wkoch/TARS"

const (
	limiteBaixar = 200 << 20 // 200 MB
	intervalo    = 6 * time.Hour
)

// Estado é o que a tela mostra.
type Estado struct {
	Atual        string
	Nova         string // vazio = sem versão mais nova
	Notas        string // página da release
	VerificadoEm string
	Erro         string
	Pronta       bool // instalada; falta reiniciar
	PodeInstalar bool
	Motivo       string // por que não pode instalar sozinho
}

type ativo struct {
	Nome    string `json:"name"`
	URL     string `json:"browser_download_url"`
	Tamanho int64  `json:"size"`
	Resumo  string `json:"digest"`
}

type release struct {
	Tag    string  `json:"tag_name"`
	URL    string  `json:"html_url"`
	Draft  bool    `json:"draft"`
	Pre    bool    `json:"prerelease"`
	Ativos []ativo `json:"assets"`
}

// Atualizador faz a verificação e a instalação.
type Atualizador struct {
	db      *sql.DB
	log     *slog.Logger
	versao  string
	repo    string
	baseAPI string
	cliente *http.Client
	// hostsOK são os hosts de download aceitos; testes acrescentam o do servidor falso.
	hostsOK []string
	// executavel devolve o caminho do binário em uso.
	executavel func() (string, error)
	agora      func() time.Time

	operacao         sync.Mutex // verificar e instalar compartilham a release e o executável
	destinoInstalado string     // nome original no disco, mesmo após renomear o processo em execução
	mu               sync.Mutex
	estado           Estado
	rel              *release
}

// Novo cria o atualizador para a versão e o repositório dados.
func Novo(db *sql.DB, log *slog.Logger, versao, repo string) *Atualizador {
	a := &Atualizador{
		db: db, log: log, versao: versao, repo: repo,
		baseAPI:    "https://api.github.com",
		cliente:    &http.Client{Timeout: 5 * time.Minute},
		hostsOK:    []string{"github.com", "api.github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com"},
		executavel: os.Executable,
		agora:      time.Now,
		estado:     Estado{Atual: versao},
	}
	// Cada redirecionamento do download também tem de ficar nos hosts do GitHub.
	a.cliente.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !a.hostPermitido(req.URL.String()) {
			return errors.New("redirecionamento recusado")
		}
		return nil
	}
	return a
}

// Estado devolve uma cópia do estado atual.
func (a *Atualizador) Estado() Estado {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.estado
}

func (a *Atualizador) modo() string {
	var v string
	if err := a.db.QueryRow(`SELECT valor FROM config WHERE chave = 'atualizacao.modo'`).Scan(&v); err != nil {
		return "automatico"
	}
	switch v {
	case "avisar", "desligado":
		return v
	}
	return "automatico"
}

// Iniciar roda a verificação em segundo plano, a cada 6 horas, até o contexto acabar.
func (a *Atualizador) Iniciar(ctx context.Context) <-chan struct{} {
	pronto := make(chan struct{})
	go func() {
		defer close(pronto)
		espera := 45 * time.Second
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(espera):
			}
			espera = intervalo
			modo := a.modo()
			if modo == "desligado" {
				continue
			}
			if err := a.Verificar(ctx); err != nil {
				a.log.Warn("atualização: verificar", "erro", err)
				continue
			}
			e := a.Estado()
			if modo == "automatico" && e.Nova != "" && e.PodeInstalar && !e.Pronta {
				if err := a.Instalar(ctx); err != nil {
					a.log.Warn("atualização: instalar", "erro", err)
				}
			}
		}
	}()
	return pronto
}

// versaoNum lê "v1.2.3" (ou "1.2.3-rc1") como três números.
func versaoNum(v string) ([3]int, bool) {
	var n [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	partes := strings.Split(v, ".")
	if len(partes) == 0 || len(partes) > 3 {
		return n, false
	}
	for i, p := range partes {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return n, false
		}
		n[i] = x
	}
	return n, true
}

// MaisNova diz se candidata é uma versão maior que atual.
func MaisNova(atual, candidata string) bool {
	a, ok1 := versaoNum(atual)
	c, ok2 := versaoNum(candidata)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if c[i] != a[i] {
			return c[i] > a[i]
		}
	}
	return false
}

func nomesDoAtivo() []string {
	if runtime.GOOS == "windows" {
		return []string{"tars-windows.exe", "tars.exe"}
	}
	return []string{"tars-linux", "tars", "tars-linux-amd64"}
}

func (a *Atualizador) hostPermitido(u string) bool {
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" && !a.testeHTTP(p) {
		return false
	}
	for _, h := range a.hostsOK {
		if strings.EqualFold(p.Hostname(), h) {
			return true
		}
	}
	return false
}

// testeHTTP deixa os testes usarem http://127.0.0.1; em produção hostsOK nunca o contém.
func (a *Atualizador) testeHTTP(p *url.URL) bool {
	return p.Scheme == "http" && (p.Hostname() == "127.0.0.1")
}

func (a *Atualizador) definir(f func(e *Estado)) {
	a.mu.Lock()
	f(&a.estado)
	a.mu.Unlock()
}

// Verificar consulta a última release e atualiza o Estado.
func (a *Atualizador) Verificar(ctx context.Context) error {
	a.operacao.Lock()
	defer a.operacao.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, ok := versaoNum(a.versao); !ok {
		a.definir(func(e *Estado) {
			e.Erro = ""
			e.Nova = ""
			e.Motivo = "esta é uma versão de desenvolvimento"
		})
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseAPI+"/repos/"+a.repo+"/releases/latest", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "TARS-atualizador")
	resp, err := a.cliente.Do(req)
	if err != nil {
		a.definir(func(e *Estado) { e.Erro = "Não foi possível consultar o GitHub: " + err.Error() })
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		err := errors.New("O GitHub não encontrou uma release pública para verificar (404).")
		a.mu.Lock()
		a.rel = nil
		a.estado.Erro = err.Error()
		a.estado.Nova, a.estado.Notas, a.estado.Motivo = "", "", ""
		a.estado.Pronta, a.estado.PodeInstalar = false, false
		a.mu.Unlock()
		return err
	}
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("o GitHub respondeu %d", resp.StatusCode)
		a.definir(func(e *Estado) { e.Erro = err.Error() })
		return err
	}
	var r release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		a.definir(func(e *Estado) { e.Erro = "Resposta do GitHub ilegível." })
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.estado.Erro = ""
	a.estado.VerificadoEm = a.agora().Format("02/01 15:04")
	if r.Draft || r.Pre || !MaisNova(a.versao, r.Tag) {
		a.estado.Nova, a.estado.Notas, a.estado.PodeInstalar, a.estado.Motivo = "", "", false, ""
		a.estado.Pronta = false
		a.rel = nil
		return nil
	}
	a.rel = &r
	a.estado.Pronta = a.estado.Pronta && a.estado.Nova == r.Tag
	a.estado.Nova = r.Tag
	a.estado.Notas = ""
	if u := r.URL; strings.HasPrefix(u, "https://github.com/") {
		a.estado.Notas = u
	}
	a.estado.PodeInstalar, a.estado.Motivo = a.podeInstalar(&r)
	return nil
}

// escolher acha o arquivo desta plataforma na release.
func escolher(r *release) *ativo {
	for _, nome := range nomesDoAtivo() {
		for i := range r.Ativos {
			if r.Ativos[i].Nome == nome {
				return &r.Ativos[i]
			}
		}
	}
	return nil
}

func (a *Atualizador) podeInstalar(r *release) (bool, string) {
	at := escolher(r)
	if at == nil {
		return false, "a release não traz o arquivo para " + runtime.GOOS
	}
	if !a.hostPermitido(at.URL) {
		return false, "o endereço de download não é do GitHub"
	}
	if at.Tamanho > limiteBaixar {
		return false, "o arquivo é grande demais"
	}
	if hashPublicado(at) == "" && !temArquivoDeHash(r, at) {
		return false, "a release não publica o hash SHA-256"
	}
	return true, ""
}

func hashHex(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "sha256:")
	if len(s) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(s); err != nil {
		return ""
	}
	return s
}

// hashPublicado devolve o SHA-256 que o GitHub guarda junto do arquivo (campo digest).
func hashPublicado(at *ativo) string {
	return hashHex(at.Resumo)
}

func arquivoDeHash(r *release, at *ativo) *ativo {
	for i := range r.Ativos {
		n := r.Ativos[i].Nome
		if n == at.Nome+".sha256" || n == "SHA256SUMS" || n == "checksums.txt" || n == "SHA256SUMS.txt" {
			return &r.Ativos[i]
		}
	}
	return nil
}

func temArquivoDeHash(r *release, at *ativo) bool { return arquivoDeHash(r, at) != nil }

func (a *Atualizador) baixar(ctx context.Context, u string, max int64) ([]byte, error) {
	if !a.hostPermitido(u) {
		return nil, errors.New("endereço de download recusado")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TARS-atualizador")
	resp, err := a.cliente.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download respondeu %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("arquivo maior que o limite")
	}
	return b, nil
}

// esperado descobre o hash que o arquivo deve ter.
func (a *Atualizador) esperado(ctx context.Context, r *release, at *ativo) (string, error) {
	if h := hashPublicado(at); h != "" {
		return h, nil
	}
	f := arquivoDeHash(r, at)
	if f == nil {
		return "", errors.New("a release não publica o hash SHA-256")
	}
	b, err := a.baixar(ctx, f.URL, 1<<20)
	if err != nil {
		return "", err
	}
	for _, linha := range strings.Split(string(b), "\n") {
		campos := strings.Fields(linha)
		if len(campos) == 0 {
			continue
		}
		h := hashHex(campos[0])
		if h == "" {
			continue
		}
		if len(campos) == 1 || strings.TrimPrefix(campos[len(campos)-1], "*") == at.Nome {
			return h, nil
		}
	}
	return "", errors.New("hash não encontrado no arquivo de hashes")
}

// Instalar baixa a release achada por Verificar, confere o hash e troca o executável.
func (a *Atualizador) Instalar(ctx context.Context) error {
	a.operacao.Lock()
	defer a.operacao.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	r := a.rel
	pronta := a.estado.Pronta
	a.mu.Unlock()
	if r == nil {
		return errors.New("nenhuma versão nova para instalar; verifique primeiro")
	}
	if pronta {
		return nil
	}
	if ok, motivo := a.podeInstalar(r); !ok {
		return errors.New(motivo)
	}
	at := escolher(r)
	esperado, err := a.esperado(ctx, r, at)
	if err != nil {
		a.definir(func(e *Estado) { e.Erro = "Não foi possível conferir o hash: " + err.Error() })
		return err
	}
	b, err := a.baixar(ctx, at.URL, limiteBaixar)
	if err != nil {
		a.definir(func(e *Estado) { e.Erro = "Download falhou: " + err.Error() })
		return err
	}
	soma := sha256.Sum256(b)
	if hex.EncodeToString(soma[:]) != esperado {
		err := errors.New("o hash do arquivo baixado não confere com o publicado; nada foi instalado")
		a.definir(func(e *Estado) { e.Erro = err.Error() })
		return err
	}
	exe := a.destinoInstalado
	if exe == "" {
		exe, err = a.executavel()
		if err != nil {
			return err
		}
		err = Trocar(exe, b)
	} else {
		err = trocar(exe, b, true)
	}
	if err != nil {
		a.definir(func(e *Estado) { e.Erro = "Não foi possível trocar o executável: " + err.Error() })
		return err
	}
	a.destinoInstalado = exe
	a.definir(func(e *Estado) { e.Pronta, e.Erro = true, "" })
	a.log.Info("atualização instalada; reinicie para usar", "versao", r.Tag)
	_ = dados.GravarConfig(a.db, map[string]string{"atualizacao.instalada": r.Tag})
	return nil
}

// Trocar prepara a reserva enquanto o nome de entrada ainda aponta para a
// versão em uso. A publicação final não retira o executável antes da troca.
func Trocar(exe string, novo []byte) error {
	return trocar(exe, novo, false)
}

func trocar(exe string, novo []byte, reservaFeita bool) error {
	if len(novo) < 1024 {
		return errors.New("arquivo novo pequeno demais")
	}
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	info, err := os.Stat(exe)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("o executável deve ser um arquivo regular")
	}
	trava, err := travarExecutavel(exe)
	if err != nil {
		return err
	}
	defer trava.Close()
	// Um publicador de outra pasta de dados pode ter concluído enquanto
	// decidíamos qual executável reservar.
	atual, err := os.Stat(exe)
	if err != nil {
		return err
	}
	if !os.SameFile(info, atual) {
		return errors.New("outro processo atualizou o executável. Reinicie o TARS")
	}
	dir := filepath.Dir(exe)
	tmp, err := temporarioExecutavel(dir, bytes.NewReader(novo), info.Mode().Perm())
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	raiz, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer raiz.Close()
	if !reservaFeita {
		if err := guardarReserva(exe, info); err != nil {
			return fmt.Errorf("guardar a versão anterior: %w", err)
		}
	} else if reserva, err := os.Lstat(exe + ".antigo"); err != nil || !reserva.Mode().IsRegular() {
		return errors.New("a reserva da versão anterior mudou. Reinicie o TARS")
	}
	// Root.Rename pede ao Windows a substituição no mesmo diretório com
	// semântica POSIX quando o volume oferece esse recurso.
	if err := raiz.Rename(filepath.Base(tmp), filepath.Base(exe)); err != nil {
		return fmt.Errorf("o sistema não permitiu substituir o executável em uso. O original continua disponível: %w", err)
	}
	return nil
}

func travarExecutavel(exe string) (*os.File, error) {
	f, err := arquivolocal.Travar(filepath.Dir(exe), "."+filepath.Base(exe)+".atualizacao.lock")
	if errors.Is(err, arquivolocal.ErrEmUso) {
		return nil, errors.New("outro processo está atualizando o mesmo executável")
	}
	return f, err
}

func temporarioExecutavel(dir string, conteudo io.Reader, modo os.FileMode) (string, error) {
	tmp, err := os.CreateTemp(dir, ".tars-atualizacao-*")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(tmp, conteudo)
	if err == nil {
		err = tmp.Chmod(modo)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

func guardarReserva(exe string, original os.FileInfo) error {
	antigo := exe + ".antigo"
	if err := os.Link(exe, antigo); err == nil {
		return nil
	}
	// Uma tentativa anterior pode ter terminado entre a reserva e a publicação.
	if existente, err := os.Lstat(antigo); err == nil {
		if os.SameFile(original, existente) {
			return nil
		}
		if existente.Mode().IsRegular() && existente.Size() == original.Size() {
			a, err := hashExecutavel(antigo)
			if err != nil {
				return err
			}
			b, err := hashExecutavel(exe)
			if err != nil {
				return err
			}
			if bytes.Equal(a, b) {
				return nil
			}
		}
		return errors.New("já existe uma reserva diferente da versão em uso")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// Em volumes sem hard links, publicar uma cópia completa e fechada.
	f, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer f.Close()
	tmp, err := temporarioExecutavel(filepath.Dir(exe), f, original.Mode().Perm())
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	return arquivolocal.PublicarNovo(tmp, antigo)
}

func hashExecutavel(caminho string) ([]byte, error) {
	f, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return h.Sum(nil), err
}

// LimparAntigo apaga o executável da atualização anterior, se sobrou.
func LimparAntigo() {
	if exe, err := os.Executable(); err == nil {
		limparReserva(exe)
	}
}

func limparReserva(exe string) {
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return
	}
	antigo := exe + ".antigo"
	reserva, err := os.Lstat(antigo)
	if err != nil || !reserva.Mode().IsRegular() {
		return
	}
	trava, err := travarExecutavel(exe)
	if err != nil {
		return
	}
	defer trava.Close()
	// A abertura só recolhe a reserva que já observou. Se outra instalação
	// começou, o novo arquivo de recuperação deve permanecer com seu dono.
	mesma, err := os.Lstat(antigo)
	if err == nil && os.SameFile(reserva, mesma) {
		_ = os.Remove(antigo)
	}
}
