# Manutenção do TARS v2

## Decisões

| Área | Implementação |
| --- | --- |
| Executável | `cmd/tars` inicia o HTTP em loopback. A pasta de dados fica fora da árvore do projeto. `web/embed.go` embute a compilação do Vite. `extensao/` embute e publica o leitor ao iniciar o binário. |
| Interface | Svelte 5 com Vite e Lucide, fonte Atkinson Next local, componentes em HTML nativo, CSS e um gráfico de barras. Tema segue o sistema. O build é a única etapa que usa Node. |
| Domínio | `internal/paineltrabalho` concentra SQL, foco, delegações e agregação. O limite é aplicado dentro da transação. Uma delegação aberta por item é garantida por índice único parcial. |
| Integrações | `internal/app` coordena HTTP, sincronização e cofre. Leitores do eProtocolo e Workflow são reaproveitados com os testes e amostras sintéticas. O IMAP abre a INBOX em modo somente leitura e usa BODY.PEEK limitado a 16 KiB por mensagem. O banco guarda até 2.500 caracteres de texto tratado, além dos sinais de triagem. |
| Identidade | Tarefas locais são identificadas pela chave do item no SQLite. As tarefas criadas a partir de entradas institucionais usam a mesma chave da entrada. O eProtocolo usa o número do protocolo ou o identificador do trâmite de assinatura. O Workflow usa IID. O Conecta usa login, pasta, UIDVALIDITY e UID. |

## Regras que ajudam a diagnosticar a fila

- A ordem das tarefas locais usa a última criação, edição ou reabertura. A data de recebimento é a referência para IMAP. Nos protocolos e chamados, vale a data extraída e, quando ela falta, a primeira captura. Ao registrar o retorno de uma delegação, a atividade volta à fila com a data do retorno. Na fila, vencimento desempata datas iguais. No foco sugerido, prazo urgente, prioridade e sinais de e-mail acrescentam um peso limitado à recência.
- Urgências explícitas aparecem em ordem da marcação mais recente. Foco fixado persiste ao reiniciar, e as três vagas são contínuas. A interface apresenta sugestões para vagas livres, que passam a ocupar o foco ao serem fixadas. O gráfico conta atividades pela data que hoje determina a posição na fila e conclusões registradas no TARS.
- Listas completas e sem divergência podem retirar itens ausentes. Capturas parciais apenas acrescentam ou atualizam os itens observados. Cada escopo do eProtocolo mantém sua própria associação. O sistema desconsidera reenvios e evita que uma página antiga substitua uma visão completa mais nova.
- Título, descrição e prazo editados pela pessoa ficam em campos próprios da tarefa. A recaptura institucional preserva esses campos e o vínculo. Arquivar um projeto ou remover uma tarefa libera o foco. Tarefas concluídas podem ser reabertas, e tarefas removidas continuam no banco para restauração e histórico.
- O foco, os motivos e o histórico de delegações ficam no banco local. Quando o usuário converte uma entrada institucional em tarefa, o formulário permite revisar o título e começa com a descrição vazia. A delegação acompanha o combinado localmente.

## Migração das tarefas da v2.0.0

O esquema 2 é aplicado em uma transação ao abrir cada banco de trabalho. A migração reaproveita os IDs locais, os projetos sincronizados, os vínculos com capturas e os registros de foco e delegação. Tarefas que já tinham sido concluídas permanecem concluídas. Tarefas que haviam saído da última lista do TickTick vão para a lixeira quando estavam sem conclusão, sem foco e sem delegação aberta. Vínculos para projetos ausentes passam para a caixa de entrada.

A migração usa a cópia que já estava salva no TARS. Dados que nunca chegaram ao banco, inclusive conclusões feitas fora do TARS, exigem recuperação na origem. O aplicativo atual trabalha com o SQLite e pode ser usado imediatamente por novas contas. Se uma chave antiga do TickTick ainda estiver ativa, ela pode ser revogada na conta que a emitiu.

## Histórico, triagem e assistente

O esquema 3 acrescenta `notas_atividade` e `correio_triagem` em uma transação. Notas têm tipos de nota livre, serviço parcial e conclusão. Concluir junto com uma nota usa a mesma transação da gravação do histórico. A sincronização preserva a classificação manual de cada e-mail.

A triagem local examina destinatário direto, cópia, menções e sinais de envio em massa. A consulta de IA para triagem usa metadados de até dez e-mails e propõe classificações locais. O histórico e a prévia em texto podem ser consultados no chat pessoal para explicar as atividades selecionadas. O TARS guarda a prévia e as notas no banco próprio da conta.

`internal/app/assistente_acoes.go` restringe propostas às rotas pessoais listadas no catálogo. Cada proposta tem validade de dez minutos e uso único. Confirmar reutiliza a operação HTTP original e as validações do TARS. O retorno do modelo é interpretado como dados. As chamadas da chefia e do chat pessoal passam pela mesma reserva de orçamento e continuam sujeitas a ZDR.

## Organização automática e anexos

O esquema 4 cria `organizacao_vinculos` e `organizacao_historico` sem alterar os IDs das atividades. O organizador roda por conta, começa no primeiro ciclo periódico após a inicialização e processa até oito entradas a cada 15 minutos. O botão **Organizar agora** usa o mesmo fluxo. A análise respeita a reserva de custo e o ZDR do OpenRouter. A assinatura combina os dados relevantes da entrada e o catálogo de destinos. Ela evita novas chamadas para um lote sem mudanças relevantes.

Projetos e tarefas existentes servem de destino. O servidor valida os IDs e só move itens da caixa de entrada ou itens cujo projeto ainda pertence à organização automática. Mover manualmente ou desfazer protege a escolha contra ciclos futuros. Os registros guardam a origem, o destino, a data e o motivo. Um evento é identificado pelo UID CalDAV e, para recorrências, pelo identificador da ocorrência. Uma leitura bem-sucedida do calendário reconcilia cancelamentos.

O chat recebe arquivos de texto na própria mensagem. Valida nome, formato, caracteres e tamanho antes de qualquer chamada. A prévia local conta linhas e colunas de CSV e TSV. Os arquivos ficam em memória na conversa, e o modelo os recebe como dados de referência. As propostas de ação no chat continuam a exigir confirmação.

## Modo equipe

- `internal/app/equipe.go` mantém contas, hashes de verificadores e sessões em `equipe.db`. As credenciais das fontes ficam no cofre da instalação por identificador estável de conta. Cada usuário tem um banco de trabalho próprio. O administrador inicial usa o banco pessoal da instalação.
- `internal/app/chefia.go` controla leitura autorizada, filtros e rascunhos. A menção restringe os registros antes de buscar e chamar o modelo. Rascunhos expiram em 15 minutos e são vinculados à conta. Aplicar uma prioridade é uma transação no banco da pessoa. O calendário usa um UID estável por rascunho.
- `internal/openrouter` fixa Auto Router, exige ZDR, bloqueia coleta para treinamento e desativa cache de respostas. `internal/app/consumo_ia.go` aplica limites em transação, atribui o gasto à conta que fez a consulta e registra somente metadados de cobrança. O limite local usa uma reserva estimada por chamada e o teto de preços enviado ao provedor. Gastos realizados fora do TARS não entram nessa conta. A cobrança confirmada é preservada mesmo se superar a reserva.
- `internal/conecta` aceita apenas links de coleção da Agenda do Conecta. A leitura usa REPORT com intervalo de datas. A escrita usa PUT condicional, precedido pela verificação da capacidade de enviar convites. Valide a autenticação e a entrega no calendário real antes de divulgar o fluxo de reuniões.
- Rotas de chefia e de administração têm papéis independentes. O proxy termina o HTTPS e preserva o Host externo. Sessões usam cookies restritos à origem e o modo equipe exige conta inclusive no próprio computador. [Configurar o modo equipe](equipe.md)

## Delegações entre contas

O esquema 5 acrescenta `delegacoes_equipe` e `notas_delegacao` em transação. A delegação continua no banco do titular, ligada ao item original. A caixa de recebidas consulta os bancos das contas ativas por identificador de destinatário. O retorno reinsere o mesmo item na fila. Quando quem recebeu faz a devolução, a nota com autoria fica gravada na mesma transação. Quando o titular registra o retorno manualmente, o resultado fica no histórico da delegação. A troca ou recriação de um @usuário não transfere a delegação para outra identidade.

A visão da chefia calcula carga, prazos e retornos a cobrar com os registros das contas ativas. O indicador de retornos a cobrar inclui delegações abertas com retorno previsto para hoje ou em atraso. A filtragem por pessoa considera titularidade e recebimento. Pedidos de prioridade feitos pela lista usam o mesmo rascunho de confirmação do chat e são vinculados à atividade selecionada.

## Plano do TARS

O esquema 6 acrescenta correções diárias, preferências e decisões da IA ao banco de trabalho em uma transação. O plano usa os itens em aberto, os prazos, as delegações e a próxima janela conhecida do calendário. A conexão CalDAV configurada é consultada periodicamente para obter horários de eventos. O contexto do modelo inclui a janela de tempo, as preferências da própria conta e trechos das notas recentes e prévias de e-mail dos candidatos. O processo reutiliza os limites e o ZDR do modo equipe.

O painel responde com o plano local enquanto o processo analisa um novo contexto. Uma assinatura vincula cada decisão à fila, aos prazos e às preferências consideradas. Isso evita repetir consultas e impede que respostas atrasadas revertam correções. No modo local e quando a IA está indisponível, a ordem considera as urgências explícitas, as correções e os prazos e retornos registrados.

O acompanhamento usa a delegação existente. Uma mensagem recebida depois da delegação que cite a referência explícita do chamado ou protocolo pede conferência, com acesso ao e-mail. **Registrar cobrança feita** adia a cobrança pelo resto do dia. Uma mensagem posterior ou um reagendamento pode trazer a providência de volta. A próxima etapa usa o resultado depois que o retorno é registrado. Os rascunhos são texto para copiar e revisar na origem.

## Verificar e publicar

```sh
make check
make build
make windows
```

Verifique o painel em modo de demonstração no navegador desktop. O ambiente de teste de cada integração deve usar credencial própria e dados fictícios. Os testes da extensão verificam a fila e o contrato com o backend. Os arquivos da extensão são atualizados ao iniciar o TARS. Recarregue a extensão no navegador depois de trocar o binário. Atualize o manifesto apenas quando houver alterações distribuídas no leitor.

### Testes e cobertura

`make check` executa `make cobertura`. A meta é de **85% de instruções Go**, com instrumentação de todos os pacotes do projeto, e **85% de linhas, ramos e funções** no JavaScript da extensão. O relatório Go fica em `dist/cobertura-go.out` e pode ser aberto com `go tool cover -html=dist/cobertura-go.out`. O CI bloqueia resultados abaixo da meta.

As suítes verificam isolamento entre contas, revogação e pareamento, reservas de IA concorrentes e conciliação, reconciliação de capturas, migração das tarefas com histórico e retorno de delegações, leitura IMAP de metadados, CalDAV e regressões dos parsers. As respostas dos provedores são simuladas com dados fictícios. O CI também roda testes concorrentes com o detector de corridas e testes no Chromium desktop.

Para repetir os testes desktop localmente, instale o Chromium de testes com `npm --prefix frontend exec -- playwright install chromium` depois de compilar uma vez, e rode `make test-desktop`. Eles passam pelo binário e pela interface real, cobrindo fechamento de diálogo, delegação, convite, edição de limites e o ciclo de tarefas e projetos locais. A cobertura de instruções Go é uma métrica própria. Os testes desktop verificam os fluxos da interface Svelte.

Mudanças de schema futuras precisam de migrações sequenciais e transacionais via `PRAGMA user_version`. Preserve estabilidade das referências externas e do contrato da extensão. Faça o backup do banco com o processo encerrado. Mantenha amostras reais fora do repositório.

## Próximas decisões

1. Validar o primeiro sincronismo autenticado do executável no ambiente do usuário e registrar o contrato observado no Conecta e Workflow. O acesso ao Workflow usa o endereço que a extensão anterior já conhecia.
2. Definir a janela de retenção da caixa de entrada e a reconciliação de capturas paginadas com o uso real. A sincronização consulta até 200 e-mails e mantém as entradas já observadas.
3. Se houver necessidade de trazer dados anteriores, especificar um importador de referências e delegações do banco legado, com conferência e descarte explícito de itens duplicados. Abra a versão legada em outra instalação para consultar seu histórico.
