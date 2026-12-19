# TARS v2

Painel de trabalho para gerenciar projetos e tarefas, decidir o que fazer agora e acompanhar delegações. Reúne também protocolos, chamados e e-mails institucionais. Roda no próprio computador. O executável inclui o servidor Go, o SQLite, a interface Svelte e os arquivos instaláveis da extensão.

## Usar

```sh
make build
./dist/tars
```

Abra [TARS local](http://127.0.0.1:7878). Para experimentar com dados fictícios em memória, execute `./dist/tars -demo`. Use `-porta 17878` para abrir a demonstração ao lado da instância principal. A compilação usa Go conforme [go.mod](go.mod) e Node 24 com npm. A execução requer só o binário. `make windows` gera `dist/tars.exe` para Windows x64.

### Compartilhar pela rede

O modo equipe adiciona contas convidadas por e-mail, administração, painéis individuais e relatório da chefia. O chat da chefia consulta por pessoa ou equipe e permite revisar pedidos de prioridade e reuniões no Conecta. [Configurar o modo equipe](docs/equipe.md)

### Tarefas e projetos

- **Tarefas** reúne caixa de entrada, prazos, concluídas e lixeira. A aba **Todas** exibe as tarefas em aberto da caixa de entrada e dos projetos ativos. Use **Adicionar tarefa** para continuar na lista ou `Alt+Q` para abrir o formulário de criação. Use `Alt+/` para focar a busca.
- **Projetos** agrupam tarefas em seções, em lista ou quadro. Abra uma tarefa para alterar descrição, prazo, prioridade e seção, acompanhar subtarefas ou registrar uma delegação. Ao remover uma seção, as tarefas continuam no projeto sem seção.
- Uma tarefa pode ser concluída direto na lista, reaberta ou restaurada da lixeira. Projetos arquivados ficam disponíveis para consulta e reativação. Cada usuário gerencia seu próprio espaço de trabalho.
- **Transformar em tarefa** traz um chamado, protocolo ou e-mail para o projeto escolhido, preservando a origem e o histórico. A sincronização institucional atualiza os dados de origem e mantém os campos editados da tarefa.

### Foco e delegação

- **Foco de hoje** tem três vagas fixadas por você. O painel preenche as vagas livres com sugestões pela atividade mais recente.
- **Fazer agora** põe a atividade na frente do foco. A urgência mais recém-marcada aparece primeiro. Você também pode criar uma tarefa urgente no TARS e registrar quem pediu prioridade ou o motivo.
- **Delegar** registra pessoa, motivo e data combinada. A atividade sai do foco enquanto está com outra pessoa. O painel mostra atrasos e vencimentos. Reagendamentos guardam a data anterior e o motivo. Registrar o retorno guarda o resultado e devolve a atividade à fila.

### Chat, triagem e registros de trabalho

- O **Chat do TARS** consulta os registros da própria conta e prepara alterações de tarefas, projetos, foco, delegações, notas e agenda. Confira a proposta e confirme para aplicar. O botão **Anexar** aceita TXT, CSV, TSV, MD, JSON e LOG, até três arquivos, com até 12 KiB por arquivo e 24 KiB no total. No modo equipe, as respostas da IA usam a configuração de OpenRouter do administrador e descontam dos limites da conta e da equipe.
- Em **Hoje**, o **Plano do TARS** ordena as próximas providências. Ele prepara cobranças de retornos e destaca novas mensagens com a referência de um chamado ou protocolo delegado. Use **Corrigir prioridade** para ajustar o dia e **Lembrar para casos semelhantes** para ensinar um critério à IA no modo equipe. As preferências podem ser editadas ou esquecidas no próprio plano. Em **Fila de entrada**, filtre e-mails diretos, menções, importantes e possíveis ruídos ou peça uma análise de triagem.
- Abra qualquer atividade e use **Registrar trabalho** para salvar uma nota, um serviço parcial ou uma nota de conclusão. É possível concluir a atividade junto com a nota. Consulte as anotações das atividades finalizadas na própria tarefa ou em **Fila de entrada → Concluídas**.

### Organização automática

Com a IA ativa no modo equipe, o TARS analisa periodicamente as mudanças em projetos, tarefas, agenda, e-mails, protocolos e chamados. Vínculos com boa evidência agrupam entradas em projetos e tarefas existentes. A organização pode mover itens da caixa de entrada para um projeto e colocar tarefas em seções. Movimentos manuais têm preferência.

Abra **Organização** para rodar um lote agora, consultar o histórico e desfazer vínculos. As abas dos projetos mostram as atividades relacionadas, incluindo protocolos, chamados, e-mails e eventos. As alterações automáticas ficam no TARS.

### Integrações

- **Conecta Webmail**. Use o login institucional indicado pelo manual e sua senha. O IMAP do Conecta segue em `expresso.pr.gov.br:993`, SSL/TLS, autenticação por senha normal. O endereço `conecta.pr.gov.br/sync:443` que aparece no FAQ atende aos clientes Exchange de celular. O TARS lê até 200 mensagens recentes por sincronização de cada conta e guarda assunto, remetente, data e uma prévia limitada em texto. A triagem lê os destinatários do envelope e usa o nome informado em Integrações para identificar menções. [Manual, p. 113](https://ws.expresso.pr.gov.br/organizations/celepar/conecta/Manual_Conecta_Webmail_v1.0.pdf#page=113) · [FAQ, pp. 4–6](https://ws.expresso.pr.gov.br/organizations/celepar/conecta/FAQ_Conecta_Webmail_v1.0.pdf#page=4)
- **eProtocolo e Workflow**. Em **Integrações**, prepare a extensão. No Chrome ou Edge, ative o modo de desenvolvedor em **Gerenciar extensões** e use **Carregar sem compactação**. Selecione a pasta exibida, cole o token nas opções e teste a conexão. Abra as listas nas sessões institucionais já autenticadas. A extensão entrega as capturas ao TARS na porta 7878.

As credenciais ficam no cofre de credenciais do sistema. No Linux, a sessão gráfica precisa de um serviço Secret Service ativo. O banco padrão fica na pasta de configuração da conta, em `TARS v2/trabalho.db`. `-dados` aceita outra pasta. Com o TARS encerrado, salve a pasta de dados para backup. Em outro computador, conecte as contas novamente no cofre local.

O TARS converte automaticamente as tarefas e os projetos já guardados pela v2.0.0. Confira o detalhamento da [migração](docs/manutencao.md#migração-das-tarefas-da-v200). O código e as instruções da versão anterior seguem no [commit 57e7376](https://github.com/wkoch/TARS/tree/57e7376395a466fc5290733d04321516a461f4e7). [Resumo da v2.0.0 e pendências](docs/resumo-v2.0.0.md) · [Arquitetura e manutenção](docs/manutencao.md)
