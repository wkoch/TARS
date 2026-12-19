package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tars/internal/paineltrabalho"
)

func TestDelegacaoEntreContasETrabalhoDaChefia(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	e, err := AbrirEquipe(ctx, base, "7878", "", base, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	criar := func(id, usuario, nome, perfil string) pedidos {
		t.Helper()
		if _, err := e.db.Exec("INSERT INTO contas(id,usuario,nome,email,perfil,senha) VALUES(?,?,?,?,?,X'01')", id, usuario, nome, usuario+"@example.test", perfil); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		c := Conta{ID: id, Usuario: usuario, Nome: nome, Perfil: perfil}
		e.novaSessao(w, httptest.NewRequest(http.MethodPost, e.origem.String()+"/api/auth/entrar", nil), c)
		return pedidos{t: t, h: e.Handler(), host: e.origem.String(), cookie: w.Result().Cookies()[0]}
	}
	origem := criar("conta-origem", "origem", "Pessoa titular", "usuario")
	destino := criar("conta-destino", "destino", "Pessoa destinatária", "usuario")
	intrusa := criar("conta-intrusa", "intrusa", "Terceira pessoa", "usuario")
	chefia := criar("conta-chefia", "chefia", "Gestora de teste", "chefia")
	admin := criar("local", "admin", "Admin de teste", "admin")
	mapa := func(p pedidos, path string, corpo any, status int) map[string]any {
		t.Helper()
		m := http.MethodPost
		if corpo == nil {
			m = http.MethodGet
		}
		return respostaJSON[map[string]any](t, p.pedir(m, path, corpo, status))
	}
	acao := func(p pedidos, path string, corpo any, status int) {
		t.Helper()
		p.pedir(http.MethodPost, path, corpo, status)
	}
	painel := func(p pedidos) paineltrabalho.Painel {
		t.Helper()
		return respostaJSON[paineltrabalho.Painel](t, p.pedir(http.MethodGet, "/api/painel", nil, 200))
	}
	destinatarios := respostaJSON[[]participante](t, origem.pedir(http.MethodGet, "/api/delegacoes/destinatarios", nil, 200))
	if len(destinatarios) != 4 || strings.Contains(fmt.Sprint(destinatarios), "example.test") {
		t.Fatalf("destinatários: %v", destinatarios)
	}
	projeto := mapa(origem, "/api/projetos", map[string]string{"nome": "Inventário fictício"}, 200)["id"].(string)
	nova := func(titulo, prazo string) int64 {
		t.Helper()
		return int64(mapa(origem, "/api/tarefas", map[string]any{"titulo": titulo, "projeto": projeto, "prazo": prazo}, 200)["id"].(float64))
	}
	atraso := time.Now().In(fusoAgenda()).AddDate(0, 0, -2).Format(time.DateOnly)
	hoje := paineltrabalho.Hoje()
	item := nova("Verificar as estações", atraso)
	concluida := nova("Conferência finalizada", hoje)
	emFoco := nova("Preparar conferência", hoje)
	urgente := nova("Recuperar acesso fictício", "")
	rota := func(id int64, s string) string { return fmt.Sprintf("/api/itens/%d/%s", id, s) }
	acao(origem, rota(concluida, "concluir"), map[string]any{}, 200)
	acao(origem, rota(emFoco, "foco"), map[string]string{"foco": "normal"}, 200)
	acao(origem, rota(urgente, "foco"), map[string]string{"foco": "agora"}, 200)
	acao(origem, rota(item, "notas"), map[string]string{"tipo": "nota", "texto": "Anotação privada anterior à delegação."}, 200)
	delegar := func(u, p string, intStatus int) {
		t.Helper()
		acao(origem, rota(item, "delegar"), map[string]string{"destinatario": u, "pessoa": p, "motivo": "Conferir a lista fictícia", "previsto": atraso}, intStatus)
	}
	delegar("origem", "", 422)
	delegar("ausente", "", 422)
	delegar("@destino", "", 200)
	delegar("destino", "", 404)
	d := painel(origem).Delegacoes[0]
	if d.Destinatario != "destino" || d.Pessoa != "Pessoa destinatária" || d.Aceita != 0 {
		t.Fatalf("delegação: %+v", d)
	}
	recebidas := func(p pedidos) []delegacaoRecebida {
		t.Helper()
		return respostaJSON[[]delegacaoRecebida](t, p.pedir(http.MethodGet, "/api/delegacoes/recebidas", nil, 200))
	}
	if len(recebidas(intrusa)) != 0 || len(painel(destino).Tarefas) != 0 {
		t.Fatal("delegação vazou ou duplicou a tarefa")
	}
	inbox := recebidas(destino)
	if len(inbox) != 1 || inbox[0].Dono != "origem" || inbox[0].Item.ID != item {
		t.Fatalf("não apareceu na caixa: %+v", inbox)
	}
	atender := func(p pedidos, id, donoID, ato, texto string, codigo int) *httptest.ResponseRecorder {
		t.Helper()
		var n int64
		fmt.Sscan(id, &n)
		return p.pedir(http.MethodPost, "/api/delegacoes/recebidas/acao", map[string]any{
			"dono": "origem", "donoId": donoID, "id": n, "acao": ato, "texto": texto,
		}, codigo)
	}
	id := fmt.Sprint(inbox[0].ID)
	atender(intrusa, id, "conta-origem", "aceitar", "", 404)
	atender(destino, id, "origem-antiga", "aceitar", "", 404)
	atender(destino, id, "conta-origem", "parcial", " ", 422)
	atender(destino, id, "conta-origem", "aceitar", "", 200)
	if painel(origem).Delegacoes[0].Aceita == 0 {
		t.Fatal("o aceite não chegou ao dono")
	}
	atender(destino, id, "conta-origem", "parcial", "Foram verificadas três estações.", 200)
	notes := respostaJSON[[]paineltrabalho.Nota](t, atender(destino, id, "conta-origem", "historico", "", 200))
	if len(notes) != 1 || notes[0].Autor != "Pessoa destinatária" || strings.Contains(notes[0].Texto, "privada") {
		t.Fatalf("histórico recebido: %+v", notes)
	}
	hpriv := respostaJSON[[]paineltrabalho.Nota](t, atender(intrusa, id, "conta-origem", "historico", "", 200))
	if len(hpriv) != 0 {
		t.Fatal("histórico compartilhado com terceiro")
	}
	r := mapa(chefia, "/api/chefia/relatorio?usuario=destino", nil, 200)
	if len(r["atividades"].([]any)) != 1 || r["resumo"].(map[string]any)["retornos"] != float64(1) {
		t.Fatalf("delegação não entrou no relatório da responsável: %+v", r)
	}
	r = mapa(chefia, "/api/chefia/relatorio?projeto=Invent%C3%A1rio+fict%C3%ADcio", nil, 200)
	res := r["resumo"].(map[string]any)
	for chave, esperado := range map[string]float64{"abertas": 3, "emFoco": 1, "urgentes": 1, "prazos": 2, "retornos": 1, "concluidas": 1} {
		if res[chave] != esperado {
			t.Fatalf("%s = %v", chave, res[chave])
		}
	}
	for _, sinal := range []string{"retorno", "prazo", "urgente", "atencao", "concluida"} {
		if r := mapa(chefia, "/api/chefia/relatorio?sinal="+sinal, nil, 200); r["total"] == float64(0) {
			t.Fatal("filtro vazio: " + sinal)
		}
	}
	acao(intrusa, "/api/chefia/prioridade", map[string]any{"usuario": "origem", "item": emFoco}, 403)
	acao(chefia, "/api/chefia/prioridade", map[string]any{"usuario": "origem", "item": item}, 422)
	rapida := mapa(chefia, "/api/chefia/prioridade", map[string]any{"usuario": "origem", "item": emFoco}, 200)
	acao(chefia, "/api/chefia/aplicar", map[string]any{"id": rapida["id"], "itens": []int64{emFoco}, "motivo": "Prazo combinado."}, 200)
	if len(painel(origem).Agora) != 2 {
		t.Fatal("pedido de prioridade exato não foi aplicado")
	}
	atender(destino, id, "conta-origem", "devolver", "Inventário entregue.", 200)
	atender(destino, id, "conta-origem", "devolver", "Segunda devolução", 404)
	if inbox = recebidas(destino); len(inbox) != 1 || inbox[0].Retornou == 0 || inbox[0].Resultado != "Inventário entregue." {
		t.Fatalf("devolução: %+v", inbox)
	}
	pp := painel(origem)
	if pp.Delegacoes[0].Retornou == 0 || len(pp.Fila) != 1 || pp.Fila[0].ID != item {
		t.Fatalf("trabalho não voltou à fila: %+v", pp)
	}
	nd := mapa(origem, rota(item, "detalhes"), nil, 200)["notas"].([]any)
	if len(nd) != 3 || nd[0].(map[string]any)["tipo"] != "conclusao" || nd[0].(map[string]any)["autor"] != "Pessoa destinatária" {
		t.Fatalf("histórico do dono: %+v", nd)
	}
	delegar("", "Especialista externo", 200)
	if len(recebidas(destino)) != 1 {
		t.Fatal("terceiro criou uma delegação interna")
	}
	acao(admin, "/api/admin/remover", map[string]string{"usuario": "destino"}, 200)
	destino.pedir(http.MethodGet, "/api/delegacoes/recebidas", nil, 401)
	recriada := criar("nova-identidade", "destino", "Nova conta", "usuario")
	if len(recebidas(recriada)) != 0 {
		t.Fatal("conta recriada recebeu histórico de outra identidade")
	}
}

func TestIndicadoresDePrazoERetornoIndependentes(t *testing.T) {
	hoje := "2099-08-12"
	v := registroEquipe{Usuario: "ana", Registro: paineltrabalho.Registro{Item: paineltrabalho.Item{ID: 1, Prazo: "2099-08-10"}, Estado: "delegada", Retorno: "2099-08-09"}}
	var resumo indicadoresChefia
	s := medirChefia(&resumo, v, hoje, 0)
	tipo, data := s.principal(v)
	if !s.prazo || !s.retorno || resumo.Retornos != 1 || resumo.Prazos != 1 || tipo != "retorno" || data != v.Retorno {
		t.Fatalf("indicadores divergentes: %+v", resumo)
	}
	outro := v
	outro.ID = 2
	outro.Prazo = "2099-08-08"
	outro.Retorno = "2099-08-19"
	var prox indicadoresChefia
	s = medirChefia(&prox, outro, hoje, 0)
	if !s.prazo || s.retorno {
		t.Fatalf("retorno futuro escondeu prazo: %+v", prox)
	}
	reti := []registroEquipe{v, outro}
	ordenarRelatorio("prazo", nil, reti)
	if reti[0].ID != 2 {
		t.Fatal("prazo mais antigo ficou escondido")
	}
	ordenarRelatorio("retorno", nil, reti)
	if reti[0].ID != 1 {
		t.Fatal("retorno mais antigo ficou escondido")
	}
}
