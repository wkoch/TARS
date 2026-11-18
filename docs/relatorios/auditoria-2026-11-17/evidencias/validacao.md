# Registro de validação

Resultados obtidos nesta auditoria, sobre as alterações locais. Os arquivos de saída preservados nesta pasta complementam este registro.

| Verificação | Resultado | Alcance |
| --- | --- | --- |
| `go vet ./...` | Passou (exit 0) | Análise estática Go |
| `go test ./...` | Passou (exit 0) | Suíte padrão, sem tag de pendências nem integrações reais opt-in |
| `go test -race` nos pacotes listados no relatório | Passou (exit 0) | 11 pacotes, em duas execuções |
| `node --test extensao/*_test.cjs` | Passou (exit 0) | Suíte existente da extensão |
| `node --check web/static/tars.js` | Passou (exit 0) | Sintaxe JavaScript |
| `go mod verify` | Passou (exit 0) | Módulos locais conferidos |
| `CGO_ENABLED=0 go build ... ./cmd/tars` | Passou (exit 0) | Linux amd64 |
| `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ... ./cmd/tars` | Passou (exit 0) | Cross-build Windows amd64, sem execução em Windows |
| `govulncheck ./...` | Passou (exit 0): No vulnerabilities found. | Scanner 1.9.0, Go 1.27.4; ver ambiente.txt |
| `git diff --check` | Passou (exit 0) | Alterações de arquivos já rastreados |
| Reproduções Go com tag `auditoria_pendencias` | Falha esperada (exit 1) | F02, F03, F04 e F08 ainda abertos |
| Reprodução Node desta auditoria | Falha esperada (exit 1) | F05 ainda aberto |
| Browser Chromium/Playwright | Não executou | Restrição de socket no lançamento; nenhuma validação visual declarada |

A presença de testes verdes não apaga as pendências reproduzidas. Os dois grupos de testes são identificados separadamente e nenhum teste preexistente foi desabilitado.

## Correções para a v0.6.8

O commit `ec4078d` trata os 19 achados do backlog. As regressões Go que estavam
atrás de `auditoria_pendencias` entraram na suíte padrão. Os casos da fila e da
quarentena são exercitados pela suíte Node da extensão.

| Verificação | Resultado |
| --- | --- |
| `go vet ./...` e `go mod verify` | Aprovados |
| `go test -race -count=1` | 27 pacotes aprovados na execução com oito testes de socket excluídos localmente |
| `go test ./...` sem exclusões | O ambiente bloqueou a abertura de sockets nos testes existentes do servidor, atualizador, IMAP e painel |
| Extensão | 15 testes Node aprovados, incluindo reabertura do worker, fila antiga e falhas temporárias |
| Builds para Linux e Windows amd64, sem CGO | Aprovados com Go 1.27.4. O executável Linux informou `v0.6.8` |
| Atualização de dados da v0.6.7 | Aprovada com banco e arquivos fictícios criados pelo código da tag v0.6.7. A senha anterior abriu nova sessão, o projeto e o backup anterior foram preservados e o documento marcado para exclusão foi recuperado com o conteúdo intacto |
| Browser e scanner remoto | Chromium foi interrompido pelo ambiente. O scanner não conseguiu acessar a rede. O teste de teclado foi limitado à semântica do botão renderizado e à verificação de sintaxe do JavaScript |

Os oito casos que precisam de socket são mantidos na CI: `TestInicializacaoHTTPeEncerramentoSemServicosExternos`,
`TestPortaOcupadaNaoAbreBancoNemRecuperaPlanos`, `TestVerificaEInstalaComHashConferido`,
`TestNaoInstalaComHashErradoOuSemHash`, `TestHashEmArquivoSeparado`,
`TestSemVersaoNovaRascunhoEDev`, `TestClienteRealContraMemserver` e
`TestPainelAplicarLigaEDesliga`.

O prazo de leitura do corpo é de dois minutos para formulários comuns e de 24
horas para importação, com até 60 segundos contínuos de espera por dados.
A escrita tem prazo próprio para acomodar chamadas de IA e backups. Os testes
de upload exercitam expiração durante multipart, limpeza de temporários e um
envio legítimo. O ensaio integral com upload de 64 GiB e execução em Windows
depende de ambiente próprio.

O push foi impedido pela falha de resolução de `github.com`. A publicação fica
condicionada à suíte integral e à validação dos binários antes da distribuição.
