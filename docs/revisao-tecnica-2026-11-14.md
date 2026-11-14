**Revisão técnica do TARS — 14/11/2026**

Código avaliado: commit `d747b6a` (`Prioriza prompts e amplia cobertura dos caminhos críticos`). A análise anterior, em `analise-2026-11-14.md`, registra problemas do estado anterior e suas correções. Os achados abaixo foram conferidos no código atual. Nenhum código de produção foi alterado nesta revisão.

**Parecer.** A arquitetura é adequada ao produto: Go, SQLite e HTMX mantêm instalação, distribuição e manutenção simples. Há separação útil entre domínio, fontes, IA, interface e painel, além de uma suíte substancial. A base técnica é boa, mas ainda existem falhas de consistência que podem esconder trabalho pendente ou registrar uma conclusão incorreta. Recomendo corrigi-las e validar as entregas existentes antes de iniciar a biblioteca v0.5. Não há justificativa, nos dados desta revisão, para reescrever o sistema ou acrescentar frameworks.

Foram encontrados **11 problemas: 4 de prioridade alta (P1) e 7 de prioridade média (P2)**. Nove foram reproduzidos com testes adicionais e dados sintéticos; dois foram confirmados pela leitura dos caminhos completos de interface e servidor. Não foi identificado um P0 nesta revisão. Isso não constitui garantia de ausência de outros defeitos.

**Verificações executadas**

| Verificação | Resultado atual |
|---|---|
| `go vet ./...` | Passou |
| `go test ./... -count=1 -coverprofile=...` | Passou; **79,3%** das instruções |
| `go test -race ./... -count=1` | Passou |
| Build Linux, `CGO_ENABLED=0` | Passou |
| Build Windows amd64, `CGO_ENABLED=0` | Passou |
| `gofmt -l` nos arquivos Go versionados | Nenhuma divergência |
| `govulncheck@v1.9.0 ./...` | Nenhuma vulnerabilidade encontrada |
| Testes do worker JavaScript | Passaram; **90,86%** de linhas, **80%** de ramos |

Os comandos foram executados com Go **1.27.4**; o módulo declara 1.26.0 e o CI usa 1.26.x. A execução remota desse workflow não foi verificada. Os testes de servidores locais precisaram de permissão para abrir sockets; a falha inicial do sandbox não era defeito do TARS. A variável de teste real do OpenRouter foi removida do ambiente dos testes. Os binários, bancos e relatórios de execução ficaram em `/tmp`, sem substituir os executáveis do projeto.

A contagem dos arquivos Go versionados encontrou 70 arquivos de produção, com 17.150 linhas, e 55 arquivos de testes, com 10.991 linhas. Essas quantidades incluem comentários e linhas vazias; servem apenas para dimensionar o projeto. Cobertura não demonstra correção de regras: os cenários adicionais abaixo falham no código atual apesar da suíte permanente verde.

**Problemas de prioridade alta**

**1. P1 — Uma resposta nova pode voltar a ser concluída imediatamente.**

Quando uma conversa concluída recebe uma resposta, o sincronizador a reabre. Depois, a verificação de flags encontra `\Answered` numa mensagem antiga e conclui novamente o item. As flags anteriores são lidas, mas não usadas para identificar a transição. O resultado é uma demanda nova fora da fila de trabalho.

- Evidência: [sync.go:474](/home/wkoch/Projetos/TARS/internal/fonte/imap/sync.go:474) e [sync.go:505](/home/wkoch/Projetos/TARS/internal/fonte/imap/sync.go:505).
- Reprodução: `TestAuditoriaRespostaReabreRespondido`; resultado `concluido`, esperado `triado`.
- Correção: distinguir uma nova marcação de respondido de uma marca antiga e exercitar a sequência completa: resposta enviada, conclusão, nova mensagem recebida, sincronização seguinte.

**2. P1 — Receber uma resposta marca uma escolha do foco como feita.**

Ao anexar uma mensagem a uma conversa já existente, o sincronizador chama a conclusão da escolha independentemente do estado final do item. Na reprodução, o item permaneceu `no_foco`, mas a escolha passou para `feito`. Isso distorce o foco e os números de desempenho.

- Evidência: [sync.go:322](/home/wkoch/Projetos/TARS/internal/fonte/imap/sync.go:322) e [sync.go:619](/home/wkoch/Projetos/TARS/internal/fonte/imap/sync.go:619).
- Reprodução: `TestAuditoriaRespostaNoFocoNaoConcluiEscolha`; resultado `item=no_foco escolha=feito`.
- Correção: resolver a escolha somente quando houver a transição apropriada do item, na mesma transação. A chegada de uma resposta não equivale a trabalho concluído.

**3. P1 — Protocolo que retorna no mesmo dia pode continuar concluído.**

O conciliador recebe `Envio` com horário, mas o reduz à data antes de comparar com a entrada anterior. Tramitações às 10h e às 15h do mesmo dia ficam iguais. Assim, um protocolo que retornou não reaparece na triagem, contrariando a regra de reabertura da spec v0.2.

- Evidência: [eprotocolo.go:32](/home/wkoch/Projetos/TARS/internal/conciliador/eprotocolo.go:32) e [eprotocolo.go:134](/home/wkoch/Projetos/TARS/internal/conciliador/eprotocolo.go:134).
- Reprodução: `TestAuditoriaReaberturaProtocoloNoMesmoDia`; estado final `concluido`, esperado `triado`.
- Correção: preservar informação suficiente para distinguir as tramitações, separando a comparação do movimento da data usada no score. Qualquer ajuste de persistência deve respeitar o contrato da spec e a numeração de migrações já utilizada.

**4. P1 — A lixeira informa sucesso mesmo quando falha o registro local.**

Após o MOVE autorizado no servidor, `registrarMovida` ignora erros de atualização, transação, evento e commit. O chamador incrementa o contador de mensagens movidas sem receber esses erros. A trilha obrigatória pode desaparecer e o banco local pode continuar mostrando a mensagem como ativa.

- Evidência: [lixeira.go:235](/home/wkoch/Projetos/TARS/internal/fonte/imap/lixeira.go:235) e [lixeira.go:257](/home/wkoch/Projetos/TARS/internal/fonte/imap/lixeira.go:257).
- Reprodução 1: falha artificial apenas no evento resultou em `Movidos:1`, nenhuma falha informada e **zero eventos** `email_lixeira`.
- Reprodução 2: falha no UPDATE resultou em sucesso informado e mensagem ainda ativa no banco.
- Correção: propagar erros e fazer atualização local e evento na mesma transação. MOVE e SQLite não compartilham atomicidade; registrar a intenção e prever reconciliação de interrupções, mostrando quando o servidor foi alterado mas o registro local ficou incompleto. Não repetir automaticamente uma operação externa de resultado incerto.

**Problemas de prioridade média**

**5. P2 — Concluir pelo detalhe deixa a escolha pendente.**

`MudarEstado_tx` conclui o item sem resolver a escolha ativa. O caminho da página do item usa essa função, assim como outros caminhos de alteração. A reprodução concluiu o item e recebeu “ainda há 1 escolhas sem resultado” ao fechar o dia. A [spec v0.1:550](/home/wkoch/Projetos/TARS/docs/spec-v0.1.md:550) exige atualização conjunta.

- Evidência: [itens.go:175](/home/wkoch/Projetos/TARS/internal/itens/itens.go:175) e [rotas.go:265](/home/wkoch/Projetos/TARS/internal/web/rotas.go:265).
- Reprodução: `TestAuditoriaConcluirItemResolveEscolha`.
- Correção: concentrar o efeito sobre a escolha na operação de domínio transacional, mantendo os eventos apropriados. Testar conclusão pela folha, detalhe, lote e plano aprovado.

**6. P2 — Descartar tarefas ao concluir um projeto perde seu histórico.**

O caminho de conclusão com descarte usa UPDATE direto nas tarefas. Ele não registra evento por tarefa nem atualiza `ultimo_movimento`, e também não resolve escolhas ativas. A reprodução encontrou uma tarefa descartada com zero eventos de mudança de estado.

- Evidência: [projetos.go:200](/home/wkoch/Projetos/TARS/internal/projetos/projetos.go:200); chamada pela interface em [rotas.go:966](/home/wkoch/Projetos/TARS/internal/web/rotas.go:966).
- Reprodução: `TestAuditoriaDescarteGravaEvento`.
- Correção: aplicar as transições de domínio dentro da transação do projeto, com histórico e tratamento explícito das escolhas. A semântica de descarte deve acompanhar a spec, sem inventar que descarte significa “feito”.

**7. P2 — Abrir o dia pode retornar erro depois de salvar a operação.**

Dia e escolhas são confirmados antes de gravar `dia_aberto` numa segunda transação. Uma falha nesse evento retorna erro, embora o dia já esteja aberto; repetir a ação não equivale a tentar novamente a operação original.

- Evidência: [foco.go:167](/home/wkoch/Projetos/TARS/internal/foco/foco.go:167) e [foco.go:174](/home/wkoch/Projetos/TARS/internal/foco/foco.go:174).
- Reprodução: `TestAuditoriaAbrirDiaEventoAtomico`, com falha apenas no INSERT de `dia_aberto`.
- Correção: incluir o evento na transação original e testar rollback do conjunto inteiro.

**8. P2 — Editar um prompt troca sua agenda silenciosamente.**

O formulário restaura nome e texto, mas a agenda usa valores iniciais fixos. Ao salvar, esses valores substituem a recorrência anterior. Um prompt mensal, dia 15 às 17h45, passou a semanal, segunda às 8h, após editar apenas seu texto.

- Evidência: [ia_prompts.html:20](/home/wkoch/Projetos/TARS/web/templates/ia_prompts.html:20) e [prompts.go:243](/home/wkoch/Projetos/TARS/internal/web/prompts.go:243).
- Reprodução: formulário real renderizado, campos serializados e enviados ao handler; cron mudou de `45 17 15 * *` para `0 8 * * 1`.
- Correção: preencher a agenda atual e conservar sua representação na edição. O seletor de projeto de contexto também não marca o projeto atual como selecionado ([template:17](/home/wkoch/Projetos/TARS/web/templates/ia_prompts.html:17)); esse efeito adicional foi confirmado por leitura, sem uma segunda reprodução.

**9. P2 — O benchmark pode ultrapassar seu teto e mostrar custo zero.**

Uma chamada com resposta inválida pode ser cobrada e registrada em `gasto`, mas o erro retorna uma previsão sem custo. O benchmark soma esse zero e continua. O teto global da IA permanece como proteção; o problema é a proteção e a informação específicas da rodada.

- Evidência: [decisoes.go:75](/home/wkoch/Projetos/TARS/internal/ia/decisoes.go:75), [benchmark.go:115](/home/wkoch/Projetos/TARS/internal/ia/benchmark.go:115) e [benchmark.go:189](/home/wkoch/Projetos/TARS/internal/ia/benchmark.go:189).
- Reprodução: teto US$ 0,03 e respostas inválidas de US$ 0,01 produziram **12 chamadas, US$ 0,12 registrados no banco e US$ 0,00 no benchmark**. Todas as cobranças foram simuladas.
- Correção: preservar custo e duração nos erros posteriores à chamada, ou calcular o gasto da rodada pelos registros persistidos. Acrescentar regressão para erro semântico cobrado.

**10. P2 — A aprovação de planos esconde parte do que será alterado.**

A tela mostra somente resumo e motivo. Para alterações de descrição e condição de pronto, o resumo informa apenas o nome do campo. Ao ligar vários itens, mostra os três primeiros e “e outros”. O dono precisa clicar para executar, mas não consegue conferir todos os valores e itens que está autorizando.

- Evidência: [ia_plano.html:14](/home/wkoch/Projetos/TARS/web/templates/ia_plano.html:14), [agente.go:497](/home/wkoch/Projetos/TARS/internal/ia/agente.go:497), [agente.go:518](/home/wkoch/Projetos/TARS/internal/ia/agente.go:518) e [agente.go:560](/home/wkoch/Projetos/TARS/internal/ia/agente.go:560).
- Verificação: leitura do template e da construção dos resumos; sem simulação visual.
- Correção: permitir expandir cada ação para ver os valores efetivos e todos os itens envolvidos antes da aprovação.

**11. P2 — Selecionar seis itens desabilita também o token do formulário.**

O seletor `input:not(:checked)` alcança o campo oculto `csrf`, além dos checkboxes. Com seis seleções, o campo fica desabilitado e não participa do POST comum. Navegadores que enviam `Sec-Fetch-Site: same-origin` continuam aceitos pelo caminho alternativo; os que dependem do token, como o navegador embutido já descrito nos aprendizados, podem receber 403.

- Evidência: [tars.js:48](/home/wkoch/Projetos/TARS/web/static/tars.js:48), [abrir.html:4](/home/wkoch/Projetos/TARS/web/templates/abrir.html:4) e [web.go:219](/home/wkoch/Projetos/TARS/internal/web/web.go:219).
- Verificação: leitura do JavaScript, formulário e verificação de CSRF; não foi executado em navegador nesta rodada. Não é uma falha universal de abertura do dia.
- Correção: restringir o seletor aos checkboxes de seleção de itens. Verificar o envio do token com cinco e seis itens e com ausência do cabeçalho alternativo.

**Qualidade de arquitetura e implementação**

O principal problema estrutural demonstrado é a dispersão dos efeitos de mudança de estado. Repositórios, sincronizador, foco e SQL de projeto atualizam partes de uma mesma regra. Centralizar as transições, o registro de eventos e os reflexos nas escolhas, preservando uma transação por operação, ataca várias falhas sem exigir uma nova arquitetura.

Há pontos fortes que devem ser preservados:

- Migrações embutidas e transacionais, chaves estrangeiras, WAL e backups por `VACUUM INTO`.
- Eventos centralizados em helper e preservação do histórico existente. Os achados tratam de eventos ausentes, não de UPDATE ou DELETE em `evento`.
- IMAP de leitura, cursor com tratamento de reinício e testes com servidor em memória; capturas parciais ou divergentes não são tratadas indiscriminadamente como ausência.
- Planos com reserva persistente antes da execução e validade; lixeira com conexão própria, conferência de UIDVALIDITY e assinatura do conjunto confirmado.
- Fronteira da IA restrita ao OpenRouter, mascaramento obrigatório e exigência de retenção zero nos caminhos revisados.
- Painel com banco em `mode=ro`, `query_only`, rotas GET e seleção limitada de dados. O painel sem senha é uma decisão expressa do dono, não um defeito a ser revertido.
- Login com hash PBKDF2, cookie HttpOnly/SameSite, verificação de Host e CSRF; atualizador com SHA-256 e controle de redirecionamentos.
- Sem build de frontend, sem dependências de produção acrescentadas pela revisão e builds sem CGO nas duas plataformas.

Como manutenção, vale dividir responsabilidades do [arquivo de rotas](/home/wkoch/Projetos/TARS/internal/web/rotas.go), com mais de mil linhas, depois das correções. Priorizar a propagação de erros em escritas e transações; uma campanha indiscriminada de mudanças estilísticas teria menos valor. A separação dos pacotes já permite regressões pequenas e locais.

Não foi medido desempenho com banco grande. Portanto, não há evidência para declarar lentidão, nem para propor índices ou caches específicos agora. Antes disso, medir latência da fila, abertura do dia, sincronização e busca com volume sintético próximo do uso esperado.

**Interface: avaliação e limites**

A Folhinha tem identidade consistente, fontes locais, tokens claros e escuros, breakpoints, elementos semânticos, diversos rótulos acessíveis e tratamento de movimento reduzido. Os problemas funcionais mais relevantes desta revisão são a edição de prompts, a revisão incompleta dos planos e o seletor do formulário de abertura.

Foi usada a skill Impeccable para a inspeção estática. Seu detector produziu 47 avisos consultivos; 31 eram cores calculadas sobre templates isolados, sem a composição e o CSS da aplicação. Esses avisos não foram contabilizados como defeitos. Outros incluem valores locais de cor, raio e tamanho que exigem contexto antes de serem classificados como divergência.

O launcher de Playwright disponível no ambiente falhou por módulo ausente. Não houve validação visual real, de foco pelo teclado, contraste renderizado, zoom, responsividade ou interação HTMX nesta rodada. Não atribuo uma nota de acessibilidade ou de experiência completa com essa evidência. As cinco dimensões da inspeção ficam assim:

| Dimensão | Evidência disponível | Próximo aceite |
|---|---|---|
| Acessibilidade | Semântica e vários rótulos presentes no código | Navegação por teclado, foco após swaps e leitura dos erros |
| Performance da interface | Estrutura simples, arquivos locais | Medir com fila extensa e observar animações |
| Responsividade | Breakpoints implementados | Desktop, janela estreita e zoom de 200% |
| Temas | Tokens e tema escuro implementados | Conferir contraste e todos os estados nos dois temas |
| Integridade da implementação | Sistema visual próprio; defeitos funcionais documentados | Testar os fluxos completos, inclusive falhas e formulários |

Para uma rodada específica da interface, aplicar `$impeccable harden` nos formulários e estados de erro, `$impeccable adapt` se a validação revelar problemas de espaço e `$impeccable polish` ao final. A seleção de comandos não substitui os testes de funcionamento.

**O que falta entregar**

| Entrega | Estado do código | O que falta para fechar |
|---|---|---|
| v0.1 / v0.1.1 | Base implementada | Corrigir regressões desta análise e validar mudanças recentes no Windows real |
| v0.2 | Extensão, leitores, conciliação e Faxina implementados | Amostra real saneada do detalhe Workflow e uso no trabalho |
| v0.3 | Cliente, Jev, planos, lixeira, prompts e benchmark presentes | Corrigir falhas; fechar escopo de prazos e avaliações; aceite operacional |
| Painel | Implementado conforme decisão de acesso aberto | Testar de outro PC, dados exibidos e liga/desliga no ambiente previsto |
| Folhinha | Implementada | Aceite em navegador, teclado, temas e estados de erro |
| v0.5 | Não iniciada | Biblioteca, conversores, versões, tags, busca, perguntas e inclusão no backup |

Na IA, há diferenças concretas entre a spec original e a implementação:

- A triagem sinaliza probabilidade de existir prazo (`TemPrazo`); não entrega a data extraída com citação e aceite previstos originalmente. Ver [triagem.go:30](/home/wkoch/Projetos/TARS/internal/ia/triagem.go:30) e [spec-v0.3.md:239](/home/wkoch/Projetos/TARS/docs/spec-v0.3.md:239).
- Correções de projeto são gravadas em `caso`, mas o ciclo de avaliação a partir das correções não está implementado. O benchmark usa 12 casos sintéticos fixos, e não essa base acumulada.
- O benchmark atual avalia triagem. Não cobre planos, calibração do Jev, extração da data ou exportação Markdown conforme o adendo. Ele não comprova sozinho a qualidade do modelo forte.
- A CLI de avaliação não existe: as flags atuais são `dados`, `porta`, `abrir` e `versao`.
- O contexto de triagem usa a última mensagem e no máximo 12 projetos ordenados alfabeticamente, diferindo da spec original que menciona três mensagens e a data de hoje. Essa diferença deve ser reconciliada antes de implementar novos campos ou mudar decisões já medidas.

O [roteiro atual](/home/wkoch/Projetos/TARS/docs/roteiro.md:41) já reconhece as principais pendências. Antes da biblioteca, também falta decidir a disponibilidade de `pdftotext` no PC do trabalho e compatibilizar a exceção de comandos externos com a spec v0.5. Não é necessário acrescentar essa dependência durante a estabilização.

O CI [já existe](/home/wkoch/Projetos/TARS/.github/workflows/verificar.yml:10) com Linux/Windows, análise estática, cobertura, testes JavaScript, race no Linux, builds e verificação de vulnerabilidades. Não recomendo recriá-lo. A melhoria é incorporar as regressões novas e confirmar sua execução remota. Manter uma matriz única de implementação e aceite evita confundir release publicada com validação concluída.

**Sequência recomendada**

1. Corrigir os quatro P1: reabertura IMAP, conclusão indevida do foco, retorno de protocolo no mesmo dia e registro da lixeira. Transformar as reproduções em regressões permanentes, mantendo os invariantes intactos.
2. Consolidar transições e eventos na mesma transação; corrigir conclusão pelo detalhe, descarte de projeto e abertura do dia.
3. Corrigir edição de prompts, custos do benchmark, inspeção dos planos e seleção dos seis itens.
4. Executar os quatro comandos obrigatórios, regressões relevantes, race e CI. Validar navegador, Windows/cofre, Workflow real, painel de outro PC, restauração de backup e prompt agendado no uso real.
5. Fechar as decisões restantes de escopo da IA com o dono; depois seguir a v0.5 na ordem da sua spec.

**Evidências reproduzíveis e escopo da conclusão**

Os testes adicionais ficaram fora do código versionado. Eles usam `go test -overlay`, bancos temporários, transportes falsos e triggers que induzem erros específicos. São sondas que falham propositalmente para demonstrar os comportamentos encontrados:

- [Cenários de domínio](/tmp/tars-auditoria-dominio/overlay.json): seis defeitos de IMAP, foco, projeto e conciliação.
- [Cenários da lixeira](/tmp/tars-audit-seguranca/overlay.json): duas falhas locais após MOVE simulado.
- [Cenário do benchmark](/tmp/tars-review-roteiro/overlay.json): custo de resposta inválida.
- [Cenário de edição de prompts](/tmp/tars-review-roteiro/overlay-prompts.json): preservação da agenda.
- [Logs das verificações](/tmp/tars-revisao-uaYCEd): suíte, race, builds, vulnerabilidades, cobertura e detector de interface.

Esses caminhos são temporários e podem desaparecer ao limpar `/tmp`; os cenários, causas e resultados relevantes estão registrados neste documento. Não foram usados e-mails reais, operações reais de lixeira nem chamadas pagas à IA.

Não houve teste de invasão, inspeção do cofre real, execução em Windows real, acesso a Expresso/eProtocolo/Workflow reais, teste de outro PC, restauração numa instalação real ou repetição de benchmarks pagos. Os testes automatizados e a inspeção sustentam os achados descritos, mas não substituem esses aceites. Os aprendizados do William ajudaram a preservar as decisões de painel aberto, limites das amostras sintéticas e necessidade de validar a interface além dos testes Go.
