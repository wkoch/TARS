package web

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"tars/internal/acesso"
)

const cookieSessao = "tars_sessao"

// rotaLivre: o que abre sem sessão (a tela de entrar e o que ela precisa).
func rotaLivre(caminho string) bool {
	return caminho == "/entrar" || caminho == "/sair" || strings.HasPrefix(caminho, "/static/")
}

func (s *Servidor) logado(r *http.Request) bool {
	c, err := r.Cookie(cookieSessao)
	if err != nil {
		return false
	}
	return s.acesso.SessaoValida(c.Value)
}

func (s *Servidor) negarSemLogin(w http.ResponseWriter, r *http.Request) {
	if HX(r) {
		w.Header().Set("HX-Redirect", "/entrar")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
		return
	}
	http.Error(w, "Entre no TARS primeiro.", http.StatusUnauthorized)
}

func (s *Servidor) darSessao(w http.ResponseWriter) bool {
	v, err := s.acesso.NovaSessao()
	if err != nil {
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieSessao, Value: v, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Expires: time.Now().Add(acesso.Validade),
	})
	return true
}

type dadosEntrar struct {
	Criar bool
	Erro  string
}

func (s *Servidor) telaEntrar(w http.ResponseWriter, status int, d dadosEntrar) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.tpls.ExecuteTemplate(w, "entrar.html", map[string]any{
		"Titulo": "Entrar", "Criar": d.Criar, "Erro": d.Erro, "Minimo": acesso.SenhaMinima,
		"CSRF": s.csrf, "ClasseCorpo": "entrar-pagina",
	}); err != nil {
		s.log.Error("renderizar entrar", "erro", err)
	}
}

func (s *Servidor) entrarTela(w http.ResponseWriter, r *http.Request) {
	temSenha, err := s.acesso.TemSenha()
	if err != nil {
		http.Error(w, "Não foi possível consultar o acesso. Tente de novo.", http.StatusServiceUnavailable)
		return
	}
	if temSenha && s.logado(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.telaEntrar(w, http.StatusOK, dadosEntrar{Criar: !temSenha})
}

func (s *Servidor) entrarEnviar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	senha := r.FormValue("senha")
	// Serializa a verificação e a emissão da sessão com a troca de senha.
	s.muAcesso.Lock()
	defer s.muAcesso.Unlock()
	temSenha, err := s.acesso.TemSenha()
	if err != nil {
		http.Error(w, "Não foi possível consultar o acesso. Tente de novo.", http.StatusServiceUnavailable)
		return
	}
	if !temSenha {
		if senha != r.FormValue("confirmacao") {
			s.telaEntrar(w, http.StatusBadRequest, dadosEntrar{Criar: true, Erro: "As duas senhas não são iguais."})
			return
		}
		if err := s.acesso.Criar(senha); err != nil {
			if errors.Is(err, acesso.ErrSenhaCurta) {
				s.telaEntrar(w, http.StatusBadRequest, dadosEntrar{Criar: true, Erro: err.Error() + "."})
			} else {
				http.Error(w, "Não foi possível criar a senha. Recarregue a página.", http.StatusServiceUnavailable)
			}
			return
		}
	} else {
		if d := s.acesso.Bloqueio(); d > 0 {
			s.telaEntrar(w, http.StatusTooManyRequests, dadosEntrar{Erro: "Muitas tentativas. Tente de novo em " + acesso.Minutos(d) + "."})
			return
		}
		if !s.acesso.Verificar(senha) {
			s.acesso.RegistrarFalha()
			s.telaEntrar(w, http.StatusUnauthorized, dadosEntrar{Erro: "Senha incorreta."})
			return
		}
		s.acesso.LimparFalhas()
	}
	if !s.darSessao(w) {
		http.Error(w, "Não foi possível entrar. Tente de novo.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Servidor) sair(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(cookieSessao); err == nil {
		if err := s.acesso.EncerrarSessao(cookie.Value); err != nil {
			http.Error(w, "Não foi possível sair. A sessão ainda não foi encerrada. Tente de novo.", http.StatusInternalServerError)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: cookieSessao, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/entrar", http.StatusSeeOther)
}

// configSenha troca a senha do dono (Configuração → Acesso).
func (s *Servidor) configSenha(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	s.muAcesso.Lock()
	defer s.muAcesso.Unlock()
	if d := s.acesso.Bloqueio(); d > 0 {
		s.status(w, "erro", "Muitas tentativas. Tente de novo em "+acesso.Minutos(d)+".")
		return
	}
	if !s.acesso.Verificar(r.FormValue("atual")) {
		s.acesso.RegistrarFalha()
		s.status(w, "erro", "A senha atual não confere.")
		return
	}
	nova := r.FormValue("nova")
	if nova != r.FormValue("confirmacao") {
		s.status(w, "erro", "As duas senhas novas não são iguais.")
		return
	}
	if err := s.acesso.Definir(nova); err != nil {
		s.status(w, "erro", err.Error()+".")
		return
	}
	s.acesso.LimparFalhas()
	if !s.darSessao(w) {
		s.status(w, "erro", "Senha trocada. Entre novamente com a nova senha.")
		return
	}
	s.status(w, "ok", "Senha trocada.")
}
