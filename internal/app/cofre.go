package app

import (
	"sync"

	"github.com/zalando/go-keyring"
)

const cofre = "TARS v2"

// A sincronização de todas as contas e as solicitações HTTP compartilham
// o provedor global do cofre do sistema.
var acessoCofre sync.Mutex

func lerCofre(servico, chave string) (string, error) {
	acessoCofre.Lock()
	defer acessoCofre.Unlock()
	return keyring.Get(servico, chave)
}

func gravarCofre(servico, chave, valor string) error {
	acessoCofre.Lock()
	defer acessoCofre.Unlock()
	return keyring.Set(servico, chave, valor)
}
