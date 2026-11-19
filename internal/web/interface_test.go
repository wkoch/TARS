package web

// Testes da spec-interface (Folhinha), etapas 1–10.

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/fonte/imap"
	"tars/internal/itens"
	webfs "tars/web"
)

// 1. Sem estilo inline: nenhum template com style=, onclick= ou <script> com conteúdo.
func TestSemEstiloInline(t *testing.T) {
	raiz := ".."
	dir := filepath.Join(raiz, "..", "web", "templates")
	var arquivos []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			arquivos = append(arquivos, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, caminho := range arquivos {
		nome := filepath.Base(caminho)
		b, err := os.ReadFile(caminho)
		if err != nil {
			t.Fatal(err)
		}
		c := string(b)
		if strings.Contains(c, "style=") {
			t.Errorf("%s contém style=", nome)
		}
		if strings.Contains(c, "onclick=") {
			t.Errorf("%s contém onclick=", nome)
		}
		for _, linha := range strings.Split(c, "\n") {
			l := strings.TrimSpace(linha)
			if strings.HasPrefix(l, "<script") && !strings.Contains(l, "src=") {
				t.Errorf("%s contém <script> sem src: %s", nome, l)
			}
		}
	}
}

// 2. Moldura: exatamente um link de navegação com aria-current=page, e o certo.
func TestMolduraNav(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"N"}}, false)
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	casos := []struct {
		alvo     string
		esperado string // o item da barra lateral que fica marcado
	}{
		{"/", `href="/" aria-current="page"`},
		{"/triagem", `href="/triagem" aria-current="page"`},
		{"/item/" + fmt.Sprint(id), `href="/triagem" aria-current="page"`},
		{"/faxina", `href="/triagem" aria-current="page"`},
		{"/fila", `href="/fila" aria-current="page"`},
		{"/projetos", `href="/projetos" aria-current="page"`},
		{"/config", `href="/config" aria-current="page"`},
	}
	for _, c := range casos {
		w := chama(t, s, "GET", c.alvo, nil, false)
		if w.Code != 200 {
			t.Errorf("GET %s = %d", c.alvo, w.Code)
			continue
		}
		corpo := w.Body.String()
		i, j := strings.Index(corpo, `<aside class="lateral"`), strings.Index(corpo, "</aside>")
		if i < 0 || j < i {
			t.Errorf("GET %s sem barra lateral", c.alvo)
			continue
		}
		lateral := corpo[i:j]
		if n := strings.Count(lateral, `aria-current="page"`); n != 1 {
			t.Errorf("GET %s: %d aria-current na lateral, queria 1", c.alvo, n)
		}
		if !strings.Contains(lateral, c.esperado) {
			t.Errorf("GET %s sem %q", c.alvo, c.esperado)
		}
	}
}

// O painel do item é o mesmo conteúdo da página, sem a moldura.
func TestPainelItem(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"<b>N</b>"}}, false)
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	painel := chama(t, s, "GET", fmt.Sprintf("/item/%d?painel=1", id), nil, false).Body.String()
	if strings.Contains(painel, `<aside class="lateral"`) || !strings.Contains(painel, "&lt;b&gt;N&lt;/b&gt;") {
		t.Fatalf("painel com moldura ou sem título escapado: %s", painel)
	}
	pagina := chama(t, s, "GET", fmt.Sprintf("/item/%d", id), nil, false).Body.String()
	if !strings.Contains(pagina, `<aside class="lateral"`) || !strings.Contains(pagina, "&lt;b&gt;N&lt;/b&gt;") {
		t.Fatal("a página do item devia ter a moldura e o título")
	}
}

// 3. Selos de frescor.
func TestSelosFrescor(t *testing.T) {
	s := servidorFluxo(t)
	selos := s.selosFrescor()
	if len(selos) != 3 {
		t.Fatalf("selos = %d, queria 3", len(selos))
	}
	for _, selo := range selos {
		if selo.Estado != "sem" || selo.Sufixo != "sem captura" {
			t.Fatalf("sem captura: %+v", selo)
		}
	}
	agora := time.Now().UTC()
	recente := agora.Add(-30 * time.Minute).Format(time.RFC3339)
	_, _ = s.db.Exec(`INSERT INTO captura(fonte, lista, escopo, linhas, completa, recebida_em) VALUES ('imap','INBOX','x',1,1,?)`, recente)
	selos = s.selosFrescor()
	if selos[0].Estado != "ok" || selos[0].Idade == "" {
		t.Errorf("recente devia ser ok: %+v", selos[0])
	}
	velha := agora.Add(-6 * time.Hour).Format(time.RFC3339)
	_, _ = s.db.Exec(`INSERT INTO captura(fonte, lista, escopo, linhas, completa, recebida_em) VALUES ('eprotocolo','lista','x',1,1,?)`, velha)
	selos = s.selosFrescor()
	if selos[1].Estado != "aviso" {
		t.Errorf("6h devia ser aviso: %+v", selos[1])
	}
	muitoVelha := agora.Add(-30 * time.Hour).Format(time.RFC3339)
	_, _ = s.db.Exec(`INSERT INTO captura(fonte, lista, escopo, linhas, completa, recebida_em) VALUES ('workflow','lista','x',1,1,?)`, muitoVelha)
	selos = s.selosFrescor()
	if selos[2].Estado != "erro" {
		t.Errorf("30h devia ser erro: %+v", selos[2])
	}
}

// 4. montarFolha.
func TestMontarFolha(t *testing.T) {
	s := servidorFluxo(t)
	f := montarFolha(s.db, "2026-11-13")
	if f.Numero != "13" || f.Semana != "sexta-feira" || f.MesAno != "Novembro de 2026" {
		t.Fatalf("folha = %+v", f)
	}
	if !strings.Contains(f.Nota, "15") || !strings.Contains(f.Nota, "República") {
		t.Errorf("nota devia citar o feriado de 15/11: %q", f.Nota)
	}
	if f.Vermelha {
		t.Error("13/11 (sexta) não é vermelha")
	}
	if f2 := montarFolha(s.db, "2026-11-15"); !f2.Vermelha {
		t.Errorf("15/11 (domingo) devia ser vermelha: %+v", f2)
	}
	if f3 := montarFolha(s.db, "2026-11-16"); !strings.Contains(f3.Nota, "20") {
		t.Errorf("16/11 devia notar 20/11: %q", f3.Nota)
	}
}

// 5. magnitude e porqueTexto.
func TestMagnitudeEPorque(t *testing.T) {
	// 20 itens com scores 100, 95, ..., 5: os 2 maiores (10%) são vermelhos,
	// os 4 seguintes m3, os 6 seguintes m2 e os 8 últimos m1.
	var sc []float64
	for v := 100.0; v >= 5; v -= 5 {
		sc = append(sc, v)
	}
	c := cortesDe(sc)
	conta := map[int]int{}
	for _, v := range sc {
		conta[magnitude(v, c)]++
	}
	if conta[4] != 2 || conta[3] != 4 || conta[2] != 6 || conta[1] != 8 {
		t.Errorf("distribuição = %v, queria 2/4/6/8", conta)
	}
	if magnitude(50, cortesMag{}) != 1 {
		t.Error("sem itens abertos, nada deve ficar vermelho")
	}
	var muitos []float64
	for v := 200.0; v > 0; v-- {
		muitos = append(muitos, v)
	}
	cm := cortesDe(muitos)
	vermelhos := 0
	for _, v := range muitos {
		if magnitude(v, cm) == 4 {
			vermelhos++
		}
	}
	if vermelhos != 5 {
		t.Errorf("200 itens deram %d vermelhos, queria no máximo 5", vermelhos)
	}
	if got := cortesDe([]float64{9}); magnitude(9, got) != 4 {
		t.Error("um item só é o mais importante")
	}
	det := itens.Detalhe{
		Prazo:       itens.DetalheComp{Pts: 4, Txt: "vence hoje"},
		Solicitante: itens.DetalheComp{Pts: 3, Txt: "chefia"},
		Parado:      itens.DetalheComp{Pts: 1.1, Txt: "2 dias parado"},
		Tipo:        itens.DetalheComp{},
	}
	if got := porqueTexto(det); got != "vence hoje +4,0 · chefia +3,0 · 2 dias parado +1,1" {
		t.Errorf("porquê = %q", got)
	}
	if got := formatarPts(9.1); got != "9,1" {
		t.Errorf("score = %q", got)
	}
}

// 6. Fragmento da folha.
func TestFragmentoFolha(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"A"}}, false)
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	w := chama(t, s, "POST", "/dia/abrir", url.Values{"id": {fmt.Sprint(id)}}, false)
	if w.Code != 303 {
		t.Fatalf("abrir = %d", w.Code)
	}
	var esc int64
	_ = s.db.QueryRow(`SELECT id FROM escolha`).Scan(&esc)
	w = chama(t, s, "POST", "/escolha/"+fmt.Sprint(esc)+"/feito", nil, true)
	if w.Code != 200 {
		t.Fatalf("feito = %d", w.Code)
	}
	if corpo := w.Body.String(); !strings.Contains(corpo, `<article class="folha`) || !strings.Contains(corpo, "feito") {
		t.Errorf("folha sem linha feita: %s", corpo)
	}
	// A folha devolvida traz a contagem; o subtítulo do Hoje e a lateral se acertam por ela.
	if corpo := w.Body.String(); !strings.Contains(corpo, `data-feitos="1" data-total="1"`) {
		t.Errorf("folha sem contagem para os contadores: %s", corpo)
	}
	pagina := chama(t, s, "GET", "/", nil, false).Body.String()
	if !strings.Contains(pagina, `id="hoje-sub"`) || !strings.Contains(pagina, `id="cont-hoje"`) {
		t.Errorf("Hoje sem os contadores que a folha atualiza")
	}
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"B"}}, false)
	var id2 int64
	_ = s.db.QueryRow(`SELECT id FROM item WHERE titulo = 'B'`).Scan(&id2)
	w = chama(t, s, "POST", "/dia/adicionar", url.Values{"item_id": {fmt.Sprint(id2)}}, true)
	if w.Code != 200 {
		t.Fatalf("adicionar = %d", w.Code)
	}
	if corpo := w.Body.String(); !strings.Contains(corpo, `<article class="folha`) || !strings.Contains(corpo, "hx-swap-oob") {
		t.Errorf("adicionar devia trazer folha + oob: %s", corpo)
	}
}

// 7. Triar devolve abas com oob.
func TestTriarDevolveAbas(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"T"}}, false)
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	w := chama(t, s, "POST", "/item/"+fmt.Sprint(id)+"/estado", url.Values{"estado": {"triado"}}, true)
	if w.Code != 200 {
		t.Fatalf("triar = %d", w.Code)
	}
	if corpo := w.Body.String(); !strings.Contains(corpo, `id="abas"`) || !strings.Contains(corpo, "hx-swap-oob") {
		t.Errorf("triar devia trazer abas com oob: %s", corpo)
	}
}

// 8. Fontes servidas do próprio binário.
func TestEstaticoFontes(t *testing.T) {
	s := servidorFluxo(t)
	for alvo, ct := range map[string]string{
		"/static/atkinson-next.ttf": "font/ttf",
		"/static/icones.svg":        "image/svg+xml",
	} {
		r := httptest.NewRequest("GET", alvo, nil)
		r.Host = "127.0.0.1:7878"
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Content-Type") != ct {
			t.Errorf("%s = %d %q, queria 200 %q", alvo, w.Code, w.Header().Get("Content-Type"), ct)
		}
	}
	_ = dados.Agora
}

// O CSS precisa ter chaves balanceadas: uma chave solta (resto de um bloco
// removido) faz o navegador descartar regras seguintes, como o layout .dia.
func TestCSSBalanceado(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "static", "tars.css"))
	if err != nil {
		t.Fatal(err)
	}
	prof := 0
	for i, l := range strings.Split(string(b), "\n") {
		prof += strings.Count(l, "{") - strings.Count(l, "}")
		if prof < 0 {
			t.Fatalf("tars.css linha %d: chave fechada sem abrir", i+1)
		}
	}
	if prof != 0 {
		t.Fatalf("tars.css termina com %d chave(s) aberta(s)", prof)
	}
}

// O botão "Pôr no dia" da tela do item precisa trocar o formulário pelo
// botão "Na folha" devolvido pelo servidor.
func TestItemPorNoDiaTrocaFormulario(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "templates", "item.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `hx-post="/dia/adicionar" hx-swap="outerHTML" hx-target="this"`) {
		t.Fatal("o formulário Pôr no dia do item deve usar hx-swap=outerHTML em si mesmo")
	}
}

// A paleta devolve grupos; sem formato, /busca responde como antes.
func TestBuscaPaleta(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"reuniao"}, "titulo": {"Inventário anual"}}, false)
	chama(t, s, "POST", "/projetos", url.Values{"nome": {"Inventário"}, "cor": {"#22643e"}}, false)
	p := chama(t, s, "GET", "/busca?formato=paleta&q=Invent", nil, false).Body.String()
	for _, quer := range []string{">Itens<", ">Projetos<", "Inventário anual", "data-painel"} {
		if !strings.Contains(p, quer) {
			t.Errorf("paleta sem %q: %s", quer, p)
		}
	}
	velho := chama(t, s, "GET", "/busca?q=Invent", nil, false).Body.String()
	if !strings.Contains(velho, `<ul class="lista sug">`) || strings.Contains(velho, ">Itens<") {
		t.Errorf("/busca sem formato mudou: %s", velho)
	}
	if v := chama(t, s, "GET", "/busca?formato=paleta&q=%25", nil, false).Body.String(); strings.Contains(v, "Inventário anual") && strings.Contains(v, ">Projetos<") {
		t.Errorf("%% devia ser literal na busca de projetos")
	}
}

// O <body> do painel da chefe tem a classe "painel"; nenhuma regra solta de .painel
// pode existir no CSS, senão ela esconde ou deforma a página inteira do painel.
func TestCSSSemRegraSoltaDePainel(t *testing.T) {
	css, err := webfs.Static.ReadFile("static/tars.css")
	if err != nil {
		t.Fatal(err)
	}
	solta := regexp.MustCompile(`(^|[\s,}>+~])\.painel([\s,{:\[.>+~]|$)`)
	for i, linha := range strings.Split(string(css), "\n") {
		if solta.MatchString(linha) {
			t.Errorf("tars.css:%d usa .painel fora de body.painel: %s", i+1, linha)
		}
	}
}

// Nenhuma página pode repetir id: o painel lateral do item é procurado por id.
func TestSemIdRepetido(t *testing.T) {
	s := servidorFluxo(t)
	re := regexp.MustCompile(`\sid="([^"]+)"`)
	for _, alvo := range []string{"/", "/triagem", "/fila", "/projetos", "/config?aba=geral", "/config?aba=acesso", "/config?aba=email", "/config?aba=ia"} {
		corpo := chama(t, s, "GET", alvo, nil, false).Body.String()
		vistos := map[string]int{}
		for _, m := range re.FindAllStringSubmatch(corpo, -1) {
			vistos[m[1]]++
		}
		for id, n := range vistos {
			if n > 1 {
				t.Errorf("GET %s: id %q aparece %d vezes", alvo, id, n)
			}
		}
	}
}

// Hoje separa os prazos da semana dos vencidos, que ficam recolhidos com o total.
func TestPrazosHojeSeparaVencidos(t *testing.T) {
	s := servidorFluxo(t)
	hoje := "2026-11-16"
	for i, p := range []string{"2026-11-10", "2026-11-12", "2026-11-13", "2026-11-17", "2026-11-30"} {
		chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {fmt.Sprintf("P%d", i)}}, false)
		if _, err := s.db.Exec(`UPDATE item SET prazo = ? WHERE titulo = ?`, p, fmt.Sprintf("P%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	p := s.prazosSemana(hoje)
	if p.NVencidos != 3 || len(p.Vencidos) != 3 {
		t.Fatalf("vencidos = %d (%d listados), queria 3", p.NVencidos, len(p.Vencidos))
	}
	if len(p.Semana) != 1 || p.Semana[0].Titulo != "P3" {
		t.Fatalf("semana = %+v, queria só P3", p.Semana)
	}
	for _, v := range p.Vencidos {
		if v.Classe != "vencido" {
			t.Fatalf("vencido com classe %q", v.Classe)
		}
	}
}

// Mudar o estado pela Entrada devolve o endereço de desfazer; ele volta o item.
func TestDesfazerEstadoPeloAviso(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"Desfazível"}}, false)
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	_, _ = s.db.Exec(`UPDATE item SET estado = 'novo'`)
	w := chama(t, s, "POST", fmt.Sprintf("/item/%d/estado", id), url.Values{"estado": {"descartado"}}, true)
	d := w.Header().Get("X-Desfazer")
	if !strings.HasPrefix(d, fmt.Sprintf("/item/%d/desfazer?evento=", id)) {
		t.Fatalf("X-Desfazer = %q", d)
	}
	if w := chama(t, s, "POST", d, url.Values{}, true); w.Code != 204 {
		t.Fatalf("desfazer = %d %s", w.Code, w.Body.String())
	}
	var estado string
	_ = s.db.QueryRow(`SELECT estado FROM item WHERE id = ?`, id).Scan(&estado)
	if estado != "novo" {
		t.Fatalf("estado = %q", estado)
	}
	if w := chama(t, s, "POST", d, url.Values{}, true); w.Code != 409 {
		t.Fatalf("segundo desfazer = %d", w.Code)
	}
}

// O desfazer de e-mail só aceita números de operação e repassa o erro.
func TestDesfazerEmailRota(t *testing.T) {
	s := servidorFluxo(t)
	var recebidas []int64
	s.desfazerEmail = func(_ context.Context, ops []int64) (*imap.Resultado, error) {
		recebidas = ops
		return &imap.Resultado{Movidos: 1}, nil
	}
	if w := chama(t, s, "POST", "/triagem/email/desfazer?ops=3,4", url.Values{}, true); w.Code != 204 || len(recebidas) != 2 {
		t.Fatalf("desfazer = %d %v", w.Code, recebidas)
	}
	if w := chama(t, s, "POST", "/triagem/email/desfazer?ops=x", url.Values{}, true); w.Code != 400 {
		t.Fatalf("ops inválidas = %d", w.Code)
	}
}

// Teclado e leitor de tela: a leitura da Entrada não relê o item inteiro,
// os atalhos são anunciados, a folha tem título e o ⋯ da linha sai do Tab.
func TestAcessibilidadeTeclado(t *testing.T) {
	ler := func(nome string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "web", "templates", nome))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	tri := ler("triagem.html")
	if strings.Contains(tri, `id="leitura" aria-label="Leitura do item" aria-live`) || !strings.Contains(tri, `id="leitura-status" role="status"`) {
		t.Error("a leitura não pode ser região viva; o status curto anuncia a troca")
	}
	rev := ler("_triagem_revisao.html")
	for _, quer := range []string{`aria-keyshortcuts="T"`, `aria-keyshortcuts="E"`, `<h2 tabindex="-1">`} {
		if !strings.Contains(rev, quer) {
			t.Errorf("leitura sem %s", quer)
		}
	}
	if strings.Contains(rev, `class="ajuda-teclas" aria-hidden="true"`) {
		t.Error("a ajuda de teclas não pode ficar escondida do leitor de tela")
	}
	folha := ler("_folha.html")
	if !strings.Contains(folha, `<h2 class="sr">Folha do dia`) || !strings.Contains(folha, `mais-acoes" type="button" tabindex="-1"`) {
		t.Error("folha sem título ou com o ⋯ no Tab")
	}
	item := ler("item.html")
	if !strings.Contains(item, `{{if .Painel}}<h3 class="h-sec">Resumo</h3>{{else}}<h2 class="h-sec">Resumo</h2>{{end}}`) {
		t.Error("na página do item, o Resumo é h2 (o título é h1)")
	}
}

// Fechar na folha: o botão troca a folha pelo modo fechando, cada motivo
// devolve a folha, "mudar" reabre e, fechado o dia, aparece a folha de amanhã.
func TestFecharNaFolha(t *testing.T) {
	s := servidorFluxo(t)
	ids := criarItens(t, s, 2, "chamado")
	chama(t, s, "POST", "/dia/abrir", url.Values{"id": ids}, false)
	var es []int64
	rows, _ := s.db.Query(`SELECT id FROM escolha ORDER BY posicao`)
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		es = append(es, id)
	}
	rows.Close()
	f := chama(t, s, "GET", "/fechamento?formato=folha", nil, true).Body.String()
	for _, quer := range []string{" fechando", "Faltam <b>2</b>", `class="chip" type="submit" name="categoria_id"`, `name="justificativa"`} {
		if !strings.Contains(f, quer) {
			t.Fatalf("folha no modo fechando sem %q: %s", quer, f)
		}
	}
	var cat string
	_ = s.db.QueryRow(`SELECT id FROM categoria_justificativa WHERE ativa = 1 ORDER BY id LIMIT 1`).Scan(&cat)
	const anotacao = "Aguardando avaliação do fornecedor fictício"
	w := chama(t, s, "POST", fmt.Sprintf("/fechamento/%d", es[0]), url.Values{"resultado": {"nao_feito"}, "categoria_id": {cat}, "justificativa": {anotacao}, "painel": {"folha"}}, true)
	if b := w.Body.String(); w.Code != 200 || !strings.Contains(b, "Não feito ·") || !strings.Contains(b, "/reabrir") {
		t.Fatalf("motivo não ficou escrito na folha: %d %s", w.Code, b)
	}
	var registrada string
	if err := s.db.QueryRow(`SELECT justificativa FROM escolha WHERE id = ?`, es[0]).Scan(&registrada); err != nil || registrada != anotacao {
		t.Fatalf("justificativa registrada: %q, erro: %v", registrada, err)
	}
	if b := chama(t, s, "POST", fmt.Sprintf("/fechamento/%d/reabrir", es[0]), nil, true).Body.String(); !strings.Contains(b, "Faltam <b>2</b>") {
		t.Fatalf("mudar não reabriu: %s", b)
	}
	for _, e := range es {
		chama(t, s, "POST", fmt.Sprintf("/fechamento/%d", e), url.Values{"resultado": {"nao_feito"}, "categoria_id": {cat}, "painel": {"folha"}}, true)
	}
	if w := chama(t, s, "POST", "/dia/fechar", nil, false); w.Code != 303 {
		t.Fatalf("fechar = %d", w.Code)
	}
	corpo := chama(t, s, "GET", "/", nil, false).Body.String()
	for _, quer := range []string{"Folha de amanhã", "folha-entra", "voltaram para a fila"} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("dia fechado sem %q", quer)
		}
	}
	if strings.Contains(corpo, `id="dlg-fechar"`) {
		t.Error("o diálogo de fechar não existe mais")
	}
}

// A tecla ? abre a lista de atalhos, que existe em toda tela com moldura.
func TestListaDeAtalhos(t *testing.T) {
	s := servidorFluxo(t)
	corpo := chama(t, s, "GET", "/projetos", nil, false).Body.String()
	if !strings.Contains(corpo, `id="dlg-atalhos"`) || !strings.Contains(corpo, `data-abre="dlg-atalhos"`) {
		t.Fatal("faltou a lista de atalhos ou o caminho para ela no menu da conta")
	}
}

// Delegar pela rota, ver na tela Delegados, cobrar e voltar para mim.
func TestDelegarETelaDelegados(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/item/novo", url.Values{"tipo": {"nota"}, "titulo": {"Revisar contrato"}}, false)
	var id int64
	_ = s.db.QueryRow(`SELECT id FROM item`).Scan(&id)
	amanha := time.Now().In(dados.Local()).AddDate(0, 0, 1).Format("2006-01-02")
	w := chama(t, s, "POST", fmt.Sprintf("/item/%d/delegar", id), url.Values{"quem": {"Ana Paula"}, "cobrar_em": {amanha}}, true)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("X-Desfazer"), fmt.Sprintf("/item/%d/desfazer", id)) {
		t.Fatalf("delegar = %d %q %s", w.Code, w.Header().Get("X-Desfazer"), w.Body.String())
	}
	corpo := chama(t, s, "GET", "/delegados", nil, false).Body.String()
	for _, quer := range []string{"Ana Paula", "Revisar contrato", "delegado há menos de 1 dia", "cobrar em", `href="/delegados" aria-current="page"`} {
		if !strings.Contains(corpo, quer) {
			t.Errorf("tela Delegados sem %q", quer)
		}
	}
	// O nome volta como sugestão no popover de qualquer tela.
	if !strings.Contains(chama(t, s, "GET", "/projetos", nil, false).Body.String(), `<option value="Ana Paula">`) {
		t.Error("a pessoa não aparece nas sugestões do popover")
	}
	depois := time.Now().In(dados.Local()).AddDate(0, 0, 5).Format("2006-01-02")
	if w := chama(t, s, "POST", fmt.Sprintf("/item/%d/cobrar", id), url.Values{"cobrar_em": {depois}}, false); w.Code != 303 {
		t.Fatalf("cobrar = %d", w.Code)
	}
	var ate string
	_ = s.db.QueryRow(`SELECT aguardando_ate FROM item WHERE id = ?`, id).Scan(&ate)
	if ate != depois {
		t.Fatalf("próxima cobrança = %q", ate)
	}
	chama(t, s, "POST", fmt.Sprintf("/item/%d/estado", id), url.Values{"estado": {"triado"}, "volta": {"/delegados"}}, false)
	if strings.Contains(chama(t, s, "GET", "/delegados", nil, false).Body.String(), "Revisar contrato") {
		t.Error("voltou para mim e continuou na tela Delegados")
	}
	if w := chama(t, s, "POST", fmt.Sprintf("/item/%d/delegar", id), url.Values{"quem": {""}, "cobrar_em": {amanha}}, true); w.Code != 400 {
		t.Fatalf("delegar sem pessoa = %d", w.Code)
	}
}
