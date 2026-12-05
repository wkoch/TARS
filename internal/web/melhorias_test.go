package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"tars/internal/foco"
)

func criarItens(t *testing.T, s *Servidor, n int, tipo string) []string {
	t.Helper()
	var ids []string
	for i := 0; i < n; i++ {
		chama(t, s, "POST", "/item/novo", url.Values{"tipo": {tipo}, "titulo": {fmt.Sprintf("Item %s %03d", tipo, i)}}, false)
	}
	rows, err := s.db.Query(`SELECT id FROM item WHERE tipo = ? ORDER BY id`, tipo)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, fmt.Sprint(id))
	}
	return ids
}

func TestFolhaOrdenaLinhasPorResultadoEScore(t *testing.T) {
	s := servidorFluxo(t)
	itens := criarItens(t, s, 4, "chamado")
	w := chama(t, s, "POST", "/dia/abrir", url.Values{"id": itens}, false)
	if w.Code != 303 {
		t.Fatalf("abrir dia: HTTP %d", w.Code)
	}
	escolhas, err := foco.Novo(s.db).EscolhasDoDia(hojeLocal())
	if err != nil || len(escolhas) != len(itens) {
		t.Fatalf("escolhas: %v, erro: %v", escolhas, err)
	}
	for i, score := range []int{10, 90, 50, 50} {
		if _, err := s.db.Exec("UPDATE item SET score = ? WHERE id = ?", score, escolhas[i].ItemID); err != nil {
			t.Fatal(err)
		}
	}
	conferir := func(t *testing.T, corpo, prefixo string, ordem ...int) {
		t.Helper()
		anterior := -1
		for _, i := range ordem {
			pos := strings.Index(corpo, fmt.Sprintf(`id="%s-%d"`, prefixo, escolhas[i].ID))
			if pos <= anterior {
				t.Fatalf("ordem %v: escolha no índice %d apareceu na posição %d depois de %d", ordem, i, pos, anterior)
			}
			anterior = pos
		}
	}
	conferir(t, chama(t, s, "GET", "/", nil, false).Body.String(), "escolha", 1, 2, 3, 0)
	urlEscolha := fmt.Sprintf("/escolha/%d", escolhas[1].ID)
	w = chama(t, s, "POST", urlEscolha+"/feito", nil, true)
	if w.Code != 200 {
		t.Fatalf("marcar feito: HTTP %d", w.Code)
	}
	conferir(t, w.Body.String(), "escolha", 2, 3, 0, 1)
	conferir(t, chama(t, s, "GET", "/", nil, false).Body.String(), "escolha", 2, 3, 0, 1)
	w = chama(t, s, "POST", urlEscolha+"/desmarcar", nil, true)
	if w.Code != 200 {
		t.Fatalf("desmarcar: HTTP %d", w.Code)
	}
	// Reabrir recalcula o score do item. As outras três mantêm a ordem.
	conferir(t, w.Body.String(), "escolha", 2, 3, 0)
	if !strings.Contains(w.Body.String(), urlEscolha+`/feito"`) {
		t.Fatal("a escolha deveria voltar ao grupo aberto")
	}
	for i, score := range map[int]int{0: 80, 1: 20} {
		w := chama(t, s, "POST", fmt.Sprintf("/escolha/%d/feito", escolhas[i].ID), nil, true)
		if w.Code != 200 {
			t.Fatalf("marcar feito: HTTP %d", w.Code)
		}
		if _, err := s.db.Exec(`UPDATE item SET score = ? WHERE id = ?`, score, escolhas[i].ItemID); err != nil {
			t.Fatal(err)
		}
	}
	for rota, prefixo := range map[string]string{
		"/": "escolha", "/?fechar=1": "escolha", "/fechamento?formato=folha": "escolha",
		"/fechamento": "fech", "/trabalho": "trab",
	} {
		t.Run(rota, func(t *testing.T) {
			w := chama(t, s, "GET", rota, nil, false)
			if w.Code != 200 {
				t.Fatalf("HTTP %d", w.Code)
			}
			conferir(t, w.Body.String(), prefixo, 2, 3, 0, 1)
		})
	}
}

func TestModoTrabalhoMostraSoAsLinhasDoDia(t *testing.T) {
	s := servidorFluxo(t)
	if w := chama(t, s, "GET", "/trabalho", nil, false); w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatalf("sem dia aberto o modo trabalho devia voltar para /: %d", w.Code)
	}
	ids := criarItens(t, s, 8, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids[:3]}, false)
	w := chama(t, s, "GET", "/trabalho", nil, false)
	corpo := w.Body.String()
	if w.Code != 200 {
		t.Fatalf("GET /trabalho = %d", w.Code)
	}
	for _, i := range []int{0, 1, 2} {
		if !strings.Contains(corpo, fmt.Sprintf("Item chamado %03d", i)) {
			t.Errorf("faltou a linha %d do dia", i)
		}
	}
	// As outras cinco ficam de fora. Desde 15/11/2026 (pedido do dono), Focar
	// usa a moldura inteira com a barra recolhida: a busca (Ctrl K), o
	// assistente e o sino continuam funcionando.
	for _, fora := range []string{"Item chamado 003", "Item chamado 007", "Só a folha"} {
		if strings.Contains(corpo, fora) {
			t.Errorf("o modo Focar não devia mostrar %q", fora)
		}
	}
	for _, dentro := range []string{`id="dlg-paleta"`, `id="assistente"`, `class="app recolhida"`, `popovertarget="pop-sino"`, "#volta"} {
		if !strings.Contains(corpo, dentro) {
			t.Errorf("o modo Focar devia ter %q", dentro)
		}
	}
	if !strings.Contains(corpo, "Voltar para Hoje") || !strings.Contains(corpo, "0</b> de 3") {
		t.Errorf("faltou a saída ou o progresso")
	}

	var esc int64
	_ = s.db.QueryRow(`SELECT id FROM escolha ORDER BY posicao LIMIT 1`).Scan(&esc)
	w = chama(t, s, "POST", fmt.Sprintf("/trabalho/%d/feito", esc), nil, true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "1</b> de 3") || strings.Contains(w.Body.String(), "<html") {
		t.Fatalf("marcar feito devia devolver só a lista: %d %s", w.Code, w.Body.String())
	}
	var resultado string
	_ = s.db.QueryRow(`SELECT resultado FROM escolha WHERE id = ?`, esc).Scan(&resultado)
	if resultado != "feito" {
		t.Fatalf("resultado = %q", resultado)
	}
	// Quando tudo está resolvido, aparece o caminho para fechar o dia.
	rows, _ := s.db.Query(`SELECT id FROM escolha WHERE resultado IS NULL`)
	var resto []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		resto = append(resto, id)
	}
	rows.Close()
	var ultimo *string
	for _, id := range resto {
		w = chama(t, s, "POST", fmt.Sprintf("/trabalho/%d/feito", id), nil, true)
		b := w.Body.String()
		ultimo = &b
	}
	if ultimo == nil || !strings.Contains(*ultimo, "Fechar o dia") {
		t.Fatalf("com tudo feito devia oferecer fechar o dia")
	}
}

func TestTrocaNaoDeixaLinhaFantasmaNaFolha(t *testing.T) {
	s := servidorFluxo(t)
	ids := criarItens(t, s, 4, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids[:2]}, false)
	var esc int64
	_ = s.db.QueryRow(`SELECT id FROM escolha ORDER BY posicao LIMIT 1`).Scan(&esc)
	w := chama(t, s, "POST", fmt.Sprintf("/escolha/%d/trocar", esc), url.Values{"item_id": {ids[3]}}, false)
	if w.Code != 200 {
		t.Fatalf("trocar = %d (%s)", w.Code, w.Body.String())
	}
	corpo := chama(t, s, "GET", "/trabalho", nil, false).Body.String()
	if strings.Contains(corpo, "Item chamado 000") || !strings.Contains(corpo, "Item chamado 003") {
		t.Fatalf("a linha trocada não pode aparecer e a nova tem de aparecer")
	}
	if !strings.Contains(corpo, "0</b> de 2") {
		t.Fatalf("o total devia ser 2, não contar a linha trocada")
	}
}

func TestTriagemLimitaEPagina(t *testing.T) {
	s := servidorFluxo(t)
	criarItens(t, s, 60, "email")
	criarItens(t, s, 3, "chamado")
	w := chama(t, s, "GET", "/triagem?aba=fila", nil, false)
	corpo := w.Body.String()
	if n := strings.Count(corpo, `<li class="item tri-item"`); n != paginaTriagem {
		t.Fatalf("a primeira página devia ter %d itens, tem %d", paginaTriagem, n)
	}
	if !strings.Contains(corpo, "Mostrando 25 de 63") || !strings.Contains(corpo, "Mostrar mais 25") {
		t.Fatalf("faltou o resumo ou o botão de mostrar mais")
	}
	w = chama(t, s, "GET", "/triagem?aba=fila&dono=todos&de=25", nil, true)
	corpo = w.Body.String()
	if strings.Contains(corpo, "<html") || strings.Count(corpo, `<li class="item tri-item"`) != 25 || !strings.Contains(corpo, "Mostrar mais 13") {
		t.Fatalf("segunda página: %d itens, %s", strings.Count(corpo, `<li class="item tri-item"`), corpo[:min(200, len(corpo))])
	}
	w = chama(t, s, "GET", "/triagem?aba=fila&dono=todos&de=50", nil, true)
	corpo = w.Body.String()
	if strings.Count(corpo, `<li class="item tri-item"`) != 13 || strings.Contains(corpo, "Mostrar mais") {
		t.Fatalf("última página: %d itens", strings.Count(corpo, `<li class="item tri-item"`))
	}
	corpo = chama(t, s, "GET", "/triagem?aba=fila&tipo=chamado", nil, false).Body.String()
	if strings.Count(corpo, `<li class="item tri-item"`) != 3 || strings.Contains(corpo, "Mostrar mais") {
		t.Fatalf("filtro por tipo: %d itens", strings.Count(corpo, `<li class="item tri-item"`))
	}
	corpo = chama(t, s, "GET", "/triagem?aba=fila&q=email+007", nil, false).Body.String()
	if strings.Count(corpo, `<li class="item tri-item"`) != 1 || !strings.Contains(corpo, "Item email 007") {
		t.Fatalf("busca: %d itens", strings.Count(corpo, `<li class="item tri-item"`))
	}
	corpo = chama(t, s, "GET", "/triagem?aba=fila&q=nada+disso", nil, false).Body.String()
	if !strings.Contains(corpo, "Nada casa com o filtro") {
		t.Fatalf("sem resultado devia dizer isso")
	}
	if w := chama(t, s, "GET", "/triagem?tipo=bobagem", nil, false); w.Code != 400 {
		t.Fatalf("tipo inválido = %d", w.Code)
	}
	if !strings.Contains(chama(t, s, "GET", "/triagem", nil, false).Body.String(), "Decida um por vez") {
		t.Fatalf("a Entrada devia dizer em uma frase como funciona")
	}
}

func TestTriarTodosDaPagina(t *testing.T) {
	s := servidorFluxo(t)
	criarItens(t, s, 3, "email")
	// Itens manuais já entram triados; volta os três para "novo" para testar o lote.
	_, _ = s.db.Exec(`UPDATE item SET estado = 'novo'`)
	corpo := chama(t, s, "GET", "/triagem?aba=novos", nil, false).Body.String()
	if !strings.Contains(corpo, "Pôr estes 3 na fila") {
		t.Fatalf("faltou o botão de triar em lote")
	}
	ids := url.Values{"estado": {"triado"}, "volta": {"/triagem?aba=novos"}}
	rows, _ := s.db.Query(`SELECT id FROM item`)
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids.Add("id", fmt.Sprint(id))
	}
	rows.Close()
	w := chama(t, s, "POST", "/itens/estado", ids, false)
	if w.Code != 303 || w.Header().Get("Location") != "/triagem?aba=novos" {
		t.Fatalf("lote = %d %q", w.Code, w.Header().Get("Location"))
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE estado = 'novo'`).Scan(&n)
	if n != 0 {
		t.Fatalf("ainda há %d novos", n)
	}
	// "volta" de fora do site é ignorada.
	ids.Set("volta", "https://evil.example/")
	if w := chama(t, s, "POST", "/itens/estado", ids, false); w.Header().Get("Location") != "/triagem" {
		t.Fatalf("volta externa devia virar /triagem: %q", w.Header().Get("Location"))
	}
}

func TestPaginasInexistentesTemTelaDeVerdade(t *testing.T) {
	s := servidorFluxo(t)
	for _, alvo := range []string{"/nao-existe", "/item/99999", "/projetos/99999", "/item/abc"} {
		w := chama(t, s, "GET", alvo, nil, false)
		corpo := w.Body.String()
		if w.Code != 404 && w.Code != 400 {
			t.Errorf("GET %s = %d", alvo, w.Code)
		}
		if !strings.Contains(corpo, `class="lateral"`) || !strings.Contains(corpo, "Voltar para Hoje") {
			t.Errorf("GET %s devia mostrar uma página com menu e saída, veio %q", alvo, corpo)
		}
	}
}

func TestFechamentoSemDiaVoltaParaHoje(t *testing.T) {
	s := servidorFluxo(t)
	if w := chama(t, s, "GET", "/fechamento", nil, false); w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatalf("fechamento sem dia = %d", w.Code)
	}
	ids := criarItens(t, s, 2, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids}, false)
	w := chama(t, s, "GET", "/fechamento", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Fechar o dia") {
		t.Fatalf("fechamento com dia aberto = %d", w.Code)
	}
}

func TestItemTemAcoesDeEstadoPrazoEProjeto(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/projetos", url.Values{"nome": {"Portal"}}, false)
	ids := criarItens(t, s, 1, "chamado")
	corpo := chama(t, s, "GET", "/item/"+ids[0], nil, false).Body.String()
	for _, quer := range []string{"Concluir", "Descartar", "Aguardando alguém", `action="/item/` + ids[0] + `/prazo"`, `<option value="1"`, "Portal"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("a tela do item devia ter %q", quer)
		}
	}
	w := chama(t, s, "POST", "/item/"+ids[0]+"/prazo", url.Values{"prazo": {"31/12"}}, false)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Prazo inválido") {
		t.Fatalf("prazo inválido = %d", w.Code)
	}
	w = chama(t, s, "POST", "/item/"+ids[0]+"/estado", url.Values{"estado": {"concluido"}}, false)
	if w.Code != 303 || w.Header().Get("Location") != "/item/"+ids[0] {
		t.Fatalf("concluir = %d %q", w.Code, w.Header().Get("Location"))
	}
	corpo = chama(t, s, "GET", "/item/"+ids[0], nil, false).Body.String()
	if !strings.Contains(corpo, "Reabrir na fila") {
		t.Errorf("item concluído devia poder reabrir")
	}
	// "não pode" vira página com explicação, não texto solto.
	w = chama(t, s, "POST", "/item/"+ids[0]+"/estado", url.Values{"estado": {"aguardando"}}, false)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Voltar para Hoje") {
		t.Fatalf("transição inválida = %d", w.Code)
	}
}

func TestBuscaDoAbrirDiaDevolveCaixasMarcaveis(t *testing.T) {
	s := servidorFluxo(t)
	criarItens(t, s, 2, "protocolo")
	corpo := chama(t, s, "GET", "/busca?q=protocolo&para=abrir", nil, true).Body.String()
	if strings.Count(corpo, `type="checkbox" name="id"`) != 2 {
		t.Fatalf("a busca do abrir devia devolver checkboxes: %s", corpo)
	}
	corpo = chama(t, s, "GET", "/busca?q=zzz", nil, true).Body.String()
	if !strings.Contains(corpo, "Nenhum item aberto") {
		t.Fatalf("busca vazia devia avisar: %q", corpo)
	}
}

func TestConfigEmAbasMantemOsFormulariosDepoisDeSalvar(t *testing.T) {
	s := servidorFluxo(t)
	corpo := chama(t, s, "GET", "/config", nil, false).Body.String()
	if !strings.Contains(corpo, `href="/config?aba=acesso"`) || !strings.Contains(corpo, "Seu nome") {
		t.Fatalf("a Configuração devia ter abas e abrir em Geral")
	}
	if strings.Contains(corpo, "Feriados") && strings.Contains(corpo, `id="feriados-lista"`) {
		t.Fatalf("feriados só na aba Dia")
	}
	w := chama(t, s, "POST", "/config/feriados", url.Values{"acao": {"adicionar"}, "data": {"2026-05-02"}, "nome": {"Teste"}}, true)
	b := w.Body.String()
	if !strings.Contains(b, `id="feriados-lista"`) || !strings.Contains(b, `name="data"`) || !strings.Contains(b, `hx-vals='{"acao":"remover","data":"2026-05-02"}'`) {
		t.Fatalf("depois de adicionar, a lista deve voltar inteira com formulário e botão remover: %s", b)
	}
	w = chama(t, s, "POST", "/config/geral", url.Values{"nome": {"Fulana"}}, true)
	if !strings.Contains(w.Body.String(), `class="status ok"`) {
		t.Fatalf("salvar devia devolver um recado: %s", w.Body.String())
	}
	w = chama(t, s, "POST", "/config/painel", url.Values{"porta": {"80"}}, true)
	if w.Code != 400 {
		t.Fatalf("porta baixa = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/painel", url.Values{"porta": {"7878"}}, true)
	if w.Code != 400 {
		t.Fatalf("porta igual à do TARS = %d", w.Code)
	}
	w = chama(t, s, "POST", "/config/atualizacao", url.Values{"modo": {"avisar"}}, true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Salvo") {
		t.Fatalf("modo de atualização = %d", w.Code)
	}
	if w := chama(t, s, "POST", "/config/atualizacao", url.Values{"modo": {"x"}}, true); w.Code != 400 {
		t.Fatalf("modo inválido = %d", w.Code)
	}
}

func TestProjetosCapaECriacaoDeTarefa(t *testing.T) {
	s := servidorFluxo(t)
	corpo := chama(t, s, "GET", "/projetos", nil, false).Body.String()
	if !strings.Contains(corpo, "capa-nova") || !strings.Contains(corpo, `name="cor"`) || !strings.Contains(corpo, `type="date" name="prazo"`) {
		t.Fatalf("a lista de projetos devia ter o bloco Novo projeto com cor e prazo")
	}
	w := chama(t, s, "POST", "/projetos", url.Values{"nome": {"Portal"}, "cor": {"#727645"}, "prazo": {"2026-12-15"}}, false)
	if w.Code != 303 {
		t.Fatalf("criar projeto = %d", w.Code)
	}
	var cor, prazo string
	_ = s.db.QueryRow(`SELECT cor, prazo FROM projeto WHERE nome = 'Portal'`).Scan(&cor, &prazo)
	if cor != "#727645" || prazo != "2026-12-15" {
		t.Fatalf("cor/prazo não gravados: %q %q", cor, prazo)
	}
	// Formulário aberto antes da troca de paleta ainda manda a cor antiga: ela vira a equivalente.
	chama(t, s, "POST", "/projetos", url.Values{"nome": {"Antigo"}, "cor": {"#2a55b8"}}, false)
	_ = s.db.QueryRow(`SELECT cor FROM projeto WHERE nome = 'Antigo'`).Scan(&cor)
	if cor != "#5f6d7d" {
		t.Fatalf("cor antiga não convertida: %q", cor)
	}
	if w := chama(t, s, "POST", "/projetos", url.Values{"nome": {"X"}, "prazo": {"amanhã"}}, false); w.Code != 400 {
		t.Fatalf("prazo inválido = %d", w.Code)
	}
	if w := chama(t, s, "POST", "/projetos", url.Values{"nome": {"X"}, "cor": {"#000000"}}, false); w.Code != 400 {
		t.Fatalf("cor fora da paleta = %d", w.Code)
	}
	chama(t, s, "POST", "/projetos/1/tarefas", url.Values{"titulo": {"Levantar requisitos"}, "prazo": {"2026-12-01"}, "pronto_quando": {"lista aprovada"}}, false)
	chama(t, s, "POST", "/projetos/1/tarefas", url.Values{"titulo": {"Montar protótipo"}}, false)
	corpo = chama(t, s, "GET", "/projetos/1", nil, false).Body.String()
	for _, quer := range []string{"Levantar requisitos", "Montar protótipo", "Nova tarefa…", "Pronto quando: lista aprovada", "0</b> de 2", "Editar projeto", `aria-label="Concluir: Levantar requisitos"`} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("a tela do projeto devia conter %q", quer)
		}
	}
	var tid string
	_ = s.db.QueryRow(`SELECT CAST(id AS TEXT) FROM item WHERE titulo = 'Levantar requisitos'`).Scan(&tid)
	w = chama(t, s, "POST", "/item/"+tid+"/estado", url.Values{"estado": {"concluido"}, "volta": {"/projetos/1"}}, false)
	if w.Code != 303 || w.Header().Get("Location") != "/projetos/1" {
		t.Fatalf("concluir pela tela do projeto = %d %q", w.Code, w.Header().Get("Location"))
	}
	corpo = chama(t, s, "GET", "/projetos/1", nil, false).Body.String()
	if !strings.Contains(corpo, "1</b> de 2") || !strings.Contains(corpo, `aria-label="Reabrir: Levantar requisitos"`) {
		t.Fatalf("depois de concluir devia contar 1 de 2 e oferecer reabrir")
	}
	if !strings.Contains(chama(t, s, "GET", "/projetos", nil, false).Body.String(), "<b>1</b> de 2") {
		t.Fatalf("a capa devia mostrar 1 de 2")
	}
}

func TestFocoRolanteConcluirLiberaVaga(t *testing.T) {
	s := servidorFluxo(t)
	ids := criarItens(t, s, 9, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids[:6]}, false)
	if w := chama(t, s, "POST", "/dia/adicionar", url.Values{"item_id": {ids[6]}}, true); w.Code != 400 {
		t.Fatalf("com 6 em aberto não pode puxar mais: %d", w.Code)
	}
	var esc int64
	_ = s.db.QueryRow(`SELECT id FROM escolha ORDER BY posicao LIMIT 1`).Scan(&esc)
	chama(t, s, "POST", fmt.Sprintf("/escolha/%d/feito", esc), nil, true)
	// Concluiu uma: abre uma vaga, mesmo com a feita ainda na folha.
	for _, id := range ids[6:8] {
		w := chama(t, s, "POST", "/dia/adicionar", url.Values{"item_id": {id}}, true)
		if id == ids[6] && w.Code != 200 {
			t.Fatalf("depois de concluir devia puxar mais: %d %s", w.Code, w.Body.String())
		}
		if id == ids[7] && w.Code != 400 {
			t.Fatalf("a vaga é uma só por conclusão: %d", w.Code)
		}
	}
	corpo := chama(t, s, "GET", "/", nil, false).Body.String()
	if !strings.Contains(corpo, "1</b> de 7 feitos") || !strings.Contains(corpo, "6 em aberto") {
		t.Fatalf("a folha devia mostrar 1 de 7 e 6 em aberto")
	}
	// Conclui de novo e puxa de novo, várias vezes: nunca trava por posição ocupada.
	for i := 0; i < 2; i++ {
		var e int64
		_ = s.db.QueryRow(`SELECT id FROM escolha WHERE resultado IS NULL ORDER BY id LIMIT 1`).Scan(&e)
		chama(t, s, "POST", fmt.Sprintf("/escolha/%d/feito", e), nil, true)
	}
	if w := chama(t, s, "POST", "/dia/adicionar", url.Values{"item_id": {ids[7]}}, true); w.Code != 200 {
		t.Fatalf("puxar de novo = %d %s", w.Code, w.Body.String())
	}
	if w := chama(t, s, "POST", "/dia/adicionar", url.Values{"item_id": {ids[8]}}, true); w.Code != 200 {
		t.Fatalf("e mais uma = %d %s", w.Code, w.Body.String())
	}
}

func TestDiaFechadoMostraFolhaSemAcoes(t *testing.T) {
	s := servidorFluxo(t)
	ids := criarItens(t, s, 2, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids}, false)
	rows, _ := s.db.Query(`SELECT id FROM escolha`)
	var es []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		es = append(es, id)
	}
	rows.Close()
	for _, e := range es {
		chama(t, s, "POST", fmt.Sprintf("/trabalho/%d/feito", e), nil, true)
	}
	if w := chama(t, s, "POST", "/dia/fechar", nil, false); w.Code != 303 {
		t.Fatalf("fechar = %d", w.Code)
	}
	corpo := chama(t, s, "GET", "/", nil, false).Body.String()
	for _, quer := range []string{"Dia fechado", "2</b> de 2 feitos", "Abra o dia de manhã", "Folha de amanhã"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("depois de fechar devia mostrar %q", quer)
		}
	}
	for _, fora := range []string{"Fechar o dia", "Modo trabalho", "Trocar", `id="fila"`, "Pôr no dia"} {
		if strings.Contains(corpo, fora) {
			t.Errorf("depois de fechar não devia oferecer %q", fora)
		}
	}
	if w := chama(t, s, "GET", "/trabalho", nil, false); w.Code != 303 {
		t.Fatalf("modo trabalho com dia fechado = %d", w.Code)
	}
	if w := chama(t, s, "POST", "/dia/adicionar", url.Values{"item_id": {fmt.Sprint(1)}}, true); w.Code != 400 {
		t.Fatalf("adicionar em dia fechado = %d", w.Code)
	}
}

func TestModoTrabalhoOfereceMaisQuandoTudoResolvido(t *testing.T) {
	s := servidorFluxo(t)
	ids := criarItens(t, s, 2, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids[:1]}, false)
	var e int64
	_ = s.db.QueryRow(`SELECT id FROM escolha`).Scan(&e)
	b := chama(t, s, "POST", fmt.Sprintf("/trabalho/%d/feito", e), nil, true).Body.String()
	if !strings.Contains(b, "Puxar mais da fila") || !strings.Contains(b, "Fechar o dia") {
		t.Fatalf("foco resolvido devia oferecer puxar mais ou fechar: %s", b)
	}
}

// Esqueceu de fechar a folha: antes de qualquer coisa de hoje, fecha-se a antiga
// (a mais velha primeiro), e só então a folha de hoje abre, sempre vazia.
func TestFolhaEsquecidaVemAntesDeHoje(t *testing.T) {
	s := servidorFluxo(t)
	ids := criarItens(t, s, 4, "chamado")
	num := func(a ...string) []int64 {
		var out []int64
		for _, x := range a {
			var n int64
			fmt.Sscan(x, &n)
			out = append(out, n)
		}
		return out
	}
	rep := foco.Novo(s.db)
	if err := rep.AbrirDia("2020-01-06", num(ids[:2]...)); err != nil { // segunda
		t.Fatal(err)
	}
	if err := rep.AbrirDia("2020-01-07", num(ids[2:3]...)); err != nil {
		t.Fatal(err)
	}
	for _, alvo := range []string{"/", "/trabalho"} {
		w := chama(t, s, "GET", alvo, nil, false)
		if w.Code != 303 || w.Header().Get("Location") != "/fechamento?data=2020-01-06" {
			t.Fatalf("GET %s = %d %q", alvo, w.Code, w.Header().Get("Location"))
		}
	}
	if w := chama(t, s, "POST", "/dia/abrir", url.Values{"id": {ids[3]}}, false); w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), "/fechamento") {
		t.Fatalf("abrir hoje com folha esquecida = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := chama(t, s, "POST", "/dia/adicionar", url.Values{"item_id": {ids[3]}}, true); w.Code != 204 || !strings.HasPrefix(w.Header().Get("HX-Redirect"), "/fechamento") {
		t.Fatalf("adicionar com folha esquecida = %d", w.Code)
	}
	corpo := chama(t, s, "GET", "/fechamento?data=2020-01-06", nil, false).Body.String()
	if !strings.Contains(corpo, "Esta folha ficou aberta") || !strings.Contains(corpo, "segunda-feira") || strings.Contains(corpo, "Voltar ao dia") {
		t.Fatalf("o fechamento da folha esquecida devia explicar e não oferecer voltar ao dia")
	}
	for _, id := range ids[:2] {
		if link := fmt.Sprintf(`href="/item/%s" data-painel class="detalhe-fech"`, id); !strings.Contains(corpo, link) {
			t.Errorf("o fechamento devia abrir o painel do item %s", id)
		}
	}
	// Uma feita, a outra justificada.
	rows, _ := s.db.Query(`SELECT id FROM escolha WHERE data = '2020-01-06' ORDER BY posicao`)
	var es []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		es = append(es, id)
	}
	rows.Close()
	var cat int64
	_ = s.db.QueryRow(`SELECT id FROM categoria_justificativa WHERE ativa = 1 AND nome <> 'Entrou urgente' LIMIT 1`).Scan(&cat)
	acaoFeito := fmt.Sprintf("/fechamento/%d", es[0])
	if !strings.Contains(corpo, `<form class="feito-fech" action="`+acaoFeito+`" method="post"`) {
		t.Fatal("Feito precisa ser um formulário POST na folha esquecida")
	}
	w := chama(t, s, "POST", acaoFeito, url.Values{"resultado": {"feito"}, "painel": {"pagina"}}, false)
	if w.Code != 303 || w.Header().Get("Location") != "/fechamento?data=2020-01-06" {
		t.Fatalf("Feito sem HTMX = %d %q", w.Code, w.Header().Get("Location"))
	}
	w = chama(t, s, "GET", w.Header().Get("Location"), nil, false)
	corpo = w.Body.String()
	aberta := strings.Index(corpo, fmt.Sprintf(`id="fech-%d"`, es[1]))
	feita := strings.Index(corpo, fmt.Sprintf(`id="fech-%d"`, es[0]))
	if w.Code != 200 || aberta < 0 || feita <= aberta {
		t.Fatalf("a linha aberta deve aparecer antes da concluída na folha esquecida: HTTP %d", w.Code)
	}
	w = chama(t, s, "POST", fmt.Sprintf("/fechamento/%d", es[1]), url.Values{"resultado": {"nao_feito"}, "categoria_id": {fmt.Sprint(cat)}, "painel": {"pagina"}}, true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `name="data" value="2020-01-06"`) {
		t.Fatalf("resolver = %d, e o botão de fechar precisa levar a data da folha", w.Code)
	}
	w = chama(t, s, "POST", "/dia/fechar", url.Values{"data": {"2020-01-06"}}, false)
	if w.Code != 303 {
		t.Fatalf("fechar = %d", w.Code)
	}
	// A seguinte esquecida vem agora; fechar sem resolver é recusado.
	if w := chama(t, s, "GET", "/", nil, false); w.Header().Get("Location") != "/fechamento?data=2020-01-07" {
		t.Fatalf("depois de fechar vem a seguinte: %q", w.Header().Get("Location"))
	}
	if w := chama(t, s, "POST", "/dia/fechar", url.Values{"data": {"2020-01-07"}}, false); w.Code != 400 {
		t.Fatalf("fechar com linha sem resultado = %d", w.Code)
	}
	var e3 int64
	_ = s.db.QueryRow(`SELECT id FROM escolha WHERE data = '2020-01-07'`).Scan(&e3)
	chama(t, s, "POST", fmt.Sprintf("/fechamento/%d", e3), url.Values{"resultado": {"feito"}}, true)
	chama(t, s, "POST", "/dia/fechar", url.Values{"data": {"2020-01-07"}}, false)
	// Agora sim: a folha de hoje, vazia, para escolher.
	w = chama(t, s, "GET", "/", nil, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Abrir o dia") || strings.Contains(w.Body.String(), "Item chamado") && strings.Contains(w.Body.String(), `class="slot feito"`) {
		t.Fatalf("hoje devia abrir limpa: %d", w.Code)
	}
}

func TestMarcarItemComoDeUmProjeto(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/projetos", url.Values{"nome": {"Portal"}}, false)
	chama(t, s, "POST", "/projetos", url.Values{"nome": {"Rotinas"}}, false)
	ids := criarItens(t, s, 4, "chamado")
	corpo := chama(t, s, "GET", "/triagem?aba=fila", nil, false).Body.String()
	for _, quer := range []string{`class="menu-proj"`, "Novo projeto com este item", ">Portal<", `name="projeto"`, "Sem projeto", "Ligar ao projeto", `form="f-lote"`} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("a Triagem devia conter %q", quer)
		}
	}
	// Um clique: o menu volta já mostrando o projeto.
	w := chama(t, s, "POST", "/item/"+ids[0]+"/projeto", url.Values{"projeto_id": {"1"}}, true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `<span class="mp-nome">Portal</span>`) || !strings.Contains(w.Body.String(), "Tirar do projeto") || strings.Contains(w.Body.String(), "<html") {
		t.Fatalf("ligar pelo menu: %d %s", w.Code, w.Body.String())
	}
	var pid int64
	s.db.QueryRow(`SELECT projeto_id FROM item WHERE id = ?`, ids[0]).Scan(&pid)
	if pid != 1 {
		t.Fatalf("projeto_id = %d", pid)
	}
	w = chama(t, s, "POST", "/item/"+ids[0]+"/projeto", url.Values{"projeto_id": {""}}, true)
	if strings.Contains(w.Body.String(), "mp-nome") || !strings.Contains(w.Body.String(), ">Projeto<") {
		t.Fatalf("tirar do projeto: %s", w.Body.String())
	}
	// Em lote.
	w = chama(t, s, "POST", "/itens/projeto", url.Values{"id": {ids[0], ids[1], ids[2]}, "projeto_id": {"2"}, "volta": {"/triagem?aba=fila"}}, false)
	if w.Code != 303 || w.Header().Get("Location") != "/triagem?aba=fila" {
		t.Fatalf("lote = %d %q", w.Code, w.Header().Get("Location"))
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id = 2`).Scan(&n)
	if n != 3 {
		t.Fatalf("lote ligou %d, queria 3", n)
	}
	if w := chama(t, s, "POST", "/itens/projeto", url.Values{"projeto_id": {"2"}}, false); w.Code != 400 {
		t.Fatalf("lote sem marcados = %d", w.Code)
	}
	// Filtro da Triagem por projeto.
	if c := strings.Count(chama(t, s, "GET", "/triagem?aba=fila&projeto=2", nil, false).Body.String(), `<li class="item tri-item"`); c != 3 {
		t.Fatalf("filtro por projeto: %d itens, queria 3", c)
	}
	if c := strings.Count(chama(t, s, "GET", "/triagem?aba=fila&projeto=sem", nil, false).Body.String(), `<li class="item tri-item"`); c != 1 {
		t.Fatalf("filtro sem projeto: %d itens, queria 1", c)
	}
	if w := chama(t, s, "GET", "/triagem?projeto=abc", nil, false); w.Code != 400 {
		t.Fatalf("projeto inválido = %d", w.Code)
	}
	// A página do projeto mostra os itens ligados; a capa conta.
	pag := chama(t, s, "GET", "/projetos/2?aba=ligados", nil, false).Body.String()
	if !strings.Contains(pag, "Itens ligados") || !strings.Contains(pag, "Item chamado 000") || !strings.Contains(pag, "Tirar do projeto") {
		t.Fatalf("a página do projeto devia listar os itens ligados")
	}
	if !strings.Contains(chama(t, s, "GET", "/projetos", nil, false).Body.String(), "3 itens ligados") {
		t.Fatalf("a capa devia dizer 3 itens ligados")
	}
	// Tirar pela página do projeto volta para ela.
	w = chama(t, s, "POST", "/item/"+ids[0]+"/projeto", url.Values{"projeto_id": {""}, "volta": {"/projetos/2"}}, false)
	if w.Code != 303 || w.Header().Get("Location") != "/projetos/2" {
		t.Fatalf("tirar pela página do projeto = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Novo projeto a partir do item: nome vem do título, item já fica ligado.
	w = chama(t, s, "POST", "/item/"+ids[3]+"/projeto/novo", nil, true)
	if w.Code != 204 || !strings.HasPrefix(w.Header().Get("HX-Redirect"), "/projetos/") {
		t.Fatalf("novo projeto a partir do item = %d", w.Code)
	}
	var nome string
	s.db.QueryRow(`SELECT p.nome FROM projeto p JOIN item i ON i.projeto_id = p.id WHERE i.id = ?`, ids[3]).Scan(&nome)
	if nome != "Item chamado 003" {
		t.Fatalf("nome do projeto = %q", nome)
	}
	// A tela do item mostra o menu rápido.
	if !strings.Contains(chama(t, s, "GET", "/item/"+ids[1], nil, false).Body.String(), `class="menu-proj"`) {
		t.Fatalf("a tela do item devia ter o menu de projeto")
	}
}
