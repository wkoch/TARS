// Package conecta consulta e organiza eventos pela coleção CalDAV do Conecta.
package conecta

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

type Agenda struct{ URL, Login, Senha string }

type Evento struct {
	UID         string    `json:"-"`
	Recorrencia string    `json:"-"`
	Organizacao string    `json:"organizacao,omitempty"`
	Titulo      string    `json:"titulo"`
	Inicio      time.Time `json:"inicio"`
	Fim         time.Time `json:"fim"`
	DiaInteiro  bool      `json:"diaInteiro"`
}

func ValidarColecao(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host != "conecta.pr.gov.br" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || !strings.Contains(u.Path, "/dav/") || !strings.Contains(u.Path, "/Calendar/") {
		return "", errors.New("Copie a URL CalDAV do calendário no Conecta Webmail.")
	}
	u.Scheme = "https"
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
		if u.RawPath != "" {
			u.RawPath += "/"
		}
	}
	return u.String(), nil
}

var transporte = &http.Client{
	Timeout: 18 * time.Second,
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 2 || r.URL.Scheme != via[0].URL.Scheme || r.URL.Host != via[0].URL.Host || r.Method != via[0].Method {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

func (a Agenda) requisitar(ctx context.Context, metodo, alvo, tipo string, corpo io.Reader, headers map[string]string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, metodo, alvo, corpo)
	if err != nil {
		return nil, err
	}
	r.SetBasicAuth(a.Login, a.Senha)
	if tipo != "" {
		r.Header.Set("Content-Type", tipo)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	return transporte.Do(r)
}

const momentoDAV = "20060102T150405Z"

func (a Agenda) Buscar(ctx context.Context, inicio, fim time.Time) ([]Evento, error) {
	query := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
<D:prop><C:calendar-data><C:expand start="%s" end="%s"/></C:calendar-data></D:prop>
<C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VEVENT"><C:time-range start="%s" end="%s"/></C:comp-filter></C:comp-filter></C:filter>
</C:calendar-query>`, inicio.UTC().Format(momentoDAV), fim.UTC().Format(momentoDAV), inicio.UTC().Format(momentoDAV), fim.UTC().Format(momentoDAV))
	resp, err := a.requisitar(ctx, "REPORT", a.URL, "application/xml; charset=utf-8", strings.NewReader(query), map[string]string{"Depth": "1"})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("CalDAV REPORT: %d", resp.StatusCode)
	}
	return lerEventos(io.LimitReader(resp.Body, 5<<20), inicio, fim)
}

func lerEventos(r io.Reader, inicio, fim time.Time) ([]Evento, error) {
	var ms struct {
		Respostas []struct {
			Props []struct {
				Status string `xml:"status"`
				Dados  string `xml:"prop>calendar-data"`
			} `xml:"propstat"`
		} `xml:"response"`
	}
	if err := xml.NewDecoder(r).Decode(&ms); err != nil {
		return nil, err
	}
	result := []Evento{}
	for _, res := range ms.Respostas {
		for _, p := range res.Props {
			if !strings.Contains(p.Status, " 200 ") || strings.TrimSpace(p.Dados) == "" {
				continue
			}
			cal, err := ical.NewDecoder(strings.NewReader(p.Dados)).Decode()
			if err != nil {
				return nil, err
			}
			for _, c := range cal.Events() {
				t, err := c.DateTimeStart(inicio.Location())
				if err != nil {
					return nil, err
				}
				f, err := c.DateTimeEnd(inicio.Location())
				if err != nil {
					return nil, err
				}
				if !t.Before(fim) || f.Before(inicio) {
					continue
				}
				status, _ := c.Status()
				if status == ical.EventCancelled {
					continue
				}
				titulo, _ := c.Props.Text(ical.PropSummary)
				if titulo == "" {
					titulo = "Evento sem título"
				}
				all := c.Props.Get(ical.PropDateTimeStart)
				uid, _ := c.Props.Text(ical.PropUID)
				recorrencia := ""
				if inst := c.Props.Get(ical.PropRecurrenceID); inst != nil {
					recorrencia = inst.Value
				}
				result = append(result, Evento{UID: uid, Recorrencia: recorrencia, Titulo: titulo, Inicio: t, Fim: f, DiaInteiro: all != nil && all.ValueType() == ical.ValueDate})
			}
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Inicio.Before(result[j].Inicio) })
	return result, nil
}

func (a Agenda) Criar(ctx context.Context, uid, titulo, organizador string, inicio, fim time.Time, participantes []string) error {
	op, err := a.requisitar(ctx, http.MethodOptions, a.URL, "", nil, nil)
	if err != nil {
		return err
	}
	op.Body.Close()
	if op.StatusCode < 200 || op.StatusCode >= 300 || !strings.Contains(strings.Join(op.Header.Values("DAV"), ","), "calendar-auto-schedule") {
		return errors.New("O Conecta não anunciou o envio de convites pelo CalDAV.")
	}
	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropProductID, "-//TARS//Agenda da equipe//PT")
	cal.Props.SetText(ical.PropVersion, "2.0")
	evento := ical.NewEvent()
	evento.Props.SetText(ical.PropUID, uid+"@tars")
	evento.Props.SetText(ical.PropSummary, titulo)
	evento.Props.SetDateTime(ical.PropDateTimeStamp, time.Now().UTC())
	evento.Props.SetDateTime(ical.PropDateTimeStart, inicio.UTC())
	evento.Props.SetDateTime(ical.PropDateTimeEnd, fim.UTC())
	org := ical.NewProp(ical.PropOrganizer)
	org.Value = "mailto:" + organizador
	evento.Props.Set(org)
	for _, email := range participantes {
		if strings.EqualFold(email, organizador) {
			continue
		}
		p := ical.NewProp(ical.PropAttendee)
		p.Value = "mailto:" + email
		p.Params.Set("RSVP", "TRUE")
		evento.Props.Add(p)
	}
	cal.Children = append(cal.Children, evento.Component)
	var corpo bytes.Buffer
	if err := ical.NewEncoder(&corpo).Encode(cal); err != nil {
		return err
	}
	res, err := a.requisitar(ctx, http.MethodPut, a.URL+uid+".ics", "text/calendar; charset=utf-8", &corpo, map[string]string{"If-None-Match": "*"})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 201, 204, 412:
		// O mesmo ID representa o mesmo rascunho em uma retentativa.
		return nil
	default:
		return fmt.Errorf("CalDAV PUT: %d", res.StatusCode)
	}
}
