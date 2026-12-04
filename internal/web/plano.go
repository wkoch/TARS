package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"tars/internal/foco"
	"time"

	"tars/internal/dados"
	"tars/internal/itens"
	"tars/internal/projetos"
)

type acaoPlano struct {
	ID         int64
	Ordem      int
	Ferramenta string
	Args       map[string]any
	Resumo     string
	Motivo     string
	Estado     string
	Resultado  string
	Valores    string
	Itens      []string
}

type planoVisao struct {
	ID       int64
	CriadoEm string
	Pedido   string
	Modelo   string
	Estado   string
	Resposta string
	Acoes    []acaoPlano
	Custo    string
}

const pedidoProjetos = "Olhe os itens abertos que ainda não pertencem a nenhum projeto (buscar_itens com sem_projeto) e os projetos existentes (listar_projetos). " +
	"Proponha ligar itens aos projetos que já existem quando o assunto combinar. Para grupos de pelo menos 3 itens do mesmo assunto que não têm projeto, " +
	"proponha um projeto novo com poucas tarefas concretas e ligue os itens a ele. Não invente nada: use só o que as ferramentas devolveram."

func (s *Servidor) expirarPlanos() {
	corte := time.Now().UTC().Add(-7 * 24 * time.Hour).Format(time.RFC3339)
	_, _ = s.db.Exec(`UPDATE plano SET estado = 'expirado' WHERE estado = 'pendente' AND criado_em < ?`, corte)
}

func (s *Servidor) carregarPlano(id int64) (*planoVisao, error) {
	var p planoVisao
	var em string
	if err := s.db.QueryRow(`SELECT id, criado_em, pedido, modelo, estado, resposta FROM plano WHERE id = ?`, id).
		Scan(&p.ID, &em, &p.Pedido, &p.Modelo, &p.Estado, &p.Resposta); err != nil {
		return nil, err
	}
	if t, err := time.Parse(time.RFC3339, em); err == nil {
		p.CriadoEm = t.In(dados.Local()).Format("02/01 15:04")
	}
	var custo float64
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(custo_usd),0) FROM chamada_ia WHERE plano_id = ?`, id).Scan(&custo)
	p.Custo = fmt.Sprintf("%.4f", custo)
	rows, err := s.db.Query(`SELECT id, ordem, ferramenta, argumentos, resumo, motivo, estado, resultado FROM plano_acao WHERE plano_id = ? ORDER BY ordem`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a acaoPlano
		var args string
		if err := rows.Scan(&a.ID, &a.Ordem, &a.Ferramenta, &args, &a.Resumo, &a.Motivo, &a.Estado, &a.Resultado); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(args), &a.Args); err != nil {
			return nil, err
		}
		valores, err := json.MarshalIndent(a.Args, "", "  ")
		if err != nil {
			return nil, err
		}
		a.Valores = string(valores)
		p.Acoes = append(p.Acoes, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range p.Acoes {
		a := &p.Acoes[i]
		if ids, ok := a.Args["item_ids"].([]any); ok {
			for _, v := range ids {
				id, ok := v.(float64)
				if !ok {
					return nil, fmt.Errorf("item inválido no plano")
				}
				var titulo string
				if err := s.db.QueryRow(`SELECT titulo FROM item WHERE id = ?`, int64(id)).Scan(&titulo); err != nil {
					titulo = "item indisponível"
				}
				a.Itens = append(a.Itens, fmt.Sprintf("%d · %s", int64(id), titulo))
			}
		}
	}

	return &p, nil
}

// planosTela mostra o pedido ao TARS e os últimos planos.
func (s *Servidor) planosTela(w http.ResponseWriter, r *http.Request) {
	s.expirarPlanos()
	cfg, _ := dados.ObterConfig(s.db)
	rows, _ := s.db.Query(`SELECT p.id, p.criado_em, p.pedido, p.estado, (SELECT COUNT(*) FROM plano_acao a WHERE a.plano_id = p.id) FROM plano p ORDER BY p.id DESC LIMIT 20`)
	type linha struct {
		ID     int64
		Quando string
		Pedido string
		Estado string
		Acoes  int
	}
	var lista []linha
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var l linha
			var em string
			if rows.Scan(&l.ID, &em, &l.Pedido, &l.Estado, &l.Acoes) == nil {
				if t, err := time.Parse(time.RFC3339, em); err == nil {
					l.Quando = t.In(dados.Local()).Format("02/01 15:04")
				}
				if r := []rune(l.Pedido); len(r) > 90 {
					l.Pedido = string(r[:90]) + "…"
				}
				lista = append(lista, l)
			}
		}
	}
	var semProjeto int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id IS NULL AND tipo <> 'tarefa' AND estado IN ('novo','triado','no_foco','aguardando')`).Scan(&semProjeto)
	s.render(w, "ia_planos.html", base{Titulo: "Pedir ao TARS"}, map[string]any{
		"Planos": lista, "ModeloForte": cfg["ia.modelo_forte"], "IALigada": cfg["ia.ativa"] == "true", "SemProjeto": semProjeto,
	})
}

// planoPedir roda o agente e leva ao plano gerado.
func (s *Servidor) planoPedir(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	pedido := strings.TrimSpace(r.FormValue("pedido"))
	if r.FormValue("atalho") == "projetos" {
		pedido = pedidoProjetos
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancelar()
	id, err := s.agente.Pedir(ctx, pedido)
	if err != nil {
		s.paginaErro(w, http.StatusBadGateway, "Não saiu um plano", err.Error()+".")
		return
	}
	http.Redirect(w, r, "/ia/plano/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Servidor) planoTela(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Endereço inválido", "O número do plano não é válido.")
		return
	}
	s.expirarPlanos()
	p, err := s.carregarPlano(id)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	pendente := 0
	for _, a := range p.Acoes {
		if a.Estado == "pendente" {
			pendente++
		}
	}
	s.render(w, "ia_plano.html", base{Titulo: "Plano da IA"}, map[string]any{"Plano": p, "Pendente": p.Estado == "pendente" && pendente > 0})
}

func (s *Servidor) planoDescartar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Plano não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		s.erro(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE plano SET estado = 'descartado' WHERE id = ? AND estado = 'pendente'`, id)
	if err != nil {
		s.erro(w, err)
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		s.erro(w, err)
		return
	}
	if n == 1 {
		if _, err := tx.Exec(`UPDATE plano_acao SET estado = 'rejeitada' WHERE plano_id = ? AND estado = 'pendente'`, id); err != nil {
			s.erro(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.erro(w, err)
		return
	}
	if r.FormValue("volta") == "assistente" {
		s.fragmentoAssistente(w, "")
		return
	}
	http.Redirect(w, r, "/ia/plano", http.StatusSeeOther)
}

// planoAprovar é o ÚNICO caminho que executa ações propostas pela IA: só as marcadas, em ordem,
// uma por vez, pelos mesmos repositórios das telas.
func (s *Servidor) planoAprovar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Plano não encontrado. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	p, err := s.carregarPlano(id)
	if err != nil {
		s.naoEncontrado(w, r)
		return
	}
	if p.Estado != "pendente" {
		s.paginaErro(w, http.StatusBadRequest, "Este plano não está mais pendente", "Ele já foi aplicado, descartado ou expirou.")
		return
	}
	marcadas := map[int64]bool{}
	for _, v := range r.Form["acao"] {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			marcadas[n] = true
		}
	}
	if len(marcadas) == 0 {
		s.paginaErro(w, http.StatusBadRequest, "Nenhuma ação marcada", "Marque o que você aprova, ou descarte o plano.")
		return
	}
	// A reserva persistente e a validade são verificadas antes de qualquer efeito.
	tx, err := s.db.Begin()
	if err != nil {
		s.erro(w, err)
		return
	}
	defer tx.Rollback()
	corte := time.Now().UTC().Add(-7 * 24 * time.Hour).Format(time.RFC3339)
	res, err := tx.Exec(`UPDATE plano SET estado = 'aplicado' WHERE id = ? AND estado = 'pendente' AND criado_em >= ?`, id, corte)
	if err != nil {
		s.erro(w, err)
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		s.erro(w, err)
		return
	}
	if n != 1 {
		if _, err := tx.Exec(`UPDATE plano SET estado = 'expirado' WHERE id = ? AND estado = 'pendente' AND criado_em < ?`, id, corte); err != nil {
			s.erro(w, err)
			return
		}
		if err := tx.Commit(); err != nil {
			s.erro(w, err)
			return
		}
		s.paginaErro(w, http.StatusBadRequest, "Este plano não está mais pendente", "Ele já foi aplicado, descartado ou expirou.")
		return
	}
	validas := 0
	for _, a := range p.Acoes {
		if a.Estado != "pendente" {
			continue
		}
		estado := "rejeitada"
		if marcadas[a.ID] {
			estado = "aprovada"
			validas++
		}
		if _, err := tx.Exec(`UPDATE plano_acao SET estado = ? WHERE id = ? AND plano_id = ? AND estado = 'pendente'`, estado, a.ID, id); err != nil {
			s.erro(w, err)
			return
		}
	}
	if validas == 0 {
		tx.Rollback()
		s.paginaErro(w, http.StatusBadRequest, "Nenhuma ação marcada", "Marque uma ação pendente deste plano.")
		return
	}
	if err := tx.Commit(); err != nil {
		s.erro(w, err)
		return
	}
	aliases := map[string]int64{}
	for _, a := range p.Acoes {
		if a.Estado != "pendente" {
			continue
		}
		if !marcadas[a.ID] {
			continue
		}
		resultado, execErr := s.executarAcaoPlano(a, aliases)
		estado := "feita"
		if execErr != nil {
			estado, resultado = "falhou", execErr.Error()
		}
		if _, err := s.db.Exec(`UPDATE plano_acao SET estado = ?, resultado = ? WHERE id = ? AND estado = 'aprovada'`, estado, resultado, a.ID); err != nil {
			s.erro(w, err)
			return
		}
	}
	if r.FormValue("volta") == "assistente" {
		s.fragmentoAssistente(w, "")
		return
	}
	http.Redirect(w, r, "/ia/plano/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func resolverProjeto(ref string, aliases map[string]int64) (int64, error) {
	if strings.HasPrefix(ref, "@") {
		id, ok := aliases[ref]
		if !ok {
			return 0, fmt.Errorf("depende do projeto %s, que não foi criado", ref)
		}
		return id, nil
	}
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("projeto %q inválido", ref)
	}
	return id, nil
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func num(m map[string]any, k string) int64 {
	if f, ok := m[k].(float64); ok {
		return int64(f)
	}
	return 0
}

// executarAcaoPlano faz uma ação aprovada. Cada ação deixa um evento com origem "ia".
func (s *Servidor) executarAcaoPlano(a acaoPlano, aliases map[string]int64) (string, error) {
	rep, prj := itens.Novo(s.db), projetos.Novo(s.db)
	var itemID, projID *int64
	var res string
	switch a.Ferramenta {
	case "criar_projeto":
		pid, err := prj.Criar(str(a.Args, "nome"), str(a.Args, "descricao"), str(a.Args, "cor"), str(a.Args, "prazo"))
		if err != nil {
			return "", err
		}
		aliases[str(a.Args, "alias")] = pid
		projID = &pid
		res = "Projeto criado (id " + strconv.FormatInt(pid, 10) + ")"
	case "criar_tarefa":
		pid, err := resolverProjeto(str(a.Args, "projeto"), aliases)
		if err != nil {
			return "", err
		}
		tid, err := rep.CriarTarefa(pid, str(a.Args, "titulo"), str(a.Args, "prazo"), str(a.Args, "pronto_quando"))
		if err != nil {
			return "", err
		}
		projID, itemID = &pid, &tid
		res = "Tarefa criada (id " + strconv.FormatInt(tid, 10) + ")"
	case "mover_tarefa":
		id, pid := num(a.Args, "id"), num(a.Args, "projeto_id")
		direcao := 1
		switch str(a.Args, "direcao") {
		case "subir":
			direcao = -1
		case "descer":
		default:
			return "", fmt.Errorf("direção inválida para mover a tarefa")
		}
		if pid <= 0 {
			return "", fmt.Errorf("projeto inválido para mover a tarefa")
		}
		if err := rep.TrocarOrdemNoProjeto(id, pid, direcao); err != nil {
			return "", err
		}
		projID, itemID = &pid, &id
		res = "Tarefa reordenada"
	case "ligar_itens":
		pid, err := resolverProjeto(str(a.Args, "projeto"), aliases)
		if err != nil {
			return "", err
		}
		feitos, falhas := 0, 0
		brutos, _ := a.Args["item_ids"].([]any)
		for _, b := range brutos {
			f, _ := b.(float64)
			if rep.EditarProjeto(int64(f), &pid) == nil {
				feitos++
			} else {
				falhas++
			}
		}
		projID = &pid
		res = fmt.Sprintf("%d ligados", feitos)
		if falhas > 0 {
			res += fmt.Sprintf(", %d não deu", falhas)
		}
		if feitos == 0 {
			return "", fmt.Errorf("nenhum item pôde ser ligado")
		}
	case "editar_projeto":
		pid := num(a.Args, "id")
		campo := func(nome string) *string {
			if v, ok := a.Args[nome].(string); ok {
				return &v
			}
			return nil
		}
		edicao := projetos.Edicao{Nome: campo("nome"), Descricao: campo("descricao"), Cor: campo("cor"), Estado: campo("estado"), Prazo: campo("prazo")}
		if err := prj.Editar(pid, edicao, "ia"); err != nil {
			return "", err
		}
		projID = &pid
		res = "Projeto atualizado"
	case "editar_item":
		id := num(a.Args, "id")
		tx, err := s.db.Begin()
		if err != nil {
			return "", err
		}
		defer tx.Rollback()
		if v, ok := a.Args["projeto_id"].(float64); ok {
			if pid := int64(v); pid > 0 {
				projID = &pid
			}
			if err := itens.EditarProjetoTx(tx, id, projID, "ia"); err != nil {
				return "", err
			}
		}
		if v, ok := a.Args["prazo"].(string); ok {
			if err := itens.EditarPrazoTx(tx, id, v, "ia"); err != nil {
				return "", err
			}
		}
		if v, ok := a.Args["pronto_quando"].(string); ok {
			if err := itens.EditarProntoQuandoTx(tx, id, v, "ia"); err != nil {
				return "", err
			}
		}
		if err := tx.Commit(); err != nil {
			return "", err
		}
		itemID = &id
		res = "Item atualizado"
	case "mudar_estado":
		id := num(a.Args, "id")
		if err := rep.MudarEstado(id, str(a.Args, "estado"), "ia", "{}", str(a.Args, "aguardando_ate"), str(a.Args, "aguardando_quem")); err != nil {
			return "", err
		}
		itemID = &id
		res = "Estado mudado para " + str(a.Args, "estado")
	case "delegar":
		id := num(a.Args, "item_id")
		if err := rep.Delegar(id, str(a.Args, "quem"), str(a.Args, "cobrar_em"), str(a.Args, "nota")); err != nil {
			return "", err
		}
		itemID = &id
		res = "Delegado a " + str(a.Args, "quem")
	case "mover_documento":
		pid, err := resolverProjeto(str(a.Args, "projeto"), aliases)
		if err != nil {
			return "", err
		}
		if s.biblioteca == nil {
			return "", fmt.Errorf("biblioteca indisponível")
		}
		if err := s.biblioteca.MoverDocumento(num(a.Args, "documento_id"), pid, ""); err != nil {
			return "", err
		}
		projID = &pid
		res = "Documento na biblioteca do projeto"
	case "por_no_dia":
		id := num(a.Args, "item_id")
		hoje := hojeLocal()
		if data := str(a.Args, "data"); data != "" && data != hoje {
			return "", fmt.Errorf("esta proposta era para a folha de %s", data)
		}
		if err := foco.Novo(s.db).Adicionar(hoje, id); err != nil {
			return "", err
		}
		itemID = &id
		res = "Posto na folha de hoje"
	case "abrir_dia":
		hoje := hojeLocal()
		if data := str(a.Args, "data"); data != "" && data != hoje {
			return "", fmt.Errorf("esta proposta era para abrir o dia %s", data)
		}
		var ids []int64
		if v, ok := a.Args["item_ids"].([]any); ok {
			for _, x := range v {
				if f, ok := x.(float64); ok {
					ids = append(ids, int64(f))
				}
			}
		}
		if err := foco.Novo(s.db).AbrirDia(hoje, ids); err != nil {
			return "", err
		}
		res = "Dia aberto com " + strconv.Itoa(len(ids)) + " linhas"
	case "sugerir_foco":
		hoje := hojeLocal()
		if data := str(a.Args, "data"); data != hoje {
			return "", fmt.Errorf("esta proposta era para a folha de %s", data)
		}
		if foco.Novo(s.db).DiaAberto(hoje) {
			return "", fmt.Errorf("o dia de hoje já foi aberto")
		}
		res = "Sugestões disponíveis em Abrir o dia"
	case "trocar_linha":
		id := num(a.Args, "item_id")
		if err := foco.Novo(s.db).Trocar(num(a.Args, "escolha_id"), id); err != nil {
			return "", err
		}
		itemID = &id
		res = "Linha trocada"
	case "marcar_feito":
		if err := foco.Novo(s.db).MarcarFeito(num(a.Args, "escolha_id")); err != nil {
			return "", err
		}
		res = "Linha marcada como feita"
	default:
		return "", fmt.Errorf("ferramenta desconhecida: %s", a.Ferramenta)
	}
	// Marca na história que foi uma ação aprovada de um plano da IA.
	tx, err := s.db.Begin()
	if err != nil {
		return "", fmt.Errorf("ação aplicada, mas não foi possível registrar o evento: %w", err)
	}
	defer tx.Rollback()
	b, err := json.Marshal(a.Args)
	if err != nil {
		return "", err
	}
	if err := dados.RegistrarEvento(tx, "ia_acao", itemID, projID, "", a.Ferramenta, "ia", string(b)); err != nil {
		return "", fmt.Errorf("ação aplicada, mas o evento falhou: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return res, nil
}

// Não é seguro repetir uma escrita após interrupção: ela pode já ter sido aplicada.
func recuperarPlanos(db *sql.DB) error {
	_, err := db.Exec(`UPDATE plano_acao SET estado = 'falhou', resultado = 'Execução interrompida. Confira o resultado antes de propor outra ação.' WHERE estado = 'aprovada'`)
	return err
}
