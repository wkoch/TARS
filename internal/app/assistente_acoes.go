package app

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"tars/internal/paineltrabalho"
)

type acaoAssistente struct {
	Titulo, Caminho, Campos string
}

var acoesAssistente = map[string]acaoAssistente{
	"criar_tarefa":     {"Criar tarefa", "/api/tarefas", "titulo descricao? projeto? secao? prazo? prioridade? urgente? pedido? vincular?"},
	"editar_tarefa":    {"Editar tarefa", "/api/tarefas/{item}", "titulo descricao? projeto? secao? prazo? prioridade?"},
	"concluir":         {"Concluir atividade", "/api/itens/{item}/concluir", ""},
	"reabrir":          {"Reabrir tarefa", "/api/tarefas/{item}/reabrir", ""},
	"lixeira":          {"Mover para a lixeira ou restaurar", "/api/tarefas/{item}/lixeira", "remover"},
	"subtarefa":        {"Salvar ou remover subtarefa", "/api/tarefas/{item}/subtarefas", "id? titulo? concluida? remover?"},
	"criar_projeto":    {"Criar projeto", "/api/projetos", "nome descricao? cor?"},
	"editar_projeto":   {"Editar projeto", "/api/projetos/{projeto}", "nome descricao? cor?"},
	"arquivar_projeto": {"Arquivar ou reativar projeto", "/api/projetos/{projeto}/arquivo", "arquivar"},
	"criar_secao":      {"Criar seção", "/api/projetos/{projeto}/secoes", "nome"},
	"editar_secao":     {"Editar seção", "/api/projetos/{projeto}/secoes/{secao}", "nome"},
	"remover_secao":    {"Remover seção", "/api/projetos/{projeto}/secoes/{secao}/remover", ""},
	"foco":             {"Alterar foco", "/api/itens/{item}/foco", "foco pedido?"},
	"delegar":          {"Registrar delegação", "/api/itens/{item}/delegar", "pessoa? destinatario? motivo previsto"},
	"retorno":          {"Registrar retorno", "/api/delegacoes/{delegacao}/retorno", "resultado"},
	"reagendar":        {"Reagendar retorno", "/api/delegacoes/{delegacao}/reagendar", "previsto motivo"},
	"nota":             {"Registrar no histórico", "/api/itens/{item}/notas", "tipo texto finalizar?"},
	"triagem":          {"Classificar e-mail no TARS", "/api/itens/{item}/triagem", "classe"},
	"sincronizar":      {"Sincronizar o Conecta", "/api/sync/conecta", ""},
	"criar_evento":     {"Criar evento no Conecta", "/api/agenda/eventos", "titulo inicio minutos emails?"},
}

type campoProposta struct {
	Nome  string `json:"nome"`
	Valor string `json:"valor"`
}

type propostaPessoal struct {
	ID     string          `json:"id"`
	Titulo string          `json:"titulo"`
	Campos []campoProposta `json:"campos"`
	rota   string
	corpo  []byte
	expira time.Time
}

type comandoAssistente struct {
	Acao string                     `json:"acao"`
	Args map[string]json.RawMessage `json:"argumentos"`
}

func (a *App) propor(c comandoAssistente, p paineltrabalho.Painel, registros []paineltrabalho.Registro) *propostaPessoal {
	m, ok := acoesAssistente[c.Acao]
	if !ok {
		return nil
	}
	agora := time.Now()
	n := 0
	a.propostas.Range(func(chave, valor any) bool {
		if valor.(propostaPessoal).expira.Before(agora) {
			a.propostas.Delete(chave)
		} else {
			n++
		}
		return true
	})
	if n >= 40 {
		return nil
	}
	d := propostaPessoal{ID: rand.Text(), Titulo: m.Titulo, rota: m.Caminho, expira: agora.Add(10 * time.Minute)}
	usados := 0
	body := make(map[string]json.RawMessage)

	// Para editar uma tarefa, parte do registro atual e muda só os campos pedidos.
	campos := strings.Fields(m.Campos)
	for _, tipo := range []string{"projeto", "secao", "item", "delegacao"} {
		chave := "{" + tipo + "}"
		if !strings.Contains(d.rota, chave) {
			continue
		}
		id, nome, existe := alvoAssistente(tipo, c.Args[tipo], p, registros)
		if !existe {
			return nil
		}
		d.rota = strings.Replace(d.rota, chave, url.PathEscape(id), 1)
		d.Campos = append(d.Campos, campoProposta{tipo, nome})
		usados++
		if c.Acao == "editar_tarefa" {
			i := slices.IndexFunc(registros, func(r paineltrabalho.Registro) bool { return strconv.FormatInt(r.ID, 10) == id })
			t := registros[i]
			if !t.Tarefa {
				return nil
			}
			for k, v := range map[string]any{"titulo": t.Titulo, "descricao": t.Detalhe, "projeto": t.Projeto, "secao": t.Secao, "prazo": t.Prazo, "prioridade": t.Prioridade} {
				body[k], _ = json.Marshal(v)
			}
			campos = strings.Fields("titulo? descricao? projeto? secao? prazo? prioridade?")
		}
	}
	for _, campo := range campos {
		nome := strings.TrimSuffix(campo, "?")
		// A rota usa o projeto de destino como alvo apenas nas operações sobre projetos e seções.
		v, ok := c.Args[nome]
		if !ok {
			if nome == campo {
				return nil
			}
			continue
		}
		exibicao, valido := valorProposta(v)
		if !valido {
			return nil
		}
		if nome == "projeto" && exibicao != "" {
			_, projetoNome, existe := alvoAssistente("projeto", v, p, registros)
			if !existe {
				return nil
			}
			exibicao = projetoNome
		}
		if nome == "secao" && exibicao != "0" {
			_, secaoNome, existe := alvoAssistente("secao", v, p, registros)
			if !existe {
				return nil
			}
			exibicao = secaoNome
		}
		if nome == "vincular" && exibicao != "0" {
			_, titulo, existe := alvoAssistente("item", v, p, registros)
			if !existe {
				return nil
			}
			exibicao = titulo
		}
		d.Campos = append(d.Campos, campoProposta{nome, exibicao})
		body[nome] = v
		usados++
	}
	if usados != len(c.Args) {
		return nil
	}
	if c.Acao == "editar_tarefa" && c.Args["projeto"] != nil && c.Args["secao"] == nil {
		body["secao"] = json.RawMessage("0")
	}
	d.corpo, _ = json.Marshal(body)
	a.propostas.Store(d.ID, d)
	return &d
}

func valorProposta(v json.RawMessage) (string, bool) {
	var dado any
	if len(v) > 16384 || json.Unmarshal(v, &dado) != nil {
		return "", false
	}
	switch atual := dado.(type) {
	case string:
		return atual, true
	case bool:
		if atual {
			return "Sim", true
		}
		return "Não", true
	case float64:
		return string(v), true
	case []any:
		var textos []string
		for _, parte := range atual {
			t, ok := parte.(string)
			if !ok {
				return "", false
			}
			textos = append(textos, t)
		}
		return strings.Join(textos, ", "), true
	default:
		return "", false
	}
}

func alvoAssistente(tipo string, v json.RawMessage, p paineltrabalho.Painel, registros []paineltrabalho.Registro) (string, string, bool) {
	if tipo == "projeto" {
		var id string
		if json.Unmarshal(v, &id) == nil {
			for _, pr := range p.Projetos {
				if pr.ID == id {
					return id, pr.Nome, true
				}
			}
		}
		return "", "", false
	}
	var id int64
	if json.Unmarshal(v, &id) != nil || id <= 0 {
		return "", "", false
	}
	chave := strconv.FormatInt(id, 10)
	switch tipo {
	case "item":
		for _, r := range registros {
			if r.ID == id {
				return chave, r.Titulo, true
			}
		}
	case "secao":
		for _, s := range p.Secoes {
			if s.ID == id {
				return chave, s.Nome, true
			}
		}
	case "delegacao":
		for _, d := range p.Delegacoes {
			if d.ID == id && d.Retornou == 0 {
				return chave, d.Item.Titulo + " · " + d.Pessoa, true
			}
		}
	}
	return "", "", false
}

func (a *App) aplicarProposta(mux *http.ServeMux, w http.ResponseWriter, r *http.Request) {
	var f struct{ ID string }
	if !lerJSON(w, r, &f, 4096) {
		return
	}
	valor, ok := a.propostas.LoadAndDelete(f.ID)
	if !ok || time.Now().After(valor.(propostaPessoal).expira) {
		falha(w, 422, "A proposta expirou ou já foi aplicada. Peça uma nova no chat.")
		return
	}
	d := valor.(propostaPessoal)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, d.rota, bytes.NewReader(d.corpo))
	if err != nil {
		responder(w, err)
		return
	}
	req.Host = r.Host
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(w, req)
}
