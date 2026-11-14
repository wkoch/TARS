package segredo

import (
	"fmt"

	"github.com/zalando/go-keyring"
)

const Servico = "TARS"

func chaveImap(usuario string) string {
	return "imap:" + usuario
}

func LerImap(usuario string) (string, error) {
	if usuario == "" {
		return "", nil
	}
	senha, err := keyring.Get(Servico, chaveImap(usuario))
	if err == keyring.ErrNotFound {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ler senha do cofre: %w", err)
	}
	return senha, nil
}

func GuardarImap(usuario, senha string) error {
	if usuario == "" {
		return fmt.Errorf("usuário vazio")
	}
	if err := keyring.Set(Servico, chaveImap(usuario), senha); err != nil {
		return fmt.Errorf("guardar senha no cofre: %w", err)
	}
	return nil
}

func ApagarImap(usuario string) error {
	if usuario == "" {
		return nil
	}
	if err := keyring.Delete(Servico, chaveImap(usuario)); err != nil && err != keyring.ErrNotFound {
		return fmt.Errorf("apagar senha do cofre: %w", err)
	}
	return nil
}

// GuardarExtensao grava o token da extensão no cofre (serviço TARS, usuário "extensao").
func GuardarExtensao(token string) error {
	if token == "" {
		return fmt.Errorf("token vazio")
	}
	if err := keyring.Set(Servico, "extensao", token); err != nil {
		return fmt.Errorf("guardar token no cofre: %w", err)
	}
	return nil
}

// LerExtensao lê o token da extensão do cofre. Vazio = nunca gerado.
func LerExtensao() (string, error) {
	token, err := keyring.Get(Servico, "extensao")
	if err == keyring.ErrNotFound {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ler token do cofre: %w", err)
	}
	return token, nil
}

// GuardarOpenRouter grava a chave do OpenRouter no cofre (serviço TARS, usuário "openrouter").
func GuardarOpenRouter(chave string) error {
	if chave == "" {
		return fmt.Errorf("chave vazia")
	}
	if err := keyring.Set(Servico, "openrouter", chave); err != nil {
		return fmt.Errorf("guardar chave no cofre: %w", err)
	}
	return nil
}

// LerOpenRouter lê a chave do cofre. Vazio = nunca guardada.
func LerOpenRouter() (string, error) {
	chave, err := keyring.Get(Servico, "openrouter")
	if err == keyring.ErrNotFound {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ler chave do cofre: %w", err)
	}
	return chave, nil
}
