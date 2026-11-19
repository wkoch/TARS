package web

// Folha do dia: dados para o componente _folha.html (spec seção 5).

import (
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"tars/internal/dados"
	"tars/internal/foco"
	"tars/internal/itens"
)

type Folha struct {
	Numero   string // "13" (sem zero à esquerda)
	Semana   string // "sexta-feira"
	MesAno   string // "Novembro de 2026"
	Nota     string // vazio quando não há feriado próximo
	Vermelha bool   // sábado, domingo ou feriado cadastrado
}

type LinhaFolha struct {
	EscolhaID    int64
	ItemID       int64
	Titulo       string
	Tipo         string
	Referencia   string
	Prazo        string // já formatado "dd/mm" ou "vence hoje" ou "venceu dd/mm"
	PrazoClasse  string // "hoje" | "vencido" | "perto" (até 2 dias úteis) | ""
	ProntoQuando string
	Feito        bool // Resultado == "feito"
	Resultado    string
}

var diasSemana = map[time.Weekday]string{
	time.Sunday: "domingo", time.Monday: "segunda-feira", time.Tuesday: "terça-feira",
	time.Wednesday: "quarta-feira", time.Thursday: "quinta-feira", time.Friday: "sexta-feira",
	time.Saturday: "sábado",
}

var diasSemanaMaiusc = map[time.Weekday]string{
	time.Sunday: "Domingo", time.Monday: "Segunda-feira", time.Tuesday: "Terça-feira",
	time.Wednesday: "Quarta-feira", time.Thursday: "Quinta-feira", time.Friday: "Sexta-feira",
	time.Saturday: "Sábado",
}

var meses = map[time.Month]string{
	time.January: "Janeiro", time.February: "Fevereiro", time.March: "Março",
	time.April: "Abril", time.May: "Maio", time.June: "Junho",
	time.July: "Julho", time.August: "Agosto", time.September: "Setembro",
	time.October: "Outubro", time.November: "Novembro", time.December: "Dezembro",
}

// montarFolha monta o cabeçalho da folha para data "2006-01-02".
func montarFolha(db *sql.DB, data string) Folha {
	t, err := time.Parse("2006-01-02", data)
	if err != nil {
		return Folha{Numero: data}
	}
	f := Folha{
		Numero: fmt.Sprint(t.Day()),
		Semana: diasSemana[t.Weekday()],
		MesAno: meses[t.Month()] + " de " + fmt.Sprint(t.Year()),
	}
	feriados, _ := dados.CarregarFeriados(db)
	f.Vermelha = t.Weekday() == time.Saturday || t.Weekday() == time.Sunday || feriados[data]
	limite := t.AddDate(0, 0, 7).Format("2006-01-02")
	var fdata, fnome string
	if err := db.QueryRow(`SELECT data, nome FROM feriado WHERE data > ? AND data <= ? ORDER BY data LIMIT 1`, data, limite).Scan(&fdata, &fnome); err == nil {
		ft, _ := time.Parse("2006-01-02", fdata)
		f.Nota = diasSemanaMaiusc[ft.Weekday()] + ", " + fmt.Sprint(ft.Day()) + ": " + fnome
	}
	return f
}

// notaPartes divide Nota em antes/dia/depois para o template escapar cada parte.
func (f Folha) NotaAntes() string {
	i := strings.Index(f.Nota, ", ")
	if i < 0 {
		return f.Nota
	}
	return f.Nota[:i+2]
}

func (f Folha) NotaDia() string {
	i := strings.Index(f.Nota, ", ")
	if i < 0 {
		return ""
	}
	resto := f.Nota[i+2:]
	if j := strings.Index(resto, ":"); j >= 0 {
		return resto[:j]
	}
	return resto
}

func (f Folha) NotaDepois() string {
	i := strings.Index(f.Nota, ", ")
	if i < 0 {
		return ""
	}
	resto := f.Nota[i+2:]
	if j := strings.Index(resto, ":"); j >= 0 {
		return resto[j:]
	}
	return ""
}

// escolhasDaFolha agrupa as linhas abertas primeiro e ordena cada grupo por score.
func (s *Servidor) escolhasDaFolha(data string) ([]foco.Escolha, error) {
	escolhas, err := foco.Novo(s.db).EscolhasDoDia(data)
	if err != nil {
		return nil, err
	}
	// Em empates, mantém a ordem da folha gravada no banco.
	sort.SliceStable(escolhas, func(i, j int) bool {
		a, b := escolhas[i], escolhas[j]
		if (a.Resultado == "") != (b.Resultado == "") {
			return a.Resultado == ""
		}
		return a.Score > b.Score
	})
	return escolhas, nil
}

// linhasFolha converte as escolhas do dia em linhas da folha.
func linhasFolha(db *sql.DB, escolhas []foco.Escolha) []LinhaFolha {
	rep := itens.Novo(db)
	feriados, _ := dados.CarregarFeriados(db)
	hoje := dados.Hoje()
	var out []LinhaFolha
	for _, e := range escolhas {
		l := LinhaFolha{
			EscolhaID: e.ID, ItemID: e.ItemID, Titulo: e.Titulo,
			Tipo: nomeTipoItem(e.Tipo), ProntoQuando: e.ProntoQuando,
			Feito: e.Resultado == "feito", Resultado: e.Resultado,
		}
		if it, err := rep.Obter(e.ItemID); err == nil {
			l.Referencia = it.Referencia
			l.Prazo, l.PrazoClasse = prazoFolha(it.Prazo, hoje, feriados)
		}
		out = append(out, l)
	}
	return out
}

// iconeTipoItem devolve o símbolo de icones.svg do tipo, pela chave ("reuniao") ou pelo nome ("reunião").
func iconeTipoItem(tipo string) string {
	switch tipo {
	case "email", "e-mail":
		return "email"
	case "chamado":
		return "workflow"
	case "protocolo":
		return "protocolo"
	case "assinatura":
		return "assinatura"
	case "reuniao", "reunião":
		return "reuniao"
	case "tarefa":
		return "tarefa"
	case "nota":
		return "nota"
	}
	return "documento"
}

func nomeTipoItem(tipo string) string {
	nomes := map[string]string{
		"email": "e-mail", "chamado": "chamado", "protocolo": "protocolo",
		"assinatura": "assinatura", "reuniao": "reunião", "tarefa": "tarefa", "nota": "nota",
	}
	if n, ok := nomes[tipo]; ok {
		return n
	}
	return tipo
}

// prazoFolha formata o prazo e classifica para a folha.
func prazoFolha(prazo, hoje string, feriados map[string]bool) (texto, classe string) {
	prazo = strings.TrimSpace(prazo)
	if prazo == "" {
		return "", ""
	}
	if len(prazo) >= 10 {
		prazo = prazo[:10]
	}
	if prazo == hoje {
		return "vence hoje", "hoje"
	}
	if prazo < hoje {
		t, err := time.Parse("2006-01-02", prazo)
		if err != nil {
			return prazo, "vencido"
		}
		return "venceu " + t.Format("02/01"), "vencido"
	}
	if dados.SomarDiasUteis(hoje, 2, feriados) >= prazo {
		t, err := time.Parse("2006-01-02", prazo)
		if err != nil {
			return prazo, "perto"
		}
		return t.Format("02/01"), "perto"
	}
	t, err := time.Parse("2006-01-02", prazo)
	if err != nil {
		return prazo, ""
	}
	return t.Format("02/01"), ""
}

func vazias(n int) []int {
	if n <= 0 {
		return nil
	}
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// cortesMagnitude devolve os scores de corte entre os itens abertos: os 10%
// de maior score, até 5 itens, ficam com magnitude 4 (o único ponto vermelho), os 20%
// seguintes com 3, os 30% seguintes com 2 e o resto com 1. Os cortes são
// relativos porque a escala do score muda com os fatores (prazo, IA, tipo);
// um corte fixo deixava a lista inteira vermelha.
type cortesMag [3]float64 // m4, m3, m2

func cortesMagnitude(db *sql.DB) cortesMag {
	var sc []float64
	rows, err := db.Query(`SELECT score FROM item WHERE estado IN ('novo','triado','no_foco','aguardando') ORDER BY score DESC`)
	if err != nil {
		return cortesMag{}
	}
	for rows.Next() {
		var v float64
		if rows.Scan(&v) == nil {
			sc = append(sc, v)
		}
	}
	rows.Close()
	return cortesDe(sc)
}

// cortesDe recebe scores em ordem decrescente.
func cortesDe(sc []float64) cortesMag {
	n := len(sc)
	if n == 0 {
		return cortesMag{}
	}
	at := func(frac float64) float64 {
		i := int(math.Ceil(frac*float64(n))) - 1
		if i < 0 {
			i = 0
		}
		if i >= n {
			i = n - 1
		}
		return sc[i]
	}
	// O vermelho é exceção: no máximo 5 itens, mesmo numa lista grande.
	i4 := int(math.Ceil(0.10*float64(n))) - 1
	if i4 > 4 {
		i4 = 4
	}
	if i4 < 0 {
		i4 = 0
	}
	return cortesMag{sc[i4], at(0.30), at(0.60)}
}

func magnitude(score float64, c cortesMag) int {
	switch {
	case c == cortesMag{}:
		return 1
	case score >= c[0]:
		return 4
	case score >= c[1]:
		return 3
	case score >= c[2]:
		return 2
	}
	return 1
}

// porqueTexto monta o motivo da posição: fatores com Txt, na ordem
// prazo, solicitante, parado, tipo, no formato "<Txt> +<pts>".
func porqueTexto(det itens.Detalhe) string {
	ordem := []itens.DetalheComp{det.Prazo, det.Solicitante, det.Parado, det.Tipo, det.SinalIA, det.Habito}
	partes := []string{}
	for _, c := range ordem {
		if c.Txt == "" {
			continue
		}
		if c.Pts < 0 {
			partes = append(partes, c.Txt+" −"+formatarPts(-c.Pts))
			continue
		}
		partes = append(partes, c.Txt+" +"+formatarPts(c.Pts))
	}
	return strings.Join(partes, " · ")
}

func formatarPts(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	return strings.Replace(s, ".", ",", 1)
}

// linhaFilaVisao embute LinhaFila e acrescenta os campos calculados da tela.
type linhaFilaVisao struct {
	itens.LinhaFila
	Magnitude   int
	PorqueTexto string
	PrazoTexto  string
	PrazoClasse string
	TipoNome    string
	ProjetoNome string
	ProjetoCor  string
	Sug         *sugVisao
}

func visaoLinha(db *sql.DB, l itens.LinhaFila, cortes cortesMag) linhaFilaVisao {
	feriados, _ := dados.CarregarFeriados(db)
	prazo, classe := prazoFolha(l.Prazo, dados.Hoje(), feriados)
	if l.Estado == "aguardando" {
		prazo, classe = "", ""
	}
	return linhaFilaVisao{
		LinhaFila: l, Magnitude: magnitude(l.Score, cortes),
		PorqueTexto: porqueTexto(l.Detalhe), PrazoTexto: prazo, PrazoClasse: classe,
		TipoNome: nomeTipoItem(l.Tipo),
	}
}

func visaoLinhas(db *sql.DB, lista []itens.LinhaFila) []linhaFilaVisao {
	out := make([]linhaFilaVisao, 0, len(lista))
	nomes := map[int64][2]string{}
	if rows, err := db.Query(`SELECT id, nome, cor FROM projeto`); err == nil {
		for rows.Next() {
			var id int64
			var n, c string
			if rows.Scan(&id, &n, &c) == nil {
				nomes[id] = [2]string{n, c}
			}
		}
		rows.Close()
	}
	ids := make([]int64, 0, len(lista))
	for _, l := range lista {
		ids = append(ids, l.ID)
	}
	sugs := sugestoesDe(db, ids)
	cortes := cortesMagnitude(db)
	for _, l := range lista {
		v := visaoLinha(db, l, cortes)
		v.Sug = sugs[l.ID]
		if l.ProjetoID != nil {
			v.ProjetoNome, v.ProjetoCor = nomes[*l.ProjetoID][0], nomes[*l.ProjetoID][1]
		}
		out = append(out, v)
	}
	return out
}
