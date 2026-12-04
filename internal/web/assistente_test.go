package web

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
)

// Com a IA desligada o painel diz como ligar e nada sai do PC.
func TestAssistenteSemIA(t *testing.T) {
	s := servidorFluxo(t)
	if b := chama(t, s, "GET", "/assistente", nil, true).Body.String(); !strings.Contains(b, "A IA está desligada") || !strings.Contains(b, "Peça qualquer coisa") {
		t.Fatalf("painel sem IA: %s", b)
	}
	b := chama(t, s, "POST", "/assistente", url.Values{"texto": {"o que vence hoje?"}}, true).Body.String()
	if !strings.Contains(b, "A IA está desligada. Ligue em Configuração") {
		t.Fatalf("envio sem IA: %s", b)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM conversa_msg`).Scan(&n)
	if n != 0 {
		t.Fatal("com a IA desligada nenhuma mensagem é guardada como enviada")
	}
}

// O arquivo vai para a Biblioteca sem chamar a IA e aparece na conversa.
func TestArquivoNoAssistenteVaiParaBiblioteca(t *testing.T) {
	s := servidorFluxo(t)
	s.UsarBiblioteca(t.TempDir())
	var corpo bytes.Buffer
	mw := multipart.NewWriter(&corpo)
	fw, _ := mw.CreateFormFile("arquivo", "plano-de-acao.md")
	io.WriteString(fw, "# Plano\n\n- Levantar requisitos\n- Montar protótipo\n")
	mw.Close()
	r := httptest.NewRequest("POST", "/assistente/arquivo", &corpo)
	r.Host = "127.0.0.1:7878"
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("X-CSRF-Token", s.csrf)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "plano-de-acao") {
		t.Fatalf("arquivo = %d %s", w.Code, w.Body.String())
	}
	var docs, msgs, chamadas int
	s.db.QueryRow(`SELECT COUNT(*) FROM documento`).Scan(&docs)
	s.db.QueryRow(`SELECT COUNT(*) FROM conversa_msg WHERE documento_id IS NOT NULL`).Scan(&msgs)
	s.db.QueryRow(`SELECT COUNT(*) FROM chamada_ia`).Scan(&chamadas)
	if docs != 1 || msgs != 1 || chamadas != 0 {
		t.Fatalf("documentos %d, mensagens com anexo %d, chamadas à IA %d", docs, msgs, chamadas)
	}
}

// A conversa vira plano; aprovar no painel executa e devolve a conversa.
func TestAssistenteConversaEAprova(t *testing.T) {
	amanha := time.Now().In(dados.Local()).AddDate(0, 0, 1).Format("2006-01-02")
	s := servidorIA(t, scriptado(
		chamadasJSON(`delegar|{"item_id":1,"quem":"Ana","cobrar_em":"`+amanha+`"}`),
		`{"choices":[{"message":{"content":"Proponho delegar para a Ana."}}],"usage":{"cost":0.0002}}`,
	))
	ligarIAForte(s)
	criarItens(t, s, 1, "chamado")
	b := chama(t, s, "POST", "/assistente", url.Values{"texto": {"delegue isto para a Ana"}, "item": {"1"}, "rota": {"/triagem"}}, true).Body.String()
	for _, quer := range []string{"delegue isto para a Ana", "Proponho delegar para a Ana.", "Delegar “", "a Ana, cobrar em " + amanha, "Aprovar as marcadas"} {
		if !strings.Contains(b, quer) {
			t.Errorf("conversa sem %q", quer)
		}
	}
	var estado string
	s.db.QueryRow(`SELECT estado FROM item WHERE id = 1`).Scan(&estado)
	if estado == "aguardando" {
		t.Fatal("a IA não executa nada antes da aprovação")
	}
	var acao int64
	s.db.QueryRow(`SELECT id FROM plano_acao`).Scan(&acao)
	b = chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {fmt.Sprint(acao)}, "volta": {"assistente"}}, true).Body.String()
	if !strings.Contains(b, `id="assist-msgs"`) || !strings.Contains(b, "Delegado a Ana") {
		t.Fatalf("depois de aprovar: %s", b)
	}
	var quem string
	s.db.QueryRow(`SELECT estado, aguardando_quem FROM item WHERE id = 1`).Scan(&estado, &quem)
	if estado != "aguardando" || quem != "Ana" {
		t.Fatalf("item depois de aprovar: %s %s", estado, quem)
	}
}

func TestAssistenteImportaListaColadaParaProjetosExistenteENovo(t *testing.T) {
	s := servidorIA(t, scriptado(
		chamadasJSON(`listar_projetos|{"q":"OPERAÇÃO"}`, `listar_projetos|{"q":"Plano novo"}`),
		chamadasJSON(
			`criar_tarefa|{"projeto":"1","titulo":"Revisar inventário"}`,
			`criar_projeto|{"alias":"novo","nome":"Plano novo"}`,
			`criar_tarefa|{"projeto":"@novo","titulo":"Conferência final","pronto_quando":"Checklist preenchido"}`,
		),
		`{"choices":[{"message":{"content":"Proponho duas tarefas e um projeto."}}],"usage":{"cost":0.0002}}`,
	))
	ligarIAForte(s)
	if _, err := s.db.Exec(`INSERT INTO projeto(id,nome,criado_em,atualizado_em) VALUES (1,'Operação','x','x')`); err != nil {
		t.Fatal(err)
	}
	pedido := "Importe esta lista\nProjeto Operação\n- Revisar inventário\n" +
		strings.Repeat("Contexto fictício da importação.\n", 75) + "Projeto Plano novo\n- Conferência final"
	w := chama(t, s, "POST", "/assistente", url.Values{"texto": {pedido}}, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Proponho duas tarefas e um projeto.") {
		t.Fatalf("importação: %d %s", w.Code, w.Body.String())
	}
	var acoes, tarefas int
	s.db.QueryRow(`SELECT COUNT(*) FROM plano_acao WHERE estado = 'pendente'`).Scan(&acoes)
	s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE tipo = 'tarefa'`).Scan(&tarefas)
	if acoes != 3 || tarefas != 0 {
		t.Fatalf("antes de aprovar: %d propostas, %d tarefas", acoes, tarefas)
	}
	w = chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {"1", "2", "3"}, "volta": {"assistente"}}, true)
	if w.Code != http.StatusOK {
		t.Fatalf("aprovação: %d %s", w.Code, w.Body.String())
	}
	var existentes, novas int
	s.db.QueryRow(`SELECT COUNT(*) FROM item WHERE projeto_id = 1 AND titulo = 'Revisar inventário'`).Scan(&existentes)
	s.db.QueryRow(`SELECT COUNT(*) FROM item i JOIN projeto p ON p.id = i.projeto_id
		WHERE p.nome = 'Plano novo' AND i.titulo = 'Conferência final' AND i.pronto_quando = 'Checklist preenchido'`).Scan(&novas)
	if existentes != 1 || novas != 1 {
		t.Fatalf("depois de aprovar: %d tarefas no projeto existente, %d no novo", existentes, novas)
	}
}

func TestAssistenteSugereMensagemNaFolhaEAguardaAprovacao(t *testing.T) {
	s := servidorIA(t, scriptado(
		chamadasJSON(`ver_dia|{}`, `buscar_mensagens|{}`),
		chamadasJSON(`ler_mensagem|{"mensagem_id":8}`),
		chamadasJSON(`abrir_dia|{"item_ids":[1],"motivo":"A vistoria tem prazo hoje."}`),
		`{"choices":[{"message":{"content":"A vistoria tem prazo hoje."}}],"usage":{"cost":0.0002}}`,
	))
	ligarIAForte(s)
	criarItens(t, s, 1, "email")
	if _, err := s.db.Exec(`INSERT INTO email(id,pasta,uidvalidity,uid,assunto,data,corpo_texto,sincronizado_em)
		VALUES (8,'INBOX',1,8,'Vistoria',?,'A vistoria vence hoje.',?);
		INSERT INTO item_email(item_id,email_id) VALUES (1,8)`, dados.Agora(), dados.Agora()); err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "POST", "/assistente", url.Values{"texto": {"Priorize os e-mails de hoje e coloque os mais importantes na folha."}}, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "A vistoria tem prazo hoje.") {
		t.Fatalf("proposta: %d %s", w.Code, w.Body.String())
	}
	var linhas int
	s.db.QueryRow(`SELECT COUNT(*) FROM escolha`).Scan(&linhas)
	if linhas != 0 {
		t.Fatalf("antes de aprovar: %d linhas", linhas)
	}
	w = chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {"1"}, "volta": {"assistente"}}, true)
	if w.Code != http.StatusOK {
		t.Fatalf("aprovação: %d %s", w.Code, w.Body.String())
	}
	s.db.QueryRow(`SELECT COUNT(*) FROM escolha WHERE data = ? AND item_id = 1`, dados.Hoje()).Scan(&linhas)
	if linhas != 1 {
		t.Fatalf("depois de aprovar: %d linhas da mensagem", linhas)
	}
}

func TestAssistenteAprovaReordenacaoCorEVinculo(t *testing.T) {
	s := servidorIA(t, scriptado(
		chamadasJSON(`obter_projeto|{"id":1,"estado":"abertos"}`),
		chamadasJSON(
			`mover_tarefa|{"id":2,"direcao":"subir"}`,
			`editar_projeto|{"id":1,"cor":"#227982"}`,
			`editar_item|{"id":3,"projeto_id":1}`,
		),
		`{"choices":[{"message":{"content":"Preparei as mudanças para o Portal."}}],"usage":{"cost":0.0002}}`,
	))
	ligarIAForte(s)
	if _, err := s.db.Exec(`INSERT INTO projeto(id,nome,cor,criado_em,atualizado_em) VALUES (1,'Portal','#5f6d7d','x','x');
		INSERT INTO item(id,tipo,fonte,chave_fonte,titulo,estado,entrou_em,ultimo_movimento,criado_em,atualizado_em,projeto_id,ordem) VALUES
		(1,'tarefa','manual','t1','Revisar','triado','x','x','x','x',1,1),
		(2,'tarefa','manual','t2','Conferir','triado','x','x','x','x',1,2),
		(3,'chamado','workflow','c3','Ajustar acesso','novo','x','x','x','x',NULL,NULL)`); err != nil {
		t.Fatal(err)
	}
	estado := func(ordem1, ordem2, projeto int, cor string) {
		t.Helper()
		var a, b, pid int
		var atual string
		if err := s.db.QueryRow(`SELECT (SELECT ordem FROM item WHERE id=1), (SELECT ordem FROM item WHERE id=2),
			COALESCE((SELECT projeto_id FROM item WHERE id=3),0), (SELECT cor FROM projeto WHERE id=1)`).Scan(&a, &b, &pid, &atual); err != nil {
			t.Fatal(err)
		}
		if a != ordem1 || b != ordem2 || pid != projeto || atual != cor {
			t.Fatalf("ordem %d/%d, projeto do chamado %d, cor %s", a, b, pid, atual)
		}
	}
	w := chama(t, s, "POST", "/assistente", url.Values{"texto": {"Suba Conferir no Portal, vincule o chamado e mude a cor do projeto."}}, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Subir a tarefa “Conferir” uma posição em Portal") {
		t.Fatalf("proposta: %d %s", w.Code, w.Body.String())
	}
	estado(1, 2, 0, "#5f6d7d")
	w = chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {"1", "2", "3"}, "volta": {"assistente"}}, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Tarefa reordenada") {
		t.Fatalf("aprovação: %d %s", w.Code, w.Body.String())
	}
	estado(2, 1, 1, "#227982")
	var eventos int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM evento WHERE origem='ia' AND tipo='ia_acao'`).Scan(&eventos); err != nil || eventos != 3 {
		t.Fatalf("eventos da IA: %d, %v", eventos, err)
	}
}

func TestAssistenteAprovaSugestoesSemAbrirODia(t *testing.T) {
	s := servidorIA(t, scriptado(
		chamadasJSON(`sugerir_foco|{"item_ids":[2,1]}`),
		`{"choices":[{"message":{"content":"Proponho duas sugestões para a folha."}}],"usage":{"cost":0.0002}}`,
	))
	ligarIAForte(s)
	criarItens(t, s, 2, "chamado")
	if _, err := s.db.Exec(`UPDATE item SET score = 100 - id WHERE id IN (1,2)`); err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "POST", "/assistente", url.Values{"texto": {"Sugira estes dois itens para a folha."}}, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Sugerir para a folha") {
		t.Fatalf("proposta: %d %s", w.Code, w.Body.String())
	}
	antes := chama(t, s, "GET", "/", nil, false).Body.String()
	primeiro := strings.Index(antes, `name="id" value="1" data-titulo`)
	segundo := strings.Index(antes, `name="id" value="2" data-titulo`)
	if primeiro < 0 || segundo <= primeiro {
		t.Fatal("antes da aprovação deve valer a ordem automática")
	}
	w = chama(t, s, "POST", "/ia/plano/1/aprovar", url.Values{"acao": {"1"}, "volta": {"assistente"}}, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Sugestões disponíveis em Abrir o dia") {
		t.Fatalf("aprovação: %d %s", w.Code, w.Body.String())
	}
	depois := chama(t, s, "GET", "/", nil, false).Body.String()
	a := strings.Index(depois, `name="id" value="2" data-titulo`)
	b := strings.Index(depois, `name="id" value="1" data-titulo`)
	if a < 0 || b <= a {
		t.Fatal("os itens aprovados devem aparecer na ordem indicada")
	}
	var dias int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM dia`).Scan(&dias); err != nil || dias != 0 {
		t.Fatalf("sugerir foco abriu o dia: %d, %v", dias, err)
	}
}

// A janela literal é de 6 mensagens; enquanto o resumo não cobre as mais
// antigas, elas ainda vão literais, até 12 (spec de memória 3.4).
func TestJanelaDaConversa(t *testing.T) {
	s := servidorFluxo(t)
	conv := s.conversaAtiva(true)
	var ids []int64
	for i := 0; i < 14; i++ {
		autor := "dono"
		if i%2 == 1 {
			autor = "tars"
		}
		r, _ := s.db.Exec(`INSERT INTO conversa_msg(conversa_id, em, autor, texto) VALUES (?,?,?,?)`, conv, dados.Agora(), autor, fmt.Sprintf("mensagem %d", i))
		id, _ := r.LastInsertId()
		ids = append(ids, id)
	}
	resumo, hist := s.janelaConversa(conv)
	if resumo != "" || len(hist) != 12 || hist[0]["content"] != "mensagem 2" {
		t.Fatalf("sem resumo: %d mensagens, primeira %v", len(hist), hist[0]["content"])
	}
	s.db.Exec(`UPDATE conversa SET resumo = 'Combinaram o relatório.', resumido_ate = ? WHERE id = ?`, ids[7], conv)
	resumo, hist = s.janelaConversa(conv)
	if resumo != "Combinaram o relatório." || len(hist) != 6 || hist[0]["content"] != "mensagem 8" {
		t.Fatalf("com resumo: %q, %d mensagens, primeira %v", resumo, len(hist), hist[0]["content"])
	}
	// Com a IA desligada o resumo não muda e nada é chamado.
	s.atualizarResumo(conv)
	var ate int64
	s.db.QueryRow(`SELECT resumido_ate FROM conversa WHERE id = ?`, conv).Scan(&ate)
	if ate != ids[7] {
		t.Fatal("o resumo andou com a IA desligada")
	}
}
