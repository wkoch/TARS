// Package cron entende as recorrências dos prompts agendados: cron de 5 campos
// (minuto hora dia-do-mês mês dia-da-semana) e "uma vez" (@uma AAAA-MM-DDThh:mm).
// Tudo no fuso de São Paulo, sem dependência nova.
package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var fuso = func() *time.Location {
	if l, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return l
	}
	return time.FixedZone("BRT", -3*3600)
}()

type campo struct {
	permitidos map[int]bool
	curinga    bool // "*" (ou "*/n" sem restringir: tratado como restrito só quando há passo)
}

type agenda struct {
	min, hora, dom, mes, dow campo
	uma                      time.Time
	ehUma                    bool
}

func parseCampo(txt string, min, max int, nome string) (campo, error) {
	c := campo{permitidos: map[int]bool{}}
	if txt == "*" {
		c.curinga = true
		for i := min; i <= max; i++ {
			c.permitidos[i] = true
		}
		return c, nil
	}
	for _, parte := range strings.Split(txt, ",") {
		passo := 1
		corpo := parte
		if i := strings.Index(parte, "/"); i >= 0 {
			n, err := strconv.Atoi(parte[i+1:])
			if err != nil || n < 1 {
				return c, fmt.Errorf("%s: passo inválido em %q", nome, parte)
			}
			passo, corpo = n, parte[:i]
		}
		ini, fim := min, max
		switch {
		case corpo == "*":
		case strings.Contains(corpo, "-"):
			p := strings.SplitN(corpo, "-", 2)
			a, err1 := strconv.Atoi(p[0])
			b, err2 := strconv.Atoi(p[1])
			if err1 != nil || err2 != nil {
				return c, fmt.Errorf("%s: intervalo inválido %q", nome, parte)
			}
			ini, fim = a, b
		default:
			a, err := strconv.Atoi(corpo)
			if err != nil {
				return c, fmt.Errorf("%s: valor inválido %q", nome, parte)
			}
			ini, fim = a, a
			if passo > 1 {
				fim = max
			}
		}
		if ini < min || fim > max || ini > fim {
			return c, fmt.Errorf("%s: fora do intervalo %d a %d (%q)", nome, min, max, parte)
		}
		for i := ini; i <= fim; i += passo {
			c.permitidos[i] = true
		}
	}
	return c, nil
}

func parse(expr string) (*agenda, error) {
	expr = strings.TrimSpace(expr)
	if strings.HasPrefix(expr, "@uma") {
		t, err := time.ParseInLocation("2006-01-02T15:04", strings.TrimSpace(strings.TrimPrefix(expr, "@uma")), fuso)
		if err != nil {
			return nil, fmt.Errorf("use @uma AAAA-MM-DDThh:mm")
		}
		return &agenda{uma: t, ehUma: true}, nil
	}
	f := strings.Fields(expr)
	if len(f) != 5 {
		return nil, fmt.Errorf("a recorrência precisa de 5 campos (minuto hora dia mês dia-da-semana)")
	}
	var a agenda
	var err error
	if a.min, err = parseCampo(f[0], 0, 59, "minuto"); err != nil {
		return nil, err
	}
	if a.hora, err = parseCampo(f[1], 0, 23, "hora"); err != nil {
		return nil, err
	}
	if a.dom, err = parseCampo(f[2], 1, 31, "dia do mês"); err != nil {
		return nil, err
	}
	if a.mes, err = parseCampo(f[3], 1, 12, "mês"); err != nil {
		return nil, err
	}
	if a.dow, err = parseCampo(f[4], 0, 6, "dia da semana"); err != nil {
		return nil, err
	}
	return &a, nil
}

// Validar diz se a expressão é aceita.
func Validar(expr string) error {
	_, err := parse(expr)
	return err
}

func (a *agenda) diaCasa(t time.Time) bool {
	domOK := a.dom.permitidos[t.Day()]
	dowOK := a.dow.permitidos[int(t.Weekday())]
	// Regra clássica: com os dois restritos, vale qualquer um.
	if !a.dom.curinga && !a.dow.curinga {
		return domOK || dowOK
	}
	return domOK && dowOK
}

// Proxima devolve a primeira execução estritamente depois de "depois".
func Proxima(expr string, depois time.Time) (time.Time, error) {
	a, err := parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	if a.ehUma {
		if !a.uma.After(depois) {
			return time.Time{}, fmt.Errorf("data já passou")
		}
		return a.uma, nil
	}
	t := depois.In(fuso).Truncate(time.Minute).Add(time.Minute)
	limite := t.AddDate(8, 0, 0)
	for t.Before(limite) {
		switch {
		case !a.mes.permitidos[int(t.Month())]:
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, fuso)
		case !a.diaCasa(t):
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, fuso)
		case !a.hora.permitidos[t.Hour()]:
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, fuso)
		case !a.min.permitidos[t.Minute()]:
			t = t.Add(time.Minute)
		default:
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("nenhuma execução nos próximos 8 anos")
}

var nomesDia = []string{"domingo", "segunda", "terça", "quarta", "quinta", "sexta", "sábado"}

func hhmm(a *agenda) (string, bool) {
	if len(a.min.permitidos) != 1 || len(a.hora.permitidos) != 1 || a.min.curinga || a.hora.curinga {
		return "", false
	}
	var h, m int
	for k := range a.hora.permitidos {
		h = k
	}
	for k := range a.min.permitidos {
		m = k
	}
	return fmt.Sprintf("%02d:%02d", h, m), true
}

func lista(nomes []string) string {
	switch len(nomes) {
	case 0:
		return ""
	case 1:
		return nomes[0]
	}
	return strings.Join(nomes[:len(nomes)-1], ", ") + " e " + nomes[len(nomes)-1]
}

// Descrever devolve a recorrência em português; no caso avançado, a própria expressão.
func Descrever(expr string) string {
	a, err := parse(expr)
	if err != nil {
		return expr
	}
	if a.ehUma {
		return "Uma vez em " + a.uma.Format("02/01/2006") + " às " + a.uma.Format("15:04")
	}
	h, ok := hhmm(a)
	if !ok || !a.mes.curinga {
		return strings.TrimSpace(expr)
	}
	todosMes := a.dom.curinga
	todosSem := a.dow.curinga
	switch {
	case todosMes && todosSem:
		return "Todo dia às " + h
	case todosMes && !todosSem:
		var dias []int
		for d := 0; d <= 6; d++ {
			if a.dow.permitidos[d] {
				dias = append(dias, d)
			}
		}
		if len(dias) == 5 && a.dow.permitidos[1] && a.dow.permitidos[5] && !a.dow.permitidos[0] && !a.dow.permitidos[6] {
			return "Dias úteis às " + h
		}
		var nomes []string
		for _, d := range dias {
			nomes = append(nomes, nomesDia[d])
		}
		pre := "Toda "
		if len(dias) > 1 {
			pre = "Toda "
		}
		return pre + lista(nomes) + " às " + h
	case !todosMes && todosSem && len(a.dom.permitidos) == 1:
		for d := range a.dom.permitidos {
			return fmt.Sprintf("Todo mês no dia %d às %s", d, h)
		}
	}
	return strings.TrimSpace(expr)
}
