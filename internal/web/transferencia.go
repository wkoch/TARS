package web

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"tars/internal/acesso"
	"tars/internal/dados"
	"tars/internal/transferencia"
)

func (s *Servidor) dadosTransferencia(d map[string]any, r *http.Request) error {
	p, err := transferencia.Pendente(s.dirDados)
	if err != nil {
		return err
	}
	d["ResultadoRestauracao"], err = transferencia.UltimoResultado(s.dirDados)
	if err != nil {
		return err
	}
	d["ImportacaoPendente"] = p
	d["Backups"], err = transferencia.ListarBackups(s.dirDados)
	if err != nil {
		return err
	}
	if id := r.URL.Query().Get("previa"); id != "" {
		previa, err := transferencia.Carregar(s.dirDados, id)
		if err != nil {
			d["ErroDados"] = err.Error()
		} else {
			d["PreviaImportacao"] = previa
		}
	}
	d["BackupCriado"] = r.URL.Query().Get("criado") == "1"
	return nil
}
func (s *Servidor) exportarDados(w http.ResponseWriter, r *http.Request) {
	if s.dirDados == "" {
		http.Error(w, "A pasta de dados não está disponível. Reinicie o TARS.", 503)
		return
	}
	local := r.FormValue("guardar") == "true"
	dir := filepath.Join(s.dirDados, "backups")
	if !local {
		var err error
		dir, err = os.MkdirTemp("", "tars-download-")
		if err != nil {
			s.erro(w, err)
			return
		}
		defer os.RemoveAll(dir)
	}
	if err := dados.DiretorioPrivado(dir); err != nil {
		s.erro(w, err)
		return
	}
	nome := transferencia.NomeArquivo()
	p := filepath.Join(dir, nome)
	if _, err := transferencia.Exportar(r.Context(), s.db, s.dirDados, p); err != nil {
		s.paginaErro(w, 500, "O backup não foi criado", err.Error())
		return
	}
	if local {
		http.Redirect(w, r, "/config?aba=dados&criado=1", 303)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, nome))
	w.Header().Set("Content-Type", "application/zip")
	http.ServeFile(w, r, p)
}
func (s *Servidor) importarDados(w http.ResponseWriter, r *http.Request) {
	if s.dirDados == "" {
		http.Error(w, "A pasta de dados não está disponível. Reinicie o TARS.", 503)
		return
	}
	f, _, err := r.FormFile("backup")
	if err != nil {
		s.paginaErro(w, 400, "Escolha um backup", "Selecione um arquivo ZIP exportado pelo TARS.")
		return
	}
	defer f.Close()
	tmp, err := os.CreateTemp("", "tars-importar-*.zip")
	if err != nil {
		s.erro(w, err)
		return
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, io.LimitReader(f, transferencia.LimiteBytes+1))
	fe := tmp.Close()
	if err == nil {
		err = fe
	}
	if err != nil {
		s.erro(w, err)
		return
	}
	var referencia string
	if cookie, err := r.Cookie(cookieSessao); err == nil {
		referencia = acesso.ReferenciaSessao(cookie.Value)
	}
	p, err := transferencia.PrepararDaSessao(r.Context(), s.dirDados, tmp.Name(), referencia)
	if err != nil {
		s.paginaErro(w, 400, "O backup não pôde ser importado", err.Error())
		return
	}
	http.Redirect(w, r, "/config?aba=dados&previa="+p.ID, 303)
}
func (s *Servidor) confirmarImportacao(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("substituir") != "true" {
		s.paginaErro(w, 400, "Confirme a substituição", "Marque a confirmação para preparar a restauração.")
		return
	}
	if err := transferencia.Agendar(s.dirDados, r.FormValue("id")); err != nil {
		s.paginaErro(w, 400, "A restauração não foi preparada", err.Error())
		return
	}
	http.Redirect(w, r, "/config?aba=dados", 303)
}
func (s *Servidor) cancelarImportacao(w http.ResponseWriter, r *http.Request) {
	if err := transferencia.Cancelar(s.dirDados, r.PostFormValue("id")); err != nil {
		if errors.Is(err, transferencia.ErrPendenciaMudou) {
			s.paginaErro(w, http.StatusConflict, "A restauração continua preparada", err.Error())
		} else {
			s.erro(w, err)
		}
		return
	}
	http.Redirect(w, r, "/config?aba=dados", 303)
}

func (s *Servidor) descartarPrevia(w http.ResponseWriter, r *http.Request) {
	if s.dirDados == "" {
		http.Error(w, "A pasta de dados não está disponível. Reinicie o TARS.", http.StatusServiceUnavailable)
		return
	}
	if err := transferencia.DescartarPrevia(s.dirDados, r.PostFormValue("id")); err != nil {
		s.paginaErro(w, http.StatusBadRequest, "A prévia não foi descartada", err.Error())
		return
	}
	http.Redirect(w, r, "/config?aba=dados", http.StatusSeeOther)
}
func (s *Servidor) baixarBackup(w http.ResponseWriter, r *http.Request) {
	nome := r.PathValue("nome")
	if filepath.Base(nome) != nome || strings.ContainsAny(nome, "/\\") || !strings.HasSuffix(nome, ".zip") {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(s.dirDados, "backups", nome)
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, nome))
	http.ServeFile(w, r, p)
}
