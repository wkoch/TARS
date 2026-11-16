package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/atualizacao"
	"tars/internal/dados"
)

func versaoAtual(s *Servidor) string {
	if s.atualizador != nil {
		return s.atualizador.Estado().Atual
	}
	return atualizacao.Versao
}

func (s *Servidor) estadoAtualizacao() atualizacao.Estado {
	if s.atualizador == nil {
		return atualizacao.Estado{Atual: atualizacao.Versao, Motivo: "atualização não configurada"}
	}
	return s.atualizador.Estado()
}

// estadoPainel resume o painel público para a tela de Acesso.
func (s *Servidor) estadoPainel() (texto, url string) {
	if s.painel == nil {
		return "indisponível nesta execução", ""
	}
	e := s.painel.Estado()
	texto = e.TextoCurto
	if e.Erro != "" {
		texto += ": " + e.Erro
	}
	return texto, s.painel.URL()
}

// configPainel salva as chaves do painel público e o reinicia com elas.
func (s *Servidor) configPainel(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	porta := strings.TrimSpace(r.FormValue("porta"))
	if porta == "" {
		porta = "7879"
	}
	n, err := strconv.Atoi(porta)
	if err != nil || n < 1024 || n > 65535 {
		http.Error(w, "Use uma porta entre 1024 e 65535.", http.StatusBadRequest)
		return
	}
	if n == s.Porta {
		http.Error(w, "Essa porta já é do TARS. Escolha outra.", http.StatusBadRequest)
		return
	}
	endereco := strings.TrimSpace(r.FormValue("endereco"))
	if endereco == "" {
		endereco = "0.0.0.0"
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"painel.ativo":           strconv.FormatBool(r.FormValue("ativo") == "true"),
		"painel.mostrar_titulos": strconv.FormatBool(r.FormValue("mostrar_titulos") == "true"),
		"painel.endereco":        endereco,
		"painel.porta":           porta,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if s.painel != nil {
		s.painel.Aplicar()
		if e := s.painel.Estado(); e.Erro != "" {
			s.status(w, "erro", e.Erro)
			return
		}
	}
	s.status(w, "ok", "Salvo. Recarregue a página para ver o endereço.")
}

func (s *Servidor) configAtualizacao(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	modo := r.FormValue("modo")
	if modo != "automatico" && modo != "avisar" && modo != "desligado" {
		http.Error(w, "Opção não reconhecida. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{"atualizacao.modo": modo}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Salvo.")
}

func (s *Servidor) atualizacaoEstadoHTML(w http.ResponseWriter) {
	s.parcial(w, "cfg-atualizacao-estado", map[string]any{"Atualizacao": s.estadoAtualizacao()})
}

func (s *Servidor) atualizacaoVerificar(w http.ResponseWriter, r *http.Request) {
	if s.atualizador != nil {
		ctx, cancelar := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancelar()
		_ = s.atualizador.Verificar(ctx)
	}
	s.atualizacaoEstadoHTML(w)
}

func (s *Servidor) atualizacaoInstalar(w http.ResponseWriter, r *http.Request) {
	if s.atualizador != nil {
		ctx, cancelar := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancelar()
		_ = s.atualizador.Instalar(ctx)
	}
	s.atualizacaoEstadoHTML(w)
}
