# Evidências de validação do TARS

18 de novembro de 2026. Base `0f7d4ca`, tag `v0.6.7`, com as alterações locais presentes no início da auditoria e as correções identificadas no [backlog](BACKLOG.csv). Os ensaios usaram bancos, pastas temporárias, documentos e credenciais de teste fictícios.

## Verificações do projeto

Ambiente Linux amd64, Go 1.27.4 e Node.js 24.22.1. O módulo declara Go 1.26.0 e a CI está configurada para Go 1.26.x e Node 24 em Ubuntu e Windows. A árvore contém 31 pacotes Go.

| Verificação | Resultado local |
| --- | --- |
| `go vet ./...` | Aprovado. |
| `go test -count=1 ./...` | Incompleto. O ambiente recusou a abertura de sockets TCP, inclusive em loopback. Foram afetados `cmd/tars`, `internal/atualizacao`, `internal/fonte/imap` e `internal/painel`. O mesmo impedimento foi observado na árvore inicial. |
| `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$saida/tars" ./cmd/tars` | Aprovado. A opção `-versao` do binário gerado mostrou `TARS v0.6.7`. |
| `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o "$saida/tars.exe" ./cmd/tars` | Aprovado por compilação cruzada. A execução nativa em Windows continua pendente. |
| `go mod verify` | Todos os módulos do cache conferiram. A consulta de vulnerabilidades é uma verificação separada. |
| Testes Go com os oito casos de TCP filtrados | **541 testes de primeiro nível e 92 subtestes aprovados**, sem falha. Oito outros testes de integração, já opcionais no projeto, foram pulados por dependerem de configuração de IA ou memória com provedor real. |
| Cobertura Go na execução filtrada | **71,7% das instruções** no perfil agregado. O percentual se refere a essa execução. |
| Detector de corridas Go na execução filtrada | Aprovado. Duas regressões da primeira etapa passaram com 15 repetições cada. Cinco ensaios da continuação passaram com 12 repetições cada. |
| JavaScript embarcado e extensão | **16 testes aprovados**, incluindo teclado, opção ativa e foco na paleta. A CI inclui o teste da paleta nos dois sistemas. |
| Análise de alcance Go | Com testes incluídos, quatro funções do projeto foram identificadas antes da limpeza em ambos os sistemas. Após a limpeza, o analisador concluiu sem apontamentos em Linux/amd64 e Windows/amd64. |
| `govulncheck` 1.9.0 | A consulta a `vuln.go.dev` falhou na resolução de nome. O estado atual das vulnerabilidades conhecidas permanece pendente. |
| Chromium | O navegador terminou ao inicializar o sandbox com `Operation not permitted`. A execução usou handlers HTTP, templates e JavaScript com DOM simulado. Foco visual, contraste e leitura assistiva ainda requerem ensaio interativo. |

Os oito casos de TCP continuam habilitados na suíte e na CI. O primeiro teste de atualização com `httptest.NewServer` encerra o processo de testes desse pacote quando o socket é recusado. Os quatro casos de atualização também foram executados separadamente, e os quatro encontraram a mesma recusa.

## Cobertura por área

As contagens somam os 541 testes Go de primeiro nível aprovados. Um teste de um pacote pode exercitar outro, como ocorre com a montagem das URIs SQLite e com os templates embarcados. Os 92 subtestes são contabilizados à parte.

| Área e pacotes | Aprovados | Exemplos do que foi conferido |
| --- | ---: | --- |
| Inicialização, CLI, demonstração e invariantes (`cmd/tars`, `cmd/tars-demo`, `internal`, `demonstracao`) | 29 | Posse da pasta em dois processos e após queda, comandos sem credencial, demonstração importável, ausência de envio de mensagens, restrições de IMAP, endereços de escuta e desfazer para a pasta de origem. |
| Identidade e painel (`acesso`, `segredo`, `painel`) | 16 | Primeiro cadastro, expiração e revogação persistente da sessão, erros do cofre, conexão de leitura do painel e ausência de conteúdo sigiloso nas suas páginas. |
| Persistência, atualização e portabilidade (`dados`, `sqliteuri`, `transferencia`, `atualizacao`, `arquivolocal`) | 43 | Publicação sem sobrescrita, prévias abandonadas, migrações e arquivos, esquema de importação, retenção, checkpoint, recuperação de troca interrompida, validação de download e reserva do executável anterior. |
| Captura e reconciliação (`captura`, `conciliador`, `fonte/eprotocolo`, `fonte/imap`, `fonte/workflow`) | 102 | Fila e relógio da captura, reabertura de protocolo, prazos manuais, leitores de páginas fictícias, limites de mensagens e operações IMAP por clique. |
| Organização do trabalho (`agendador`, `cron`, `foco`, `itens`, `projetos`, `faxina`, `rotulo`) | 57 | Agendamento, horário de silêncio, fechamento do dia, delegação e desfazer, progresso de projetos e eventos de descarte. |
| Documentos e memória (`biblioteca`, `conversor`, `memoria`) | 58 | Versões, busca, recuperação de exclusão, limite de saída do PDF e reversão conjunta de extração e marcador de progresso. |
| Assistente e prompts (`ia`, `prompts`) | 65 | Ferramentas permitidas, proposta de escrita dependente de aprovação, custos após falha, resposta interrompida, reserva da agenda e histórico da nota. |
| Interface Go e recursos embarcados (`internal/web`, `web`) | 171 | Rotas públicas e privadas, navegação restaurada, validação dos formulários, cookies, integração da Biblioteca e confirmações em mais de uma aba. Os 16 testes JavaScript são contabilizados à parte. |

## Comandos para repetir

Executar na raiz da árvore. Os filtros abaixo servem para reproduzir a medição local em ambiente com a mesma restrição. Para qualificar uma versão, executar também os comandos integrais em uma máquina que permita loopback.

```sh
saida=$(mktemp -d)
go vet ./...
go test -count=1 ./...
go mod verify
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$saida/tars" ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o "$saida/tars.exe" ./cmd/tars
node --experimental-test-coverage --test extensao/*_test.cjs web/*_test.cjs
node --test --test-isolation=none extensao/*_test.cjs web/*_test.cjs
```

```sh
tcp='^(TestInicializacaoHTTPeEncerramentoSemServicosExternos|TestPortaOcupadaNaoAbreBancoNemRecuperaPlanos|TestVerificaEInstalaComHashConferido|TestNaoInstalaComHashErradoOuSemHash|TestHashEmArquivoSeparado|TestSemVersaoNovaRascunhoEDev|TestClienteRealContraMemserver|TestPainelAplicarLigaEDesliga)$'
go test -count=1 -json -skip "$tcp" -coverprofile="$saida/cobertura.out" ./... > "$saida/testes.jsonl"
go tool cover -func="$saida/cobertura.out" | tail -1
go test -race -count=1 -skip "$tcp" ./...
go test -count=15 -run '^(TestInstalacoesSimultaneasPreservamExecutavelAnterior|TestAgendaReservaAntesDeChamarIA)$' ./internal/atualizacao ./internal/prompts
```

Para consultar a base atual em um ambiente conectado, a CI usa `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...`. A análise de alcance usou a ferramenta `golang.org/x/tools/cmd/deadcode` v0.52.0 fora do módulo do TARS.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 deadcode -test ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 deadcode -test ./...
```

As quatro remoções apontadas nos dois alvos foram `biblioteca.(*Repositorio).Listar`, `prompts.criarNota`, `web.resumoAba` e `web.latin1ParaUTF8`. O alcance parte dos comandos e dos testes conhecidos. O utilitário de ordenação usado apenas por testes e as referências da antiga interação na paleta foram conferidos separadamente.

## Atualização a partir de dados da v0.6.7

Um checkout separado da tag produziu um ZIP com 291 itens, 8 projetos, 32 dias, 198 escolhas, 23 e-mails fictícios, 8 documentos, 12 versões, 4 prompts, 225 chamadas registradas e 4 planos. O teste da árvore atual fez a prévia, confirmou a restauração, aplicou-a em uma pasta nova e reexportou a instalação. Conferiu todas as contagens do manifesto e os tamanhos e hashes dos arquivos da Biblioteca. O arquivo SQLite é recriado no processo de exportação.

Após criar a senha da instalação restaurada, o teste abriu Hoje, Triagem, Fila, Projetos, Delegados, Faxina, Biblioteca, Dados, Prompts, Benchmark e Memória. Em Hoje, seguiu o encaminhamento previsto para o fechamento de dia pendente. Os onze destinos retornaram sucesso.

```sh
ensaio=$(mktemp -d)
mkdir "$ensaio/legado"
git archive v0.6.7 cmd internal web go.mod go.sum | tar -x -C "$ensaio/legado"
(cd "$ensaio/legado" && go run ./cmd/tars-demo -data 2026-11-17 -saida "$ensaio/demo-v067.zip")
TARS_DEMO_TESTE_ZIP="$ensaio/demo-v067.zip" go test -count=1 -run '^TestPaginasComDemonstracaoRestaurada$' ./internal/web
```

## Interrupção e concorrência na continuação

| Achado | Ensaio local e observação |
| --- | --- |
| A18-15 · Atualizador | Subprocessos terminaram após escrever o temporário e após criar a reserva. O mesmo caminho ainda abria a versão anterior. Uma nova tentativa publicou a versão nova. Um segundo ensaio abriu uma cópia real do binário de teste, substituiu-a em uso, iniciou outro processo pelo mesmo caminho e comparou os bytes do novo e da reserva. Com o limite de gravação do subprocesso reduzido a 512 bytes, a escrita retornou erro e preservou o original. A trava por executável protege a reserva quando duas pastas de dados usam a mesma instalação. |
| A18-16 · ZIP | Durante a gravação pausada, a listagem permaneceu vazia e a limpeza preservou o escritor vivo. O download do temporário foi recusado. Uma gravação que perdeu a disputa pelo nome preservou os bytes já existentes. Um subprocesso terminou no meio da gravação. O rascunho ficou fora da listagem e foi removido pela rotina usada na abertura. A regressão de publicação usa também um caminho com mais de 260 caracteres. |
| A18-17 · Prévias | Dois tokens de teste permitiram distinguir sessões ativas, encerradas e vencidas. O teste protegeu a pendência confirmada, o diário e o ZIP original. Uma prévia legada recente sobreviveu à abertura, e uma legada de 30 dias expirou. Uma extração em curso sobreviveu à limpeza periódica e foi recolhida na próxima abertura. Uma pasta com conteúdo alheio permaneceu no disco. O teste HTTP conferiu o vínculo da prévia com quem fez o upload. |
| A18-18 · Instância | Um subprocesso abriu a instalação pelo mesmo código usado após a reserva da porta. Outro processo recebeu a recusa antes de ler o diário. Outra pasta e a CLI de avaliação funcionaram com o primeiro servidor em uso. O encerramento forçado liberou a pasta. O caso HTTP com duas portas livres foi integrado ao teste de ciclo e depende de TCP local. |

```sh
go test -count=1 -run '^Test(InterrupcaoEntreReservaEPublicacao|TrocaComExecutavelEmUso|FalhaDeEscritaPreservaExecutavel|ReservaDiferentePreservaOsDoisArquivos|OutroPublicadorProtegeReservaCompartilhada)$' ./internal/atualizacao
go test -count=1 -run '^Test(ZIPDisponivelSomenteDepoisDeConcluido|ZIPFalhaOuDisputaPreservaCopiaDoDono|LimparZIPInterrompidoAposQuedaDoProcesso|LimpezaPreservaPreviaValidaEPendenciaConfirmada|LimpezaDeExtracaoEmCursoSoNaProximaAbertura)$' ./internal/transferencia
go test -count=1 -run '^Test(InstalacaoExclusivaEntreProcessos|CLIProtegeDadosDuranteAbertura|InicializacaoHTTPeEncerramentoSemServicosExternos)$' ./cmd/tars
```

A falha de escrita por limite do processo foi ensaiada em Linux. A interrupção dos processos preserva o cache do sistema operacional. Uma perda de energia do computador e o comportamento físico de um volume cheio exigem ensaios próprios. Uma interrupção pode deixar um temporário do atualizador ao lado do binário. O nome de entrada continua disponível.

## Ensaios dirigidos e alcance

| Ensaio | Observação |
| --- | --- |
| Caminho real do SQLite | Antes da correção, ao pedir `Trabalho #1/tars.db`, o SQLite abriu `Trabalho ` no diretório pai. O arquivo pedido tinha zero bytes. Após a correção, a conexão e a do painel identificam o arquivo esperado e o backup usa a mesma origem. Se um banco TARS legado ocupa o caminho alternativo, a nova abertura preserva os arquivos e informa o conflito. |
| Restauração com WAL ocupado | Um leitor manteve uma transação aberta enquanto outra conexão confirmou uma escrita. O checkpoint indicou ocupação. A restauração recusou a troca e o valor gravado permaneceu disponível. |
| Aprovação, agenda e falhas de persistência | Testes com falha de gravação verificaram ausência de chamada ao provedor antes da reserva confirmada e rollback da nota e do evento quando o vínculo com a execução falha. O ensaio concorrente verificou que dois ciclos reservam uma única ocorrência. |
| Erros de autenticação e de IA | Um erro na consulta das credenciais devolveu HTTP 503. Uma resposta de erro remota deixou apenas o diagnóstico local. Uma leitura incompleta do provedor gerou falha mesmo quando os bytes recebidos já formavam um JSON válido. |
| Busca na Biblioteca | `BenchmarkBuscar500Documentos` procurou em 500 documentos fictícios e conferiu 30 resultados. Três medições deram 885.790, 869.291 e 803.181 ns/op, com 16.048 B/op e 303 alocações/op, em Linux amd64, Intel Core Ultra 5 245KF. Não foi definido um limiar contratual de desempenho. |

Para repetir a medição de busca, usar `go test -run '^$' -bench '^BenchmarkBuscar500Documentos$' -benchmem -count=3 ./internal/biblioteca`.

A execução nativa em Windows do atualizador com o executável em uso, da disputa pela pasta e da publicação de ZIP continua pendente. O executável e os binários de teste de atualização, transferência e inicialização compilaram para Windows amd64. Também permanecem pendentes o cenário HTTP com portas reais, a consulta atual à base de vulnerabilidades, restaurações próximas de 64 GiB, a revisão visual com tecnologia assistiva e as integrações reais com cofre, IMAP, OpenRouter, eProtocolo e Workflow. [Relatório](RELATORIO.md) · [Backlog](BACKLOG.csv)
