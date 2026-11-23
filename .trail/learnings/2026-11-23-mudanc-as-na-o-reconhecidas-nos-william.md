---
title: Mudanças não reconhecidas nos registros de design ficam fora da release e foram descartadas
author: William
date: 2026-11-23
branch: main
cost: { minutes: 7, tokens: 67906 }
id: l-fe28b48c
scope: repo
status: active
src: agent
touches:
  - ".impeccable/design.json"
---

## Decided
Em 23/11/2026, ao preparar um commit e uma release sem código novo desde a v0.7.1, o dono escolheu descartar seis arquivos modificados em `.impeccable/` que já estavam no diretório antes da sessão. Não entraram em commit nem em release.

## Tried and ruled out
Commitar essas mudanças como v0.7.2: elas removiam o breakpoint de celular de 44rem e as regras de `@media` dos registros de design, sem origem conhecida, e um release com só isso não teria conteúdo de produto.

## Watch out
- `.impeccable/` está no `.gitignore`, mas os arquivos continuam versionados, então aparecem como modificados e podem ser adicionados por engano.
- Antes de descartar, o diff foi salvo em um patch no scratchpad da sessão; essa pasta pode ser limpa.

In the code: .gitignore (linha 33, `/.impeccable/`), .impeccable/design.json, .impeccable/surfaces/*.md.
