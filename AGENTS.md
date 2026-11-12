# TARS — regras para quem escreve o código

TARS é um assistente pessoal de trabalho: um binário Go único, SQLite e interface HTMX, rodando no PC do usuário. Ele **lê e sugere**. Quem age é sempre o usuário.

## Antes de começar

- A ordem de serviço atual é `docs/spec-v0.1.md`. Siga a ordem de trabalho da seção 15, uma etapa por vez.
- Contexto: `docs/planta-fase1.html` (produto) e `docs/arquitetura.html` (peças).
- Quando a especificação não responder uma dúvida, **pare e pergunte**. Não invente regra de produto, campo, tela ou dependência.

## Regras que nunca podem ser quebradas

1. **O TARS nunca contata ninguém.** Proibido qualquer código que envie e-mail, mensagem ou notificação para fora do PC. Nada de `net/smtp`.
2. **IMAP só leitura.** Caixas abertas com `Select(..., ReadOnly: true)` (EXAMINE). Corpo sempre com `BODY.PEEK`. Proibidos `Store`, `Copy`, `Move`, `Expunge`, `Append`, `Create`, `Delete`, `Rename`, `Subscribe`.
3. **Só escuta em `127.0.0.1`** na v0.1.
4. **Senhas e chaves só no cofre do sistema** (`go-keyring`). Nunca no banco, em arquivo de configuração, em log ou na tela.
5. **Conteúdo de e-mail é texto não confiável.** Sempre escapado pelo `html/template`; nunca `template.HTML` com ele; corpo exibido em `<pre>`.
6. **Eventos só de acréscimo.** A tabela `evento` nunca recebe UPDATE nem DELETE.
7. **Nenhuma dependência nova** além das listadas na seção 2 da especificação.
8. **Funciona em Windows e Linux** com o mesmo código: `CGO_ENABLED=0`, caminhos com `filepath`, sem comandos de shell exceto abrir o navegador.

O teste `internal/invariantes_test.go` verifica as regras 1 a 3. Ele não pode ser desligado nem afrouxado.

## Comandos

```
go vet ./...
go test ./...
CGO_ENABLED=0 go build -o tars ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o tars.exe ./cmd/tars
```

Uma etapa só está pronta com os quatro passando.

## Estilo

- Nomes de domínio em português sem acento (`item`, `projeto`, `escolha`). Termos de Go no padrão da linguagem.
- Texto da interface em português, curto, com botões que dizem a ação.
- Sem ORM, sem framework web, sem build de frontend, sem CDN.
- Dados reais do usuário (nomes, e-mails, números de protocolo) nunca entram em `testdata/` nem em commits. Use dados inventados.
