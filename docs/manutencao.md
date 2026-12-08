# Manutenção do TARS v2

## Decisões

| Área | Implementação |
| --- | --- |
| Executável | `cmd/tars` inicia o HTTP em loopback. A pasta de dados fica fora da árvore do projeto. `web/embed.go` embute a compilação do Vite. `extensao/` embute e publica o leitor ao iniciar o binário. |
| Interface | Svelte 5 com Vite e Lucide, fonte Atkinson Next local, componentes em HTML nativo, CSS e um gráfico de barras. Tema segue o sistema. O build é a única etapa que usa Node. |
| Domínio | `internal/paineltrabalho` concentra SQL, foco, delegações e agregação. O limite é aplicado dentro da transação. Uma delegação aberta por item é garantida por índice único parcial. |
| Integrações | `internal/app` coordena HTTP, sincronização e cofre. `internal/ticktick` fala MCP por Streamable HTTP. Leitores do eProtocolo e Workflow são reaproveitados com os testes e amostras sintéticas. O IMAP reaproveita a conexão TLS e abre a INBOX em modo somente leitura. |
| Identidade | O TickTick usa a ID remota. O eProtocolo usa o número do protocolo ou o identificador do trâmite de assinatura. O Workflow usa IID. O Conecta usa login, pasta, UIDVALIDITY e UID. |

## Regras que ajudam a diagnosticar a fila

- O relógio de ordenação do TickTick é a última modificação ou criação disponível no MCP. A data de recebimento é a referência para IMAP. Nos protocolos e chamados, vale a data extraída e, quando ela falta, a primeira captura. Ao registrar o retorno de uma delegação, a atividade volta à fila com a data do retorno. Vencimento serve de desempate quando as datas são iguais.
- Urgências explícitas aparecem em ordem da marcação mais recente. Foco fixado persiste ao reiniciar, e as três vagas são contínuas. A interface apresenta sugestões para vagas livres, que passam a ocupar o foco ao serem fixadas. O gráfico conta atividades pela data que hoje determina a posição na fila e conclusões registradas no TARS.
- Listas completas e sem divergência podem retirar itens ausentes. Capturas parciais apenas acrescentam ou atualizam os itens observados. Cada escopo do eProtocolo mantém sua própria associação. O sistema desconsidera reenvios e evita que uma página antiga substitua uma visão completa mais nova.
- A sincronização do TickTick substitui a visão dos projetos e das tarefas em aberto após as duas consultas terem sucesso. Um item institucional mantém seu vínculo e sua presença de origem. Criação e conclusão usam ferramentas MCP por ação explícita. Diante de resposta incerta de uma criação, sincronize antes de repetir para conferir se a tarefa foi criada.
- O foco, os motivos e o histórico de delegações ficam no banco local. Quando o usuário converte uma entrada institucional em tarefa, o formulário permite revisar o título e começa com a descrição vazia. A delegação acompanha o combinado localmente.

## Modo equipe

- `internal/app/equipe.go` mantém contas, hashes de verificadores e sessões em `equipe.db`. As credenciais das fontes ficam no cofre da instalação por identificador estável de conta. Cada usuário tem um banco de trabalho próprio. O administrador inicial usa o banco pessoal da instalação.
- `internal/app/chefia.go` controla leitura autorizada, filtros e rascunhos. A menção restringe os registros antes de buscar e chamar o modelo. Rascunhos expiram em 15 minutos e são vinculados à conta. Aplicar uma prioridade é uma transação no banco da pessoa. O calendário usa um UID estável por rascunho.
- `internal/openrouter` fixa Auto Router, exige ZDR, bloqueia coleta para treinamento e desativa cache de respostas. `internal/app/consumo_ia.go` aplica limites em transação, atribui o gasto à conta que fez a consulta e registra somente metadados de cobrança. O limite local usa uma reserva estimada por chamada e o teto de preços enviado ao provedor. Gastos realizados fora do TARS não entram nessa conta. A cobrança confirmada é preservada mesmo se superar a reserva.
- `internal/conecta` aceita apenas links de coleção da Agenda do Conecta. A leitura usa REPORT com intervalo de datas. A escrita usa PUT condicional, precedido pela verificação da capacidade de enviar convites. Valide a autenticação e a entrega no calendário real antes de divulgar o fluxo de reuniões.
- Rotas de chefia e de administração têm papéis independentes. O proxy termina o HTTPS e preserva o Host externo. Sessões usam cookies restritos à origem e o modo equipe exige conta inclusive no próprio computador. [Configurar o modo equipe](equipe.md)

## Verificar e publicar

```sh
make check
make build
make windows
```

Verifique o painel em modo de demonstração no navegador desktop. O ambiente de teste de cada integração deve usar credencial própria e dados fictícios. Os testes da extensão verificam a fila e o contrato com o backend. Os arquivos da extensão são atualizados ao iniciar o TARS. Recarregue a extensão no navegador depois de trocar o binário. Atualize o manifesto apenas quando houver alterações distribuídas no leitor.

### Testes e cobertura

`make check` executa `make cobertura`. A meta é de **85% de instruções Go**, com instrumentação de todos os pacotes do projeto, e **85% de linhas, ramos e funções** no JavaScript da extensão. O relatório Go fica em `dist/cobertura-go.out` e pode ser aberto com `go tool cover -html=dist/cobertura-go.out`. O CI bloqueia resultados abaixo da meta.

As suítes verificam isolamento entre contas, revogação e pareamento, reservas de IA concorrentes e conciliação, rollback na sincronização, histórico e retorno de delegações, leitura IMAP de metadados, CalDAV e regressões dos parsers. As respostas dos provedores são simuladas com dados fictícios. O CI também roda testes concorrentes com o detector de corridas e testes no Chromium desktop.

Para repetir os testes desktop localmente, instale o Chromium de testes com `npm --prefix frontend exec -- playwright install chromium` depois de compilar uma vez, e rode `make test-desktop`. Eles passam pelo binário e pela interface real, cobrindo fechamento de diálogo, delegação, convite e edição de limites. A cobertura de instruções Go é uma métrica própria. Os testes desktop verificam os fluxos da interface Svelte.

Mudanças de schema futuras precisam de migrações sequenciais e transacionais via `PRAGMA user_version`. Preserve estabilidade das referências externas e do contrato da extensão. Faça o backup do banco com o processo encerrado. Mantenha amostras reais fora do repositório.

## Próximas decisões

1. Validar o primeiro sincronismo autenticado do executável no ambiente do usuário e registrar o contrato observado no TickTick, Conecta e Workflow. O acesso ao Workflow usa o endereço que a extensão anterior já conhecia.
2. Definir a janela de retenção da caixa de entrada e a reconciliação de capturas paginadas com o uso real. A versão inicial consulta até 200 e-mails por sincronização e mantém as entradas já observadas.
3. Se houver necessidade de trazer dados anteriores, especificar um importador de referências e delegações do banco legado, com conferência e descarte explícito de itens duplicados. Abra a versão legada em outra instalação para consultar seu histórico.
