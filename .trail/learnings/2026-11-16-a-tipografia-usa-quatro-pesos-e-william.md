---
title: A tipografia usa quatro pesos e um degrau de contador; o peso 600 saiu
author: William
date: 2026-11-16
branch: main
cost: { minutes: 7, tokens: 166711 }
id: l-5dfa718c
scope: repo
status: active
src: agent
touches:
  - DESIGN.md
  - web/static/tars.css
---

## Decided
Em 15/11/2026 (typeset de todas as telas): pesos só 400, 500, 700 e 800. O 600 ficava ao lado do 700 sem separar papel nenhum. Rótulo de seção (nome de bloco em painel, lateral, menu, paleta e cabeçalho de tabela) é um só: 0.8125rem, 700, tinta-2, sem caixa alta. O tamanho 0.75rem só serve para número dentro de pílula e kbd; metadado e porquê ficam em 0.8125rem.

## Tried and ruled out
Manter o .75rem como legenda pequena da v2: criava dois tamanhos de metadado quase iguais e deixava o porquê da Fila diferente do de Hoje.

## Watch out
Ao comparar antes e depois com dois binários na mesma porta, confira com `ss -ltnp | grep 7878` qual processo está escutando. O servidor antigo continuou de pé, o novo falhou com "porta em uso" e as capturas de "depois" saíram da versão velha.
Os únicos tamanhos literais permitidos são os de ícone (.ic) e os rótulos do gráfico SVG; o detector do impeccable ainda os aponta.

In the code: web/static/tars.css tokens --fs-mini, --fs-num-m, --fs-num-p; DESIGN.md seção Typography > Hierarchy.
