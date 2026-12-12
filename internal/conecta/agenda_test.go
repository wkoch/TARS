package conecta

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAgendaCalDAV(t *testing.T) {
	hoje := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	const dados = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//EXEMPLO//PT\r\nBEGIN:VEVENT\r\nUID:exemplo\r\nDTSTAMP:20261207T120000Z\r\nDTSTART:20261207T150000Z\r\nDTEND:20261207T160000Z\r\nSUMMARY:Revisão de teste\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	pub := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "teste" || p != "senha-de-teste" {
			t.Error("credenciais de teste")
			w.WriteHeader(401)
			return
		}
		switch r.Method {
		case "REPORT":
			if r.Header.Get("Depth") != "1" {
				t.Error("profundidade do REPORT")
			}
			w.WriteHeader(207)
			fmt.Fprintf(w, `<D:multistatus xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:response><D:propstat><D:prop><C:calendar-data><![CDATA[%s]]></C:calendar-data></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`, dados)
		case "OPTIONS":
			w.Header().Set("DAV", "calendar-access, calendar-auto-schedule")
			w.WriteHeader(200)
		case "PUT":
			if r.Header.Get("If-None-Match") != "*" || r.URL.Path != "/colecao/uid-teste.ics" {
				t.Error("PUT não idempotente")
			}
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), "mailto:participante@example.test") || !strings.Contains(string(b), "DTSTART:20261207T150000Z") {
				t.Error("participante ou início ausente")
			}
			pub++
			if pub > 1 {
				w.WriteHeader(412)
			} else {
				w.WriteHeader(201)
			}
		default:
			w.WriteHeader(405)
		}
	}))
	defer s.Close()
	a := Agenda{URL: s.URL + "/colecao/", Login: "teste", Senha: "senha-de-teste"}
	eventos, err := a.Buscar(context.Background(), hoje, hoje.AddDate(0, 0, 1))
	if err != nil || len(eventos) != 1 || eventos[0].Titulo != "Revisão de teste" {
		t.Fatalf("agenda: %+v %v", eventos, err)
	}
	for range 2 {
		if err := a.Criar(context.Background(), "uid-teste", "Reunião", "chefe@example.test", hoje.Add(15*time.Hour), hoje.Add(16*time.Hour), []string{"participante@example.test"}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestURLCalDAVInstitucional(t *testing.T) {
	if _, err := ValidarColecao("https://conecta.pr.gov.br.falso.test/SOGo/dav/teste/Calendar/personal"); err == nil {
		t.Fatal("aceitou host não institucional")
	}
	got, err := ValidarColecao("http://conecta.pr.gov.br/SOGo/dav/teste/Calendar/personal")
	if err != nil || got != "https://conecta.pr.gov.br/SOGo/dav/teste/Calendar/personal/" {
		t.Fatalf("url: %s %v", got, err)
	}
}

func TestAgendaRecusaCriarSemAgendamentoEIgnoraCancelados(t *testing.T) {
	put := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "OPTIONS":
			w.Header().Set("DAV", "calendar-access")
			w.WriteHeader(200)
		case "PUT":
			put = true
			w.WriteHeader(201)
		case "REPORT":
			w.WriteHeader(403)
		}
	}))
	defer s.Close()
	a := Agenda{URL: s.URL + "/", Login: "ficticio", Senha: "ficticia"}
	inicio := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if err := a.Criar(context.Background(), "teste", "Reunião fictícia", "org@example.test", inicio, inicio.Add(time.Hour), []string{"pessoa@example.test"}); err == nil || put {
		t.Fatalf("evento exige suporte a convites: %v", err)
	}
	if _, err := a.Buscar(context.Background(), inicio, inicio.AddDate(0, 0, 1)); err == nil {
		t.Fatal("REPORT recusado devolveu sucesso")
	}
	evento := func(id, status, start, end, titulo string) string {
		return "BEGIN:VEVENT\r\nUID:" + id + "\r\nDTSTAMP:20261207T000000Z\r\nDTSTART;VALUE=DATE:" + start + "\r\nDTEND;VALUE=DATE:" + end + "\r\nSTATUS:" + status + "\r\n" + titulo + "END:VEVENT\r\n"
	}
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//EXEMPLO//PT\r\n" +
		evento("cancelado", "CANCELLED", "20261207", "20261208", "SUMMARY:Cancelado\r\n") +
		evento("fora", "CONFIRMED", "20261210", "20261211", "SUMMARY:Fora do período\r\n") +
		evento("valido", "CONFIRMED", "20261207", "20261208", "") + "END:VCALENDAR\r\n"
	xml := fmt.Sprintf(`<D:multistatus xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
		<D:response><D:propstat><D:prop/><D:status>HTTP/1.1 403 Forbidden</D:status></D:propstat>
		<D:propstat><D:prop><C:calendar-data><![CDATA[%s]]></C:calendar-data></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`, ics)
	lista, err := lerEventos(strings.NewReader(xml), inicio, inicio.AddDate(0, 0, 1))
	if err != nil || len(lista) != 1 || !lista[0].DiaInteiro || lista[0].Titulo != "Evento sem título" {
		t.Fatalf("filtragem da agenda: %+v %v", lista, err)
	}
	if _, err := lerEventos(strings.NewReader("<incompleto"), inicio, inicio.Add(time.Hour)); err == nil {
		t.Fatal("relatório malformado aceito")
	}
}
