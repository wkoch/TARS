# Auditoria técnica do TARS — 17/11/2026

Este documento registra o diagnóstico original. O [backlog atualizado](BACKLOG.csv)
acompanha as correções, e o [registro de validação](evidencias/validacao.md)
inclui o resultado da verificação para a v0.6.8.

## Resultado e decisões

Foram registrados **19 achados: 9 corrigidos nesta revisão e 10 pendentes**. A classificação considera o uso atual do TARS: aplicação pessoal em loopback, extensão de captura e painel de leitura separado na rede local. Há **3 achados de severidade alta, 11 média e 5 baixa**; os três de severidade alta foram corrigidos. As severidades são prioridades de engenharia contextualizadas, não pontuações CVSS calculadas.

As correções mais relevantes antecipam autenticação e limites de upload, revogam sessões no servidor, eliminam a chave que permitia fabricar cookies a partir de uma cópia do banco, evitam armazenamento de páginas privadas no histórico HTMX, limitam alocação de corpos IMAP e tornam atômica a edição de campos de um item aprovada à IA.

**Impacto da atualização:** cookies antigos deixam de valer e será necessário entrar novamente uma vez. A senha existente permanece válida. Cada novo login passa a ter token aleatório próprio, armazenado no banco apenas como hash. Sair invalida aquela sessão; mudar a senha invalida todas as sessões. Não houve mudança de esquema nem inclusão de dependência de execução.

A suíte Go padrão, `go vet`, testes de concorrência em 11 pacotes, testes Node existentes, verificação dos módulos e builds Linux/Windows passaram. `govulncheck@v1.9.0` informou **“No vulnerabilities found.”**, com Go 1.27.4 e base `vuln.go.dev` atualizada em 11/11/2026. Isso não cobre vulnerabilidades ainda desconhecidas, componentes nativos externos ou uma versão diferente do compilador.

Esta auditoria não é certificação ASVS/WCAG nem garantia de ausência de falhas. A revisão foi ampla, mas a inspeção manual e os testes dirigidos priorizaram fronteiras de confiança e operações com risco de perda de dados. Os limites de cobertura estão explícitos ao final.

## Escopo, método e evidência

- Base de comparação: commit `0f7d4ca`, acrescido das alterações locais desta auditoria; nenhuma publicação ou commit foi realizado.
- Componentes: `cmd/tars`, HTTP/HTMX, autenticação, captura/extensão, IMAP, IA/planos/memória, SQLite, projetos/foco, biblioteca/conversão, backup/transferência, atualizador, painel e CI.
- Método: leitura de especificações e código, rastreamento de fluxos, revisão das invariantes existentes, testes negativos, injeção de falhas de persistência, reprodução de bugs e verificação de dependências.
- Dados: bancos temporários e conteúdo inventado. Não foram usados e-mails, documentos ou credenciais reais para explorar problemas. Não houve envio de mensagens ou alteração de sistemas externos.
- Ambiente de validação: Linux amd64, Go 1.27.4 e Node 24.22.1. O projeto declara Go 1.26.0; a CI usa 1.26.x. O resultado de SCA da máquina local não substitui a CI na versão efetivamente distribuída.
- `Reproduzido`: execução local demonstra o defeito. `Inspeção`: caminho de código confirma o comportamento, sem simular o incidente inteiro. `Endurecimento`: lacuna de defesa, sem exploração de carga demonstrada.
- Arquivos de evidência ficam em [evidencias/](evidencias/). O [BACKLOG.csv](BACKLOG.csv) permite acompanhar todos os achados; os detalhes abaixo são a referência para implementação.

## Modelo de ameaças aplicado

| Fronteira / ativo | Ameaça relevante | Controle observado e limite |
| --- | --- | --- |
| Navegador → servidor do dono em `127.0.0.1` | Requisição de site malicioso, uso indevido de sessão, consumo de memória/disco | Host permitido, CSRF, cookie HttpOnly/SameSite, senha; corrigida a ordem de leitura do corpo e a revogação. Loopback reduz exposição, mas não elimina ataques pelo navegador ou por processos locais. |
| Extensão → `/captura` | Token indevido, origem inválida, payload excessivo, replay/ordem incorreta | Token específico, origem e limite próprios; persiste o problema de relógio futuro F08 e a fila bloqueada F05. |
| Rede local → painel | Divulgação de informações e tentativa de escrita | Servidor, rotas e conexão SQLite de leitura separados; campos privados filtrados. Painel sem login é uma decisão explícita da especificação, não um bypass da autenticação do dono. |
| IMAP / HTML / arquivos → parsers | Conteúdo hostil, recursos excessivos, caminhos inválidos | Parsers, saneamento, limites, `BODY.PEEK`, validação de caminhos; corrigido o limite real do literal IMAP. |
| Conteúdo / modelo → propostas IA | Prompt injection, saída inválida, ações além da intenção, custo excessivo | Catálogo restrito, validação e aprovação de planos, tetos, máscara e transporte restrito. A política do provedor não foi auditada externamente. |
| SQLite ↔ arquivos ↔ backup | Exposição de segredo, escrita parcial, queda entre operações | Permissões locais e transações; corrigidas sessões e uma falha de backup; recuperação de exclusão de documento continua pendente. |
| Release / dependências → executável | Adulteração de artefato e dependência vulnerável | Fluxos de integridade existentes revisados, `go mod verify` e SCA executados. Assinaturas de releases, proveniência e fixação de Actions por SHA merecem evolução própria. |

STRIDE foi usado como lente: falsificação de identidade (S02/S03), adulteração/integridade (F01/F02/F08), repúdio e rastreabilidade (F04/F06), divulgação (S03/S04), indisponibilidade (S01/S05/S06/F05) e elevação de privilégio (fronteira entre leitura, proposta e execução). Não foi demonstrado um caminho de execução remota arbitrária ou escalada de privilégio de sistema operacional.

## Matriz OWASP e cobertura

Mapeamento por famílias de controle; não equivale a verificar cada requisito individual de ASVS ou executar todos os casos WSTG.

| Referência | Revisão / evidência | Resultado ou lacuna |
| --- | --- | --- |
| Top 10 2025 A01 — Broken Access Control | Proteção das rotas, Host, CSRF, aprovação única de planos, painel de leitura e token de captura; `seguranca_test.go`, `plano_seguranca_test.go`, `captura_test.go`, `painel_test.go` | Proteções existentes preservadas; S01 corrigido. |
| A02 — Security Misconfiguration | Bind, cabeçalhos, histórico HTMX, limites HTTP, configuração de CI | S04 corrigido; S06 pendente. Painel público na LAN permanece decisão de implantação. |
| A03 — Software Supply Chain Failures | `go.mod`, `go.sum`, CI, atualizador, `go mod verify`, `govulncheck` | Sem vulnerabilidade conhecida apontada nesta execução. Não foram auditados binários externos como `pdftotext` nem comprometimento de fornecedores. |
| A04 — Cryptographic Failures | PBKDF2, geração aleatória, armazenamento de sessão, permissões e exportação | S03 corrigido. HTTP em loopback e painel LAN não oferecem sigilo contra comprometimento do host/rede; política de implantação deve refletir isso. |
| A05 — Injection | SQL parametrizado, `html/template`, saneamento de captura, argumentos de conversores, validação de ferramentas | Nenhum SQLi/XSS/RCE confirmado nos caminhos examinados; isso não substitui fuzzing sistemático de todos os parsers. |
| A06 — Insecure Design | Aprovação explícita, limites de recursos, transações e retries | S01, F01 e D01 corrigidos; F05, F08 e D02 pendentes. |
| A07 — Authentication Failures | Login, bloqueio de tentativas, expiração, logout, troca de senha e migração | S02/S03 corrigidos; testes de expiração, revogação persistente e rollback atômico. |
| A08 — Software or Data Integrity Failures | Importação com caminhos/esquema/hash, replay de planos, consistência banco/arquivos | Testes existentes de transferência passaram; D02, F02 e F08 permanecem. |
| A09 — Security Logging and Alerting Failures | Eventos das ações, feedback em falha, logs e checkpoint de memória | Origem `ia` corrigida em F01; F04 e F06 pendentes. Não foi feita auditoria forense de retenção em produção. |
| A10 — Mishandling of Exceptional Conditions | Upload inválido, falha de cópia, FETCH final negativo e falha SQL durante operações compostas | S01/S05/D01/F01 corrigidos; D02/F06 pendentes. |
| ASVS 5.0 / WSTG 4.2 | Autenticação, sessão, entrada, arquivos, lógica de negócio, comunicação, dados e configuração | Aplicação seletiva baseada em risco; sem declaração de nível de conformidade ASVS. |
| LLM Top 10 2025: LLM01, 02, 05, 06, 08, 10 | Prompt injection, dados sensíveis, validação de saída, autonomia, RAG e consumo; testes `AgenteLeNaHoraEPropoeEscritaSemExecutar`, `CatalogoNaoTemFerramentasProibidas`, `MascaraNoRetornoDeFerramentas`, `PerguntaProjetoNaoEnviaTrechosDeOutrasBibliotecas`, `TetoNaoEnviaNada` | Limites existentes passaram; F01 corrigido; F06 pendente. Não há prova de imunidade semântica a prompt injection nem atestado independente de ZDR. |
| WCAG 2.2 | Operação por teclado, semântica dos controles, mensagens e limites de entrada | U01 e U03 pendentes; U02 corrigido. Contraste, leitores de tela e responsividade visual não foram validados nesta execução. |
| NIST SSDF 1.1 | Verificação de código, dependências, regressão e tratamento dos achados | Relatório, backlog e reproduções entregues. Recomendações de CI e resposta estão abaixo. |

## Inventário priorizado

| ID | Severidade | Estado | Achado | Evidência |
| --- | --- | --- | --- | --- |
| S01 | Alta | Corrigido | Corpo multipart lido antes de autenticar e limitar | Reprodução HTTP + testes de limite/CSRF |
| S02 | Alta | Corrigido | Sair não revogava cookie no servidor | Replay reproduzido + teste de revogação |
| S03 | Alta | Corrigido | Segredo de assinatura de sessão no SQLite/backups | Inspeção + testes do novo modelo |
| S04 | Média | Corrigido | Páginas privadas persistiam em cache/histórico HTMX | Inspeção + teste de cabeçalhos/configuração |
| S05 | Média | Corrigido | Literal IMAP sem limite real e status final ignorado | Servidor IMAP simulado em memória |
| S06 | Baixa | Pendente | Servidor local sem prazo total de leitura/escrita | Endurecimento por inspeção |
| D01 | Média | Corrigido | Falha ao copiar biblioteca deixava backup DB com aparência de sucesso | Falha de cópia reproduzida |
| D02 | Média | Pendente | Queda ao apagar documento pode separar arquivo e banco | Janela de falha identificada no código |
| F01 | Média | Corrigido | Edição de item aprovada à IA podia gravar só parte dos campos | Falha SQL injetada |
| F02 | Média | Pendente | Concluir projeto perde outras edições do mesmo envio | Reprodução usuário e IA |
| F03 | Média | Pendente | Descrição e prazo de projeto não podem ser limpos | Reprodução HTTP |
| F04 | Baixa | Pendente | Fechar dia novamente duplica evento | Reprodução no repositório |
| F05 | Média | Pendente | Captura inválida bloqueia a fila da extensão | Reprodução Node com mocks |
| F06 | Média | Pendente | Extração de memória avança após falha de persistência | Inspeção |
| F07 | Baixa | Corrigido | Atualizador conserva “pronta” de outra release | Testes de respostas HTTP simuladas |
| F08 | Média | Pendente | Captura com data futura bloqueia capturas atuais | Reprodução em banco temporário |
| U01 | Média | Pendente | Anexar arquivo ao assistente não é operável por Tab | Inspeção do HTML/JavaScript |
| U02 | Baixa | Corrigido | “Pronto quando” contava bytes como caracteres | Teste de limite com texto acentuado |
| U03 | Baixa | Pendente | Justificativa de fechamento conta bytes como caracteres | Inspeção |

## Achados de segurança

### S01 — Upload processado antes da autenticação e do limite

**Local:** `internal/web/web.go`, `Servidor.Handler`; leitura de CSRF via `PostFormValue`; rotas `/assistente/arquivo`, `/biblioteca` e `/config/dados/importar`. **Referências:** CWE-400/CWE-770; OWASP A01/A06/A10.

**Problema e impacto:** a leitura de formulário multipart podia acontecer antes de recusar uma sessão ausente. No assistente, o limite do handler era instalado depois de o middleware já ter analisado o corpo. Uma requisição podia consumir memória e arquivos temporários antes de ser recusada. O ataque exige conseguir alcançar o HTTP local; não se presume que o serviço do dono esteja exposto à internet.

**Reprodução:** enviar multipart sem sessão às rotas de upload e observar leitura do corpo; com sessão, enviar 31 MiB ao assistente, incluindo CSRF no corpo ou no cabeçalho. O limite tardio não protegia a leitura anterior. Foram usados leitor instrumentado e diretório temporário, sem inundar disco real.

**Correção aplicada:** autenticação primeiro nas rotas protegidas; `MaxBytesReader` antes de qualquer parse/CSRF; multipart com 1 MiB de memória e remoção dos temporários ao terminar. Respostas 413 para excesso e 400 para formulário malformado. Envelopes: 10 MiB para formulários comuns, 51 MiB para biblioteca (arquivo continua limitado a 50 MiB), 30 MiB para assistente e 64 GiB + 1 MiB para importação.

**Regressão:** `TestAuditoriaLoginAntesDeLerUpload`, `TestAuditoriaLimiteAssistenteAntesDoCSRF` e `TestAuditoriaUploadComCSRFNoFormulario`, em `internal/web/auditoria_test.go`. Verificam zero leitura sem login, 413, limpeza de temporários, preservação do envio legítimo com token no formulário e recusa do token errado sem gravar documento.

**Limite residual:** o tamanho permitido de importação continua grande por contrato do produto; isso não constitui quota total de disco nem timeout de transferência (S06).

### S02 — Logout não revogava sessão

**Local:** `internal/web/login.go`, `sair`; `internal/acesso/acesso.go`. **Referências:** CWE-613; OWASP A07; ASVS sessão.

**Problema:** “Sair” apagava apenas o cookie do navegador. Uma cópia previamente obtida continuava válida até expirar, por até 30 dias. O achado exige posse prévia do cookie; não demonstra um meio adicional de roubá-lo.

**Reprodução:** autenticar, guardar o cookie, fazer POST `/sair` com CSRF e reapresentar o cookie antigo em GET protegido. Antes da correção, a sessão continuava autenticada.

**Correção:** sessão persistida por hash; logout remove a autorização no SQLite antes de informar sucesso. Erro na revogação responde 500 com aviso de que a sessão continua aberta. A revogação resiste à reinicialização e não desconecta outras sessões válidas.

**Regressão:** `TestAuditoriaLogoutInvalidaCookie`, `TestAuditoriaLogoutInformaFalhaDeRevogacao` e `TestAuditoriaSessaoPersisteRevogacaoSemSegredoNoBanco`. Critérios: replay recusado, revogação persistente, segunda sessão preservada e falha de banco nunca apresentada como logout bem-sucedido.

### S03 — Cópia do banco continha chave para fabricar sessões

**Local:** implementação anterior de `internal/acesso/acesso.go`, configuração `acesso.segredo`; backups automáticos do SQLite. **Referências:** CWE-312; OWASP A04/A07.

**Problema:** a chave HMAC usada para assinar o cookie era armazenada junto do hash da senha. Quem obtivesse uma cópia legível do banco ou de backup automático poderia produzir um cookie aceito sem conhecer a senha, desde que também conseguisse alcançar a interface do dono. Exportações sanitizadas são um fluxo diferente; não se afirma que incluíam essa configuração.

**Evidência:** inspeção do armazenamento e da validação HMAC, não exploração em uma instalação real. Permissões do arquivo mitigam a obtenção da cópia, mas não removem a consequência de uma cópia exposta.

**Correção:** tokens opacos de 256 bits de `crypto/rand`, formato `v2`, identificadores SHA-256 no banco e expiração persistida. O hash armazenado não é uma credencial reapresentável. Inicialização remove a chave antiga e rejeita cookies `v1`; alteração de senha e revogação de sessões são uma só transação. Sessões vencidas são limpas ao criar outra.

**Regressão:** os três testes de `internal/acesso/auditoria_test.go` verificam tokens diferentes por login, ausência do token/chave em configuração, rejeição do hash como cookie, migração sem perda da senha, limite exato de expiração, limpeza e rollback completo quando a escrita de senha falha.

**Limite:** acesso de escrita ao banco ou comprometimento do processo/usuário do sistema continua fora da proteção oferecida por uma senha da aplicação. Cópias antigas ainda contêm dados privados; esta mudança elimina a aceitação das antigas assinaturas, não apaga backups existentes.

### S04 — Cache de conteúdo privado no navegador

**Local:** `internal/web/web.go`, `web/templates/_moldura.html`, `web/static/tars.js`. **Referências:** CWE-525; OWASP A02/A04; orientação HTMX para dados sensíveis.

**Problema:** as páginas privadas não tinham uma política geral `no-store`, e o histórico padrão do HTMX podia guardar snapshots HTML em `localStorage`, persistindo depois de sair. O acesso depende do mesmo perfil/origem do navegador ou de comprometimento local; não torna `localStorage` legível por qualquer site.

**Correção:** `Cache-Control: no-store`, `historyCacheSize: 0` e remoção da chave legada `htmx-history-cache` ao carregar o JavaScript. Preferências não sensíveis de interface foram preservadas.

**Regressão:** `TestAuditoriaPaginasPrivadasSemCache` verifica páginas reais renderizadas e configuração do HTMX; `node --check` valida sintaxe. A limpeza foi inspecionada, mas não foi executado um teste de navegador nesta auditoria. Em um futuro teste de browser, semear o cache legado, recarregar, navegar por HTMX, sair e confirmar que conteúdo sensível não reaparece pelo histórico da aplicação.

**Limite:** não é apagamento remoto de cache já existente em um navegador que ainda não carregou a versão nova, nem garantia sobre todas as políticas de back/forward cache de cada browser.

### S05 — Tamanho real de resposta IMAP não limitado

**Local:** `internal/fonte/imap/cliente.go`, `BuscarCorpo`. **Referências:** CWE-400/CWE-20; OWASP A06/A10.

**Problema:** o limite se apoiava no tamanho informado nos metadados, enquanto `io.ReadAll` lia o literal inteiro. Metadados incorretos ou conteúdo/cabeçalhos muito grandes podiam exceder a proteção. O retorno antecipado também ignorava erro final do comando FETCH depois de receber o literal.

**Correção:** leitura por `io.LimitReader` com limite + 1 byte e recusa de mais de 5 MiB; sucesso depende também de `cmd.Close()`. Permanece `BODY.PEEK`, sem marcar mensagem como lida nessa busca.

**Regressão:** `TestAuditoriaCorpoIMAPLimitaBytesRecebidos`, com servidor falso sobre `net.Pipe`: 5 MiB aceitos, corpo maior recusado, cabeçalhos excessivos recusados e status final `NO` propagado. Não usa caixa de e-mail real. O limite é de alocação/conteúdo aceito; drenagem/cancelamento de transporte e prazo de conexão são controles distintos.

### S06 — Falta de prazo total no servidor HTTP local

**Estado:** pendente; endurecimento de baixa severidade. **Local:** `cmd/tars/main.go`, construção de `http.Server`. **Referências:** CWE-400; OWASP A02/A06.

**Evidência:** há `ReadHeaderTimeout=10s` e `IdleTimeout=60s`, mas não há prazo total de leitura de corpo/escrita nem um `MaxHeaderBytes` explícito (vale o padrão de `net/http`). Uma transferência autenticada muito lenta pode reter recursos por tempo indefinido mesmo respeitando o limite em bytes. Não foi feito ataque de carga.

**Correção recomendada:** definir política por operação, por exemplo com deadlines de `http.ResponseController`; limitar cabeçalhos explicitamente e suportar cancelamento. Importar até 64 GiB e chamadas IA exigem prazos diferentes de um formulário comum. Não aplicar um timeout global curto que interrompa transferências legítimas.

**Teste de aceite:** cliente autenticado envia corpo em parcelas abaixo da taxa mínima; conexão deve ser interrompida no limite escolhido, temporários removidos e outras requisições devem continuar funcionando. Repetir com upload legítimo grande, resposta IA lenta e cabeçalho excessivo.

**Distinção:** este achado é do servidor do dono. O painel já configura `ReadTimeout=15s`, `WriteTimeout=30s`, `ReadHeaderTimeout=10s` e limite de cabeçalho de 16 KiB.

## Integridade e recuperação de dados

### D01 — Backup falho deixava snapshot novo elegível

**Local:** `internal/dados/backup.go`, `Backup`; `internal/agendador/agendador.go`, `ultimoBackup`. **Referências:** OWASP A08/A10; tratamento de erro e recuperabilidade.

**Problema:** após `VACUUM INTO`, uma falha retornada pela cópia da biblioteca deixava o novo `tars-*.db`. O agendador usa a existência/data desses arquivos para decidir a próxima cópia; um backup incompleto podia adiar nova tentativa por cerca de 20 horas e parecer utilizável.

**Reprodução:** criar banco temporário e um backup anterior; colocar arquivo comum no lugar da pasta `biblioteca`; executar `Backup`. Antes, retornava erro mas mantinha novo snapshot.

**Correção:** depois do VACUUM bem-sucedido, remover o snapshot novo se falhar a restrição de acesso ou cópia da biblioteca; podar antigos somente depois de concluir. O teste `TestAuditoriaBackupIncompletoNaoPublicaSnapshot` verifica retorno de erro e preservação do backup anterior.

**Limite:** correção para falhas retornadas nesse trecho. Durabilidade perante término abrupto do processo, falha dentro do próprio VACUUM e publicação atômica de DB + biblioteca exigem protocolo de staging/manifesto e ensaios adicionais. Também não altera a política histórica de retenção da biblioteca.

### D02 — Exclusão de documento não recupera queda entre rename e commit

**Estado:** pendente. **Local:** `internal/biblioteca/biblioteca.go`, `Repositorio.Apagar`, por volta das linhas 377–409. **Referências:** OWASP A08/A10; consistência entre recursos.

**Problema:** a exclusão abre transação, apaga linhas, renomeia a pasta para `<id>.apagar`, faz commit e remove a pasta renomeada. O rollback de rename existe para erro retornado por `Commit`, mas não para interrupção do processo. Se cair depois do rename e antes do commit, SQLite reverte as linhas, enquanto a pasta mantém o nome temporário. Não foi encontrada reconciliação de `.apagar` na inicialização.

**Impacto:** documento segue registrado e seus arquivos deixam de ser encontrados. Os bytes podem ser recuperáveis na pasta temporária; não se afirma perda irrecuperável em todos os casos. Esta janela foi identificada por inspeção, sem matar processo de produção.

**Correção recomendada:** registrar intenção durável de exclusão e reconciliar banco/arquivos ao iniciar. Restaurar o nome se o documento ainda existir; concluir limpeza se a exclusão foi confirmada. Tratar falha ao restaurar rename, symlinks e permissões sem remover uma pasta alheia.

**Teste de aceite:** fixture arquivada com arquivo e hash; interromper worker em cada fronteira (antes/depois do rename, antes/depois do commit e antes/depois da limpeza); reiniciar e verificar estado coerente, hash preservado quando não houve confirmação e ausência de duplicação/perda de registros.

## Funcionalidade e fluxo de trabalho

### F01 — Edição de item pela IA tinha commit parcial

**Local:** `internal/web/plano.go`, `executarAcaoPlano`, caso `editar_item`; `internal/itens/edicao.go`. **Referências:** OWASP A08/A10; LLM05, validação e tratamento da execução.

**Problema:** prazo e “pronto quando” eram editados em chamadas separadas, cada uma com sua transação. Se o segundo campo falhasse, a ação retornava erro embora o prazo e seu evento já tivessem mudado. Eventos desses campos também eram atribuídos ao usuário em vez de `ia`.

**Reprodução:** aprovar edição de ambos os campos e injetar trigger SQLite que recusa a segunda escrita. O prazo alterava apesar do erro.

**Correção:** ambos os campos e seus eventos usam a mesma transação e origem `ia`; extraído `EditarProntoQuandoTx`. A aprovação explícita continua necessária.

**Regressão:** `TestAuditoriaEdicaoDoPlanoRevertePrazoSeProntoQuandoFalhar` verifica campos e eventos após erro; testes existentes de execução e aprovação concorrente continuam passando. A atomicidade é dessa ação, não de um plano inteiro com múltiplas ações ou de todo o registro de auditoria global do plano.

### F02 — Conclusão de projeto ignora campos enviados junto

**Estado:** pendente. **Local:** `internal/web/projetos_paginas.go`, `projetoEditar`; `internal/web/plano.go`, caso `editar_projeto`.

**Reprodução:** criar projeto ativo; no mesmo envio mudar nome, descrição, prazo e estado para `concluido`. A resposta é de sucesso e o estado muda, mas os outros campos mantêm valores anteriores. O mesmo acontece ao aprovar proposta IA equivalente. O ramo de conclusão retorna antes de atualizar os campos.

**Impacto:** perda silenciosa de intenção do usuário e divergência entre proposta aprovada e resultado.

**Correção recomendada:** operação transacional única que valide/aplique os campos e conclua com as mesmas regras de tarefas pendentes/descarte. Não corrigir apenas chamando duas operações com commits separados.

**Teste já entregue:** `TestAuditoriaPendenteConclusaoPreservaCampos`, subcasos `usuario` e `ia`, em `internal/web/auditoria_pendencias_test.go`. Hoje falha. Acrescentar pendências sem autorização de descarte, falha de persistência e garantia de rollback de todos os campos.

### F03 — Não é possível esvaziar descrição ou prazo de projeto

**Estado:** pendente. **Local:** `internal/web/projetos_paginas.go`, `projetoEditar`.

**Reprodução:** abrir projeto com descrição e prazo, apagar os dois campos e salvar. O handler interpreta string vazia como “manter valor anterior”. A interface informa sucesso, mas os dados permanecem.

**Correção recomendada:** distinguir chave ausente (edição parcial) de chave presente com valor vazio (limpeza explícita), por presença em `r.PostForm`. Nome obrigatório e outros invariantes continuam validados. Aplicar a mesma distinção a argumentos opcionais de IA quando o contrato permitir limpeza.

**Teste já entregue:** `TestAuditoriaPendenteProjetoPermiteLimparCampos`. Acrescentar envios parciais sem a chave, vazio explícito, data inválida e campos obrigatórios. Não transformar um formulário parcial legítimo em limpeza involuntária.

### F04 — Fechamento repetido duplica histórico

**Estado:** pendente. **Local:** `internal/foco/foco.go`, `FecharDia`.

**Reprodução:** resolver todas as escolhas e chamar fechamento duas vezes. São criados dois eventos `dia_fechado`; `fechado_em` é atualizado novamente. A reprodução sequencial já basta; corrida concorrente não foi demonstrada.

**Correção recomendada:** verificar fechamento e pendências dentro da transação; atualização condicional de dia ainda aberto; verificar `RowsAffected`; repetir deve ser idempotente ou responder “já fechado”, sem segundo evento.

**Teste já entregue:** `TestAuditoriaPendenteFechamentoNaoDuplicaEvento`. Acrescentar duas requisições concorrentes, dia inexistente e inclusão de pendência durante fechamento. Esperado: uma transição, um evento, data original preservada.

### F05 — Resposta permanente de erro paralisa a fila da extensão

**Estado:** pendente. **Local:** `extensao/servico.js`, `transmitirAoTars` e `drenarFila`.

**Reprodução:** fila recebe captura inválida (HTTP 422) e depois válida. A rotina retorna na primeira resposta `!ok`, sem passar à próxima. Em duas tentativas, o mock registrou `envios=["invalida","invalida"]`, com dois itens guardados; a válida não foi tentada.

**Impacto:** captura antiga malformada impede atualização de listas posteriores. O bloqueio dura até correção/intervenção ou eventual expulsão do item pelo limite de 50 entradas; o código não diferencia erro transitório de payload irrecuperável.

**Correção recomendada:** quarentena persistente com payload e motivo para erros permanentes de conteúdo; aviso e ação de reenvio/exclusão na interface; permitir progresso da fila válida. Erros 401/403 exigem corrigir token/política; 429, rede e 5xx devem manter retry/backoff. Não descartar silenciosamente erro permanente nem tratar qualquer 4xx como descartável.

**Teste já entregue:** [reproduzir-extensao.cjs](reproduzir-extensao.cjs), executado com mocks de Chrome/storage/fetch. Hoje falha. Ao corrigir, mover o caso para a suíte `extensao/*_test.cjs` e adicionar reinício do worker, retries, preservação da quarentena e envio concorrente sem perda.

### F06 — Checkpoint de memória avança mesmo quando a gravação falha

**Estado:** pendente. **Local:** `internal/memoria/consolidar.go`, `extrair`, `aplicar` e `marcarExtraida`.

**Evidência por inspeção:** `aplicar` retorna apenas bool. Falhas de banco em criar/corrigir/substituir viram `false`, indistinguível de uma operação ignorada legitimamente. Depois do loop, `extrair` avança `extraida_ate` e retorna sem erro; `marcarExtraida` também ignora o erro de UPDATE.

**Impacto:** se uma operação válida falhar temporariamente e a gravação do checkpoint conseguir, a conversa é considerada consumida sem que a lembrança tenha sido persistida. Uma simples próxima execução não recupera o trecho. Operações de substituição também merecem atomicidade entre criação e vínculo; não foi reproduzida a sequência completa nesta revisão.

**Correção recomendada:** separar “sem mudança” de erro com retorno estruturado; propagar erro de persistência; transacionar alterações e checkpoint ou usar resultados idempotentes por operação. Manter as regras de descarte de saída semanticamente inválida explícitas e diferentes de erro operacional.

**Teste de aceite:** resposta IA simulada válida; trigger provoca falha só na escrita de lembrança, deixando atualização de conversa disponível; exigir erro e checkpoint inalterado. Retirar trigger e repetir: uma lembrança, sem duplicação. Cobrir lote parcial, corrigir, substituir, rollback de evento e falha no checkpoint.

### F07 — Atualizador mostrava release como pronta indevidamente

**Local:** `internal/atualizacao/atualizacao.go`, `Verificar`.

**Problema:** o código atribuía `Nova` antes de compará-la com a tag recebida, mantendo `Pronta` de uma release anterior. Em 404 e releases não elegíveis, alguns campos também continuavam obsoletos. O achado prova estado incorreto na interface/controle, não instalação demonstrada de binário malicioso.

**Correção:** comparar a tag anterior antes de atribuir; limpar prontidão, elegibilidade e referência da release ao receber 404 ou versão inelegível.

**Regressão:** `TestAuditoriaAtualizacaoNaoConservaEstadoDeOutraRelease` usa HTTP simulado para mesma tag, nova tag, draft e 404. Mesma release preserva prontidão; outra tag não herda o estado anterior.

### F08 — Relógio futuro envenena a ordenação das capturas

**Estado:** pendente. **Local:** `internal/captura/captura.go`, `ProcessarParte`, `captura_versao`. **Referências:** CWE-20; OWASP A06/A08.

**Reprodução:** processar captura válida com `capturado_em=2099-01-01T00:00:00Z`; enviar captura atual da mesma fonte/lista/escopo/chave. A segunda retorna `Ignorada:true`. O código valida o formato e impede regressão temporal, mas aceita qualquer instante futuro.

**Impacto:** relógio errado ou cliente autorizado malformado pode congelar atualização daquele escopo até intervenção ou até a data futura. Não é bypass do token da captura.

**Correção recomendada:** tolerância explícita de desvio de relógio com base na hora do servidor; rejeitar ou normalizar futuro excessivo com feedback. Definir recuperação para registros já envenenados e compatibilidade com fila offline. Usar data de recebimento como única ordenação sem estudar fila atrasada também pode causar regressão de dados.

**Teste já entregue:** `TestAuditoriaPendenteCapturaFuturaNaoBloqueiaAtual`, em `internal/captura/auditoria_pendencias_test.go`, com relógio fixo. Cobrir futuro dentro/fora da tolerância, data antiga legítima, timestamps iguais, fusos, fila offline e recuperação de estado já persistido.

## Usabilidade e acessibilidade

### U01 — Anexo do assistente inacessível pelo teclado

**Estado:** pendente. **Local:** `web/templates/_moldura.html`, `.assist-clipe`; `web/static/tars.js`, entrega de arquivos. **Referência:** WCAG 2.2, critério 2.1.1 (Keyboard).

**Evidência:** “Arquivo” é um `<label>` sem `tabindex`, contendo `<input type="file" hidden>`. O label não entra na ordem de Tab e o input fica removido da interação visual/foco. O JavaScript trata seleção de arquivo e arraste, mas não oferece botão de teclado equivalente nessa barra.

**Impacto:** usuário que depende de teclado não consegue abrir o seletor por esse controle. A confirmação foi estática; Playwright/Chromium foi tentado, mas não iniciou por restrição de socket do ambiente, portanto não há confirmação visual/interativa nesta execução.

**Correção recomendada:** botão nativo com nome acessível, acionando o input no gesto do usuário, ou input visualmente oculto de forma que continue acessível com label/foco corretos. Preservar feedback de upload e retorno de foco ao fechar/cancelar o seletor.

**Teste de aceite:** abrir assistente, navegar apenas com Tab/Shift+Tab, abrir seletor com Enter/Espaço, cancelar e conferir foco; selecionar arquivo permitido e verificar feedback. Incluir leitor de tela e zoom de 200%, sem exigir arraste ou mouse.

### U02 — Limite de “pronto quando” usava bytes

**Local:** `internal/itens/edicao.go`, `EditarProntoQuandoTx`.

**Problema:** `len(texto)>200` aplicava limite de bytes UTF-8, mas a mensagem prometia 200 caracteres. Texto em português com acentos atingia o limite antes do informado.

**Correção:** contagem de runes, mantendo 200 pontos de código como limite do domínio. O wrapper de usuário e a ação IA compartilham a validação.

**Regressão:** `TestAuditoriaProntoQuandoContaCaracteres`: 200 `é` aceitos, 201 recusados. Runes não são grafemas visuais; sequências de emoji combinados e HTML `maxlength` (UTF-16) ainda exigem definição uniforme se o produto desejar contagem visual idêntica em todas as camadas.

### U03 — Justificativa ainda tem limite por bytes

**Estado:** pendente. **Local:** `internal/foco/foco.go`, `Resolver`, validação `len(justificativa)>500`.

**Reprodução proposta:** justificativa com 251 letras `é` ocupa 502 bytes e é recusada apesar de ter menos de 500 caracteres. A condição está confirmada por inspeção; não foi adicionado teste dinâmico deste caminho nesta rodada.

**Correção recomendada:** aplicar uma política de contagem documentada e consistente com o formulário e demais campos, por exemplo runes como em U02. Não truncar silenciosamente justificativa do usuário.

**Teste de aceite:** limites 500/501 com ASCII e texto acentuado; emoji e caracteres combinados conforme a política escolhida; confirmar que erro não modifica escolha, item ou evento e que o formulário preserva o texto digitado.

## Testes entregues e como executar

Foram acrescentadas **14 funções de teste na suíte padrão**, com subcasos para cenários positivos, negativos e limites, em:

- `internal/web/auditoria_test.go` — autenticação antes do corpo, multipart/CSRF, cache, atomicidade, Unicode e logout.
- `internal/acesso/auditoria_test.go` — tokens, hash, migração, revogação, expiração e troca de senha atômica.
- `internal/dados/auditoria_test.go` — falha de backup sem publicar novo snapshot utilizável.
- `internal/fonte/imap/auditoria_test.go` — tamanho real e resposta final do FETCH.
- `internal/atualizacao/auditoria_test.go` — estado por release.

Os testes existentes continuam ativos. A alteração em `acesso_test.go` adapta a inicialização ao retorno de erro do novo `Novo`; não remove uma asserção de segurança.

Comandos da suíte que deve passar, a partir da raiz:

```sh
go vet ./...
go test ./...
go test -race ./internal/web ./internal/acesso ./internal/itens ./internal/dados ./internal/ia ./internal/biblioteca ./internal/foco ./internal/memoria ./internal/transferencia ./internal/fonte/imap ./internal/atualizacao
node --test extensao/*_test.cjs
node --check web/static/tars.js
go mod verify
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/tars-auditoria ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /tmp/tars-auditoria.exe ./cmd/tars
govulncheck ./...
```

Nesta máquina foi usado `GOCACHE=/tmp/tars-audit-go-cache`; a ferramenta `govulncheck@v1.9.0` foi instalada em diretório temporário isolado, sem modificar `go.mod`/`go.sum`. A CI existente já exige `go test -race ./...`; nesta execução local o detector de corrida foi rodado nos 11 pacotes listados, não em todos os pacotes.

**Reproduções das pendências — devem falhar enquanto os respectivos bugs existirem:**

```sh
go test -tags auditoria_pendencias ./internal/web ./internal/captura -run TestAuditoriaPendente -count=1
node --test docs/relatorios/auditoria-2026-11-17/reproduzir-extensao.cjs
```

Os quatro testes Go adicionais têm tag explícita `auditoria_pendencias`; reproduzem F02, F03, F04 e F08. O script Node reproduz F05. Não são apresentados como regressões resolvidas nem como parte da suíte verde. A tag foi usada somente nos novos critérios ainda não atendidos, sem desabilitar testes preexistentes. Ao corrigir cada bug, mover seu teste para a suíte padrão e removê-lo da lista de pendências. F02 tem dois subcasos (usuário e IA), portanto o total é de seis cenários reproduzidos em cinco achados.

## Sequência recomendada para as próximas correções

1. **F08 e F05:** recuperar capturas congeladas, separar erros permanentes/transitórios e garantir progresso sem perda silenciosa. São complementares: recusar data futura sem uma estratégia de fila pode manter o bloqueio da extensão.
2. **F02 e F03:** corrigir o contrato de atualização de projetos, com transação única para edição + conclusão e distinção entre vazio e ausência.
3. **D02 e F06:** incluir recuperação por reinício e propagação de falhas de persistência. Exigem projeto transacional e testes de injeção de falha; não devem ser resolvidos apenas ignorando erros ou repetindo tudo.
4. **U01, U03 e F04:** restaurar operação por teclado, padronizar contagem e tornar fechamento idempotente.
5. **S06:** estabelecer deadlines e limites adequados por rota, com ensaio de transferência legítima.

Em paralelo, como evolução preventiva e não como novas vulnerabilidades comprovadas: fixar Actions por SHA com atualização automatizada; conferir a versão efetiva do Go na distribuição; manter inventário dos conversores externos; acrescentar fuzzing de MIME/captura/ZIP e testes de navegador; ampliar invariantes que hoje dependem de busca textual com testes de comportamento; testar recuperação de backup após término abrupto em diferentes etapas.

## O que foi preservado e o que não foi validado

O painel sem senha na LAN é previsto em `docs/spec-v0.4.md`. Foram preservados servidor de leitura separado, filtragem de conteúdo privado e testes que recusam escrita. Isso não elimina o risco de um observador da mesma rede ver as informações deliberadamente publicadas; sua adequação depende do ambiente de implantação. Não foi adicionada autenticação ao painel contrariando essa decisão de produto.

As invariantes de rede e execução existentes passaram: não houve inclusão de envio de e-mail/mensagens, ferramenta de escrita livre da IA ou comando shell dinâmico. O uso normal do IMAP continua em leitura; exceções explícitas de ações de e-mail continuam nos fluxos já aprovados pelo usuário.

Máscaras de dados, tetos de IA, restrição de host e parâmetros de retenção zero foram avaliados no código e nos testes simulados. Máscaras por padrão não equivalem a anonimização completa, e a configuração enviada não prova a retenção efetiva de terceiros. Não foram usadas chamadas pagas reais nem adversarial testing semântico com todos os modelos.

Limites concretos desta execução:

- Browser: Chromium/Playwright instalado, mas lançamento falhou com `socket() failed: Operation not permitted`. Não há execução nova de navegação visual, responsividade, contraste ou leitor de tela. Relatórios antigos de UI no repositório são apenas contexto.
- Integrações reais: IMAP, Expresso/eProtocolo, OpenRouter e cofre do SO não foram exercitados com contas reais; os casos marcados para uso real não integram a garantia da suíte padrão.
- Windows: cross-build bem-sucedido; não foi executado o programa em Windows nem validado ACL/cofre/instalador no sistema.
- Resiliência: sem ensaio de falta de energia, esgotamento real de disco, vazamento de descritores sob carga longa ou teste de intrusão na rede de produção.
- Dependências: scanner Go sem achados conhecidos na versão/base descritas; não é análise de vulnerabilidades de navegador, sistema operacional, PDF converter ou de toda a cadeia de publicação.
- Não foi produzida uma cobertura requisito a requisito de ASVS, uma certificação de acessibilidade, nem uma prova de segurança do projeto inteiro.

## Referências consultadas

- [OWASP Top 10:2025](https://top10.owasp.org/2025/) — classificação de risco da aplicação.
- [OWASP ASVS 5.0](https://asvs.owasp.org/) — famílias de requisitos de verificação.
- [OWASP WSTG 4.2](https://wstg.owasp.org/v4.2/) — orientação de testes de segurança web.
- [OWASP Top 10 for LLM Applications 2025](https://genai.owasp.org/llm-top-10/) — ameaças em IA, ferramentas e RAG.
- [NIST SP 800-218, SSDF 1.1](https://csrc.nist.gov/pubs/sp/800/218/final) — desenvolvimento e tratamento de vulnerabilidades.
- [WCAG 2.2](https://www.w3.org/TR/WCAG22/) — acessibilidade, especialmente operação por teclado.
- [HTMX: histórico e dados sensíveis](https://htmx.org/attributes/hx-history/) — armazenamento de histórico no cliente.
- Especificações locais: `docs/spec-v0.1.md`, `docs/spec-v0.2.md`, `docs/spec-v0.3.md`, `docs/spec-v0.4.md`, `docs/spec-v0.5.md`, `docs/spec-dados.md`, `docs/spec-triagem-revisao.md`, `docs/roteiro.md`.
