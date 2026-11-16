package web

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/fonte/imap"
	"tars/internal/itens"
	"tars/internal/memoria"
)

type acaoEmailVisao struct {
	Chave, Rotulo, Icone, Destino, Lote string
	Permitida                           bool
}

func destinoEmail(cfg map[string]string, acao string) string {
	chave, padrao := "imap.lixeira", "INBOX/Lixeira"
	switch acao {
	case "arquivar":
		chave, padrao = "imap.arquivo", "INBOX/Arquivo Geral"
	case "spam":
		chave, padrao = "imap.spam", "INBOX/Spam"
	}
	if v := strings.TrimSpace(cfg[chave]); v != "" {
		return v
	}
	return padrao
}
func (s *Servidor) dadosRevisaoTriagem(id int64, volta string) (map[string]any, error) {
	it, err := itens.Novo(s.db).Obter(id)
	if err != nil {
		return nil, err
	}
	emails, total := s.emailsDoItem(id)
	sug := s.sugestaoDoItem(id)
	resumo, origem := strings.TrimSpace(it.Resumo), "Resumo"
	if sug != nil && sug.Resumo != "" && !sug.Ignorada {
		resumo, origem = sug.Resumo, "Resumo da IA"
	}
	if resumo == "" && len(emails) > 0 {
		r := []rune(strings.TrimSpace(emails[len(emails)-1].Corpo))
		if len(r) > 500 {
			r = append(r[:500], []rune("…")...)
		}
		resumo, origem = string(r), "Prévia da mensagem"
	}
	d := map[string]any{"Item": it, "Emails": emails, "EmailsTotal": total, "Ultima": len(emails) - 1, "EmailsOcultos": total - len(emails), "Resumo": resumo, "OrigemResumo": origem, "Sug": sug, "CSRF": s.csrf, "VoltaURL": volta, "AbrirSistema": linkSistema(it)}
	var fatores itens.Detalhe
	if json.Unmarshal([]byte(it.ScoreDetalhe), &fatores) == nil {
		d["Porque"] = porqueTexto(fatores)
	}
	cfg, err := dados.ObterConfig(s.db)
	if err != nil {
		return nil, err
	}
	var restantes, pendentes int
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM item_email ie JOIN email e ON e.id=ie.email_id WHERE ie.item_id=? AND e.removido=0`, id).Scan(&restantes); err != nil {
		return nil, err
	}
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM lixeira_operacao WHERE estado IN ('preparada','movida')`).Scan(&pendentes); err != nil {
		return nil, err
	}
	d["MensagensNaCaixa"] = restantes
	aviso := ""
	switch {
	case !imap.Ativa(cfg):
		aviso = "Ative as ações de e-mail em Configuração → E-mail."
	case it.Estado == "no_foco":
		aviso = "Este item está no foco do dia. Resolva ou troque a escolha antes de mover."
	case pendentes > 0:
		aviso = "Há uma movimentação pendente de conferência no Expresso."
	case restantes > imap.MaxLote:
		aviso = fmt.Sprintf("Esta conversa tem mais de %d mensagens; confira no Expresso.", imap.MaxLote)
	}
	d["AvisoEmail"] = aviso
	d["AvisoEmailLink"], d["AvisoEmailAcao"] = "/config?aba=email", "Configurar"
	if it.Estado == "no_foco" {
		d["AvisoEmailLink"], d["AvisoEmailAcao"] = "/", "Abrir Hoje"
	} else if pendentes > 0 {
		d["AvisoEmailLink"], d["AvisoEmailAcao"] = "/triagem/lixeira", "Conferir movimentação"
	}
	if restantes > 0 && (it.Tipo == "email" || it.Tipo == "nota") && itens.Aberto(it.Estado) {
		var assinatura string
		if aviso == "" {
			lote, e := imap.PrepararLote(s.db, []int64{id})
			if e != nil {
				return nil, e
			}
			assinatura = lote.Assinatura()
		}
		var acoes []acaoEmailVisao
		for _, a := range []acaoEmailVisao{{Chave: "arquivar", Rotulo: "Arquivar", Icone: "arquivo"}, {Chave: "lixeira", Rotulo: "Apagar", Icone: "lixeira"}, {Chave: "spam", Rotulo: "Spam", Icone: "spam"}} {
			a.Destino = destinoEmail(cfg, a.Chave)
			a.Permitida = aviso == ""
			if a.Permitida {
				a.Lote = assinatura + "." + s.assinarLote([]int64{id}, a.Chave+":"+a.Destino+":"+assinatura)
			}
			acoes = append(acoes, a)
		}
		d["AcoesEmail"] = acoes
	}
	var estados []acaoEstado
	for _, a := range acoesEstado(it.Estado) {
		if a.Estado != "aguardando" {
			estados = append(estados, a)
		}
	}
	d["AcoesEstado"] = estados
	d["TipoNome"] = nomeTipoItem(it.Tipo)
	d["HabitoBotao"] = ""
	if ativo, prop := memoria.ParaItem(s.db, id); ativo != nil || prop != nil {
		if ativo != nil && itens.Aberto(it.Estado) {
			d["HabitoAtivo"] = ativo
			d["HabitoBotao"] = memoria.ChaveBotao(ativo.Resultado)
		}
		if prop != nil && itens.Aberto(it.Estado) {
			d["HabitoProposta"] = prop
		}
	}
	d["PorHabito"] = it.ProjetoID != nil && memoria.LigadoPorHabito(s.db, id)
	d["MenuProj"] = s.menuComSugestao(id)
	d["PodePorNoDia"] = itens.Aberto(it.Estado) && it.Estado != "no_foco"
	feriados, _ := dados.CarregarFeriados(s.db)
	d["PrazoTexto"], d["PrazoClasse"] = prazoFolha(it.Prazo, dados.Hoje(), feriados)
	return d, nil
}
func (s *Servidor) triagemRevisao(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", 400)
		return
	}
	d, err := s.dadosRevisaoTriagem(id, r.URL.Query().Get("volta"))
	if err != nil {
		http.Error(w, "Não foi possível abrir o item. Recarregue a página.", 404)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err = s.tpls.ExecuteTemplate(w, "tri-revisao", d); err != nil {
		s.log.Error("prévia da Triagem", "erro", err)
	}
}
func (s *Servidor) triagemEmailAcao(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Item não encontrado. Recarregue a página e tente de novo.", 400)
		return
	}
	acao := r.PathValue("acao")
	if acao != "arquivar" && acao != "spam" && acao != "lixeira" {
		http.Error(w, "Ação não reconhecida. Recarregue a página e tente de novo.", 400)
		return
	}
	if err = r.ParseForm(); err != nil {
		http.Error(w, "Não foi possível ler o formulário. Recarregue a página e tente de novo.", 400)
		return
	}
	cfg, err := dados.ObterConfig(s.db)
	if err != nil {
		s.erro(w, err)
		return
	}
	if !imap.Ativa(cfg) {
		s.falhaLixeira(w, r, 400, "Ações de e-mail desligadas", "Ative em Configuração → E-mail.")
		return
	}
	partes := strings.Split(r.FormValue("lote"), ".")
	if len(partes) != 2 || !hmac.Equal([]byte(partes[1]), []byte(s.assinarLote([]int64{id}, acao+":"+destinoEmail(cfg, acao)+":"+partes[0]))) {
		s.falhaLixeira(w, r, 400, "A prévia mudou", "Abra o item novamente antes de agir.")
		return
	}
	atual, err := imap.PrepararLote(s.db, []int64{id})
	if err != nil {
		s.falhaLixeira(w, r, 409, "Ação não permitida", err.Error())
		return
	}
	if len(atual.Alvos) == 0 || !hmac.Equal([]byte(partes[0]), []byte(atual.Assinatura())) {
		s.falhaLixeira(w, r, 409, "A conversa mudou", "Chegaram ou saíram mensagens. Abra a prévia novamente.")
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancelar()
	var res *imap.Resultado
	if acao == "lixeira" {
		res, err = s.moverLixeira(ctx, []int64{id}, partes[0])
	} else {
		res, err = s.organizarEmail(ctx, []int64{id}, partes[0], acao)
	}
	if err != nil {
		msg := err.Error()
		if res != nil && len(res.Falhas) > 0 {
			msg = strings.Join(res.Falhas, " ") + " " + msg
		}
		s.falhaLixeira(w, r, 502, "Não foi possível concluir", msg)
		return
	}
	if res == nil {
		s.falhaLixeira(w, r, 502, "Resultado não confirmado", "Confira o Expresso antes de repetir.")
		return
	}
	if len(res.Falhas) > 0 {
		s.falhaLixeira(w, r, 502, "Movimentação incompleta", strings.Join(res.Falhas, " "))
		return
	}
	if !strings.Contains(r.Header.Get("Accept"), "application/json") {
		http.Redirect(w, r, voltaSegura(r, "/triagem"), 303)
		return
	}
	resposta := map[string]any{"movidos": res.Movidos, "itens": res.Itens, "ignorados": res.Ignorados, "acao": acao}
	if len(res.Operacoes) > 0 {
		ops := make([]string, len(res.Operacoes))
		for i, o := range res.Operacoes {
			ops[i] = strconv.FormatInt(o, 10)
		}
		resposta["desfazer"] = "/triagem/email/desfazer?ops=" + strings.Join(ops, ",")
	}
	respostaLixeiraJSON(w, 200, resposta)
}

// triagemEmailDesfazer devolve à caixa as mensagens de uma ação recente.
func (s *Servidor) triagemEmailDesfazer(w http.ResponseWriter, r *http.Request) {
	var ops []int64
	for _, p := range strings.Split(r.URL.Query().Get("ops"), ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil {
			http.Error(w, "Ação não reconhecida. Recarregue a página e tente de novo.", http.StatusBadRequest)
			return
		}
		ops = append(ops, id)
	}
	if len(ops) == 0 || len(ops) > 10 {
		http.Error(w, "Ação não reconhecida. Recarregue a página e tente de novo.", http.StatusBadRequest)
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancelar()
	res, err := s.desfazerEmail(ctx, ops)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if len(res.Falhas) > 0 {
		http.Error(w, strings.Join(res.Falhas, " "), http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
