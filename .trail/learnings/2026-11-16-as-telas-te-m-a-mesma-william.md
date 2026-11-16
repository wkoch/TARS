---
title: "As telas têm a mesma largura máxima de 80rem, inclusive o Hoje; o ocre de projeto parado nas capas fica"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 17, tokens: 57913 }
id: l-bf87e4c7
scope: repo
status: active
src: agent
touches:
  - ".impeccable/critique/2026-11-16T02-32-04Z__web-templates.md"
  - ".impeccable/critique/2026-11-16T03-53-08Z__web-templates.md"
  - DESIGN.md
  - internal/web/config.go
  - internal/web/formularios_test.go
  - web/static/tars.css
  - web/templates/config.html
  - web/templates/ia_prompts.html
  - web/templates/projeto.html
---

## Decided
Em 16/11/2026, na 5ª crítica, o dono decidiu que o Hoje segue a mesma largura máxima das outras telas (80rem na área de conteúdo); em 1822px sobra margem à direita e isso está certo. Também decidiu manter o selo ocre "parado há N dias" nas capas de projeto, mesmo quando aparece em quase todas, com a contagem vermelha só no topo da página.

## Tried and ruled out
Hoje sem o limite, com a coluna da direita até a borda em telas largas (como dizia um aprendizado de 15/11 sobre conferir a interface): recusado; vale uma largura para todas as telas. Selo neutro nas capas, sem cor de sinal: recusado; o ocre é o segundo sinal e continua.

## Watch out
O aprendizado de 15/11 "Para conferir a interface…" ainda fala em coluna até a borda; esta decisão vem depois e prevalece.

In the code: web/static/tars.css (.area main{max-width:80rem}, .velho-2, .velho-3).
