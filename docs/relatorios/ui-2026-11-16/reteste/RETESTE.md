# Reteste independente das correções de UI — 16/11/2026

> **Atualização posterior — R01 corrigida e validada:** 76/76 verificações de navegador e as quatro verificações Go passaram. A pendência abaixo é histórica. [Ver a correção e as evidências](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/CORRECAO.md).

**Resultado: aceite com pendência. Nove achados foram confirmados como corrigidos nos cenários exercitados; a correção 04 continua parcial quando duas edições de prazo se sobrepõem. Não é possível confirmar ausência de falhas remanescentes.**

Os nove testes do script de regressão passam depois de ajustar o teste de horário ao novo campo nativo. Isso, sozinho, não basta: a bateria ampliada e uma confirmação isolada reproduziram a pendência R01 duas vezes.

O código do aplicativo não foi alterado neste reteste. Foram acrescentados testes, evidências e esta avaliação; o único ajuste em arquivo anterior foi no teste de horário do script de regressão, além da anotação de resultado no relatório histórico.

## Versão e isolamento

- Commit testado: **`5df906fecdeeb94535bc2747855a25681e27c87b`**, “corrige os 10 problemas da auditoria de uso de 16/11”.
- Binário recompilado desse código e iniciado em **`127.0.0.1:7892`**. Foi usada outra porta para evitar confundir o JavaScript embutido de um processo antigo com a correção nova.
- Banco novo de demonstração em `/tmp/tars-ui-reteste-20261116/dados`, gerado pelo próprio `internal/demonstracao`. Estados extras de hábitos, lembranças e fichas são inventados. A folha do dia foi removida somente dessa demonstração para testar a abertura do começo.
- Playwright **1.57.0**, Chromium Headless Shell no Linux. O número completo do Chromium está nos resultados funcionais.
- IA desligada, painel público desligado e cofre isolado. Não houve operação em e-mail real, chamada paga à IA, instalação de atualização ou acesso aos dados habituais do dono.
- A instância de teste foi encerrada ao concluir o trabalho.

## Resultado por achado original

| ID | Achado | Resultado do reteste | Evidência exercitada |
|---|---|---|---|
| 01 | Item anterior substitui último item aberto | **Corrigido nos casos testados** | Resposta atrasada, fechar/reabrir, identidade do campo do segundo item; com e sem `AbortController`; fechar com erro antigo pendente |
| 02 | Documento anterior substitui último documento aberto | **Corrigido nos casos testados** | Dois documentos diferentes, resposta atrasada, Escape e nova abertura; com e sem `AbortController`; edição/versão do documento continuam funcionando |
| 03 | Atalhos/remover prazo mantêm data antiga | **Corrigido** | Hoje, Amanhã, Sexta, +5 dias úteis e Tirar o prazo; conferência após atualização e após recarregar |
| 04 | Página inteira não atualiza chip de prazo | **Parcial — R01 permanece** | Uma edição e edições sequenciais passam, preservando o aviso e sem reload completo; duas atualizações sobrepostas podem deixar o chip antigo |
| 05 | Abertura ignora ordem das marcações | **Corrigido** | Marcar, desmarcar, remarcar; prévia, `FormData`, corpo do POST e folha após recarregar têm a mesma ordem; limite de seis continua funcionando |
| 06 | Peso `NaN` aceito | **Corrigido** | `NaN`, `+Inf`, `-Inf`, `Infinity`, `-Infinity`, `1e999` recusados sem persistir; valor finito com vírgula aceito |
| 07 | Horário impossível salvo | **Corrigido** | `type=time` no navegador e rejeição no servidor ao contornar só a barreira nativa no teste; horário anterior preservado; `00:00`, `23:59` e vazio aceitos |
| 08 | Já pôr no dia ignorado sem motivo | **Corrigido** | Sem dia aberto, folha cheia e dia fechado mostram motivos específicos; com dia aberto e vaga o item entra na folha |
| 09 | Adiamento de hábito sem feedback | **Corrigido** | Proposta vai para “Adiados por você”, mostra “Adiado até” e conserva a informação após recarregar; aceitar antes da data continua possível |
| 10 | Editor de agenda mostra campos incompatíveis | **Corrigido** | Criar, reabrir e salvar semanal, diário, dias úteis, mensal, uma vez e cron avançado; valores, visibilidade e habilitação coerentes; cron avançado conservado |

No teste 05, a ordem esperada, enviada e persistida foi a mesma: **`[2, 194, 222]`**, após marcar e remarcar em sequência diferente da posição na lista. Não foi verificada apenas a aparência da prévia.

## Pendência R01 — [P2] Atualizações sobrepostas da página inteira conservam a primeira resposta

**Relação:** extensão do achado original 04. É uma correção incompleta sob concorrência. Não foi estabelecido que seja uma regressão nova em relação ao código anterior à correção: naquele código o chip já ficava desatualizado no caso simples.

**Local:** [recarregarItemPagina, tars.js:692](/var/home/wkoch/Projetos/TARS/web/static/tars.js:692), chamado após salvar em [tars.js:680](/var/home/wkoch/Projetos/TARS/web/static/tars.js:680).

### Reprodução confirmada

1. Abrir um item fictício em página inteira.
2. Definir o prazo como **11/12/2026** e clicar em **Salvar prazo**.
3. Reter temporariamente a resposta GET que atualizaria o corpo do item. A resposta contém o estado real do servidor nesse momento, com 11/12.
4. Antes dessa resposta chegar à tela, abrir novamente o prazo, definir **22/12/2026** e salvar.
5. Reter também a segunda resposta GET, que contém 22/12.
6. Liberar a resposta de 11/12 e depois a de 22/12.

Os dois POSTs são processados normalmente. Não se substitui seu conteúdo por dados artificiais; apenas se controla quando as respostas GET reais chegam ao navegador.

**Esperado:** ao terminar, chip e campo exibem **22/12**, a última data persistida.

**Observado:** o chip ficou em **“Prazo: 11/12”**, embora uma consulta independente ao servidor devolvesse o campo com **22/12**. Isso foi reproduzido na suíte ampliada e novamente em outro item criado pela confirmação isolada (`/item/300`, exclusivamente fictício).

![Chip antigo após a segunda gravação](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/evidencias/R01-chip-antigo.png)

**Impacto:** o usuário vê uma confirmação/estado visual que não corresponde ao último dado salvo. Pode tentar salvar novamente ou acreditar que o segundo clique não funcionou. Não foi constatada perda da segunda data no banco neste caso.

### Causa verificada

`recarregarItemPagina` captura `.item-pagina` na variável `atual` **antes** de aguardar o `fetch`. As duas chamadas ficam com referência ao mesmo elemento.

- A primeira resposta troca esse elemento por um novo.
- A segunda resposta chama `replaceWith` no elemento antigo, que já está desconectado do documento.
- Essa segunda troca não atualiza a tela e não produz exceção JavaScript.

O cancelamento/controle de identidade acrescentado aos painéis não existe para essa atualização da página inteira.

**Controles executados:**

| Sequência | Resultado |
|---|---|
| Uma gravação, esperar atualizar, depois outra | Passou; último prazo exibido corretamente |
| Duas gravações sobrepostas; liberar resposta mais nova primeiro | Passou no cenário testado |
| Duas gravações sobrepostas; liberar resposta mais antiga primeiro | **Falhou duas vezes; chip antigo e servidor com data nova** |

**Recomendação para fechar o aceite:** coordenar a identidade/geração das atualizações da página inteira e conferir o elemento atualmente conectado antes de substituir. Repetir ambas as ordens de resposta; atualizar apenas a referência do elemento, sem impedir uma resposta antiga de prevalecer, não protege todas as sequências.

**Artefatos:** [confirmação isolada](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/confirmacoes.json), [suíte ampliada](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/funcional.json), [script](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/scripts/confirmar.cjs), [trace](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/evidencias/R01-trace.zip).

## Bateria de regressão executada

Foram registradas **432 verificações**, incluindo a execução inicial do script e as confirmações:

| Lote | Verificações | Resultado bruto | Triagem |
|---|---:|---|---|
| Script original, sem ajuste | 9 | 8 passaram, 1 falhou | Tentativa de preencher `99:99` em `type=time` bloqueada pelo Playwright; não era falha do servidor |
| Script original com teste de horário ajustado | 9 | **9 passaram** | Validação nativa e rejeição do servidor conferidas |
| Matriz de navegação/interface | 351 | **351 passaram** | 225 percursos de navegação/guias; 44 telas, 44 grupos de menus/dobras, 33 combinações de tamanho/tema e 5 verificações de histórico |
| Suíte funcional ampliada | 58 | 55 passaram, 3 falharam | R01 confirmada; outras duas eram asserções de formatação localizada e espera de navegação, corrigidas e verificadas separadamente |
| Confirmações isoladas | 5 | 4 passaram, 1 falhou | R01 reproduzida novamente; controles e os dois testes ajustados passaram |
| **Total bruto** | **432** | **427 passaram; 5 falhas registradas** | **2 ocorrências do mesmo defeito R01 e 3 problemas da bateria resolvidos no reteste** |

### Fluxos relacionados que passaram

- Hoje: marcar/desmarcar e contadores; modo Focar; trocar linha com cancelamento e confirmação; preencher seis vagas; fechar o dia, mudar motivo e travar a folha fechada.
- Novo: segmentos Item/Nota/Tarefa, cancelar, Escape; criar nota e triar; mensagens para falta de dia, folha cheia e dia fechado.
- Itens: pronto quando, escape de conteúdo não confiável, delegar pelo painel, anotar, registrar cobrança e voltar para mim; prazo sequencial com HTMX ainda ativo depois de atualizar o corpo.
- Entrada e Fila: filtros/vazio/limpar, paginação, busca de nota triada e controle de resposta antiga na leitura.
- Projetos: criar/editar, refletir título, adicionar/reordenar/concluir/reabrir tarefas; isolamento da biblioteca de projeto.
- Biblioteca: criar pasta/documento, fechar/reabrir, editar conteúdo e metadados, nova versão, mover, histórico, download, arquivar/desarquivar.
- Memória: adiamento/aceite/pausa/reativação de hábito; editar/arquivar/reativar lembrança; voltar ficha anterior gerando nova versão.
- Dados: exportar backup, conferir prévia, preparar e cancelar restauração.
- Interface: paleta/busca, atalhos, foco do modal, tema e persistência; navegação por toque em sete telas; reflow equivalente a zoom 200% e movimento reduzido.
- Autenticação: sair, impedir acesso não autenticado à configuração e entrar novamente.

Não foram capturadas exceções JavaScript não tratadas nos lotes funcionais e de navegação. A ausência de exceção não detecta R01, que falha silenciosamente.

### Ajustes feitos na bateria, sem alterar o aplicativo

1. **Horário:** o script antigo tentava preencher `99:99` diretamente em `input type=time`. O navegador agora recusa esse valor antes do POST. O teste foi ajustado para primeiro verificar o tipo nativo e então trocar o tipo só no DOM de teste, permitindo enviar a entrada inválida e comprovar que o servidor também a rejeita. O horário anterior foi preservado.
2. **Vírgula:** a UI exibe `30,5`, enquanto a gravação normaliza para `30.5`. A asserção inicial comparava texto com ponto; a conferência numérica normalizada passou. Não era regressão do score. O peso original foi restaurado.
3. **Toque:** uma asserção lia a URL imediatamente após o toque. Passou com espera explícita pela navegação resultante do **mesmo toque**, sem repetir a ação.

Os JSONs mantêm os resultados originais e recebem uma classificação de triagem. Não foram apagadas falhas para produzir um resultado positivo.

## Verificações do repositório

As quatro verificações exigidas passaram no código testado:

```text
go vet ./...
go test ./...
CGO_ENABLED=0 go build -o /tmp/tars-ui-reteste-20261116/tars ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /tmp/tars-ui-reteste-windows.exe ./cmd/tars
```

`git diff --check` passou. `trail check` terminou sem conflitos bloqueantes; a ferramenta limitou a análise aos primeiros 400 KB do diff e apontou correspondências documentais não bloqueantes, sem mudança de regra do aplicativo.

Foi usado `GOCACHE` temporário; a suíte Go foi executada com sockets locais permitidos para seus servidores simulados, incluindo invariantes. Nenhum binário habitual foi substituído.

SHA-256 dos binários produzidos:

- Linux: `026c9bfd7725257d206220e777b985d4aff51c649cf1e4526c222b3ff30e7559`
- Windows: `bbf6b59371cecdba34cd2bc993633260ec7bfa934a4afd4790818ce5f42197d9`

## Limites do aceite

Este reteste não comprova ausência absoluta de regressões. Exercitou o commit indicado no Chromium/Linux, com dados fictícios, e encontrou uma pendência concreta.

Continuam fora da comprovação operacional: IMAP real e MOVE/desfazer, chamadas reais OpenRouter, cofre e extensão reais, instalação de atualização, substituição efetiva do banco após reiniciar, Windows em execução, Firefox/WebKit, dispositivo físico, painel de outro PC e auditoria integral de leitor de tela/contraste/carga. O build Windows e testes simulados não substituem esses aceites.

**Conclusão:** as correções melhoraram os dez fluxos originais e nove achados tiveram seus critérios confirmados. A página inteira do item ainda precisa resolver R01 para completar a correção 04. O script básico 9/9 e a suíte Go verde não autorizam, neste estado, declarar o conjunto sem falhas remanescentes.

## Arquivos para revisão

- [Resumo estruturado](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/resumo.json)
- [Casos e triagem em CSV](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/casos.csv)
- [Navegação](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/navegacao.json)
- [Suíte funcional](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/funcional.json)
- [Confirmação isolada](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/confirmacoes.json)
- [Script original, execução antes do ajuste](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/script-existente.json)
- [Script ajustado, resultado 9/9](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/script-ajustado.json)
- [Preparação e instruções dos testes](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/scripts/README.md)

As capturas e o trace contêm exclusivamente a demonstração fictícia. Não incluem a sessão do aplicativo real do dono.
