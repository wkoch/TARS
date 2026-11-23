package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/cron"
	"tars/internal/dados"
	"tars/internal/foco"
	"tars/internal/itens"
)

// Operações em massa das telas com lista marcável. Cada uma recebe os ids
// marcados (campo "id"), aplica a mesma regra do item avulso e volta à tela.
// Os itens que já mudam por outras rotas (estado, projeto, cobrança) usam
// /itens/estado, /itens/projeto e /itens/cobrar.

// idsMarcados lê os ids marcados de um lote, sem repetir e sem o que não é número.
func idsMarcados(r *http.Request) []int64 {
	var ids []int64
	vistos := map[int64]bool{}
	for _, t := range r.Form["id"] {
		id, err := strconv.ParseInt(t, 10, 64)
		if err != nil || id < 1 || vistos[id] {
			continue
		}
		vistos[id] = true
		ids = append(ids, id)
	}
	return ids
}

// loteLer faz o ParseForm e exige pelo menos um marcado; responde o erro e devolve false se algo faltar.
func (s *Servidor) loteLer(w http.ResponseWriter, r *http.Request) ([]int64, bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return nil, false
	}
	ids := idsMarcados(r)
	if len(ids) == 0 {
		s.paginaErro(w, http.StatusBadRequest, "Nada foi marcado", "Marque os itens da lista e escolha a ação.")
		return nil, false
	}
	return ids, true
}

// loteFim volta à tela do lote. Se algum item não mudou, mostra quantos, sem desfazer o que já mudou.
func (s *Servidor) loteFim(w http.ResponseWriter, r *http.Request, padrao string, falhas int, motivo error) {
	if falhas > 0 {
		texto := "Os outros itens foram salvos."
		if motivo != nil {
			texto = motivo.Error() + ". " + texto
		}
		s.paginaErro(w, http.StatusBadRequest, "Alguns itens não mudaram ("+itoa(falhas)+")", texto)
		return
	}
	http.Redirect(w, r, voltaSegura(r, padrao), http.StatusSeeOther)
}

// itensCobrarLote registra a próxima cobrança de vários itens delegados.
func (s *Servidor) itensCobrarLote(w http.ResponseWriter, r *http.Request) {
	ids, ok := s.loteLer(w, r)
	if !ok {
		return
	}
	proxima := r.FormValue("cobrar_em")
	if proxima == "outra" {
		proxima = r.FormValue("cobrar_data")
	}
	rep := itens.Novo(s.db)
	var falhas int
	var motivo error
	for _, id := range ids {
		if err := rep.Cobrar(id, proxima); err != nil {
			falhas++
			motivo = err
		}
	}
	s.loteFim(w, r, "/delegados", falhas, motivo)
}

// trabalhoLote marca ou desmarca como feitas as linhas do Focar.
func (s *Servidor) trabalhoLote(w http.ResponseWriter, r *http.Request) {
	ids, ok := s.loteLer(w, r)
	if !ok {
		return
	}
	acao := r.FormValue("acao")
	if acao != "feito" && acao != "desmarcar" {
		s.paginaErro(w, http.StatusBadRequest, "Ação não reconhecida", "Recarregue a página e tente de novo.")
		return
	}
	rep := foco.Novo(s.db)
	var falhas int
	var motivo error
	for _, id := range ids {
		var err error
		if acao == "feito" {
			err = rep.MarcarFeito(id)
		} else {
			err = rep.DesmarcarFeito(id)
		}
		if err != nil {
			falhas++
			motivo = err
		}
	}
	s.loteFim(w, r, "/trabalho", falhas, motivo)
}

// bibliotecaLote arquiva, desarquiva ou muda de pasta vários documentos do mesmo escopo.
// Apagar não entra aqui: apagar documento exige confirmação por documento.
func (s *Servidor) bibliotecaLote(w http.ResponseWriter, r *http.Request) {
	ids, ok := s.loteLer(w, r)
	if !ok {
		return
	}
	repo := s.bib(w)
	if repo == nil {
		return
	}
	escopo, err := s.escopoBiblioteca(r)
	if err != nil {
		s.paginaErro(w, http.StatusBadRequest, "Lote não aplicado", err.Error()+".")
		return
	}
	acao := r.FormValue("acao")
	pasta := strings.TrimSpace(r.FormValue("pasta"))
	var falhas int
	var motivo error
	for _, id := range ids {
		switch acao {
		case "arquivar":
			err = repo.Arquivar(id, true)
		case "desarquivar":
			err = repo.Arquivar(id, false)
		case "pasta":
			err = repo.MoverDocumento(id, escopo, pasta)
		default:
			err = fmt.Errorf("ação não reconhecida")
		}
		if err != nil {
			falhas++
			motivo = err
		}
	}
	s.loteFim(w, r, "/biblioteca", falhas, motivo)
}

// promptsLote ativa, pausa ou apaga prompts agendados em massa.
func (s *Servidor) promptsLote(w http.ResponseWriter, r *http.Request) {
	ids, ok := s.loteLer(w, r)
	if !ok {
		return
	}
	acao := r.FormValue("acao")
	var falhas int
	var motivo error
	for _, id := range ids {
		var err error
		switch acao {
		case "ativar":
			err = s.promptLoteAtivar(id)
		case "pausar":
			_, err = s.db.Exec(`UPDATE prompt SET ativo = 0, atualizado_em = ? WHERE id = ?`, dados.Agora(), id)
		case "apagar":
			_, err = s.db.Exec(`DELETE FROM prompt WHERE id = ?`, id)
		default:
			err = fmt.Errorf("ação não reconhecida")
		}
		if err != nil {
			falhas++
			motivo = err
		}
	}
	s.loteFim(w, r, "/ia/prompts", falhas, motivo)
}

// promptLoteAtivar reativa um prompt pausado e recalcula a próxima execução, como o botão avulso.
func (s *Servidor) promptLoteAtivar(id int64) error {
	var rec string
	var ativo int
	if err := s.db.QueryRow(`SELECT recorrencia, ativo FROM prompt WHERE id = ?`, id).Scan(&rec, &ativo); err != nil {
		return fmt.Errorf("prompt não encontrado")
	}
	if ativo == 1 {
		return nil
	}
	prox, err := cron.Proxima(rec, time.Now())
	if err != nil {
		return fmt.Errorf("não dá para reativar: %w. Edite a recorrência", err)
	}
	_, err = s.db.Exec(`UPDATE prompt SET ativo = 1, proxima = ?, atualizado_em = ? WHERE id = ?`, prox.UTC().Format(time.RFC3339), dados.Agora(), id)
	return err
}

// fechamentoLote resolve várias linhas do dia de uma vez: feitas, ou não feitas com um motivo.
func (s *Servidor) fechamentoLote(w http.ResponseWriter, r *http.Request) {
	ids, ok := s.loteLer(w, r)
	if !ok {
		return
	}
	resultado := r.FormValue("resultado")
	var cat *int64
	if resultado == "nao_feito" {
		v, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("categoria_id")), 10, 64)
		if err != nil {
			s.paginaErro(w, http.StatusBadRequest, "Escolha o motivo", "Marque um motivo para as linhas não feitas.")
			return
		}
		cat = &v
	}
	rep := foco.Novo(s.db)
	var falhas int
	var motivo error
	for _, id := range ids {
		if err := rep.Resolver(id, resultado, cat, ""); err != nil {
			falhas++
			motivo = err
		}
	}
	s.loteFim(w, r, "/fechamento", falhas, motivo)
}

// memoriaLoteLembrancas arquiva, reativa ou apaga lembranças marcadas.
func (s *Servidor) memoriaLoteLembrancas(w http.ResponseWriter, r *http.Request) {
	ids, ok := s.loteLer(w, r)
	if !ok {
		return
	}
	acao := r.FormValue("acao")
	if acao == "apagar" && r.FormValue("confirmar") != "1" {
		s.paginaErro(w, http.StatusBadRequest, "Confirme para apagar", "Marque a confirmação antes de apagar as lembranças.")
		return
	}
	var falhas int
	var motivo error
	for _, id := range ids {
		var err error
		switch acao {
		case "arquivar":
			err = s.mem.Arquivar(id)
		case "reativar":
			err = s.mem.Reativar(id)
		case "apagar":
			err = s.mem.Apagar(id)
		default:
			err = fmt.Errorf("ação não reconhecida")
		}
		if err != nil {
			falhas++
			motivo = err
		}
	}
	s.loteFim(w, r, "/memoria?aba=lembrancas", falhas, motivo)
}
