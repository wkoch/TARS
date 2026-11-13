package web

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"tars/internal/dados"
	"tars/internal/fonte/imap"
	"tars/internal/segredo"
)

type pesoLinha struct {
	Nome, Chave, Valor string
}

func (s *Servidor) configTela(w http.ResponseWriter, r *http.Request) {
	cfg, err := dados.ObterConfig(s.db)
	if err != nil {
		s.erro(w, err)
		return
	}
	feriados, err := s.listaFeriados()
	if err != nil {
		s.erro(w, err)
		return
	}
	m := map[string]string{}
	for k, v := range cfg {
		m[strings.ReplaceAll(k, ".", "_")] = v
	}
	senhaEstado := "vazia"
	if u := cfg["imap.usuario"]; u != "" {
		if sv, _ := segredo.LerImap(u); sv != "" {
			senhaEstado = "guardada no cofre"
		}
	}
	pesos := []pesoLinha{}
	for _, p := range [][2]string{{"Prazo", "peso.prazo"}, {"Solicitante", "peso.solicitante"}, {"Parado", "peso.parado"}, {"Tipo", "peso.tipo"}, {"Sinal IA", "peso.sinal_ia"}} {
		pesos = append(pesos, pesoLinha{p[0], strings.ReplaceAll(p[1], ".", "_"), cfg[p[1]]})
	}
	for _, t := range []string{"assinatura", "reuniao", "chamado", "protocolo", "tarefa", "email", "nota"} {
		pesos = append(pesos, pesoLinha{"Tipo " + t, "tipo_" + t, cfg["tipo."+t]})
	}
	pesos = append(pesos, pesoLinha{"Parado dias cheio", "parado_dias_cheio", cfg["parado.dias_cheio"]})
	pesos = append(pesos, pesoLinha{"Encalhado dias", "encalhado_dias", cfg["encalhado.dias"]})
	soma := 0.0
	for _, k := range []string{"peso.prazo", "peso.solicitante", "peso.parado", "peso.tipo", "peso.sinal_ia"} {
		var v float64
		fmt.Sscanf(cfg[k], "%f", &v)
		soma += v
	}
	s.render(w, "config.html", base{Titulo: "Configuração"}, map[string]any{
		"Cfg": m, "SenhaEstado": senhaEstado, "Pesos": pesos,
		"SomaPesos":    fmt.Sprintf("%.0f", soma),
		"Solicitantes": s.listaSolicitantes(), "Filtros": s.listaFiltros(), "Categorias": s.listaCategorias(),
		"Feriados": feriados, "TokenEstado": s.tokenEstado(), "Capturas": s.ultimasCapturas(),
	})
}

type linhaSimples struct {
	ID      int64
	Padrao  string
	Peso    string
	Campo   string
	Nome    string
	Sistema bool
	Ativa   bool
}

func (s *Servidor) listaSolicitantes() []linhaSimples {
	rows, err := s.db.Query(`SELECT id, padrao, peso FROM solicitante_peso ORDER BY padrao`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []linhaSimples
	for rows.Next() {
		var l linhaSimples
		var peso float64
		rows.Scan(&l.ID, &l.Padrao, &peso)
		l.Peso = strconv.FormatFloat(peso, 'f', -1, 64)
		out = append(out, l)
	}
	return out
}

func (s *Servidor) listaFiltros() []linhaSimples {
	rows, err := s.db.Query(`SELECT id, campo, padrao FROM filtro_ignorar ORDER BY campo, padrao`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []linhaSimples
	for rows.Next() {
		var l linhaSimples
		rows.Scan(&l.ID, &l.Campo, &l.Padrao)
		out = append(out, l)
	}
	return out
}

func (s *Servidor) listaCategorias() []linhaSimples {
	rows, err := s.db.Query(`SELECT id, nome, ativa, sistema FROM categoria_justificativa ORDER BY nome`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []linhaSimples
	for rows.Next() {
		var ativa, sistema int
		var l linhaSimples
		rows.Scan(&l.ID, &l.Nome, &ativa, &sistema)
		l.Ativa = ativa == 1
		l.Sistema = sistema == 1
		out = append(out, l)
	}
	return out
}

// listaCategoriasAtivas devolve só as ativas (para o fechamento).
func (s *Servidor) listaCategoriasAtivas() []linhaSimples {
	var todas = s.listaCategorias()
	var out []linhaSimples
	for _, c := range todas {
		if c.Ativa {
			out = append(out, c)
		}
	}
	return out
}

func (s *Servidor) configImap(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	usuario := strings.TrimSpace(r.FormValue("usuario"))
	pastas := strings.TrimSpace(r.FormValue("pastas"))
	dias := strings.TrimSpace(r.FormValue("dias"))
	intervalo := strings.TrimSpace(r.FormValue("intervalo"))
	resp := r.FormValue("respondido") == "true"
	rem := r.FormValue("removido") == "true"
	valores := map[string]string{
		"imap.host": imap.HostExpresso, "imap.porta": imap.PortaExpresso, "imap.tls": "implicito",
		"imap.usuario": usuario,
		"imap.pastas":  pastas, "imap.dias_iniciais": dias, "imap.intervalo_min": intervalo,
		"imap.respondido_conclui": strconv.FormatBool(resp), "imap.removido_conclui": strconv.FormatBool(rem),
	}
	if err := dados.GravarConfig(s.db, valores); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	senha := r.FormValue("senha")
	if senha != "" {
		if usuario == "" {
			http.Error(w, "informe o usuário para guardar a senha", http.StatusBadRequest)
			return
		}
		if err := segredo.GuardarImap(usuario, senha); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>E-mail salvo.</p>"))
}

func (s *Servidor) configImapTestar(w http.ResponseWriter, r *http.Request) {
	cfg, err := dados.ObterConfig(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	usuario := cfg["imap.usuario"]
	senha, err := segredo.LerImap(usuario)
	if err != nil || senha == "" {
		http.Error(w, "sem senha no cofre; salve a senha primeiro", http.StatusBadRequest)
		return
	}
	resumo, err := imap.Testar(cfg, senha)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err != nil {
		w.Write([]byte("<p>Erro: " + templateEscape(err.Error()) + "</p>"))
		return
	}
	w.Write([]byte("<p>" + templateEscape(resumo) + "</p>"))
}

func (s *Servidor) configNotas(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"notas.remetente": strings.TrimSpace(r.FormValue("remetente")),
		"notas.marcador":  strings.TrimSpace(r.FormValue("marcador")),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>Notas salvas.</p>"))
}

func (s *Servidor) configPesos(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	chaves := []string{"peso_prazo", "peso_solicitante", "peso_parado", "peso_tipo", "peso_sinal_ia",
		"tipo_assinatura", "tipo_reuniao", "tipo_chamado", "tipo_protocolo", "tipo_tarefa", "tipo_email", "tipo_nota",
		"parado_dias_cheio", "encalhado_dias"}
	valores := map[string]string{}
	for _, c := range chaves {
		valores[strings.Replace(c, "_", ".", 1)] = strings.TrimSpace(r.FormValue(c))
	}
	if err := dados.GravarConfig(s.db, valores); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>Pesos salvos. Os scores serão recalculados no próximo ciclo.</p>"))
}

func (s *Servidor) configGeral(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"usuario.nome": strings.TrimSpace(r.FormValue("nome")),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>Dados gerais salvos.</p>"))
}

type linhaFeriado struct {
	Data string
	Nome string
}

func (s *Servidor) listaFeriados() ([]linhaFeriado, error) {
	rows, err := s.db.Query(`SELECT data, nome FROM feriado ORDER BY data`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []linhaFeriado
	for rows.Next() {
		var l linhaFeriado
		if err := rows.Scan(&l.Data, &l.Nome); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Servidor) configFeriado(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	acao := r.FormValue("acao")
	if acao == "remover" {
		data := strings.TrimSpace(r.FormValue("data"))
		if _, err := s.db.Exec(`DELETE FROM feriado WHERE data = ?`, data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		data := strings.TrimSpace(r.FormValue("data"))
		nome := strings.TrimSpace(r.FormValue("nome"))
		if len(data) != 10 || nome == "" {
			http.Error(w, "data e nome são obrigatórios (AAAA-MM-DD)", http.StatusBadRequest)
			return
		}
		if _, err := s.db.Exec(`INSERT INTO feriado(data, nome) VALUES (?, ?) ON CONFLICT(data) DO UPDATE SET nome=excluded.nome`, data, nome); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	feriados, err := s.listaFeriados()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var b strings.Builder
	for _, f := range feriados {
		b.WriteString("<div>" + templateEscape(f.Data) + " · " + templateEscape(f.Nome) + "</div>")
	}
	w.Write([]byte(b.String()))
}

func (s *Servidor) configFoco(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"foco.lembrete_abrir":  strings.TrimSpace(r.FormValue("abrir")),
		"foco.lembrete_fechar": strings.TrimSpace(r.FormValue("fechar")),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>Foco salvo.</p>"))
}

func (s *Servidor) configSilencio(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"silencio.inicio": strings.TrimSpace(r.FormValue("inicio")),
		"silencio.fim":    strings.TrimSpace(r.FormValue("fim")),
		"backup.manter":   strings.TrimSpace(r.FormValue("manter")),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte("<p>Silêncio salvo.</p>"))
}

func (s *Servidor) configSolicitantes(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	acao := r.FormValue("acao")
	if acao == "remover" {
		id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
		if _, err := s.db.Exec(`DELETE FROM solicitante_peso WHERE id = ?`, id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		peso, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("peso")), 64)
		if err != nil || peso < 0 || peso > 1 {
			http.Error(w, "peso deve estar entre 0 e 1", http.StatusBadRequest)
			return
		}
		padrao := strings.TrimSpace(r.FormValue("padrao"))
		if padrao == "" {
			http.Error(w, "padrão é obrigatório", http.StatusBadRequest)
			return
		}
		if _, err := s.db.Exec(`INSERT INTO solicitante_peso(padrao, peso) VALUES (?, ?) ON CONFLICT(padrao) DO UPDATE SET peso=excluded.peso`, padrao, peso); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for _, l := range s.listaSolicitantes() {
		w.Write([]byte("<div>" + templateEscape(l.Padrao) + " · " + l.Peso + "</div>"))
	}
}

func (s *Servidor) configIgnorar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	acao := r.FormValue("acao")
	if acao == "remover" {
		id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
		if _, err := s.db.Exec(`DELETE FROM filtro_ignorar WHERE id = ?`, id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		campo := r.FormValue("campo")
		if campo != "de" && campo != "assunto" {
			http.Error(w, "campo inválido", http.StatusBadRequest)
			return
		}
		padrao := strings.TrimSpace(r.FormValue("padrao"))
		if padrao == "" {
			http.Error(w, "padrão é obrigatório", http.StatusBadRequest)
			return
		}
		if _, err := s.db.Exec(`INSERT INTO filtro_ignorar(campo, padrao) VALUES (?, ?)`, campo, padrao); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for _, l := range s.listaFiltros() {
		w.Write([]byte("<div>" + templateEscape(l.Campo) + " contém " + templateEscape(l.Padrao) + "</div>"))
	}
}

func (s *Servidor) configCategorias(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	if r.FormValue("acao") == "adicionar" {
		nome := strings.TrimSpace(r.FormValue("nome"))
		if nome == "" {
			http.Error(w, "nome é obrigatório", http.StatusBadRequest)
			return
		}
		if _, err := s.db.Exec(`INSERT INTO categoria_justificativa(nome) VALUES (?)`, nome); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for _, l := range s.listaCategorias() {
		w.Write([]byte("<div>" + templateEscape(l.Nome) + "</div>"))
	}
}

var _ = sql.ErrNoRows
