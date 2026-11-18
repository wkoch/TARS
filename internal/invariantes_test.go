package invariantes_test

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func listarGo(t *testing.T) []string {
	t.Helper()
	var arquivos []string
	raiz := ".."
	err := filepath.Walk(raiz, func(caminho string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == ".trail" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(caminho, ".go") && !strings.HasSuffix(caminho, "_test.go") {
			arquivos = append(arquivos, caminho)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return arquivos
}

func conteudo(t *testing.T, caminho string) string {
	t.Helper()
	b, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSemEnvioParaFora(t *testing.T) {
	for _, arq := range listarGo(t) {
		c := conteudo(t, arq)
		if strings.Contains(c, "net/smtp") {
			t.Errorf("%s: proibido net/smtp (regra 1)", arq)
		}
	}
}

func TestImapSomenteLeitura(t *testing.T) {
	proibidos := []string{".Store(", ".Copy(", ".Move(", ".Expunge(", ".Append(", ".Create(", ".Delete(", ".Rename(", ".Subscribe("}
	for _, arq := range listarGo(t) {
		if !strings.Contains(filepath.ToSlash(arq), "fonte/imap") {
			continue
		}
		if strings.HasSuffix(arq, "_test.go") {
			continue
		}
		c := conteudo(t, arq)
		usaCliente := strings.Contains(c, "imapclient.")
		// Exceções aprovadas: MOVE no executor e somente Seen ao arquivar.
		ehLixeira := strings.HasSuffix(filepath.ToSlash(arq), "internal/fonte/imap/lixeira.go")
		ehArquivo := strings.HasSuffix(filepath.ToSlash(arq), "internal/fonte/imap/arquivo.go")
		for _, p := range proibidos {
			if (ehLixeira && p == ".Move(") || (ehArquivo && p == ".Store(") {
				continue
			}
			for _, linha := range strings.Split(c, "\n") {
				l := strings.TrimSpace(linha)
				if strings.HasPrefix(l, "//") {
					continue
				}
				if !strings.Contains(l, p) {
					continue
				}
				if strings.Contains(l, ".c.") || usaCliente && strings.Contains(l, "cl.c.") {
					t.Errorf("%s: proibido %s (regra 2), linha: %s", arq, p, l)
				} else if strings.Contains(l, "client.") || strings.Contains(l, "Client.") {
					t.Errorf("%s: proibido %s (regra 2), linha: %s", arq, p, l)
				}
			}
		}
		if strings.Contains(c, "Select(") && !strings.Contains(c, "ReadOnly: true") && !ehLixeira {
			t.Errorf("%s: Select sem ReadOnly: true (regra 2)", arq)
		}
	}
}

func TestSomenteLocalhost(t *testing.T) {
	for _, arq := range listarGo(t) {
		c := conteudo(t, arq)
		for _, linha := range strings.Split(c, "\n") {
			l := strings.TrimSpace(linha)
			if strings.HasPrefix(l, "//") {
				continue
			}
			temEscuta := strings.Contains(l, "net.Listen(") || strings.Contains(l, "ListenAndServe(")
			if !temEscuta {
				continue
			}
			if strings.Contains(l, `"127.0.0.1`) || strings.Contains(l, `"localhost`) {
				continue
			}
			if strings.Contains(l, `"0.0.0.0`) || strings.Contains(l, `":"`) || strings.Contains(l, `":787`) {
				t.Errorf("%s: escuta fora de 127.0.0.1 (regra 3), linha: %s", arq, l)
			}
		}
	}
}

func raizRepo(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func lerExtensao(t *testing.T, nome string) string {
	t.Helper()
	return conteudo(t, filepath.Join(raizRepo(t), "extensao", nome))
}

func TestExtensaoManifest(t *testing.T) {
	c := lerExtensao(t, "manifest.json")
	for _, esperado := range []string{
		`"name": "TARS leitor"`,
		`"version": "0.2.2"`,
		`"description": "Lê as listas do eProtocolo e do Workflow que você abre e manda para o TARS no seu PC."`,
		`"service_worker": "servico.js"`,
		`"options_page": "opcoes.html"`,
		`"128": "icone-128.png"`,
		`"https://www.eprotocolo.pr.gov.br/spiweb/*"`,
		`"https://expresso.pr.gov.br/*"`,
		`"http://127.0.0.1:7878/*"`,
		`"all_frames": true`,
		`"run_at": "document_idle"`,
		`"js": ["conteudo.js"]`,
	} {
		if !strings.Contains(c, esperado) {
			t.Errorf("manifest.json sem %s", esperado)
		}
	}
	proibidas := []string{`"cookies"`, `"scripting"`, `"tabs"`, `"webRequest"`, `"debugger"`, `"<all_urls>"`}
	for _, p := range proibidas {
		if strings.Contains(c, p) {
			t.Errorf("manifest.json com permissão proibida %s", p)
		}
	}
}

func TestExtensaoManifestPermissoes(t *testing.T) {
	c := lerExtensao(t, "manifest.json")
	inicio := strings.Index(c, `"permissions"`)
	if inicio < 0 {
		t.Fatal("manifest.json sem permissions")
	}
	bloco := c[inicio : inicio+60]
	_ = bloco
	// permissions exatamente ["storage","alarms"]
	permIdx := strings.Index(c, `"permissions"`)
	abre := strings.Index(c[permIdx:], "[")
	fecha := strings.Index(c[permIdx+abre:], "]")
	lista := c[permIdx+abre+1 : permIdx+abre+fecha]
	partes := strings.Split(lista, ",")
	var limpas []string
	for _, p := range partes {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"`)
		if p != "" {
			limpas = append(limpas, p)
		}
	}
	if len(limpas) != 2 || limpas[0] != "storage" || limpas[1] != "alarms" {
		t.Errorf("permissions deve ser exatamente [storage alarms], achado %v", limpas)
	}
	hpIdx := strings.Index(c, `"host_permissions"`)
	if hpIdx < 0 {
		t.Fatal("manifest.json sem host_permissions")
	}
	ah := strings.Index(c[hpIdx:], "[")
	fh := strings.Index(c[hpIdx+ah:], "]")
	lh := c[hpIdx+ah+1 : hpIdx+ah+fh]
	var hosts []string
	for _, p := range strings.Split(lh, ",") {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"`)
		if p != "" {
			hosts = append(hosts, p)
		}
	}
	esperados := []string{
		"https://www.eprotocolo.pr.gov.br/spiweb/*",
		"https://expresso.pr.gov.br/*",
		"http://127.0.0.1:7878/*",
	}
	if len(hosts) != len(esperados) {
		t.Fatalf("host_permissions deve ter 3 itens, achado %v", hosts)
	}
	for i, e := range esperados {
		if hosts[i] != e {
			t.Errorf("host_permissions[%d] = %q, esperado %q", i, hosts[i], e)
		}
	}
}

func TestExtensaoSemAcao(t *testing.T) {
	proibidos := []string{".click(", "dispatchEvent(", ".submit(", "requestSubmit(", "document.cookie", "chrome.cookies", "eval(", "new Function"}
	for _, arq := range []string{"conteudo.js", "servico.js"} {
		c := lerExtensao(t, arq)
		for _, p := range proibidos {
			if strings.Contains(c, p) {
				t.Errorf("extensao/%s contém %q (proibido, spec 6.3/6.4)", arq, p)
			}
		}
	}
}

func TestExtensaoFetch(t *testing.T) {
	conteudoJS := lerExtensao(t, "conteudo.js")
	if strings.Contains(conteudoJS, "fetch(") {
		t.Errorf("conteudo.js não pode conter fetch(")
	}
	servico := lerExtensao(t, "servico.js")
	n := strings.Count(servico, "fetch(")
	if n != 2 {
		t.Errorf("servico.js deve conter fetch( exatamente 2x, achado %d", n)
	}
	for _, fn := range []string{"enviarAoTars", "buscarDetalheChamado"} {
		if !strings.Contains(servico, fn) {
			t.Errorf("servico.js sem função %s", fn)
		}
	}
}

func TestExtensaoDetalheAtivo(t *testing.T) {
	servico := lerExtensao(t, "servico.js")
	if !strings.Contains(servico, `URL_DETALHE = /^https:\/\/expresso\.pr\.gov\.br\/index\.php\?menuaction=workflow\.run_activity\.go&iid=\d+&activity_id=984$/`) {
		t.Errorf("servico.js sem a constante URL_DETALHE literal de 6.5")
	}
	// activity_id=974 não pode aparecer em .js nem .go fora deste teste
	raiz := raizRepo(t)
	err := filepath.Walk(raiz, func(caminho string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			nome := info.Name()
			if nome == ".git" || nome == ".trail" || nome == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		seJS := strings.HasSuffix(caminho, ".js")
		seGo := strings.HasSuffix(caminho, ".go")
		if !seJS && !seGo {
			return nil
		}
		if strings.HasSuffix(caminho, "invariantes_test.go") {
			return nil
		}
		b, err := os.ReadFile(caminho)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), "activity_id=974") {
			t.Errorf("%s contém activity_id=974 (proibido, spec 6.5)", caminho)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// ---- Verificações acrescentadas para o painel público da chefe e a atualização ----
// (só somam; as de cima não mudaram.)

func emPainel(arq string) bool {
	return strings.Contains(filepath.ToSlash(arq), "internal/painel/")
}

// codigoSemComentarios devolve o código sem as linhas de comentário.
func codigoSemComentarios(c string) string {
	var b strings.Builder
	for _, l := range strings.Split(c, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "//") {
			continue
		}
		b.WriteString(l + "\n")
	}
	return b.String()
}

// O painel da chefe é o único código que escuta na rede e abre sem senha. Por isso
// é só leitura: nenhuma escrita no banco, nenhuma rota que não seja GET e nenhum
// acesso ao que é sigiloso (e-mail, solicitante, resumo, extra, texto de justificativa).
func TestPainelSoLeitura(t *testing.T) {
	achou := false
	for _, arq := range listarGo(t) {
		if !emPainel(arq) {
			continue
		}
		achou = true
		c := codigoSemComentarios(conteudo(t, arq))
		for _, proibido := range []string{
			".Exec(", "ExecContext(", ".Begin(", "BeginTx(", "Prepare(",
			`HandleFunc("POST`, `HandleFunc("PUT`, `HandleFunc("DELETE`, `HandleFunc("PATCH`,
			`"tars/internal/dados"`, `"tars/internal/itens"`, `"tars/internal/web"`, "net/smtp", "go-keyring",
		} {
			if strings.Contains(c, proibido) {
				t.Errorf("%s: o painel não pode usar %s", arq, proibido)
			}
		}
		for _, sigiloso := range []string{
			`FROM email`, `JOIN email`, `item_email`, `corpo_texto`, `resumo`, `solicitante`,
			`e\.justificativa`, `extra`, `chamada_ia`, `sugestao`, `documento`, `versao`, `tag`, `documento_tag`, `trecho`, `biblioteca_pasta`, `projeto_biblioteca`, `aguardando_quem`, `delegado_em`, `habito`, `habito_conta`, `habito_obs`, `memoria_cursor`, `lembranca`, `ficha_projeto`, `lembranca_uso`, `episodio_fts`, `conversa_msg`, `conversa`, `email_memoria`, `jev_limiar`, `diario_semana`, `memoria_benchmark`,
		} {
			if regexp.MustCompile(`\b` + sigiloso + `\b`).MatchString(c) {
				t.Errorf("%s: o painel não pode ler %q", arq, sigiloso)
			}
		}
		if strings.Contains(c, "sql.Open(") && !strings.Contains(c, "mode=ro") {
			t.Errorf("%s: o banco do painel tem de abrir com mode=ro", arq)
		}
	}
	if !achou {
		t.Fatal("pacote internal/painel não encontrado")
	}
}

// Fora do atualizador e das fontes, nada faz requisição de saída; e ninguém envia dados com POST.
func TestSaidasParaARede(t *testing.T) {
	for _, arq := range listarGo(t) {
		c := codigoSemComentarios(conteudo(t, arq))
		if strings.Contains(c, "http.Post(") || strings.Contains(c, "http.PostForm(") {
			t.Errorf("%s: o TARS não envia nada para fora", arq)
		}
		if strings.Contains(c, "http.NewRequest") && !strings.Contains(arq, "atualizacao") && !strings.Contains(arq, "fonte") && !strings.Contains(filepath.ToSlash(arq), "internal/ia/") {
			t.Errorf("%s: requisição HTTP de saída fora do atualizador", arq)
		}
		if strings.Contains(arq, "atualizacao") && strings.Contains(c, "http.MethodPost") {
			t.Errorf("%s: o atualizador só faz GET", arq)
		}
	}
}

// A IA: openrouter.ai só aparece em internal/ia, e o código de produção de lá nunca pede
// ferramentas ("tools", "tool_choice", "functions", "plugins") nem manda corpo sem retenção zero.
func TestIASoFalaComOpenRouterESemFerramentas(t *testing.T) {
	achou := false
	for _, arq := range listarGo(t) {
		c := codigoSemComentarios(conteudo(t, arq))
		dentro := strings.Contains(filepath.ToSlash(arq), "internal/ia/")
		if !dentro && strings.Contains(c, "openrouter.ai") {
			t.Errorf("%s: o endereço do OpenRouter só pode aparecer em internal/ia", arq)
		}
		if !dentro {
			continue
		}
		achou = true
		// Só o agente (docs/spec-v0.3-agente.md) pode pedir ferramentas; a triagem, os testes e o
		// cliente de texto nunca enviam "tools".
		if !strings.HasSuffix(filepath.ToSlash(arq), "internal/ia/agente.go") {
			for _, proibida := range []string{`"tools"`, `"tool_choice"`, `"functions"`, `"plugins"`} {
				if strings.Contains(c, proibida) {
					t.Errorf("%s: só internal/ia/agente.go pode pedir %s", arq, proibida)
				}
			}
		}
		if strings.Contains(arq, "ia.go") || strings.Contains(arq, "decisoes.go") || strings.Contains(arq, "agente.go") {
			if !(strings.Contains(c, `"zdr": true`) && strings.Contains(c, `"data_collection"`)) && !strings.Contains(c, "provedorRetencaoZero()") {
				t.Errorf("%s: todo pedido tem de exigir retenção zero", arq)
			}
		}
	}
	if !achou {
		t.Fatal("pacote internal/ia não encontrado")
	}
}

// O executor das ações propostas pela IA só é chamado pelo handler de aprovação do plano.
func TestExecutorDoPlanoSoNaAprovacao(t *testing.T) {
	achou := false
	for _, arq := range listarGo(t) {
		c := codigoSemComentarios(conteudo(t, arq))
		n := strings.Count(c, "executarAcaoPlano(")
		if n == 0 {
			continue
		}
		achou = true
		if !strings.HasSuffix(filepath.ToSlash(arq), "internal/web/plano.go") {
			t.Errorf("%s: executarAcaoPlano só pode ser usado em internal/web/plano.go", arq)
			continue
		}
		// uma definição e uma chamada, dentro de planoAprovar
		if n != 2 {
			t.Errorf("%s: executarAcaoPlano aparece %d vezes; queria 2 (definição e a chamada de planoAprovar)", arq, n)
		}
		i := strings.Index(c, "func (s *Servidor) planoAprovar(")
		j := strings.Index(c, "func resolverProjeto(")
		if i < 0 || j < i || !strings.Contains(c[i:j], "executarAcaoPlano(") {
			t.Errorf("%s: a chamada a executarAcaoPlano tem de estar em planoAprovar", arq)
		}
	}
	if !achou {
		t.Fatal("executarAcaoPlano não encontrado")
	}
}

// Regra 2, a exceção da lixeira: tudo o que o arquivo único pode e não pode fazer.
func TestLixeiraEhAUnicaExcecao(t *testing.T) {
	const alvo = "internal/fonte/imap/lixeira.go"
	achou := false
	for _, arq := range listarGo(t) {
		c := codigoSemComentarios(conteudo(t, arq))
		if !strings.HasSuffix(filepath.ToSlash(arq), alvo) {
			if strings.Contains(c, ".Move(") && strings.Contains(filepath.ToSlash(arq), "internal/fonte/imap") {
				t.Errorf("%s: Move só pode existir em %s", arq, alvo)
			}
			continue
		}
		achou = true
		for _, proibido := range []string{".Store(", ".Copy(", ".Expunge(", ".Append(", ".Create(", ".Delete(", ".Rename(", ".Subscribe(", "UIDExpunge", "StoreFlags", "BODY[", "Fetch("} {
			if strings.Contains(c, proibido) {
				t.Errorf("%s: a exceção da lixeira só permite Move, e aqui há %s", arq, proibido)
			}
		}
		if n := strings.Count(c, ".Move("); n != 1 {
			t.Errorf("%s: queria exatamente uma chamada a Move, há %d", arq, n)
		}
		for _, exige := range []string{"CapMove", "ReadOnly: false", "MaxLote", "UIDValidity", "Ativa(cfg)"} {
			if !strings.Contains(c, exige) {
				t.Errorf("%s: faltou %q", arq, exige)
			}
		}
		// A checagem de MOVE e a de ativação vêm antes de qualquer movimento.
		i := strings.Index(c, "func MoverItens(")
		if i < 0 {
			t.Fatalf("%s: MoverItens não encontrado", arq)
		}
		corpo := c[i:]
		pAtiva, pTem, pMover := strings.Index(corpo, "Ativa(cfg)"), strings.Index(corpo, "TemMove()"), strings.Index(corpo, "e.Mover(")
		if pAtiva < 0 || pTem < 0 || pMover < 0 || !(pAtiva < pTem && pTem < pMover) {
			t.Errorf("%s: MoverItens tem de checar Ativa e TemMove antes de mover", arq)
		}
	}
	if !achou {
		t.Fatal("lixeira.go não encontrado")
	}
}

// Regra 2, o desfazer de e-mail (decisão do dono em 15/11/2026): o único
// outro MOVE devolve a mensagem à pasta de onde ela saiu, dentro da janela de
// desfazer, depois de checar ativação e MOVE. Fora disso, só a ação aprovada.
func TestDesfazerEmailSoDevolveAOrigem(t *testing.T) {
	const alvo = "internal/fonte/imap/lixeira.go"
	for _, arq := range listarGo(t) {
		if !strings.HasSuffix(filepath.ToSlash(arq), alvo) {
			continue
		}
		c := codigoSemComentarios(conteudo(t, arq))
		if n := strings.Count(c, "e.Mover("); n != 2 {
			t.Fatalf("%s: queria e.Mover só na ação aprovada e no desfazer, há %d", arq, n)
		}
		i := strings.Index(c, "func DesfazerMovimento(")
		if i < 0 {
			t.Fatalf("%s: DesfazerMovimento não encontrado", arq)
		}
		corpo := c[i:]
		if j := strings.Index(corpo[1:], "\nfunc "); j >= 0 {
			corpo = corpo[:j+1]
		}
		pAtiva, pJanela, pTem, pMover := strings.Index(corpo, "Ativa(cfg)"), strings.Index(corpo, "itens.JanelaDesfazer"), strings.Index(corpo, "TemMove()"), strings.Index(corpo, "e.Mover(uids, pastaOrigem)")
		if pAtiva < 0 || pJanela < 0 || pTem < 0 || pMover < 0 || !(pAtiva < pTem && pJanela < pTem && pTem < pMover) {
			t.Errorf("%s: o desfazer tem de checar ativação, janela e MOVE antes de devolver à origem", arq)
		}
		if !strings.Contains(corpo, "pastaOrigem := o.alvos[0].Pasta") || strings.Count(corpo, "pastaOrigem =") != 0 {
			t.Errorf("%s: o destino do desfazer tem de ser a pasta de origem registrada na operação", arq)
		}
		if !strings.Contains(corpo, "desfeita=1 WHERE id=? AND desfeita=0") {
			t.Errorf("%s: o desfazer tem de marcar a operação antes de mover, para não repetir", arq)
		}
		return
	}
	t.Fatal("lixeira.go não encontrado")
}

func TestComandosExternosRestritos(t *testing.T) {
	for _, arq := range listarGo(t) {
		c := codigoSemComentarios(conteudo(t, arq))
		if !strings.Contains(c, "exec.Command") {
			continue
		}
		p := filepath.ToSlash(arq)
		if !strings.Contains(p, "internal/conversor/") && !strings.HasSuffix(p, "cmd/tars/main.go") {
			t.Errorf("%s: comando externo fora do navegador ou conversor", arq)
		}
	}
}

// A exceção nova não libera STORE genérico: só UID +FLAGS.SILENT (Seen)
// no método da conexão própria usado para arquivar após clique do dono.
func TestStoreSomenteSeenAoArquivar(t *testing.T) {
	const alvo = "internal/fonte/imap/arquivo.go"
	fs := token.NewFileSet()
	total := 0
	texto := func(n ast.Node) string {
		var b bytes.Buffer
		if err := format.Node(&b, fs, n); err != nil {
			t.Fatal(err)
		}
		return regexp.MustCompile(`\s+`).ReplaceAllString(b.String(), "")
	}
	for _, arq := range listarGo(t) {
		if !strings.Contains(filepath.ToSlash(arq), "internal/fonte/imap/") {
			continue
		}
		f, err := parser.ParseFile(fs, arq, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				chamada, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := chamada.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Store" {
					return true
				}
				total++
				if !strings.HasSuffix(filepath.ToSlash(arq), alvo) || fn.Name.Name != "MarcarLidos" || fn.Recv == nil || texto(fn.Recv.List[0].Type) != "*escritorReal" {
					t.Errorf("%s: STORE fora da única exceção aprovada", arq)
					return true
				}
				if texto(sel.X) != "e.cl.c" || len(chamada.Args) != 3 {
					t.Error("STORE precisa usar a conexão própria e os argumentos fixos")
					return true
				}
				if texto(chamada.Args[0]) != "set" || texto(chamada.Args[2]) != "nil" {
					t.Error("STORE deve usar o conjunto de UIDs aprovado e nenhuma opção extra")
				}
				const flags = "&gimap.StoreFlags{Op:gimap.StoreFlagsAdd,Silent:true,Flags:[]gimap.Flag{gimap.FlagSeen}}"
				if texto(chamada.Args[1]) != flags {
					t.Error("STORE só pode acrescentar Seen em modo Silent; outras flags/operações são proibidas")
				}
				corpo := texto(fn.Body)
				if !strings.Contains(corpo, "varsetgimap.UIDSet") || !strings.Contains(corpo, "set.AddNum(gimap.UID(u))") {
					t.Error("STORE precisa de UIDSet, nunca números de sequência")
				}
				return true
			})
		}
	}
	if total != 1 {
		t.Errorf("queria exatamente uma escrita de flags restrita a Seen; há %d", total)
	}
}

// Spec de memória, seção 12: só internal/memoria escreve nos hábitos e nas
// lembranças, e nada em internal/memoria move e-mail, grava flag ou fala com a
// rede, a não ser pelo cliente da IA (internal/ia). Um hábito aprovado
// prepara; quem age é o dono.
func TestHabitosSoEmMemoria(t *testing.T) {
	escrita := regexp.MustCompile(`(?i)(INSERT( OR [A-Z]+)? INTO|UPDATE|DELETE FROM|REPLACE INTO)\s+(habito|habito_conta|habito_obs|memoria_cursor|lembranca|lembranca_uso|lembranca_fts|ficha_projeto|email_memoria|jev_limiar|diario_semana|memoria_benchmark)\b`)
	achou := false
	for _, arq := range listarGo(t) {
		c := codigoSemComentarios(conteudo(t, arq))
		naMemoria := strings.Contains(filepath.ToSlash(arq), "internal/memoria/")
		if naMemoria {
			achou = true
			for _, proibido := range []string{`"tars/internal/fonte/imap"`, `"net/http"`, `"net/smtp"`, "go-imap", ".Move(", ".Store(", "http.Client"} {
				if strings.Contains(c, proibido) {
					t.Errorf("%s: a memória não pode usar %s", arq, proibido)
				}
			}
			continue
		}
		if escrita.MatchString(c) {
			t.Errorf("%s: só internal/memoria escreve nos hábitos", arq)
		}
	}
	if !achou {
		t.Fatal("pacote internal/memoria não encontrado")
	}
}
