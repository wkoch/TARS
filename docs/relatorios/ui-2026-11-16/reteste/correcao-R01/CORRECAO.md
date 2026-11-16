# R01 corrigida e validada — 16/11/2026

**Resultado: 76/76 verificações de navegador passaram, sem exceções JavaScript não tratadas. A pendência R01 da correção 04 está resolvida nos cenários testados.**

## Alteração

[recarregarItemPagina](/var/home/wkoch/Projetos/TARS/web/static/tars.js:693) agora identifica cada atualização por um número crescente. Antes de agir sobre a resposta, confere se ela ainda pertence à atualização mais recente e ao item da mesma URL. Essa conferência ocorre depois dos cabeçalhos e depois da leitura do corpo.

A substituição procura o elemento atualmente conectado à página. Não conserva a referência ao elemento que outra resposta já pode ter retirado da tela. Erros de solicitações antigas são ignorados; uma falha da solicitação atual conserva a recuperação por recarregamento.

Não houve mudança de regra de produto, dependência ou saída de rede. A alteração do aplicativo ficou em `web/static/tars.js`.

## Confirmação do caso que falhava

| Execução | Respostas liberadas | Chip ao terminar | Servidor |
|---|---|---|---|
| Antes, commit `5df906f` | 11/12, depois 22/12 | **11/12 — incorreto** | 22/12 |
| Depois desta correção | 11/12, depois 22/12 | **22/12 — correto** | 22/12 |

O teste usa respostas reais da demonstração, retidas pelo Playwright. A segunda data não foi apenas conferida visualmente: a consulta independente ao servidor também a confirmou.

![Último prazo corretamente exibido](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/evidencias/R01-ultimo-prazo.png)

## Testes executados

| Lote | Resultado |
|---|---|
| Suíte funcional ampliada | **58/58** |
| Confirmações isoladas de R01 e controles | **9/9** |
| Script básico de regressão | **9/9** |
| `go vet ./...` | Passou |
| `go test ./...`, incluindo invariantes | Passou |
| Build Linux com `CGO_ENABLED=0` | Passou |
| Build Windows/amd64 com `CGO_ENABLED=0` | Passou |
| `trail check --base e944551` | Sem conflitos bloqueantes |

As confirmações isoladas cobriram:

- Respostas na ordem das gravações e na ordem inversa.
- Gravações sequenciais, como controle.
- Falha HTTP antiga e falha de rede antiga chegando depois da edição nova, sem recarregar a página.
- Corpo da resposta antiga atrasado **depois** dos cabeçalhos.
- Falha da atualização atual, conservando a recuperação por recarregamento.
- Formatação de pesos com vírgula e navegação por toque.

Os 58 cenários repetiram os dez achados originais e fluxos de Hoje, Focar, abertura/fechamento, itens, delegação, agendas, memória, projetos, Biblioteca, backup, autenticação, tema, toque, reflow de 200% e movimento reduzido. Não foram observadas regressões nesses cenários.

## Isolamento e rastreabilidade

- Base do trabalho: commit `e944551`, com a alteração descrita acima.
- SHA-256 do JavaScript validado: `f757e2fa4157bba0b45c3697ef4bc8f5a68c0bd447b01dd7d930d55ef1c4b95c`.
- Linux: `8ba25adcfd2b412c95a5fe50c1c814f0adc0665e44d6efa22f925128cc371bb4`.
- Windows: `4a4ef73b72b7fc2345f0bac192a1aa212c9466d801a7603779392926a004c889`.
- Playwright 1.57.0 e Chromium no Linux; demonstração nova em `127.0.0.1:7893`, banco/arquivos em `/tmp/tars-ui-correcao-r01-20261116`.
- Dados exclusivamente fictícios, IA desligada e cofre isolado. O aplicativo habitual não foi utilizado. O servidor de teste foi encerrado ao concluir o trabalho.
- Os scripts receberam parâmetros para diretório de saída e arquivos temporários, preservando as evidências anteriores. O relatório que mostrava a falha permanece como registro histórico.

Os limites operacionais anteriores continuam: estes testes não certificam integrações IMAP/IA reais, execução no Windows, outros navegadores ou ausência absoluta de falhas em estados não exercitados.

## Evidências

- [Resumo estruturado](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/resumo.json)
- [58 cenários funcionais](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/funcional.json)
- [9 confirmações isoladas](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/confirmacoes.json)
- [9 testes básicos](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/script-basico.json)
- [Trace da correção](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/evidencias/R01-trace.zip)
