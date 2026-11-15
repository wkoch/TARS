---
title: Mutações contínuas adiavam a coleta do eProtocolo indefinidamente
author: William
date: 2026-11-15
branch: codex/transferencia-dados-e-polimento
id: l-8cad763c
scope: repo
status: active
src: agent
touches:
  - extensao/conteudo.js
  - extensao/servico.js
  - internal/fonte/eprotocolo/protocolos_local.go
---

## Decided
Listas do eProtocolo são trocadas por AJAX no mesmo documento e endereço. O coletor precisa limitar a espera por mutações e incluir os filtros na identidade da captura. O diagnóstico deve separar estrutura encontrada de envio recebido, sem conteúdo de células, URL, filtros ou credenciais.

## Tried and ruled out
O debounce anterior cancelava e remarcava a coleta em toda mutação. No Chromium com amostra fictícia e mutações a cada 25 ms enviou zero capturas, enquanto o agendamento limitado enviou a lista. Hash somente do HTML também descartava troca de local com linhas iguais. Não foi necessário ampliar permissões nem acessar iframe: a estrutura informada pelo dono não tinha quadros.

## Watch out
Bootstrap pode migrar title para data-bs-original-title ou aria-label. Preservar os três na leitura. Clonar só tabela e paginação; copiar o ancestral pode incluir dados da conta e formulários. Não persistir HTML real fornecido pelo usuário em testdata ou commits. Recarregar a extensão e as páginas abertas é necessário para trocar o content script.

In the code: extensao/conteudo.js, extensao/conteudo_test.cjs, extensao/servico.js, internal/fonte/eprotocolo/protocolos_local.go. Versão 0.2.1.
