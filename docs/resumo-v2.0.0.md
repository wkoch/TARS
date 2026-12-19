# TARS v2.0.0

Esta versão reconstrói o TARS para uso em computadores desktop. O executável reúne o servidor Go, o banco SQLite, a interface Svelte e a extensão Chrome/Edge. O build usa Node e compila Go sem CGO para Linux e Windows x64. O aplicativo continua disponível em loopback e pode ser compartilhado na rede de trabalho por um proxy HTTPS.

## O que foi entregue

| Área | Entrega |
| --- | --- |
| Painel desktop | Interface em Svelte 5, Vite e Lucide, com fonte local, temas claro e escuro, gráfico de atividade e transições. O diálogo de atividade fecha ao clicar fora dele, ao pressionar Esc ou pelo botão de fechar. |
| Foco e recência | Três vagas de foco, com sugestões pela atividade mais recente. A fila **Fazer agora** aceita urgências extras a qualquer momento, com prioridade para a última marcação e registro do solicitante ou motivo. |
| Delegações | Pessoa responsável, motivo, data combinada, atrasos, reagendamentos e histórico das datas. O retorno guarda o resultado e devolve a atividade à fila. |
| TickTick | O MCP oficial fornece tarefas e projetos. O TARS permite criar, renomear e concluir tarefas, além de criar e renomear projetos por ação explícita. O foco e as delegações ficam no SQLite. |
| eProtocolo e Workflow | Reaproveitamento do contrato de captura e dos parsers. A extensão usa as sessões do navegador e envia capturas para a conta pareada. O executável atualiza os arquivos da subpasta **Extensão** ao iniciar. Outros desktops podem usar o ZIP em **Integrações**. A instalação e a recarga no navegador são manuais. |
| E-mail do Conecta | O FAQ e o manual da Celepar distinguem a configuração Exchange para celulares da configuração IMAP mantida no Conecta. O TARS utiliza IMAP somente leitura por TLS em `expresso.pr.gov.br:993` e reúne assunto, remetente e data de até 200 mensagens recentes da caixa de entrada por sincronização. |
| Agenda do Conecta | Leitura dos próximos 15 dias de eventos por CalDAV HTTPS. A chefia pode revisar um rascunho e criar a reunião. O envio de convites depende do suporte a agendamento automático no calendário organizador. |
| Contas e administração | Convites individuais de uso único com validade de 72 horas. A tela abre um e-mail preenchido para o administrador enviar. Cada usuário tem seu banco de trabalho. A remoção revoga as sessões e o pareamento da extensão, retira a conta das consultas e preserva o histórico arquivado. Credenciais ficam no cofre do sistema. |
| Chefia | Painéis individuais em modo de leitura e relatório de andamento com filtros por pessoa, atividade, projeto e situação. A busca do chat consulta a equipe ou restringe a consulta a `@usuário`. O chat prepara solicitações de prioridade e reuniões para a chefia revisar e confirmar. |
| OpenRouter e ZDR | O Auto Router (`openrouter/auto`) foi escolhido para o chat exclusivo da chefia. As chamadas exigem ZDR, rejeitam coleta de dados e desativam cache de respostas. A ativação requer a configuração de privacidade do workspace e sua confirmação pelo administrador. O registro de consumo guarda metadados de cobrança. |
| Orçamento de IA | Custos em dólares por pessoa e pelo total da equipe, com limites diários, semanais e mensais no fuso de Brasília, globais ou individuais. O TARS reserva uma estimativa antes da chamada, bloqueia ao atingir o limite aplicável e concilia cobranças informadas pelo provedor. |

## Verificação

- Cobertura de instruções Go de **85,50%**, com todos os pacotes instrumentados. A extensão alcançou **95,58%** de linhas, **85,71%** de ramos e **87,67%** de funções. `make check` aplica a meta de 85% ao Go e às três métricas da extensão.
- Os testes exercitam isolamento e revogação de contas, pareamento, concorrência e conciliação dos limites de IA, rollback nas sincronizações, histórico de delegações, parsers institucionais, IMAP, CalDAV e MCP. Os testes de provedores usam respostas simuladas e dados fictícios.
- O Chromium desktop percorre o fechamento do diálogo, delegação, criação de convite e edição de limites individuais e globais pelo binário Linux. A interface Svelte é verificada por tipo e por fluxos de navegador.
- Os binários de Linux e Windows x64 são produzidos sem CGO. A execução nativa no Windows fica para a validação no computador de trabalho.

## Pendências de implantação e validação

1. **Rede e contas.** Configurar HTTPS interno no computador de trabalho, confirmar o acesso por outro desktop, cadastrar o administrador e a chefia e testar convite, revogação, pareamento e recarga da extensão. Verificar o cofre de credenciais e fazer um teste de backup e restauração da pasta de dados.
2. **TickTick, eProtocolo e Workflow.** Validar no executável a primeira sincronização autenticada do TickTick e o resultado de ações autorizadas de tarefa e projeto. Conferir as capturas e a reconciliação das páginas institucionais na rede de trabalho, inclusive em listas paginadas. Capturas parciais atualizam o que foi observado e retiradas dependem de uma visão completa e consistente.
3. **Conecta.** A conexão TLS com o host IMAP foi conferida. Faltam o primeiro login institucional pelo executável, a leitura do calendário real por CalDAV e um teste autorizado de convite para confirmar entrega e permissões do organizador. Definir com o uso a janela de retenção local dos metadados da caixa de entrada.
4. **OpenRouter.** Configurar a chave dedicada e validar o workspace real com ZDR em todos os grupos, Safety Retention excluída onde disponível, logs de conteúdo e cache desligados e plugins padrão desativados. Fazer uma chamada autorizada e verificar o valor e a conciliação no painel de consumo do TARS.
5. **Histórico legado.** A v2 abre um banco próprio. Se for necessário trazer referências antigas ou delegações, definir o importador e validar a deduplicação. O atualizador da instalação anterior consulta a release marcada como mais recente no GitHub. A v2 é publicada com seus próprios binários e instalação manual.

[Produto](../PRODUCT.md) · [Design](../DESIGN.md) · [Modo equipe](equipe.md) · [Manutenção e testes](manutencao.md)
