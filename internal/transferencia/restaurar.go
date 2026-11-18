package transferencia

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"tars/internal/dados"
)

var pendenciaMu sync.Mutex
var ErrPendenciaMudou = errors.New("a restauração preparada mudou; recarregue a tela Dados")

type restauracao struct {
	ID                 string
	BancoAnterior      bool
	BibliotecaAnterior bool
	Concluida          bool
	Backup             string
}

func Pendente(dir string) (Preparado, error) {
	var p Preparado
	b, err := os.ReadFile(filepath.Join(dir, "importacao-pendente.json"))
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	if !idValido.MatchString(p.ID) {
		return p, fmt.Errorf("pendência inválida")
	}
	return p, nil
}
func Agendar(dir, id string) error {
	pendenciaMu.Lock()
	defer pendenciaMu.Unlock()
	p, err := Carregar(dir, id)
	if err != nil {
		return err
	}
	atual, err := Pendente(dir)
	if err != nil {
		return err
	}
	if atual.ID != "" {
		return fmt.Errorf("já existe uma restauração preparada; cancele-a antes")
	}
	if err = conferirPreparado(dir, p); err != nil {
		return err
	}
	return gravarJSON(filepath.Join(dir, "importacao-pendente.json"), p)
}
func Cancelar(dir, id string) error {
	pendenciaMu.Lock()
	defer pendenciaMu.Unlock()
	p, err := Pendente(dir)
	if err != nil {
		return err
	}
	if p.ID == "" {
		return nil
	}
	if p.ID != id {
		return ErrPendenciaMudou
	}
	if err = os.Remove(filepath.Join(dir, "importacao-pendente.json")); err != nil {
		return err
	}
	return removerPrevia(dir, p.ID)
}

// DescartarPrevia atende ao botão da prévia. Outra aba pode já tê-la confirmado.
func DescartarPrevia(dir, id string) error {
	pendenciaMu.Lock()
	defer pendenciaMu.Unlock()
	p, err := Pendente(dir)
	if err != nil {
		return err
	}
	if p.ID != "" && p.ID == id {
		return fmt.Errorf("essa restauração já foi preparada; confira a pendência na tela Dados")
	}
	return removerPrevia(dir, id)
}
func conferirPreparado(dir string, p Preparado) error {
	raiz := filepath.Join(dir, ".importacoes", p.ID)
	for nome, meta := range p.Manifesto.Arquivos {
		if !caminhoPermitido(nome) || nome == "manifesto.json" {
			return fmt.Errorf("caminho inválido na prévia")
		}
		if err := semLinks(raiz, nome); err != nil {
			return err
		}
		f, err := os.Open(filepath.Join(raiz, filepath.FromSlash(nome)))
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(f, meta.Tamanho+1))
		f.Close()
		if err != nil {
			return err
		}
		if n != meta.Tamanho || hex.EncodeToString(h.Sum(nil)) != meta.SHA256 {
			return fmt.Errorf("a prévia foi alterada; importe novamente")
		}
	}
	return nil
}
func existe(p string) bool { _, err := os.Lstat(p); return err == nil }
func recuperar(dir string, j restauracao) error {
	if !idValido.MatchString(j.ID) {
		return fmt.Errorf("registro de restauração inválido")
	}
	rollback := filepath.Join(dir, ".restauracao", j.ID)
	if !j.Concluida {
		for _, x := range []struct {
			nome     string
			anterior bool
		}{{"tars.db", j.BancoAnterior}, {"biblioteca", j.BibliotecaAnterior}} {
			ativo := filepath.Join(dir, x.nome)
			antigo := filepath.Join(rollback, x.nome)
			if existe(antigo) {
				if err := os.RemoveAll(ativo); err != nil {
					return err
				}
				if err := os.Rename(antigo, ativo); err != nil {
					return err
				}
			} else if !x.anterior && !existe(filepath.Join(dir, ".importacoes", j.ID, x.nome)) {
				if err := os.RemoveAll(ativo); err != nil {
					return err
				}
			}
		}
	}
	if err := os.Remove(filepath.Join(dir, "importacao-pendente.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := removerPrevia(dir, j.ID); err != nil {
		return err
	}
	if err := os.RemoveAll(rollback); err != nil {
		return err
	}
	return os.Remove(filepath.Join(dir, "restauracao.json"))
}

// AplicarPendente só pode rodar na abertura, antes de qualquer conexão ou serviço.
// O diário permite recuperar a instalação anterior após uma interrupção na troca.
func AplicarPendente(ctx context.Context, dir string) error {
	pendenciaMu.Lock()
	defer pendenciaMu.Unlock()
	diario := filepath.Join(dir, "restauracao.json")
	if b, err := os.ReadFile(diario); err == nil {
		var j restauracao
		if err = json.Unmarshal(b, &j); err != nil {
			return err
		}
		if err = recuperar(dir, j); err != nil {
			return fmt.Errorf("recuperar restauração: %w", err)
		}
		mensagem := "Restauração concluída. Crie sua nova senha para entrar."
		if !j.Concluida {
			mensagem = "A restauração foi interrompida. Os dados anteriores foram recuperados; confira o backup novamente para restaurar."
		}
		return gravarResultado(dir, Resultado{Aplicada: j.Concluida, Mensagem: mensagem, Backup: j.Backup})
	} else if !os.IsNotExist(err) {
		return err
	}
	p, err := Pendente(dir)
	if err != nil {
		return cancelarAntesDaTroca(dir, err)
	}
	if p.ID == "" {
		return nil
	}
	if err = conferirPreparado(dir, p); err != nil {
		return cancelarAntesDaTroca(dir, err)
	}
	j := restauracao{ID: p.ID, BancoAnterior: existe(filepath.Join(dir, "tars.db")), BibliotecaAnterior: existe(filepath.Join(dir, "biblioteca"))}
	if j.BancoAnterior {
		db, err := dados.Abrir(filepath.Join(dir, "tars.db"))
		if err != nil {
			return err
		}
		if err = dados.DiretorioPrivado(filepath.Join(dir, "backups")); err != nil {
			db.Close()
			return err
		}
		j.Backup = "antes-da-importacao-" + NomeArquivo()
		_, err = Exportar(ctx, db, dir, filepath.Join(dir, "backups", j.Backup))
		if err == nil {
			var ocupado, paginas, copiadas int
			err = db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&ocupado, &paginas, &copiadas)
			if err == nil && (ocupado != 0 || paginas != copiadas) {
				err = fmt.Errorf("o banco continua em uso; feche as outras conexões antes de restaurar")
			}
		}
		fe := db.Close()
		if err == nil {
			err = fe
		}
		if err != nil {
			return cancelarAntesDaTroca(dir, fmt.Errorf("criar cópia antes de restaurar: %w", err))
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	rollback := filepath.Join(dir, ".restauracao", j.ID)
	if err = dados.DiretorioPrivado(rollback); err != nil {
		return err
	}
	if err = gravarJSON(diario, j); err != nil {
		return err
	}
	aplicar := func() error {
		for _, x := range []struct {
			nome     string
			anterior bool
		}{{"tars.db", j.BancoAnterior}, {"biblioteca", j.BibliotecaAnterior}} {
			if x.anterior {
				if err := os.Rename(filepath.Join(dir, x.nome), filepath.Join(rollback, x.nome)); err != nil {
					return err
				}
			}
			if err := os.Rename(filepath.Join(dir, ".importacoes", j.ID, x.nome), filepath.Join(dir, x.nome)); err != nil {
				return err
			}
		}
		j.Concluida = true
		return gravarJSON(diario, j)
	}
	if err = aplicar(); err != nil {
		j.Concluida = false
		if re := recuperar(dir, j); re != nil {
			return fmt.Errorf("restaurar: %v; recuperar: %w", err, re)
		}
		return gravarResultado(dir, Resultado{Mensagem: "A restauração não foi aplicada. Os dados anteriores foram recuperados. Confira o backup novamente.", Backup: j.Backup})
	}
	if err = recuperar(dir, j); err != nil {
		return err
	}
	return gravarResultado(dir, Resultado{Aplicada: true, Mensagem: "Restauração concluída. Os dados do backup já estão em uso.", Backup: j.Backup})
}

// Resultado mantém o recado de uma restauração fora do banco substituído.
type Resultado struct {
	Aplicada bool
	Mensagem string
	Backup   string
}

func gravarResultado(dir string, r Resultado) error {
	return gravarJSON(filepath.Join(dir, "restauracao-resultado.json"), r)
}
func UltimoResultado(dir string) (Resultado, error) {
	var r Resultado
	b, err := os.ReadFile(filepath.Join(dir, "restauracao-resultado.json"))
	if os.IsNotExist(err) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(b, &r)
	return r, err
}
func cancelarAntesDaTroca(dir string, causa error) error {
	if err := gravarResultado(dir, Resultado{Mensagem: "A restauração não foi aplicada. Os dados atuais foram preservados. Confira o backup novamente. Detalhe: " + causa.Error()}); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, "importacao-pendente.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
