---
title: "Cores de projeto saem dos tons de sinal: nada de azul, vermelho ou ocre para distinguir projetos"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 20, tokens: 95049 }
id: l-11fd0373
scope: repo
status: active
src: agent
touches:
  - ".impeccable/critique/2026-11-16T02-32-04Z__web-templates.md"
  - internal/web/interface_test.go
  - web/static/tars.css
  - web/static/tars.js
  - web/templates/_folha.html
  - web/templates/_moldura.html
  - web/templates/hoje.html
  - DESIGN.md
  - internal/projetos/projetos.go
---

## Decided
Em 16/11/2026, depois da crítica de todas as telas (28/40), o dono escolheu: projetos continuam com marca de cor, mas em tons que não se confundem com os sinais do sistema (azul só de foco, vermelho de prazo, ocre de aviso). Os projetos existentes são remapeados para os tons novos. Também escolheu atacar os cinco problemas da crítica, começando pelos contadores e pela cor, um comando por vez com commit e push a cada etapa.

## Tried and ruled out
Tirar a cor dos projetos e distinguir só por inicial ou forma em tinta: mais fiel ao "instrumento calmo", mas o dono preferiu manter a cor. Manter a paleta atual e registrar a exceção no DESIGN.md: recusado, porque o azul #2a55b8 quebra a regra "Azul É Foco" e o vermelho e o ocre da paleta disputam com os sinais de prazo.

## Watch out
Junto com a paleta: "parado há N dias" deve ser ocre e só vermelho após o último limiar; a contagem da Entrada e as tags da Biblioteca ficam neutras; o gráfico da IA não usa ocre como série.

In the code: internal/projetos/projetos.go:34 (Cores), web/static/tars.css .cor-* (linha ~338), snapshot .impeccable/critique/2026-11-16T02-32-04Z__web-templates.md.
