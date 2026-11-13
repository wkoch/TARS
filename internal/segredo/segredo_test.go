package segredo

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestCofreExtensao(t *testing.T) {
	keyring.MockInit()
	if s, err := LerExtensao(); err != nil || s != "" {
		t.Fatalf("vazio = %q, %v", s, err)
	}
	if err := GuardarExtensao(""); err == nil {
		t.Fatal("guardar vazio deveria falhar")
	}
	if err := GuardarExtensao("abc123"); err != nil {
		t.Fatal(err)
	}
	s, err := LerExtensao()
	if err != nil || s != "abc123" {
		t.Fatalf("ler = %q, %v", s, err)
	}
	if Servico != "TARS" {
		t.Fatalf("serviço = %q", Servico)
	}
}

func TestCofre(t *testing.T) {
	keyring.MockInit()
	if s, err := LerImap(""); err != nil || s != "" {
		t.Fatalf("usuário vazio = %q, %v", s, err)
	}
	if _, err := LerImap("u"); err != nil {
		t.Fatal(err)
	}
	if err := GuardarImap("", "x"); err == nil {
		t.Fatal("guardar sem usuário deveria falhar")
	}
	if err := GuardarImap("u", "segredo"); err != nil {
		t.Fatal(err)
	}
	s, err := LerImap("u")
	if err != nil || s != "segredo" {
		t.Fatalf("ler = %q, %v", s, err)
	}
	if err := ApagarImap("u"); err != nil {
		t.Fatal(err)
	}
	if s, _ := LerImap("u"); s != "" {
		t.Fatalf("após apagar = %q", s)
	}
	if err := ApagarImap(""); err != nil {
		t.Fatal(err)
	}
	if err := ApagarImap("inexistente"); err != nil {
		t.Fatal(err)
	}
	if Servico != "TARS" {
		t.Fatalf("serviço = %q", Servico)
	}
}

func TestCofreErro(t *testing.T) {
	keyring.MockInitWithError(errors.New("simulado"))
	if _, err := LerImap("u"); err == nil {
		t.Fatal("erro do cofre deveria falhar")
	}
	if err := GuardarImap("u", "x"); err == nil {
		t.Fatal("erro do cofre deveria falhar")
	}
	if err := ApagarImap("u"); err == nil {
		t.Fatal("erro do cofre deveria falhar")
	}
	keyring.MockInit()
}
