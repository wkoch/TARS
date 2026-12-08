# TARS v2

Painel pessoal para escolher o que fazer agora, acompanhar delegações e reunir tarefas do TickTick, protocolos, chamados e e-mails institucionais. Roda no próprio computador. O executável inclui o servidor Go, o SQLite, a interface Svelte e os arquivos instaláveis da extensão.

## Usar

```sh
make build
./dist/tars
```

Abra [TARS local](http://127.0.0.1:7878). Para experimentar com dados fictícios em memória, execute `./dist/tars -demo`. Use `-porta 17878` para abrir a demonstração ao lado da instância principal. A compilação usa Go conforme [go.mod](go.mod) e Node 24 com npm. A execução requer só o binário. `make windows` gera `dist/tars.exe` para Windows x64.

### Compartilhar pela rede

O modo equipe adiciona contas convidadas por e-mail, administração, painéis individuais e relatório da chefia. O chat da chefia consulta por pessoa ou equipe e permite revisar pedidos de prioridade e reuniões no Conecta. [Configurar o modo equipe](docs/equipe.md)

### Foco e delegação

- **Foco de hoje** tem três vagas fixadas por você. O painel preenche as vagas livres com sugestões pela atividade mais recente.
- **Fazer agora** põe a atividade na frente do foco. A urgência mais recém-marcada aparece primeiro. Você também pode criar uma tarefa urgente já no TickTick e registrar quem pediu prioridade ou o motivo.
- **Delegar** registra pessoa, motivo e data combinada. A atividade sai do foco enquanto está com outra pessoa. O painel mostra atrasos e vencimentos. Reagendamentos guardam a data anterior e o motivo. Registrar o retorno guarda o resultado e devolve a atividade à fila.

### Integrações

- **TickTick**. Em Configurações → Conta e segurança → Token de API no TickTick web, gere um token. Cole-o em **Integrações**. O executável usa esse token para o MCP oficial. A autorização do plugin do Codex tem sessão própria. As tarefas e os projetos têm o TickTick como fonte de verdade. O TARS lê, cria, renomeia e conclui tarefas, cria e renomeia projetos e mantém o foco e o acompanhamento no SQLite. [Guia de MCP do TickTick](https://help.ticktick.com/articles/7438129581631995904)
- **Conecta Webmail**. Use o login institucional indicado pelo manual e sua senha. O IMAP do Conecta segue em `expresso.pr.gov.br:993`, SSL/TLS, autenticação por senha normal. O endereço `conecta.pr.gov.br/sync:443` que aparece no FAQ atende aos clientes Exchange de celular. O TARS lê até 200 mensagens recentes por sincronização de cada conta e guarda o assunto, o remetente e a data. [Manual, p. 113](https://ws.expresso.pr.gov.br/organizations/celepar/conecta/Manual_Conecta_Webmail_v1.0.pdf#page=113) · [FAQ, pp. 4–6](https://ws.expresso.pr.gov.br/organizations/celepar/conecta/FAQ_Conecta_Webmail_v1.0.pdf#page=4)
- **eProtocolo e Workflow**. Em **Integrações**, prepare a extensão. No Chrome ou Edge, ative o modo de desenvolvedor em **Gerenciar extensões** e use **Carregar sem compactação**. Selecione a pasta exibida, cole o token nas opções e teste a conexão. Abra as listas nas sessões institucionais já autenticadas. A extensão entrega as capturas ao TARS na porta 7878.

As credenciais ficam no cofre de credenciais do sistema. No Linux, a sessão gráfica precisa de um serviço Secret Service ativo. O banco padrão fica na pasta de configuração da conta, em `TARS v2/trabalho.db`. `-dados` aceita outra pasta. Com o TARS encerrado, salve a pasta de dados para backup. Em outro computador, conecte as contas novamente no cofre local.

A nova versão inicia com um banco próprio. O código e as instruções da versão anterior seguem no [commit 57e7376](https://github.com/wkoch/TARS/tree/57e7376395a466fc5290733d04321516a461f4e7). [Resumo da v2.0.0 e pendências](docs/resumo-v2.0.0.md) · [Arquitetura e manutenção](docs/manutencao.md)
