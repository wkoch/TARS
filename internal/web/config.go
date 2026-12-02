package web

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/extensao"
	"tars/internal/dados"
	"tars/internal/fonte/imap"
	"tars/internal/itens"
	"tars/internal/projetos"
	"tars/internal/segredo"
)

type pesoLinha struct {
	Nome, Chave, Valor string
}

// PrepararExtensao roda antes de abrir a interface, inclusive após a atualização.
func (s *Servidor) PrepararExtensao() error {
	s.pastaExtensao, s.erroExtensao = extensao.Instalar()
	return s.erroExtensao
}

type abaConfig struct {
	Chave, Rotulo string
	Ativa         bool
}

var abasConfig = [][2]string{
	{"geral", "Geral"}, {"email", "E-mail"}, {"score", "Prioridade"}, {"dia", "Dia e feriados"},
	{"biblioteca", "Biblioteca"}, {"fontes", "Fontes e extensão"}, {"ia", "IA"}, {"dados", "Dados"}, {"acesso", "Acesso e painel"}, {"atualizacao", "Atualização"},
}

func (s *Servidor) configTela(w http.ResponseWriter, r *http.Request) {
	aba := r.URL.Query().Get("aba")
	valida := false
	for _, a := range abasConfig {
		if a[0] == aba {
			valida = true
		}
	}
	if !valida {
		aba = "geral"
	}
	var abas []abaConfig
	for _, a := range abasConfig {
		abas = append(abas, abaConfig{Chave: a[0], Rotulo: a[1], Ativa: a[0] == aba})
	}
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
		if strings.HasPrefix(k, "acesso.") {
			continue // hash e segredo da sessão nunca vão para uma tela
		}
		m[strings.ReplaceAll(k, ".", "_")] = v
	}
	senhaEstado := "nenhuma guardada"
	if u := cfg["imap.usuario"]; u != "" {
		if sv, _ := segredo.LerImap(u); sv != "" {
			senhaEstado = "guardada no cofre"
		}
	}
	pesos := []pesoLinha{}
	for _, p := range [][2]string{{"Prazo", "peso.prazo"}, {"Solicitante", "peso.solicitante"}, {"Parado", "peso.parado"}, {"Tipo", "peso.tipo"}, {"Sinal IA", "peso.sinal_ia"}} {
		pesos = append(pesos, pesoLinha{p[0], strings.ReplaceAll(p[1], ".", "_"), decimalBR(cfg[p[1]])})
	}
	for _, t := range []string{"assinatura", "reuniao", "chamado", "protocolo", "tarefa", "email", "nota"} {
		pesos = append(pesos, pesoLinha{"Tipo " + nomeTipoItem(t), "tipo_" + t, decimalBR(cfg["tipo."+t])})
	}
	pesos = append(pesos, pesoLinha{"Parado: dias para pontuar cheio", "parado_dias_cheio", cfg["parado.dias_cheio"]})
	pesos = append(pesos, pesoLinha{"Encalhado após (dias)", "encalhado_dias", cfg["encalhado.dias"]})
	soma := 0.0
	for _, k := range []string{"peso.prazo", "peso.solicitante", "peso.parado", "peso.tipo", "peso.sinal_ia"} {
		var v float64
		fmt.Sscanf(cfg[k], "%f", &v)
		soma += v
	}
	d := map[string]any{
		"Aba": aba, "AbasConfig": abas,
		"Cfg": m, "SenhaEstado": senhaEstado, "Pesos": pesos,
		"SomaPesos":    fmt.Sprintf("%.0f", soma),
		"Solicitantes": s.listaSolicitantes(), "Filtros": s.listaFiltros(), "Categorias": s.listaCategorias(),
		"Feriados": feriados, "TokenEstado": s.tokenEstado(), "Capturas": s.ultimasCapturas(),
		"Versao": versaoAtual(s), "Atualizacao": s.estadoAtualizacao(),
		"PastaExtensao": s.pastaExtensao, "ErroExtensao": s.erroExtensao,
	}
	if s.biblioteca != nil {
		tags, err := s.biblioteca.Tags()
		if err != nil {
			s.erro(w, err)
			return
		}
		d["TagsBiblioteca"] = tags
	}
	d["CoresBiblioteca"] = projetos.Cores
	d["PainelEstado"], d["PainelURL"] = s.estadoPainel()
	if aba == "ia" {
		s.dadosConfigIA(d, cfg)
	}
	if aba == "dados" {
		if err := s.dadosTransferencia(d, r); err != nil {
			s.erro(w, err)
			return
		}
	}
	s.render(w, "config.html", base{Titulo: "Configuração"}, d)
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
		l.Peso = decimalBR(strconv.FormatFloat(peso, 'f', -1, 64))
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
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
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
		"imap.enviados":           strings.TrimSpace(r.FormValue("enviados")),
		"usuario.enderecos":       strings.TrimSpace(r.FormValue("enderecos")),
		"imap.respondido_conclui": strconv.FormatBool(resp), "imap.removido_conclui": strconv.FormatBool(rem),
	}
	if err := dados.GravarConfig(s.db, valores); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	senha := r.FormValue("senha")
	if senha != "" {
		if usuario == "" {
			http.Error(w, "Preencha o usuário para guardar a senha.", http.StatusBadRequest)
			return
		}
		if err := segredo.GuardarImap(usuario, senha); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	// Nome, endereços e pasta de enviados mudam quais e-mails são diretos.
	if err := itens.Novo(s.db).RecalcularTodos(); err != nil {
		http.Error(w, "E-mail salvo, mas não foi possível atualizar a prioridade: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "E-mail salvo.")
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
		http.Error(w, "Salve a senha do e-mail antes de testar.", http.StatusBadRequest)
		return
	}
	resumo, err := imap.Testar(cfg, senha)
	if err != nil {
		s.status(w, "erro", "Erro: "+err.Error())
		return
	}
	s.status(w, "ok", resumo)
}

func (s *Servidor) configNotas(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"notas.remetente": strings.TrimSpace(r.FormValue("remetente")),
		"notas.marcador":  strings.TrimSpace(r.FormValue("marcador")),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Notas salvas.")
}

func (s *Servidor) configPesos(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	chaves := []string{"peso_prazo", "peso_solicitante", "peso_parado", "peso_tipo", "peso_sinal_ia",
		"tipo_assinatura", "tipo_reuniao", "tipo_chamado", "tipo_protocolo", "tipo_tarefa", "tipo_email", "tipo_nota",
		"parado_dias_cheio", "encalhado_dias"}
	valores := map[string]string{}
	for _, c := range chaves {
		v := strings.ReplaceAll(strings.TrimSpace(r.FormValue(c)), ",", ".")
		if v != "" {
			if f, err := strconv.ParseFloat(v, 64); err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				s.status(w, "erro", "Use só números nos pesos, como 0,8 ou 1.")
				return
			}
		}
		valores[strings.Replace(c, "_", ".", 1)] = v
	}
	if err := dados.GravarConfig(s.db, valores); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Pesos salvos. Os scores serão recalculados no próximo ciclo.")
}

func (s *Servidor) configGeral(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"usuario.nome": strings.TrimSpace(r.FormValue("nome")),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Salvo.")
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
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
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
		if _, err := time.Parse("2006-01-02", data); err != nil || nome == "" {
			http.Error(w, "Preencha a data e o nome do feriado.", http.StatusBadRequest)
			return
		}
		if _, err := s.db.Exec(`INSERT INTO feriado(data, nome) VALUES (?, ?) ON CONFLICT(data) DO UPDATE SET nome=excluded.nome`, data, nome); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	feriados, err := s.listaFeriados()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.parcial(w, "cfg-feriados", map[string]any{"Feriados": feriados})
}

func (s *Servidor) configFoco(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	abrir, ok1 := horaValida(r.FormValue("abrir"))
	fechar, ok2 := horaValida(r.FormValue("fechar"))
	if !ok1 || !ok2 {
		s.status(w, "erro", "Use a hora no formato HH:MM, entre 00:00 e 23:59, ou deixe vazio para não lembrar. Nada foi salvo.")
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"foco.lembrete_abrir":  abrir,
		"foco.lembrete_fechar": fechar,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Lembretes salvos.")
}

// horaValida aceita vazio (sem lembrete) ou uma hora do dia, e devolve no
// formato HH:MM com zero à esquerda, que é como os lembretes comparam.
func horaValida(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", true
	}
	t, err := time.Parse("15:04", v)
	if err != nil {
		return "", false
	}
	return t.Format("15:04"), true
}

// configProjetos grava os três limites do envelhecimento dos projetos.
func (s *Servidor) configProjetos(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	var v [3]int
	for i, k := range []string{"nivel1", "nivel2", "nivel3"} {
		n, err := strconv.Atoi(strings.TrimSpace(r.FormValue(k)))
		if err != nil || n < 1 || n > 3650 {
			s.status(w, "erro", "Use números de dias entre 1 e 3650.")
			return
		}
		v[i] = n
	}
	if !(v[0] < v[1] && v[1] < v[2]) {
		s.status(w, "erro", "Cada nível precisa de mais dias que o anterior.")
		return
	}
	if err := dados.GravarConfig(s.db, map[string]string{
		"projeto.envelhece_1": strconv.Itoa(v[0]), "projeto.envelhece_2": strconv.Itoa(v[1]), "projeto.envelhece_3": strconv.Itoa(v[2]),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.status(w, "ok", "Salvo.")
}

func (s *Servidor) configSilencio(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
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
	s.status(w, "ok", "Salvo.")
}

func (s *Servidor) configSolicitantes(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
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
		peso, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(r.FormValue("peso")), ",", "."), 64)
		if err != nil || peso < 0 || peso > 1 {
			http.Error(w, "Use um peso entre 0 e 1.", http.StatusBadRequest)
			return
		}
		padrao := strings.TrimSpace(r.FormValue("padrao"))
		if padrao == "" {
			http.Error(w, "Escreva o padrão.", http.StatusBadRequest)
			return
		}
		if _, err := s.db.Exec(`INSERT INTO solicitante_peso(padrao, peso) VALUES (?, ?) ON CONFLICT(padrao) DO UPDATE SET peso=excluded.peso`, padrao, peso); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	s.parcial(w, "cfg-solicitantes", map[string]any{"Solicitantes": s.listaSolicitantes()})
}

func (s *Servidor) configIgnorar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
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
			http.Error(w, "Campo não reconhecido. Recarregue a página e tente de novo.", http.StatusBadRequest)
			return
		}
		padrao := strings.TrimSpace(r.FormValue("padrao"))
		if padrao == "" {
			http.Error(w, "Escreva o padrão.", http.StatusBadRequest)
			return
		}
		if _, err := s.db.Exec(`INSERT INTO filtro_ignorar(campo, padrao) VALUES (?, ?)`, campo, padrao); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	s.parcial(w, "cfg-filtros", map[string]any{"Filtros": s.listaFiltros()})
}

func (s *Servidor) configCategorias(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if r.FormValue("acao") == "adicionar" {
		nome := strings.TrimSpace(r.FormValue("nome"))
		if nome == "" {
			http.Error(w, "Escreva o nome.", http.StatusBadRequest)
			return
		}
		if _, err := s.db.Exec(`INSERT INTO categoria_justificativa(nome) VALUES (?)`, nome); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	s.parcial(w, "cfg-categorias", map[string]any{"Categorias": s.listaCategorias()})
}

var _ = sql.ErrNoRows

// parcial responde um pedaço de tela (uma lista da configuração) já renderizado.
func (s *Servidor) parcial(w http.ResponseWriter, nome string, d map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpls.ExecuteTemplate(w, nome, d); err != nil {
		s.erro(w, err)
	}
}

// decimalBR mostra um número guardado com ponto usando vírgula ("0.8" → "0,8").
func decimalBR(v string) string { return strings.Replace(v, ".", ",", 1) }
