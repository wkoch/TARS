package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"tars/internal/dados"
	"tars/internal/ia"
)

type rtFalso func(r *http.Request) (*http.Response, error)

func (f rtFalso) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respHTTP(status int, corpo string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(corpo)), Header: http.Header{}}
}

const chaveTeste = "sk-or-v1-CHAVE-INVENTADA-SO-PARA-TESTE"

func servidorIA(t *testing.T, resposta func(r *http.Request) *http.Response) *Servidor {
	t.Helper()
	keyring.MockInit()
	s := servidorFluxo(t)
	s.ia.UsarTransporte(rtFalso(func(r *http.Request) (*http.Response, error) { return resposta(r), nil }))
	return s
}

const chatOK = `{"choices":[{"message":{"content":"ok"}}],"provider":"Amazon Bedrock","usage":{"prompt_tokens":10,"completion_tokens":2,"cost":0.000004}}`

func TestConfigIAFluxoCompleto(t *testing.T) {
	s := servidorIA(t, func(r *http.Request) *http.Response { return respHTTP(200, chatOK) })
	corpo := chama(t, s, "GET", "/config?aba=ia", nil, false).Body.String()
	if !strings.Contains(corpo, "Modelos aprovados") || !strings.Contains(corpo, "~typesafe/jev-latest") || !strings.Contains(corpo, "nenhuma chave guardada") {
		t.Fatalf("a aba IA devia listar os modelos aprovados e dizer que não há chave")
	}
	aprov := "~anthropic/claude-haiku-latest\n~typesafe/jev-latest\n~anthropic/claude-sonnet-latest"
	form := func(extra url.Values) url.Values {
		f := url.Values{"aprovados": {aprov}, "modelo_triagem": {"~typesafe/jev-latest"}, "modelo_forte": {"~anthropic/claude-sonnet-latest"},
			"teto_dia": {"1,00"}, "teto_mes": {"20"}, "mascarar": {"true"}}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	// Ligar sem chave e sem teste: recusado, com recado no lugar.
	w := chama(t, s, "POST", "/config/ia", form(url.Values{"ativa": {"true"}}), true)
	if !strings.Contains(w.Body.String(), "Guarde a chave") {
		t.Fatalf("ligar sem chave: %s", w.Body.String())
	}
	// Chave estranha, modelo fora da lista, Jev como modelo forte, teto inválido.
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"chave": {"qualquer"}}), true); !strings.Contains(w.Body.String(), "sk-or-") {
		t.Fatalf("chave estranha: %s", w.Body.String())
	}
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"modelo_triagem": {"openai/outro"}}), true); !strings.Contains(w.Body.String(), "não está na lista") {
		t.Fatalf("modelo fora da lista: %s", w.Body.String())
	}
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"modelo_triagem": {"~anthropic/claude-haiku-latest"}}), true); !strings.Contains(w.Body.String(), "triagem usa o Jev") {
		t.Fatalf("triagem sem Jev: %s", w.Body.String())
	}
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"modelo_forte": {"~typesafe/jev-latest"}}), true); !strings.Contains(w.Body.String(), "Jev só responde") {
		t.Fatalf("jev como forte: %s", w.Body.String())
	}
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"teto_dia": {"muito"}}), true); !strings.Contains(w.Body.String(), "tetos") {
		t.Fatalf("teto inválido: %s", w.Body.String())
	}
	// Salva a chave.
	w = chama(t, s, "POST", "/config/ia", form(url.Values{"chave": {chaveTeste}}), true)
	if !strings.Contains(w.Body.String(), "Salvo") {
		t.Fatalf("salvar: %s", w.Body.String())
	}
	if k, _ := keyring.Get("TARS", "openrouter"); k != chaveTeste {
		t.Fatal("a chave devia estar no cofre")
	}
	var naBase int
	s.db.QueryRow(`SELECT COUNT(*) FROM config WHERE valor LIKE '%CHAVE-INVENTADA%'`).Scan(&naBase)
	if naBase != 0 {
		t.Fatal("a chave não pode ir para o banco")
	}
	corpo = chama(t, s, "GET", "/config?aba=ia", nil, false).Body.String()
	if strings.Contains(corpo, chaveTeste) || !strings.Contains(corpo, "guardada no cofre") {
		t.Fatal("a tela nunca mostra a chave")
	}
	// Ainda sem teste: ligar recusado.
	if w := chama(t, s, "POST", "/config/ia", form(url.Values{"ativa": {"true"}}), true); !strings.Contains(w.Body.String(), "teste de conexão") {
		t.Fatalf("ligar sem teste: %s", w.Body.String())
	}
	// Testar.
	w = chama(t, s, "POST", "/config/ia/testar", url.Values{"modelo_teste": {"~anthropic/claude-haiku-latest"}}, true)
	if !strings.Contains(w.Body.String(), "Amazon Bedrock") || !strings.Contains(w.Body.String(), "status ok") {
		t.Fatalf("testar: %s", w.Body.String())
	}
	// Agora liga.
	w = chama(t, s, "POST", "/config/ia", form(url.Values{"ativa": {"true"}}), true)
	if !strings.Contains(w.Body.String(), "Salvo") {
		t.Fatalf("ligar depois do teste: %s", w.Body.String())
	}
	// Custo no rodapé e item no menu, sem destaque.
	pag := chama(t, s, "GET", "/projetos", nil, false).Body.String()
	if !strings.Contains(pag, "US$ 0,01 hoje") || !strings.Contains(pag, `href="/ia"`) {
		t.Fatalf("o rodapé devia mostrar o custo e o menu devia ter IA")
	}
	if !strings.Contains(chama(t, s, "GET", "/ia", nil, false).Body.String(), "Últimas chamadas") {
		t.Fatal("tela /ia")
	}
}

func TestFalhaDeModeloApareceEmTodasAsTelas(t *testing.T) {
	falhar := true
	s := servidorIA(t, func(r *http.Request) *http.Response {
		if falhar {
			return respHTTP(400, `{"error":"modelo indisponível"}`)
		}
		return respHTTP(200, chatOK)
	})
	keyring.Set("TARS", "openrouter", chaveTeste)
	s.db.Exec(`UPDATE config SET valor = 'true' WHERE chave = 'ia.ativa'`)
	dados.GravarConfig(s.db, map[string]string{"foco.lembrete_abrir": "", "foco.lembrete_fechar": ""}) // o teste não depende da hora
	testar := func() {
		chama(t, s, "POST", "/config/ia/testar", url.Values{"modelo_teste": {"~anthropic/claude-haiku-latest"}}, true)
	}
	if w := chama(t, s, "POST", "/config/ia/testar", url.Values{"modelo_teste": {"~anthropic/claude-haiku-latest"}}, true); !strings.Contains(w.Body.String(), "status erro") {
		t.Fatalf("o teste devia mostrar o erro: %s", w.Body.String())
	}
	// A falha vai para o sino, em todas as telas, com o número na cor da IA;
	// a faixa no topo não existe mais.
	for _, alvo := range []string{"/", "/projetos", "/triagem", "/config", "/ia"} {
		corpo := chama(t, s, "GET", alvo, nil, false).Body.String()
		if !strings.Contains(corpo, `class="sino-item ia"`) || !strings.Contains(corpo, "falhou 1 vez") || !strings.Contains(corpo, `class="sino-n ia"`) {
			t.Errorf("GET %s devia mostrar a falha no sino", alvo)
		}
		if strings.Contains(corpo, `class="aviso-ia`) {
			t.Errorf("GET %s ainda tem a faixa de aviso", alvo)
		}
	}
	// Dispensar tira o aviso; uma falha nova o traz de volta.
	n := s.notificacoes()
	if len(n) != 1 {
		t.Fatalf("avisos: %+v", n)
	}
	if b := chama(t, s, "POST", "/notificacoes/dispensar", url.Values{"chave": {n[0].Chave}}, true).Body.String(); strings.Contains(b, "falhou") || !strings.Contains(b, "Nenhum aviso") {
		t.Fatalf("dispensado devia sumir: %s", b)
	}
	testar()
	if corpo := chama(t, s, "GET", "/projetos", nil, false).Body.String(); !strings.Contains(corpo, "falhou 2 vezes") {
		t.Fatal("uma falha nova devia voltar ao sino")
	}
	falhar = false
	for i := 0; i < 3; i++ {
		testar()
	}
	if corpo := chama(t, s, "GET", "/projetos", nil, false).Body.String(); strings.Contains(corpo, "sino-item ia") {
		t.Fatal("depois de 3 acertos o aviso devia sumir")
	}
}

func TestIADesligadaNaoMostraNada(t *testing.T) {
	s := servidorFluxo(t)
	corpo := chama(t, s, "GET", "/projetos", nil, false).Body.String()
	if strings.Contains(corpo, "IA hoje") || strings.Contains(corpo, `href="/ia"`) || strings.Contains(corpo, "aviso-ia") {
		t.Fatal("com a IA desligada não aparece custo, menu nem faixa")
	}
	if w := chama(t, s, "GET", "/ia", nil, false); w.Code != 200 || !strings.Contains(w.Body.String(), "A IA está desligada") {
		t.Fatalf("/ia desligada: %d", w.Code)
	}
	// O painel público e o modo trabalho nunca mostram o gasto.
	ids := criarItens(t, s, 1, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids}, false)
	if strings.Contains(chama(t, s, "GET", "/trabalho", nil, false).Body.String(), "IA hoje") {
		t.Fatal("o modo trabalho não mostra o gasto")
	}
}

func TestSugestoesDaIANaTriagemEAceiteComUmClique(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/projetos", url.Values{"nome": {"Portal"}}, false)
	ids := criarItens(t, s, 3, "chamado")
	var iid [3]int64
	for i := range ids {
		iid[i], _ = strconv.ParseInt(ids[i], 10, 64)
	}
	ia.GravarSugestao(s.db, iid[0], &ia.SugestaoIA{Modelo: "typesafe/jev-1.14", Urgencia: 0.9, UrgenciaConf: 0.9, Acao: "decidir", ProjetoID: 1, ProjetoConf: 0.9})
	ia.GravarSugestao(s.db, iid[1], &ia.SugestaoIA{Modelo: "typesafe/jev-1.14", Descartavel: 0.97, Urgencia: 0.1, UrgenciaConf: 0.5})
	corpo := chama(t, s, "GET", "/triagem?aba=fila", nil, false).Body.String()
	for _, quer := range []string{"IA sugere o projeto <b>Portal</b>", "IA: decidir", "IA: parece descartável", ">Aceitar<", ">Ignorar<"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("a Triagem devia mostrar %q", quer)
		}
	}
	// A urgência da IA já está no score do item e aparece no porquê.
	if !strings.Contains(corpo, "IA: urgência crítica &#43;") {
		var det string
		s.db.QueryRow(`SELECT score_detalhe FROM item WHERE id = ?`, iid[0]).Scan(&det)
		t.Errorf("o porquê devia citar a urgência da IA; detalhe: %s", det)
	}
	var projAntes *int64
	s.db.QueryRow(`SELECT projeto_id FROM item WHERE id = ?`, iid[0]).Scan(&projAntes)
	if projAntes != nil {
		t.Fatal("a IA não liga projeto sozinha")
	}
	// Aceitar: um clique, resposta fora de banda com o menu atualizado.
	w := chama(t, s, "POST", "/item/"+ids[0]+"/sugestao/projeto", url.Values{"decisao": {"aceitar"}}, true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `hx-swap-oob="true"`) || !strings.Contains(w.Body.String(), `<span class="mp-nome">Portal</span>`) {
		t.Fatalf("aceitar: %d %s", w.Code, w.Body.String())
	}
	var proj int64
	var pest string
	s.db.QueryRow(`SELECT projeto_id FROM item WHERE id = ?`, iid[0]).Scan(&proj)
	s.db.QueryRow(`SELECT projeto_estado FROM sugestao WHERE item_id = ?`, iid[0]).Scan(&pest)
	if proj != 1 || pest != "aceita" {
		t.Fatalf("depois de aceitar: projeto %d, estado %q", proj, pest)
	}
	var casos int
	s.db.QueryRow(`SELECT COUNT(*) FROM caso WHERE campo = 'projeto' AND sugerido = escolhido`).Scan(&casos)
	if casos != 1 {
		t.Fatalf("o aceite vira um caso: %d", casos)
	}
	if strings.Contains(chama(t, s, "GET", "/item/"+ids[0], nil, false).Body.String(), "IA sugere o projeto") {
		t.Fatal("depois de aceitar a sugestão some")
	}
	// Ignorar todas as sugestões tira a urgência do score.
	var antes float64
	s.db.QueryRow(`SELECT score FROM item WHERE id = ?`, iid[0]).Scan(&antes)
	w = chama(t, s, "POST", "/item/"+ids[0]+"/sugestao/ignorar", nil, false)
	var depois float64
	s.db.QueryRow(`SELECT score FROM item WHERE id = ?`, iid[0]).Scan(&depois)
	if w.Code != 303 || depois >= antes {
		t.Fatalf("ignorar: %d, score %v → %v", w.Code, antes, depois)
	}
	// Ignorar o projeto sugerido de outro item registra o caso e não liga nada.
	ia.GravarSugestao(s.db, iid[2], &ia.SugestaoIA{Modelo: "typesafe/jev-1.14", ProjetoID: 1, ProjetoConf: 0.9})
	chama(t, s, "POST", "/item/"+ids[2]+"/sugestao/projeto", url.Values{"decisao": {"ignorar"}}, true)
	var p2 *int64
	s.db.QueryRow(`SELECT projeto_id FROM item WHERE id = ?`, iid[2]).Scan(&p2)
	if p2 != nil {
		t.Fatal("ignorar não liga")
	}
}

func TestPedirSugestaoAgoraPelaTelaDoItem(t *testing.T) {
	const jev = `{"answers":{"urgencia":{"type":"score","score":3.2,"confidence":0.7},"acao":{"type":"choice","choice":"responder","probabilities":{"responder":0.9},"confidence":0.8},
	 "acao_cabe":{"type":"noul","noul":0.95},"descartavel":{"type":"noul","noul":0.05},"tem_prazo":{"type":"noul","noul":0.2}},"provider":"TypeSafe","model":"typesafe/jev-1.14","usage":{"input_tokens":400,"output_tokens":80,"cost":0.00002}}`
	s := servidorIA(t, func(r *http.Request) *http.Response {
		if r.URL.Path == ia.CaminhoChat {
			return respHTTP(200, `{"choices":[{"message":{"content":"{\"prazo\":null,\"prazo_trecho\":\"\",\"resumo\":\"Resumo sem prazo\",\"urgencia_motivo\":\"Providência necessária\"}"}}]}`)
		}
		return respHTTP(200, jev)
	})
	keyring.Set("TARS", "openrouter", chaveTeste)
	ids := criarItens(t, s, 1, "chamado")
	// Desligada: a tela do item não oferece, e pedir dá uma página de erro com explicação.
	if strings.Contains(chama(t, s, "GET", "/item/"+ids[0], nil, false).Body.String(), "Pedir sugestão agora") {
		t.Fatal("com a IA desligada não oferece")
	}
	if w := chama(t, s, "POST", "/item/"+ids[0]+"/sugestao/pedir", nil, false); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "desligada") {
		t.Fatalf("pedir desligada: %d", w.Code)
	}
	s.db.Exec(`UPDATE config SET valor = 'true' WHERE chave = 'ia.ativa'`)
	s.db.Exec(`UPDATE config SET valor = '~typesafe/jev-latest' WHERE chave = 'ia.modelo_triagem'`)
	s.db.Exec(`UPDATE config SET valor = '~anthropic/claude-haiku-latest' WHERE chave = 'ia.modelo_forte'`)
	if !strings.Contains(chama(t, s, "GET", "/item/"+ids[0], nil, false).Body.String(), "Pedir sugestão agora") {
		t.Fatal("com a IA ligada a tela do item oferece pedir a sugestão")
	}
	w := chama(t, s, "POST", "/item/"+ids[0]+"/sugestao/pedir", nil, false)
	if w.Code != 303 {
		t.Fatalf("pedir = %d %s", w.Code, w.Body.String())
	}
	corpo := chama(t, s, "GET", "/item/"+ids[0], nil, false).Body.String()
	for _, quer := range []string{"Urgência", "alta", "responder", "Resumo sem prazo", "Ignorar as sugestões da IA"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("a tela do item devia mostrar %q", quer)
		}
	}
}

func scriptado(respostas ...string) func(r *http.Request) *http.Response {
	i := 0
	return func(r *http.Request) *http.Response {
		if i >= len(respostas) {
			return respHTTP(200, `{"choices":[{"message":{"content":"fim"}}],"usage":{"cost":0.0001}}`)
		}
		x := respostas[i]
		i++
		return respHTTP(200, x)
	}
}

func chamadasJSON(nomeArgs ...string) string {
	var tcs []string
	for i, na := range nomeArgs {
		nome, args, _ := strings.Cut(na, "|")
		a, _ := json.Marshal(args)
		tcs = append(tcs, `{"id":"c`+strconv.Itoa(i)+`","type":"function","function":{"name":"`+nome+`","arguments":`+string(a)+`}}`)
	}
	return `{"choices":[{"message":{"content":"","tool_calls":[` + strings.Join(tcs, ",") + `]}}],"provider":"Amazon Bedrock","usage":{"cost":0.0003}}`
}

func ligarIAForte(s *Servidor) {
	keyring.Set("TARS", "openrouter", chaveTeste)
	s.db.Exec(`UPDATE config SET valor = 'true' WHERE chave = 'ia.ativa'`)
	s.db.Exec(`UPDATE config SET valor = '~anthropic/claude-sonnet-latest' WHERE chave = 'ia.modelo_forte'`)
}

func TestPlanoDaIAPedirRevisarAprovar(t *testing.T) {
	s := servidorIA(t, scriptado(
		chamadasJSON(
			`criar_projeto|{"alias":"portal","nome":"Migração do portal"}`,
			`criar_tarefa|{"projeto":"@portal","titulo":"Levantar requisitos"}`,
			`criar_tarefa|{"projeto":"@portal","titulo":"Montar protótipo"}`,
			`ligar_itens|{"projeto":"@portal","item_ids":[1,2]}`,
		),
		`{"choices":[{"message":{"content":"Proponho um projeto para o portal."}}],"usage":{"cost":0.0002}}`,
	))
	ligarIAForte(s)
	criarItens(t, s, 3, "chamado")
	if !strings.Contains(chama(t, s, "GET", "/ia/plano", nil, false).Body.String(), "Propor projetos") {
		t.Fatal("a tela devia oferecer o atalho de projetos")
	}
	w := chama(t, s, "POST", "/ia/plano", url.Values{"pedido": {"Organize o portal"}}, false)
	if w.Code != 303 || w.Header().Get("Location") != "/ia/plano/1" {
		t.Fatalf("pedir plano = %d %q %s", w.Code, w.Header().Get("Location"), w.Body.String())
	}
	var projAntes int
	s.db.QueryRow(`SELECT COUNT(*) FROM projeto`).Scan(&projAntes)
	if projAntes != 0 {
		t.Fatal("pedir plano não executa nada")
	}
	corpo := chama(t, s, "GET", "/ia/plano/1", nil, false).Body.String()
	for _, quer := range []string{"Criar o projeto “Migração do portal”", "Criar a tarefa “Levantar requisitos” no projeto Migração do portal", "Ligar 2 itens ao projeto Migração do portal", "Aprovar as marcadas", "Proponho um projeto para o portal.", "4 ações propostas"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("o plano devia mostrar %q", quer)
		}
	}
	if strings.Count(corpo, `name="acao"`) != 4 {
		t.Fatalf("uma caixa por ação")
	}
	// Aprova tudo menos a segunda tarefa.
	var ids []string
	rows, _ := s.db.Query(`SELECT id, resumo FROM plano_acao ORDER BY ordem`)
	for rows.Next() {
		var id int64
		var res string
		rows.Scan(&id, &res)
		if !strings.Contains(res, "Montar protótipo") {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
	}
	rows.Close()
	w = chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": ids}, false)
	if w.Code != 303 {
		t.Fatalf("aprovar = %d %s", w.Code, w.Body.String())
	}
	var nomeProj string
	var pid int64
	s.db.QueryRow(`SELECT id, nome FROM projeto`).Scan(&pid, &nomeProj)
	var tarefas, ligados int
	s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE tipo = 'tarefa' AND projeto_id = ?`, pid).Scan(&tarefas)
	s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE tipo = 'chamado' AND projeto_id = ?`, pid).Scan(&ligados)
	if nomeProj != "Migração do portal" || tarefas != 1 || ligados != 2 {
		t.Fatalf("depois de aprovar: %q, %d tarefa(s), %d ligados", nomeProj, tarefas, ligados)
	}
	var feitas, rejeitadas int
	s.db.QueryRow(`SELECT COUNT(*) FROM plano_acao WHERE estado = 'feita'`).Scan(&feitas)
	s.db.QueryRow(`SELECT COUNT(*) FROM plano_acao WHERE estado = 'rejeitada'`).Scan(&rejeitadas)
	if feitas != 3 || rejeitadas != 1 {
		t.Fatalf("feitas %d, rejeitadas %d", feitas, rejeitadas)
	}
	var origem string
	s.db.QueryRow(`SELECT origem FROM evento WHERE tipo = 'ia_acao' ORDER BY id LIMIT 1`).Scan(&origem)
	var nIA int
	s.db.QueryRow(`SELECT COUNT(*) FROM evento WHERE tipo = 'ia_acao' AND origem = 'ia'`).Scan(&nIA)
	if origem != "ia" || nIA != 3 {
		t.Fatalf("cada ação aprovada deixa um evento da IA: %d", nIA)
	}
	var estado string
	s.db.QueryRow(`SELECT estado FROM plano WHERE id = 1`).Scan(&estado)
	if estado != "aplicado" {
		t.Fatalf("plano = %s", estado)
	}
	// Aprovar de novo não executa nada.
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": ids}, false); w.Code != 400 {
		t.Fatalf("aprovar duas vezes = %d", w.Code)
	}
	if !strings.Contains(chama(t, s, "GET", "/ia/plano/1", nil, false).Body.String(), "feita · Projeto criado") {
		t.Fatal("o plano aplicado mostra o resultado")
	}
}

func TestPlanoDependenciaNaoAprovadaFalhaSemQuebrarOResto(t *testing.T) {
	s := servidorIA(t, scriptado(
		chamadasJSON(`criar_projeto|{"alias":"x","nome":"Projeto X"}`, `criar_tarefa|{"projeto":"@x","titulo":"Tarefa do X"}`, `mudar_estado|{"id":1,"estado":"concluido"}`),
		`{"choices":[{"message":{"content":"ok"}}],"usage":{"cost":0.0001}}`,
	))
	ligarIAForte(s)
	criarItens(t, s, 1, "chamado")
	chama(t, s, "POST", "/ia/plano", url.Values{"pedido": {"faça algo"}}, false)
	rows, _ := s.db.Query(`SELECT id, ferramenta FROM plano_acao ORDER BY ordem`)
	var marcar []string
	for rows.Next() {
		var id int64
		var f string
		rows.Scan(&id, &f)
		if f != "criar_projeto" { // o projeto não é aprovado
			marcar = append(marcar, strconv.FormatInt(id, 10))
		}
	}
	rows.Close()
	chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": marcar}, false)
	var tarefa, concl string
	s.db.QueryRow(`SELECT estado FROM plano_acao WHERE ferramenta = 'criar_tarefa'`).Scan(&tarefa)
	s.db.QueryRow(`SELECT estado FROM plano_acao WHERE ferramenta = 'mudar_estado'`).Scan(&concl)
	var proj int
	s.db.QueryRow(`SELECT COUNT(*) FROM projeto`).Scan(&proj)
	if tarefa != "falhou" || concl != "feita" || proj != 0 {
		t.Fatalf("tarefa %s, estado %s, projetos %d", tarefa, concl, proj)
	}
	if !strings.Contains(chama(t, s, "GET", "/ia/plano/1", nil, false).Body.String(), "depende do projeto @x") {
		t.Fatal("o motivo da falha aparece")
	}
}

func TestPlanoDescartarExpirarERecusas(t *testing.T) {
	s := servidorIA(t, scriptado(chamadasJSON(`criar_projeto|{"alias":"a","nome":"A"}`), `{"choices":[{"message":{"content":"ok"}}],"usage":{"cost":0.0001}}`))
	ligarIAForte(s)
	if w := chama(t, s, "POST", "/ia/plano", url.Values{"pedido": {""}}, false); w.Code != http.StatusBadGateway {
		t.Fatalf("pedido vazio = %d", w.Code)
	}
	chama(t, s, "POST", "/ia/plano", url.Values{"pedido": {"crie A"}}, false)
	if w := chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{}, false); w.Code != 400 {
		t.Fatalf("sem marcar nada = %d", w.Code)
	}
	chama(t, s, "POST", "/ia/plano/1/descartar", nil, false)
	var estado, acao string
	s.db.QueryRow(`SELECT estado FROM plano WHERE id = 1`).Scan(&estado)
	s.db.QueryRow(`SELECT estado FROM plano_acao`).Scan(&acao)
	var proj int
	s.db.QueryRow(`SELECT COUNT(*) FROM projeto`).Scan(&proj)
	if estado != "descartado" || acao != "rejeitada" || proj != 0 {
		t.Fatalf("descartar: %s %s %d", estado, acao, proj)
	}
	// Plano antigo expira.
	s.db.Exec(`INSERT INTO plano(criado_em, pedido, modelo) VALUES ('2020-01-01T00:00:00Z','velho','m')`)
	chama(t, s, "GET", "/ia/plano", nil, false)
	s.db.QueryRow(`SELECT estado FROM plano WHERE id = 2`).Scan(&estado)
	if estado != "expirado" {
		t.Fatalf("plano antigo devia expirar: %s", estado)
	}
	if w := chama(t, s, "GET", "/ia/plano/999", nil, false); w.Code != 404 {
		t.Fatalf("plano inexistente = %d", w.Code)
	}
}

func TestPromptsAgendadosTela(t *testing.T) {
	s := servidorIA(t, func(r *http.Request) *http.Response {
		return respHTTP(200, `{"choices":[{"message":{"content":"Esta semana: 3 itens parados."}}],"provider":"Amazon Bedrock","usage":{"cost":0.0004}}`)
	})
	ligarIAForte(s)
	corpo := chama(t, s, "GET", "/ia/prompts", nil, false).Body.String()
	for _, quer := range []string{"Novo prompt", "Toda semana nos dias marcados", "Os 30 itens abertos de maior score", "Nenhum prompt ainda"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("a tela de prompts devia conter %q", quer)
		}
	}
	// Prévia: descrição em português e 3 próximas execuções.
	w := chama(t, s, "POST", "/ia/prompts/previa", url.Values{"quando": {"semana"}, "dia_semana": {"1", "4"}, "hora": {"08:00"}}, true)
	if !strings.Contains(w.Body.String(), "Toda segunda e quinta às 08:00") || strings.Count(w.Body.String(), "/20") != 3 {
		t.Fatalf("prévia: %s", w.Body.String())
	}
	if w := chama(t, s, "POST", "/ia/prompts/previa", url.Values{"quando": {"semana"}, "hora": {"08:00"}}, true); !strings.Contains(w.Body.String(), "pelo menos um dia") {
		t.Fatalf("semana sem dia: %s", w.Body.String())
	}
	// Salvar.
	form := url.Values{"nome": {"Resumo da semana"}, "texto": {"Resuma o que ficou parado."}, "quando": {"semana"}, "dia_semana": {"1"}, "hora": {"08:00"}, "contexto": {"fila"}, "ativo": {"true"}}
	if w := chama(t, s, "POST", "/ia/prompts", form, false); w.Code != 303 {
		t.Fatalf("salvar = %d %s", w.Code, w.Body.String())
	}
	var rec, ctx string
	var prox *string
	s.db.QueryRow(`SELECT recorrencia, contexto, proxima FROM prompt`).Scan(&rec, &ctx, &prox)
	if rec != "0 8 * * 1" || ctx != "fila" || prox == nil {
		t.Fatalf("gravado: %q %q %v", rec, ctx, prox)
	}
	lista := chama(t, s, "GET", "/ia/prompts", nil, false).Body.String()
	if !strings.Contains(lista, "Toda segunda às 08:00") || !strings.Contains(lista, "Rodar agora") || !strings.Contains(lista, "nunca") {
		t.Fatalf("lista: faltou algo")
	}
	// Validações.
	ruins := []url.Values{
		{"nome": {""}, "texto": {"x"}, "quando": {"dia"}},
		{"nome": {"A"}, "texto": {""}, "quando": {"dia"}},
		{"nome": {"A"}, "texto": {"x"}, "quando": {"avancado"}, "cron": {"61 * * * *"}},
		{"nome": {"A"}, "texto": {"x"}, "quando": {"dia"}, "contexto": {"projeto"}, "contexto_projeto": {"99"}},
		{"nome": {"A"}, "texto": {"x"}, "quando": {"dia"}, "modelo": {"~typesafe/jev-latest"}},
		{"nome": {"A"}, "texto": {"x"}, "quando": {"uma"}, "data": {"2020-01-01"}, "ativo": {"true"}},
	}
	for i, f := range ruins {
		if w := chama(t, s, "POST", "/ia/prompts", f, false); w.Code != 400 {
			t.Errorf("formulário ruim %d = %d", i, w.Code)
		}
	}
	// Rodar agora vira uma nota e leva até ela.
	w = chama(t, s, "POST", "/ia/prompts/1/rodar", nil, false)
	if w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), "/item/") {
		t.Fatalf("rodar = %d %q %s", w.Code, w.Header().Get("Location"), w.Body.String())
	}
	nota := chama(t, s, "GET", w.Header().Get("Location"), nil, false).Body.String()
	if !strings.Contains(nota, "Resumo da semana") || !strings.Contains(nota, "Esta semana: 3 itens parados.") {
		t.Fatalf("a nota devia mostrar a resposta")
	}
	if !strings.Contains(chama(t, s, "GET", "/ia/prompts", nil, false).Body.String(), "ver nota") {
		t.Fatal("a lista aponta para a nota")
	}
	// Pausar, reativar, apagar.
	chama(t, s, "POST", "/ia/prompts/1/ativo", nil, false)
	var ativo int
	s.db.QueryRow(`SELECT ativo FROM prompt`).Scan(&ativo)
	if ativo != 0 {
		t.Fatal("pausar")
	}
	chama(t, s, "POST", "/ia/prompts/1/ativo", nil, false)
	s.db.QueryRow(`SELECT ativo FROM prompt`).Scan(&ativo)
	if ativo != 1 {
		t.Fatal("reativar")
	}
	chama(t, s, "POST", "/ia/prompts/1/apagar", nil, false)
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM prompt`).Scan(&n)
	if n != 0 {
		t.Fatal("apagar")
	}
}

func TestBenchmarkDeModelosPelaTela(t *testing.T) {
	s := servidorIA(t, func(r *http.Request) *http.Response {
		switch r.URL.Path {
		case "/api/v1/models":
			return respHTTP(200, `{"data":[{"id":"~anthropic/claude-haiku-latest","pricing":{"prompt":"0.0000001","completion":"0.0000005"}}]}`)
		case "/api/alpha/decisions":
			b, _ := io.ReadAll(r.Body)
			var q struct {
				Questions map[string]json.RawMessage `json:"questions"`
			}
			json.Unmarshal(b, &q)
			ans := map[string]any{}
			for id := range q.Questions {
				switch id {
				case "urgencia":
					ans[id] = map[string]any{"type": "score", "score": 3.0, "confidence": .9}
				case "acao":
					ans[id] = map[string]any{"type": "choice", "choice": "decidir", "probabilities": map[string]float64{"decidir": .9}}
				case "acao_cabe", "projeto_cabe":
					ans[id] = map[string]any{"type": "noul", "noul": .95}
				case "projeto":
					ans[id] = map[string]any{"type": "choice", "choice": "p1", "probabilities": map[string]float64{"p1": .9}}
				default:
					ans[id] = map[string]any{"type": "noul", "noul": .1}
				}
			}
			out, _ := json.Marshal(map[string]any{"answers": ans, "provider": "TypeSafe", "usage": map[string]any{"cost": 0.00003}})
			return respHTTP(200, string(out))
		}
		return respHTTP(200, `{"choices":[{"message":{"content":"{\"urgencia\":3,\"tem_prazo\":true,\"descartavel\":false,\"acao\":\"decidir\",\"projeto\":1}"}}],"provider":"Amazon Bedrock","usage":{"cost":0.0002}}`)
	})
	keyring.Set("TARS", "openrouter", chaveTeste)
	s.db.Exec(`UPDATE config SET valor = 'true' WHERE chave = 'ia.ativa'`)
	corpo := chama(t, s, "GET", "/ia/benchmark", nil, false).Body.String()
	for _, quer := range []string{"Benchmark de modelos", "casos de triagem <b>inventados</b>", "US$ 0,10 / 0,50 por milhão", "Decisões: US$ 0,042", "Rodar o benchmark"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("a tela devia conter %q", quer)
		}
	}
	if w := chama(t, s, "POST", "/ia/benchmark", url.Values{}, false); w.Code != 400 {
		t.Fatalf("sem modelo = %d", w.Code)
	}
	if w := chama(t, s, "POST", "/ia/benchmark", url.Values{"modelo": {"openai/fora"}}, false); w.Code != 400 {
		t.Fatalf("modelo fora da lista = %d", w.Code)
	}
	w := chama(t, s, "POST", "/ia/benchmark", url.Values{"modelo": {"~typesafe/jev-latest", "~anthropic/claude-haiku-latest"}}, false)
	if w.Code != 303 {
		t.Fatalf("iniciar = %d %s", w.Code, w.Body.String())
	}
	for i := 0; i < 300 && s.benchmark.Estado().Rodando; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if s.benchmark.Estado().Rodando {
		t.Fatal("o benchmark não terminou")
	}
	res := chama(t, s, "GET", "/ia/benchmark", nil, false).Body.String()
	for _, quer := range []string{"Resultado da última rodada", "~typesafe/jev-latest", "~anthropic/claude-haiku-latest", "selo\">melhor", "Para a triagem:", "urgência"} {
		if !strings.Contains(res, quer) {
			t.Errorf("o resultado devia conter %q", quer)
		}
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM chamada_ia WHERE finalidade = 'avaliacao'`).Scan(&n)
	if n != 30 {
		t.Fatalf("24 triagens + 3 prazos + 3 planos = 30 chamadas de avaliação, vieram %d", n)
	}
}
