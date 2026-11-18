// Package transferencia exporta snapshots portáteis e prepara restaurações locais.
package transferencia

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"tars/internal/arquivolocal"
	"tars/internal/atualizacao"
	"tars/internal/dados"
	"tars/internal/sqliteuri"
)

const Formato = "tars-backup"
const LimiteBytes int64 = 64 << 30
const limiteArquivos = 200000

var caminhoBiblioteca = regexp.MustCompile(`^biblioteca/[1-9][0-9]*/[1-9][0-9]*/(conteudo\.md|original\.(md|markdown|txt|html|htm|docx|pdf|csv))$`)
var idValido = regexp.MustCompile(`^[a-f0-9]{32}$`)
var referenciaValida = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Arquivo struct {
	Tamanho int64  `json:"tamanho"`
	SHA256  string `json:"sha256"`
}
type Quantidades struct{ Itens, Projetos, Dias, Escolhas, Emails, Documentos, Versoes, Prompts, Chamadas, Planos int64 }
type Manifesto struct {
	Formato     string             `json:"formato"`
	Versao      int                `json:"versao"`
	CriadoEm    string             `json:"criado_em"`
	TARS        string             `json:"tars"`
	Quantidades Quantidades        `json:"quantidades"`
	Arquivos    map[string]Arquivo `json:"arquivos"`
}

func (m Manifesto) Data() string {
	t, err := time.Parse(time.RFC3339, m.CriadoEm)
	if err != nil {
		return m.CriadoEm
	}
	return t.In(dados.Local()).Format("02/01/2006 às 15:04")
}

type Preparado struct {
	ID        string    `json:"id"`
	Manifesto Manifesto `json:"manifesto"`
}

func novoID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
func NomeArquivo() string {
	id, err := novoID()
	if err != nil {
		return "tars-" + time.Now().UTC().Format("20060102-150405.000000000") + ".zip"
	}
	return "tars-" + time.Now().In(dados.Local()).Format("20060102-150405") + "-" + id[:8] + ".zip"
}
func abrir(p string, leitura bool) (*sql.DB, error) {
	uri, err := sqliteuri.Arquivo(p)
	if err != nil {
		return nil, err
	}
	if leitura {
		uri += "?mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)"
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
func quantidades(db *sql.DB) (Quantidades, error) {
	var q Quantidades
	for _, x := range []struct {
		t string
		p *int64
	}{{"item", &q.Itens}, {"projeto", &q.Projetos}, {"dia", &q.Dias}, {"escolha", &q.Escolhas}, {"email", &q.Emails}, {"documento", &q.Documentos}, {"versao", &q.Versoes}, {"prompt", &q.Prompts}, {"chamada_ia", &q.Chamadas}, {"plano", &q.Planos}} {
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + x.t).Scan(x.p); err != nil {
			return q, err
		}
	}
	return q, nil
}
func limparAcesso(db *sql.DB) error {
	// Credenciais não viajam e pastas externas precisam ser confirmadas neste PC.
	var tem int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='projeto_biblioteca'`).Scan(&tem); err != nil {
		return err
	}
	if tem > 0 {
		if _, err := db.Exec(`UPDATE projeto_biblioteca SET ativa=0`); err != nil {
			return err
		}
	}
	_, err := db.Exec(`PRAGMA secure_delete=ON; DELETE FROM config WHERE chave LIKE 'acesso.%'; VACUUM;`)
	return err
}
func arquivosBiblioteca(db *sql.DB) ([]string, map[string]string, error) {
	rows, err := db.Query(`SELECT documento_id,numero,extensao,sha256 FROM versao ORDER BY documento_id,numero`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var nomes []string
	hashes := map[string]string{}
	for rows.Next() {
		var doc int64
		var n int
		var ext, hash string
		if err := rows.Scan(&doc, &n, &ext, &hash); err != nil {
			return nil, nil, err
		}
		base := fmt.Sprintf("biblioteca/%d/%d/", doc, n)
		original := base + "original." + ext
		if !caminhoBiblioteca.MatchString(original) {
			return nil, nil, fmt.Errorf("caminho de documento inválido no banco")
		}
		nomes = append(nomes, original, base+"conteudo.md")
		hashes[original] = hash
	}
	return nomes, hashes, rows.Err()
}
func semLinks(raiz, nome string) error {
	p := raiz
	for _, parte := range strings.Split(nome, "/") {
		p = filepath.Join(p, parte)
		i, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if i.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("link simbólico no backup: %s", nome)
		}
	}
	return nil
}

// Exportar casa o snapshot do banco com os arquivos sob a trava da biblioteca.
// O arquivo não contém senhas do cofre nem material de autenticação da instalação.
func Exportar(ctx context.Context, db *sql.DB, dir, destino string) (Manifesto, error) {
	dados.BibliotecaMu.Lock()
	defer dados.BibliotecaMu.Unlock()
	m := Manifesto{Formato: Formato, Versao: 1, CriadoEm: dados.Agora(), TARS: atualizacao.Versao, Arquivos: map[string]Arquivo{}}
	tmp, err := os.MkdirTemp("", "tars-exportar-")
	if err != nil {
		return m, err
	}
	defer os.RemoveAll(tmp)
	banco := filepath.Join(tmp, "tars.db")
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, banco); err != nil {
		return m, fmt.Errorf("criar snapshot: %w", err)
	}
	copia, err := abrir(banco, false)
	if err != nil {
		return m, err
	}
	if err := dados.ValidarEsquemaBackup(copia); err != nil {
		copia.Close()
		return m, err
	}
	if err := limparAcesso(copia); err != nil {
		copia.Close()
		return m, err
	}
	m.Quantidades, err = quantidades(copia)
	if err != nil {
		copia.Close()
		return m, err
	}
	nomes, hashes, err := arquivosBiblioteca(copia)
	if erro := copia.Close(); err == nil {
		err = erro
	}
	if err != nil {
		return m, err
	}
	if len(nomes)+2 > limiteArquivos {
		return m, fmt.Errorf("backup com arquivos demais")
	}
	err = publicarZIP(destino, func(saida io.Writer) error {
		return escreverZIP(ctx, saida, dir, tmp, nomes, hashes, &m)
	})
	return m, err
}

// O nome final só passa a existir depois de o ZIP, inclusive seu diretório
// central, estar fechado e sincronizado. Listagem e download veem a mesma coisa.
func publicarZIP(destino string, escrever func(io.Writer) error) error {
	if _, err := os.Lstat(destino); err == nil {
		return &os.PathError{Op: "publicar", Path: destino, Err: os.ErrExist}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(destino)
	// A possibilidade de criar a nova cópia independe da limpeza de uma antiga.
	_ = LimparExportacoesInterrompidas(dir)
	id, err := novoID()
	if err != nil {
		return err
	}
	pasta := filepath.Join(dir, prefixoExportacao+id)
	if err := os.Mkdir(pasta, 0700); err != nil {
		return err
	}
	trava, err := arquivolocal.Travar(pasta, "uso.lock")
	if err != nil {
		os.Remove(pasta)
		return err
	}
	defer encerrarExportacao(pasta, trava)
	f, err := os.OpenFile(filepath.Join(pasta, "pacote.tmp"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = escrever(f)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return arquivolocal.PublicarNovo(f.Name(), destino)
}

func escreverZIP(ctx context.Context, saida io.Writer, dir, tmp string, nomes []string, hashes map[string]string, m *Manifesto) error {
	z := zip.NewWriter(saida)
	total := int64(0)
	for _, nome := range append([]string{"tars.db"}, nomes...) {
		if err := ctx.Err(); err != nil {
			return err
		}
		raiz := dir
		if nome == "tars.db" {
			raiz = tmp
		}
		if err := semLinks(raiz, nome); err != nil {
			return err
		}
		arq, err := os.Open(filepath.Join(raiz, filepath.FromSlash(nome)))
		if err != nil {
			return err
		}
		st, err := arq.Stat()
		if err != nil {
			arq.Close()
			return err
		}
		if !st.Mode().IsRegular() || st.Size() > LimiteBytes-total {
			arq.Close()
			return fmt.Errorf("backup inválido ou maior que 64 GB")
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: nome, Method: zip.Deflate})
		if err != nil {
			arq.Close()
			return err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(w, h), arq)
		fecharErr := arq.Close()
		if err == nil {
			err = fecharErr
		}
		if err != nil {
			return err
		}
		total += n
		hash := hex.EncodeToString(h.Sum(nil))
		if esperado := hashes[nome]; esperado != "" && hash != esperado {
			return fmt.Errorf("arquivo da biblioteca foi alterado: %s", nome)
		}
		m.Arquivos[nome] = Arquivo{Tamanho: n, SHA256: hash}
	}
	w, err := z.Create("manifesto.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(w).Encode(m); err != nil {
		return err
	}
	return z.Close()
}

func caminhoPermitido(s string) bool {
	return s == "tars.db" || s == "manifesto.json" || caminhoBiblioteca.MatchString(s)
}
func lerManifesto(z *zip.ReadCloser) (Manifesto, error) {
	var m Manifesto
	for _, f := range z.File {
		if f.Name != "manifesto.json" {
			continue
		}
		if f.UncompressedSize64 > 64<<20 {
			return m, fmt.Errorf("manifesto grande demais")
		}
		r, err := f.Open()
		if err != nil {
			return m, err
		}
		b, err := io.ReadAll(io.LimitReader(r, (64<<20)+1))
		r.Close()
		if err != nil {
			return m, err
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return m, fmt.Errorf("manifesto inválido")
		}
		if m.Formato != Formato || m.Versao != 1 {
			return m, fmt.Errorf("formato de backup não suportado")
		}
		if _, err := time.Parse(time.RFC3339, m.CriadoEm); err != nil {
			return m, fmt.Errorf("data do backup inválida")
		}
		return m, nil
	}
	return m, fmt.Errorf("o arquivo não é um backup do TARS")
}

// Preparar valida em pasta isolada. Nenhum dado da instalação atual é substituído.
func Preparar(ctx context.Context, dir, arquivo string) (Preparado, error) {
	return PrepararDaSessao(ctx, dir, arquivo, "")
}

func PrepararDaSessao(ctx context.Context, dir, arquivo, referencia string) (Preparado, error) {
	var p Preparado
	if referencia != "" && !referenciaValida.MatchString(referencia) {
		return p, fmt.Errorf("referência da sessão inválida")
	}
	z, err := zip.OpenReader(arquivo)
	if err != nil {
		return p, fmt.Errorf("arquivo ZIP inválido: %w", err)
	}
	defer z.Close()
	if len(z.File) > limiteArquivos {
		return p, fmt.Errorf("arquivos demais no backup")
	}
	vistos := map[string]bool{}
	total := int64(0)
	for _, f := range z.File {
		if vistos[f.Name] || !caminhoPermitido(f.Name) || f.Mode()&os.ModeSymlink != 0 || f.FileInfo().IsDir() {
			return p, fmt.Errorf("caminho inválido ou duplicado no backup: %s", f.Name)
		}
		vistos[f.Name] = true
		if f.UncompressedSize64 > uint64(LimiteBytes-total) {
			return p, fmt.Errorf("backup maior que 64 GB")
		}
		total += int64(f.UncompressedSize64)
	}
	if !vistos["tars.db"] {
		return p, fmt.Errorf("backup sem banco de dados")
	}
	p.Manifesto, err = lerManifesto(z)
	if err != nil {
		return p, err
	}
	if len(p.Manifesto.Arquivos) != len(z.File)-1 {
		return p, fmt.Errorf("a lista de arquivos do backup está incompleta")
	}
	p.ID, err = novoID()
	if err != nil {
		return p, err
	}
	raiz := filepath.Join(dir, ".importacoes")
	if err := dados.DiretorioPrivado(raiz); err != nil {
		return p, err
	}
	alvo := filepath.Join(raiz, p.ID)
	if err := os.Mkdir(alvo, 0700); err != nil {
		return p, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(alvo)
		}
	}()
	for _, f := range z.File {
		if f.Name == "manifesto.json" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return p, err
		}
		meta, existe := p.Manifesto.Arquivos[f.Name]
		if !existe || meta.Tamanho < 0 || uint64(meta.Tamanho) != f.UncompressedSize64 || len(meta.SHA256) != 64 {
			return p, fmt.Errorf("metadados inválidos: %s", f.Name)
		}
		destino := filepath.Join(alvo, filepath.FromSlash(f.Name))
		if err := dados.DiretorioPrivado(filepath.Dir(destino)); err != nil {
			return p, err
		}
		r, err := f.Open()
		if err != nil {
			return p, err
		}
		w, err := os.OpenFile(destino, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			r.Close()
			return p, err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(r, meta.Tamanho+1))
		fe := w.Close()
		re := r.Close()
		if err == nil {
			err = fe
		}
		if err == nil {
			err = re
		}
		if err != nil {
			return p, fmt.Errorf("ler arquivo do backup: %w", err)
		}
		if n != meta.Tamanho || hex.EncodeToString(h.Sum(nil)) != meta.SHA256 {
			return p, fmt.Errorf("integridade inválida: %s", f.Name)
		}
		if err := dados.RestringirArquivo(destino); err != nil {
			return p, err
		}
	}
	db, err := abrir(filepath.Join(alvo, "tars.db"), true)
	if err != nil {
		return p, err
	}
	if err := dados.ValidarEsquemaBackup(db); err != nil {
		db.Close()
		return p, err
	}
	q, err := quantidades(db)
	if err != nil {
		db.Close()
		return p, err
	}
	p.Manifesto.Quantidades = q
	nomes, hashes, err := arquivosBiblioteca(db)
	db.Close()
	if err != nil {
		return p, err
	}
	if len(nomes)+1 != len(p.Manifesto.Arquivos) {
		return p, fmt.Errorf("arquivos da biblioteca não correspondem ao banco")
	}
	for _, n := range nomes {
		meta, ok := p.Manifesto.Arquivos[n]
		if !ok {
			return p, fmt.Errorf("arquivo da biblioteca ausente: %s", n)
		}
		if hash := hashes[n]; hash != "" && hash != meta.SHA256 {
			return p, fmt.Errorf("original da biblioteca não corresponde à versão: %s", n)
		}
	}
	if err := dados.DiretorioPrivado(filepath.Join(alvo, "biblioteca")); err != nil {
		return p, err
	}
	db, err = abrir(filepath.Join(alvo, "tars.db"), false)
	if err != nil {
		return p, err
	}
	err = limparAcesso(db)
	fe := db.Close()
	if err == nil {
		err = fe
	}
	if err != nil {
		return p, err
	}
	f, err := os.Open(filepath.Join(alvo, "tars.db"))
	if err != nil {
		return p, err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	fe = f.Close()
	if err == nil {
		err = fe
	}
	if err != nil {
		return p, err
	}
	p.Manifesto.Arquivos["tars.db"] = Arquivo{Tamanho: n, SHA256: hex.EncodeToString(h.Sum(nil))}

	if referencia != "" {
		if err := os.WriteFile(filepath.Join(alvo, "sessao-"+referencia), nil, 0600); err != nil {
			return p, err
		}
	}
	if err := gravarJSON(filepath.Join(alvo, "preparado.json"), p); err != nil {
		return p, err
	}
	ok = true
	return p, nil
}
func Carregar(dir, id string) (Preparado, error) {
	var p Preparado
	if !idValido.MatchString(id) {
		return p, fmt.Errorf("importação inválida")
	}
	b, err := os.ReadFile(filepath.Join(dir, ".importacoes", id, "preparado.json"))
	if err != nil {
		return p, fmt.Errorf("prévia expirada; escolha o backup novamente")
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	if p.ID != id {
		return p, fmt.Errorf("identificador da importação inválido")
	}
	return p, nil
}
func removerPrevia(dir, id string) error {
	if !idValido.MatchString(id) {
		return fmt.Errorf("importação inválida")
	}
	return os.RemoveAll(filepath.Join(dir, ".importacoes", id))
}
func gravarJSON(p string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	id, err := novoID()
	if err != nil {
		return err
	}
	tmp := p + "." + id + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
func ListarBackups(dir string) ([]string, error) {
	es, err := os.ReadDir(filepath.Join(dir, "backups"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ns []string
	for _, e := range es {
		if !e.IsDir() && e.Type()&os.ModeSymlink == 0 && strings.HasSuffix(e.Name(), ".zip") {
			ns = append(ns, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ns)))
	return ns, nil
}
