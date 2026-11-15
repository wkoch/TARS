---
title: Vermelho da magnitude é relativo à lista e limitado a 5 itens
author: William
date: 2026-11-15
branch: main
cost: { minutes: 55, tokens: 249721 }
id: l-4036a172
scope: repo
status: active
src: agent
touches:
  - web/templates/ia.html
  - web/templates/ia_planos.html
  - web/templates/ia_prompts.html
  - DESIGN.md
  - docs/prototipo-v2.html
  - docs/spec-interface-v2.md
  - internal/web/grafico_test.go
  - internal/web/prompts.go
  - internal/web/web.go
  - web/static/tars.css
---

## Decided
A magnitude (o ponto de 4 tamanhos nas listas) usa cortes relativos aos itens abertos: os 10% de maior score, no máximo 5, ficam vermelhos (m4); os 20% seguintes m3; os 30% seguintes m2; o resto m1. Na coluna de Hoje, os vencidos ficam recolhidos sob um contador vermelho, separados dos prazos da semana.

## Tried and ruled out
Cortes fixos no score (>=8 vermelho): a escala do score mudou com os fatores (vence hoje +30, pedido de núcleo +17,5, IA +10,5) e os scores vão de 20 a 67, então todas as linhas da Fila e da Entrada ficavam vermelhas. Só 10% sem teto: a Fila mostra os de maior score primeiro, e os 10 vermelhos caíam todos seguidos na primeira página.

## Watch out
Os cortes são calculados sobre todos os itens abertos (novo, triado, no_foco, aguardando), não sobre a página exibida; por isso a Entrada pode não ter nenhum vermelho quando os mais urgentes já estão na fila.

In the code: internal/web/folha.go (cortesMagnitude, cortesDe, magnitude), internal/web/foco.go (prazosSemana devolve prazosHoje), web/templates/hoje.html (details.vencidos), teste TestMagnitudeEPorque.
