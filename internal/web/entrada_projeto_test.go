package web

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"tars/internal/dados"
	"tars/internal/ia"
	"tars/internal/projetos"
)

// Ao abrir um item na Entrada aparecem o projeto sugerido pela IA e o
// seletor manual; aceitar liga o item e a sugestão não volta.
func TestEntradaMostraProjetoSugeridoEEscolhaManual(t *testing.T) {
	s := servidorFluxo(t)
	ids := criarItens(t, s, 1, "chamado")
	s.db.Exec(`UPDATE item SET estado = 'novo' WHERE id = ?`, ids[0])
	res, err := s.db.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Portal novo','','#2a55b8','ativo','x','x')`)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := res.LastInsertId()
	s.db.Exec(`INSERT INTO projeto(nome, descricao, cor, estado, criado_em, atualizado_em) VALUES ('Outro','','#2a55b8','ativo','x','x')`)
	var id int64
	fmt.Sscan(ids[0], &id)
	if err := ia.GravarSugestao(s.db, id, &ia.SugestaoIA{ProjetoID: pid, ProjetoConf: .9, ProjetoProb: .9, ProjetoCabe: .8}); err != nil {
		t.Fatal(err)
	}
	b := chama(t, s, "GET", "/triagem/"+ids[0]+"/revisao", nil, true).Body.String()
	for _, quer := range []string{`class="tri-proj"`, "Sugestão da IA", "Portal novo", "Usar este", `id="mp-` + ids[0], "Outro"} {
		if !strings.Contains(b, quer) {
			t.Errorf("leitura da Entrada sem %q", quer)
		}
	}
	chama(t, s, "POST", "/item/"+ids[0]+"/sugestao/projeto", url.Values{"decisao": {"aceitar"}}, true)
	var got int64
	s.db.QueryRow(`SELECT COALESCE(projeto_id,0) FROM item WHERE id = ?`, id).Scan(&got)
	if got != pid {
		t.Fatalf("aceitar devia ligar o item ao projeto sugerido: %d", got)
	}
	if b := chama(t, s, "GET", "/triagem/"+ids[0]+"/revisao", nil, true).Body.String(); strings.Contains(b, "Sugestão da IA") || !strings.Contains(b, "data-projeto") {
		t.Fatal("com projeto, a sugestão some e o seletor mostra o projeto")
	}
}

// A Biblioteca do menu é a principal e não lista as de projeto; a de um
// projeto se chega pelo projeto e volta para ele.
func TestBibliotecaPrincipalSeparadaDasDeProjeto(t *testing.T) {
	s := servidorFluxo(t)
	s.UsarBiblioteca(t.TempDir())
	s.db.Exec(`INSERT INTO projeto(id, nome, descricao, cor, estado, criado_em, atualizado_em) VALUES (7,'Portal novo','','#2a55b8','ativo','x','x')`)
	b := chama(t, s, "GET", "/biblioteca", nil, false).Body.String()
	if strings.Contains(b, `href="/biblioteca?projeto=7"`) || strings.Contains(b, "Voltar ao projeto") {
		t.Fatal("a biblioteca principal não lista as bibliotecas de projeto")
	}
	p := chama(t, s, "GET", "/biblioteca?projeto=7", nil, false).Body.String()
	for _, quer := range []string{"Biblioteca do projeto Portal novo", `href="/projetos/7"`, "Voltar ao projeto"} {
		if !strings.Contains(p, quer) {
			t.Errorf("biblioteca do projeto sem %q", quer)
		}
	}
}

// O Mapa entrega o grafo (nós com nível) num atributo do SVG, sem <script>.
func TestMapaEntregaGrafo(t *testing.T) {
	s := servidorFluxo(t)
	s.db.Exec(`INSERT INTO projeto(id, nome, descricao, cor, estado, criado_em, atualizado_em) VALUES (1,'Portal','','#2a55b8','ativo','x','x'),(2,'Rede','','#22643e','ativo','x','x')`)
	b := chama(t, s, "GET", "/projetos?vista=mapa", nil, false).Body.String()
	if !strings.Contains(b, `id="grafo"`) || !strings.Contains(b, `data-grafo="{&#34;nos&#34;:[`) || !strings.Contains(b, "&#34;nivel&#34;") || !strings.Contains(b, "Ver em lista") {
		t.Fatalf("mapa sem o grafo: %s", b[strings.Index(b, "grafo-caixa"):][:400])
	}
}

// A aba Concluídos mostra a data da conclusão na capa.
func TestConcluidosMostramData(t *testing.T) {
	s := servidorFluxo(t)
	chama(t, s, "POST", "/projetos", url.Values{"nome": {"Portal velho"}, "cor": {"#2a55b8"}}, false)
	var id int64
	s.db.QueryRow(`SELECT id FROM projeto WHERE nome = 'Portal velho'`).Scan(&id)
	if err := projetos.Novo(s.db).ConcluirComDescarte(id, true); err != nil {
		t.Fatal(err)
	}
	b := chama(t, s, "GET", "/projetos?vista=concluidos", nil, false).Body.String()
	hoje := time.Now().In(dados.Local()).Format("02/01/2006")
	if !strings.Contains(b, "Concluído em "+hoje) {
		t.Fatalf("capa sem a data de conclusão")
	}
}
