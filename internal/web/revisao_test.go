package web

import (
	"github.com/PuerkitoBio/goquery"
	"net/http"
	"net/url"
	"strings"
	"tars/internal/dados"
	"testing"
)

func TestAuditoriaEditarPromptPreservaRecorrencia(t *testing.T) {
	s := servidorIA(t, func(r *http.Request) *http.Response { t.Fatal("não deveria chamar IA"); return nil })
	inicial := url.Values{"nome": {"Resumo"}, "texto": {"Texto inicial"}, "quando": {"mes"}, "dia_mes": {"15"}, "hora": {"17:45"}, "contexto": {"nenhum"}, "ativo": {"true"}}
	if w := chama(t, s, "POST", "/ia/prompts", inicial, false); w.Code != 303 {
		t.Fatalf("criar: %d %s", w.Code, w.Body.String())
	}
	var antes string
	if err := s.db.QueryRow(`SELECT recorrencia FROM prompt WHERE id=1`).Scan(&antes); err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "GET", "/ia/prompts?editar=1", nil, false)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(w.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{}
	doc.Find(`form[action="/ia/prompts"]`).First().Find(`input[name],textarea[name],select[name]`).Each(func(_ int, el *goquery.Selection) {
		nome, _ := el.Attr("name")
		if el.Is("textarea") {
			form.Add(nome, el.Text())
			return
		}
		if el.Is("select") {
			opcao := el.Find("option[selected]").First()
			if opcao.Length() == 0 {
				opcao = el.Find("option").First()
			}
			valor, _ := opcao.Attr("value")
			form.Add(nome, valor)
			return
		}
		tipo, _ := el.Attr("type")
		if tipo == "checkbox" || tipo == "radio" {
			if _, ok := el.Attr("checked"); !ok {
				return
			}
		}
		valor, _ := el.Attr("value")
		form.Add(nome, valor)
	})
	form.Set("texto", "Somente o texto foi alterado")
	if w := chama(t, s, "POST", "/ia/prompts", form, false); w.Code != 303 {
		t.Fatalf("editar: %d %s", w.Code, w.Body.String())
	}
	var depois string
	if err := s.db.QueryRow(`SELECT recorrencia FROM prompt WHERE id=1`).Scan(&depois); err != nil {
		t.Fatal(err)
	}
	t.Logf("antes=%q depois=%q campos do formulário: quando=%q hora=%q dias=%v", antes, depois, form.Get("quando"), form.Get("hora"), form["dia_semana"])
	if depois != antes {
		t.Errorf("editar só o texto alterou a agenda")
	}
}

func TestEditarPromptPreservaProjetoMesmoPausado(t *testing.T) {
	s := servidorFluxo(t)
	if _, err := s.db.Exec(`INSERT INTO projeto(nome,descricao,cor,estado,criado_em,atualizado_em) VALUES ('Projeto sintético','','#2a55b8','pausado','x','x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO prompt(nome,texto,recorrencia,contexto,criado_em,atualizado_em) VALUES ('Resumo','Texto','45 17 15 * *','projeto:1','x','x')`); err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "GET", "/ia/prompts?editar=1", nil, false)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(w.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := doc.Find(`select[name=contexto_projeto] option[selected]`).Attr("value"); v != "1" {
		t.Fatal("contexto perdido", v)
	}
}

func TestPrazoCitadoNaTriagemSoMudaAposAceite(t *testing.T) {
	s := servidorFluxo(t)
	ids := criarItens(t, s, 1, "chamado")
	if _, err := s.db.Exec(`INSERT INTO sugestao(item_id,criada_em,modelo,prazo,prazo_trecho) VALUES (?,?,'modelo-de-teste','2026-11-20','até sexta-feira')`, ids[0], dados.Agora()); err != nil {
		t.Fatal(err)
	}
	w := chama(t, s, "GET", "/triagem?aba=fila", nil, false)
	if !strings.Contains(w.Body.String(), "Aceitar prazo") || !strings.Contains(w.Body.String(), "até sexta-feira") {
		t.Fatal("prazo e citação ausentes da triagem")
	}
	w = chama(t, s, "POST", "/item/"+ids[0]+"/sugestao/prazo", nil, true)
	if w.Code != 200 || w.Header().Get("HX-Redirect") != "/item/"+ids[0] {
		t.Fatal(w.Code, w.Header())
	}
	var prazo string
	s.db.QueryRow(`SELECT prazo FROM item WHERE id=?`, ids[0]).Scan(&prazo)
	if prazo != "2026-11-20" {
		t.Fatal(prazo)
	}
}
