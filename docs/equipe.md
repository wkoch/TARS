# Usar o TARS em equipe

## Ativar no próprio computador

Sem parâmetros, o TARS abre em **Modo local**. Para usar login e configurar a IA, encerre o aplicativo e inicie o modo equipe com o primeiro convite de administrador. No PowerShell, na pasta do executável, ajuste o nome do arquivo ao que você baixou e troque o e-mail fictício pelo seu.

```powershell
.\tars.exe -equipe -criar-admin "admin@exemplo.test"
```

Abra o link impresso no terminal e defina a senha do TARS. Nas próximas execuções, use `-equipe`. Para usar outra pasta de dados, informe `-dados` no primeiro início e nas execuções seguintes.

## Publicar na rede de trabalho

O TARS continua escutando no próprio computador. Para os demais acessarem pela rede de trabalho, publique um endereço HTTPS interno que encaminhe ao TARS em `127.0.0.1:7878`. Use um nome resolvido na rede e um certificado já confiável pelos computadores da equipe. O proxy precisa preservar o cabeçalho `Host` da requisição. [Configuração de proxy reverso do Caddy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy)

Exemplo de Caddyfile ao usar certificado interno fornecido pelo órgão.

```caddyfile
tars.exemplo.test {
    tls /caminho/certificado.pem /caminho/chave.pem
    reverse_proxy 127.0.0.1:7878
}
```

Na primeira execução, informe o e-mail do administrador. Substitua o endereço e o e-mail fictícios pelos seus.

```sh
./dist/tars -equipe -origem https://tars.exemplo.test -criar-admin admin@exemplo.test
```

No Windows, use `tars.exe` com os mesmos argumentos. Abra o link impresso no terminal e defina sua senha. Nas próximas execuções, use `-equipe` e a mesma `-origem`.

## Contas e chefia

Em **Contas**, o administrador gera convites de uso único e abre o e-mail já preenchido no cliente de e-mail do computador. O link também pode ser copiado. O convite vence em 72 horas. Faça a ativação de cada usuário com seu endereço institucional. O primeiro administrador usa o banco e as credenciais da instalação pessoal que estiver na mesma pasta de dados.

Para sua chefe, escolha o perfil **Chefia**. Em **Equipe → Visão geral**, ela vê os prazos e retornos a cobrar, o que está em Fazer agora e a carga por pessoa. Os indicadores abrem listas filtradas. Em **Atividades**, ela pode filtrar por pessoa, projeto ou situação e abrir os detalhes em leitura. Ao voltar, a aba e os filtros são recuperados na mesma sessão do navegador. Um pedido de prioridade pode sair da própria lista, com motivo e confirmação. A aba **Chat da chefia** pesquisa a equipe inteira ou somente a pessoa citada por `@usuário`. O botão de confirmação em uma proposta de prioridade envia as tarefas selecionadas para **Fazer agora** da pessoa, com autoria e motivo. Os convites e as permissões são gerenciados pelo administrador.

Remover uma conta revoga as sessões, invalida os convites e o pareamento da extensão e retira a pessoa das consultas. A pasta da conta fica disponível para recuperação pelo responsável pela instalação. O modo equipe mantém os bancos em `equipe.db`, `trabalho.db` e `contas/`. Inclua esses arquivos e o diretório no backup com o TARS encerrado. Depois de criar `equipe.db`, use o modo equipe sempre que abrir essa mesma pasta.

## Delegações entre contas

Ao delegar, escolha **Conta do TARS** e selecione uma pessoa ou escolha **Terceiro sem conta** e informe o nome. Registre o motivo e a data de retorno. Em **Hoje**, a contagem de delegações recebidas abre a aba **Recebidas**. Ali, a pessoa da equipe pode aceitar, registrar andamento e devolver com o resultado. Registrar andamento ou devolver também registra o aceite se ele ainda estiver pendente. Quem delegou acompanha o aceite, o prazo e o histórico no próprio painel. Depois da devolução, o item original volta à fila do titular. Para terceiros, o titular registra manualmente os retornos e reagendamentos.

## Chat pessoal

**Chat do TARS** está disponível para cada conta consultar suas próprias atividades. Alterações exigem confirmação em uma proposta vinculada à conta. A agenda usa o calendário Conecta da pessoa que confirma. As permissões administrativas e a visão da equipe continuam nos respectivos perfis.

As consultas pessoais e as análises de foco e de e-mail usam a configuração de IA a seguir e entram no consumo individual e global. A busca local e comandos simples de criação continuam disponíveis com a IA desativada. O histórico da conversa fica na página durante a sessão do navegador. As notas de trabalho ficam no SQLite.

## Chat e reuniões

A busca, a preparação de prioridades e a revisão de reuniões funcionam pelo próprio TARS. Para respostas geradas, entre como administrador e abra **Contas → Consumo de IA → OpenRouter**. Crie uma chave dedicada à instalação e cole-a em **Chave de inferência**. O TARS usa o **Auto Router** (`openrouter/auto`). [Chaves no OpenRouter](https://openrouter.ai/settings/keys) · [Auto Router](https://openrouter.ai/openrouter/auto)

Nas configurações do OpenRouter, exija **ZDR em todos os grupos**, escolha **ZDR only** e exclua **Safety Retention** onde a opção for oferecida. Desative os logs de entrada e saída, o cache de respostas e os plugins padrão do workspace. Cadastre a chave no TARS e confirme essas opções para habilitar chamadas. O TARS valida a chave, guarda-a no cofre, exige `provider.zdr: true` e `data_collection: deny` em cada chamada e desativa o cache de respostas. A política de Safety Retention e os logs da conta são administrados no OpenRouter. [ZDR](https://openrouter.ai/docs/guides/features/zdr) · [Logs de conteúdo](https://openrouter.ai/docs/guides/features/input-output-logging)

O painel registra em dólares os custos de chamadas iniciadas no TARS, por usuário e pelo total da equipe, no dia, na semana de segunda a domingo e no mês de calendário, no fuso de Brasília. Cada período pode ter um limite de equipe e um limite individual. Campo vazio deixa o período sem limite e zero bloqueia chamadas. O TARS reserva uma estimativa conservadora antes da chamada e registra a cobrança informada pelo OpenRouter quando disponível. **Reconciliar custos** consulta gerações que ainda têm reserva e possuem identificador. Reservas sem confirmação ocupam os limites nos períodos correspondentes. [Metadados de cobrança](https://openrouter.ai/docs/api/api-reference/generations/get-generation)

As próximas duas semanas de eventos aparecem em **Agenda**. Em **Integrações**, use a URL copiada em Conecta Webmail → Agenda → menu do calendário → Links para este Calendário. Informe o login institucional e a senha. O TARS usa CalDAV por HTTPS e guarda a senha no cofre da conta do sistema que roda o binário. [Manual do Conecta, pp. 116–119](https://ws.expresso.pr.gov.br/organizations/celepar/conecta/Manual_Conecta_Webmail_v1.0.pdf#page=116)

Ao receber um pedido como “Quero reunião com todos hoje 15h”, o chat apresenta um rascunho com horário de Brasília, duração e participantes. O botão **Criar no Conecta** envia a criação pela agenda da chefe. Use o mesmo e-mail institucional no cadastro da chefia e na agenda organizadora. O calendário precisa anunciar o agendamento automático do CalDAV para enviar os convites. A abertura de um rascunho consulta dados e aguarda confirmação. [Agendamento CalDAV](https://www.rfc-editor.org/info/rfc6638/)

## Extensão do navegador

O binário atualiza os arquivos embutidos na subpasta **Extensão** a cada inicialização. Por padrão, ela fica na pasta de dados. Aponte `-pasta-extensao` para a pasta-base desejada. No navegador, use **Carregar sem compactação** na primeira vez e **Recarregar** após trocar o binário. Em outros PCs, use o ZIP disponível em **Integrações** para substituir o conteúdo da pasta que o navegador já carrega.

Por padrão, o leitor usa `http://127.0.0.1:7878`. No modo equipe, cole o endereço HTTPS exibido em **Integrações** e o token individual nas opções da extensão. Autorize esse endereço quando o navegador oferecer a permissão. A conta associada ao token recebe as capturas. Os arquivos ZIP e a pasta extraída contêm só o código do leitor.
