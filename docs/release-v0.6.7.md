## O que mudou

Correções dos dez achados da auditoria de uso de 16/11/2026 e da pendência
encontrada no reteste independente.

**Itens e Biblioteca**
- Fechar um painel e abrir outro invalida o carregamento anterior. Respostas atrasadas não trocam o item ou documento escolhido por último.
- Hoje, Amanhã e os demais atalhos de prazo prevalecem sobre a data anterior; **Tirar o prazo** realmente remove a data.
- A página inteira do item atualiza prazo e score depois de salvar. Duas gravações rápidas conservam a última atualização, mesmo com respostas fora de ordem; erros antigos não recarregam a página.

**Abrir o dia e criar itens**
- A prévia e o envio seguem a ordem em que os itens foram marcados, incluindo desmarcar e marcar novamente.
- **Já pôr no dia** explica quando o item ficou na fila por falta de dia aberto, folha cheia ou dia fechado.

**Configuração, memória e prompts**
- Pesos recusam `NaN` e infinito; lembretes recusam horários impossíveis sem gravar a alteração.
- Hábitos adiados ficam em **Adiados por você**, com a data até quando foram adiados.
- O editor de prompts recupera os controles simples das agendas que eles representam e mostra somente os campos utilizados pela recorrência escolhida. Cron avançado é preservado.

## Validação

- **76/76 verificações de navegador aprovadas** na rodada final: 58 cenários funcionais, nove confirmações de concorrência e nove testes básicos, com dados fictícios no Chromium/Linux.
- `go vet`, suíte Go com invariantes e builds Linux/Windows sem CGO aprovados.
- Evidências no [relatório da correção final](https://github.com/wkoch/TARS/blob/v0.6.7/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/CORRECAO.md).

As verificações com dados fictícios não substituem os aceites das integrações
IMAP/OpenRouter reais, da extensão nos sistemas do trabalho e do aplicativo em
execução no Windows. Esses limites permanecem registrados nos relatórios.

## Baixar e atualizar

- Windows amd64: **tars-windows.exe**.
- Linux amd64: **tars-linux**.
- **SHA256SUMS** e arquivos `.sha256`: conferência dos downloads, também exigida pelo atualizador.

Feche o TARS, substitua o executável e abra novamente. Esta versão não
acrescenta migração ao banco nem altera a extensão do navegador. Dados e
credenciais permanecem nos seus locais habituais.
