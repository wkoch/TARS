package itens

import (
	"math"
	"strings"
	"testing"

	"tars/internal/dados"
)

func cfgPadrao() ConfigScore {
	return ConfigScore{
		Pesos:       map[string]float64{"prazo": 30, "solicitante": 25, "parado": 20, "tipo": 10, "sinal_ia": 15},
		Tipos:       map[string]float64{"assinatura": 1.0, "reuniao": 0.8, "chamado": 0.7, "protocolo": 0.6, "tarefa": 0.6, "email": 0.4, "nota": 0.3},
		ParadoCheio: 30,
	}
}

func TestCalcularTabela(t *testing.T) {
	hoje := "2026-11-11"
	movHoje := "2026-11-11T10:00:00Z"
	casos := []struct {
		nome                                 string
		tipo, prazo, sol, mov                string
		sols                                 []SolicitantePeso
		score                                float64
		txtPrazo, txtSol, txtParado, txtTipo string
	}{
		{"vencido", "email", "2026-11-08", "", movHoje, nil, 34, "venceu há 3 dias", "", "", "e-mail"},
		{"hoje", "email", "2026-11-11", "", movHoje, nil, 34, "vence hoje", "", "", "e-mail"},
		{"amanha", "email", "2026-11-12", "", movHoje, nil, 31, "vence amanhã", "", "", "e-mail"},
		{"3dias", "email", "2026-11-14", "", movHoje, nil, 25, "vence em 3 dias", "", "", "e-mail"},
		{"7dias", "email", "2026-11-18", "", movHoje, nil, 16, "vence em 7 dias", "", "", "e-mail"},
		{"longe", "email", "2026-12-20", "", movHoje, nil, 7, "vence em 39 dias", "", "", "e-mail"},
		{"semPrazo", "email", "", "", movHoje, nil, 4, "", "", "", "e-mail"},
		{"solicitante", "nota", "", "Chefe pediu", movHoje, []SolicitantePeso{{"chefe", 1.0}}, 28, "", "pedido de chefe", "", "nota"},
		{"solicitanteCase", "nota", "", "A DIRETORIA mandou", movHoje, []SolicitantePeso{{"diretoria", 0.8}}, 23, "", "pedido de diretoria", "", "nota"},
		{"semSolicitante", "nota", "", "alguém", movHoje, []SolicitantePeso{{"chefe", 1.0}}, 3, "", "", "", "nota"},
		{"parado15", "tarefa", "", "", "2026-10-27T10:00:00Z", nil, 16, "", "", "15 dias parado", "tarefa"},
		{"parado60", "tarefa", "", "", "2026-09-12T10:00:00Z", nil, 26, "", "", "60 dias parado", "tarefa"},
		{"assinatura", "assinatura", "", "", movHoje, nil, 10, "", "", "", "assinatura"},
		{"reuniao", "reuniao", "", "", movHoje, nil, 8, "", "", "", "reunião"},
		{"chamado", "chamado", "", "", movHoje, nil, 7, "", "", "", "chamado"},
		{"protocolo", "protocolo", "", "", movHoje, nil, 6, "", "", "", "protocolo"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			cfg := cfgPadrao()
			cfg.Solicitantes = c.sols
			score, d := Calcular(c.tipo, c.prazo, c.sol, c.mov, cfg, hoje)
			if math.Abs(score-c.score) > 0.05 {
				t.Errorf("score = %v, queria %v", score, c.score)
			}
			if d.Prazo.Txt != c.txtPrazo {
				t.Errorf("prazo.txt = %q, queria %q", d.Prazo.Txt, c.txtPrazo)
			}
			if d.Solicitante.Txt != c.txtSol {
				t.Errorf("solicitante.txt = %q, queria %q", d.Solicitante.Txt, c.txtSol)
			}
			if d.Parado.Txt != c.txtParado {
				t.Errorf("parado.txt = %q, queria %q", d.Parado.Txt, c.txtParado)
			}
			if d.Tipo.Txt != c.txtTipo {
				t.Errorf("tipo.txt = %q, queria %q", d.Tipo.Txt, c.txtTipo)
			}
		})
	}
}

func bancoTeste(t *testing.T) *Repositorio {
	t.Helper()
	db, err := dados.Abrir(t.TempDir() + "/teste.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return Novo(db)
}

func criarItemTeste(t *testing.T, r *Repositorio, tipo, estado string) int64 {
	t.Helper()
	res, err := r.db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES (?, 'manual', 'teste-' || random(), 'teste', ?, ?, ?, ?, ?)`,
		tipo, estado, dados.Agora(), dados.Agora(), dados.Agora(), dados.Agora())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func TestTransicoesPermitidas(t *testing.T) {
	permitidas := [][2]string{
		{"novo", "triado"}, {"novo", "aguardando"}, {"novo", "descartado"}, {"novo", "concluido"},
		{"triado", "no_foco"}, {"triado", "aguardando"}, {"triado", "descartado"}, {"triado", "concluido"},
		{"no_foco", "triado"}, {"no_foco", "concluido"},
		{"aguardando", "triado"}, {"aguardando", "concluido"}, {"aguardando", "descartado"},
		{"concluido", "triado"}, {"descartado", "triado"},
	}
	for _, p := range permitidas {
		r := bancoTeste(t)
		ate := ""
		if p[1] == "aguardando" {
			ate = "2099-01-01"
		}
		id := criarItemTeste(t, r, "email", p[0])
		if err := r.MudarEstado(id, p[1], "usuario", "{}", ate, "fulano"); err != nil {
			t.Errorf("%s → %s deveria passar: %v", p[0], p[1], err)
		}
		it, _ := r.Obter(id)
		if it.Estado != p[1] {
			t.Errorf("%s → %s: estado ficou %s", p[0], p[1], it.Estado)
		}
		var n int
		_ = r.db.QueryRow(`SELECT COUNT(*) FROM evento WHERE item_id = ? AND tipo = 'estado'`, id).Scan(&n)
		if n < 1 {
			t.Errorf("%s → %s: sem evento", p[0], p[1])
		}
	}
}

func TestTransicoesProibidas(t *testing.T) {
	proibidas := [][2]string{
		{"novo", "no_foco"}, {"triado", "novo"}, {"no_foco", "aguardando"},
		{"no_foco", "descartado"}, {"concluido", "concluido"}, {"descartado", "concluido"},
	}
	for _, p := range proibidas {
		r := bancoTeste(t)
		id := criarItemTeste(t, r, "email", p[0])
		if err := r.MudarEstado(id, p[1], "usuario", "{}", "", ""); err == nil {
			t.Errorf("%s → %s deveria falhar", p[0], p[1])
		} else if !strings.Contains(err.Error(), "transição inválida") {
			t.Errorf("%s → %s: erro errado: %v", p[0], p[1], err)
		}
		it, _ := r.Obter(id)
		if it.Estado != p[0] {
			t.Errorf("%s → %s: estado mudou para %s", p[0], p[1], it.Estado)
		}
		var n int
		_ = r.db.QueryRow(`SELECT COUNT(*) FROM evento WHERE item_id = ?`, id).Scan(&n)
		if n != 0 {
			t.Errorf("%s → %s: gravou %d eventos", p[0], p[1], n)
		}
	}
}

func TestAguardandoRegras(t *testing.T) {
	r := bancoTeste(t)
	id := criarItemTeste(t, r, "email", "novo")
	if err := r.MudarEstado(id, "aguardando", "usuario", "{}", "", ""); err == nil {
		t.Fatal("aguardar sem data deveria falhar")
	}
	if err := r.MudarEstado(id, "aguardando", "usuario", "{}", "2000-01-01", ""); err == nil {
		t.Fatal("aguardar com data passada deveria falhar")
	}
	if err := r.MudarEstado(id, "aguardando", "usuario", "{}", "2099-01-05", "Fulano"); err != nil {
		t.Fatal(err)
	}
	if err := r.MudarEstado(id, "triado", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	it, _ := r.Obter(id)
	if it.AguardandoAte != "" || it.AguardandoQuem != "" {
		t.Fatalf("sair de aguardando não limpou: %q %q", it.AguardandoAte, it.AguardandoQuem)
	}
	var d string
	_ = r.db.QueryRow(`SELECT dados FROM evento WHERE item_id = ? AND tipo = 'estado' ORDER BY id DESC LIMIT 1`, id).Scan(&d)
	if !strings.Contains(d, "2099-01-05") || !strings.Contains(d, "Fulano") {
		t.Fatalf("evento não guardou valores antigos: %s", d)
	}
}

func TestEncalhados(t *testing.T) {
	r := bancoTeste(t)
	if _, err := r.db.Exec(`INSERT INTO config(chave, valor) VALUES ('encalhado.dias','90') ON CONFLICT(chave) DO UPDATE SET valor='90'`); err != nil {
		t.Fatal(err)
	}
	res, err := r.db.Exec(`INSERT INTO item(tipo, fonte, chave_fonte, titulo, estado, entrou_em, ultimo_movimento, criado_em, atualizado_em)
		VALUES ('email','manual','enc-1','velho','triado','2020-01-01T00:00:00Z','2020-01-01T00:00:00Z',?,?)`, dados.Agora(), dados.Agora())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if err := r.RecalcularTodos(); err != nil {
		t.Fatal(err)
	}
	it, _ := r.Obter(id)
	if !it.Encalhado {
		t.Fatal("item com 91+ dias deveria encalhar")
	}
	if err := r.MudarEstado(id, "concluido", "usuario", "{}", "", ""); err != nil {
		t.Fatal(err)
	}
	it, _ = r.Obter(id)
	if it.Encalhado {
		t.Fatal("ao concluir deveria desencalhar")
	}
}
