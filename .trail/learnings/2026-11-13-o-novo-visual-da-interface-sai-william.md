---
title: "O novo visual da interface sai como protótipo e especificação, e a IA programadora aplica"
author: William
date: 2026-11-13
branch: main
cost: { minutes: 3, tokens: 124643 }
id: l-b89c62f2
scope: repo
status: active
src: agent
touches:
  - PRODUCT.md
  - web/static/tars.css
  - web/static/tars.js
---

## Decided
O redesign da interface (minimalista, foco em usabilidade, com animações) é entregue como planejamento: PRODUCT.md, protótipo HTML navegável das telas reais com dados inventados, e uma spec de etapa para a IA programadora aplicar no CSS, JS e templates. Personalidade escolhida pelo usuário: "instrumento calmo" (sóbrio, preciso, cor só para o que exige atenção). Uso: sessão de manhã e no fim do dia, mais consultas de relance com a aba aberta.

## Tried and ruled out
Aplicar o redesign direto no código nesta sessão: o usuário manteve a divisão de que o modelo caro planeja e outra IA programa.
Tons "assistente com voz" (caloroso, humor seco) e "institucional neutro": descartados em favor do instrumento calmo.

## Watch out
Sem CDN nem fonte externa no produto: se a spec pedir uma fonte própria, os arquivos vão para dentro do projeto e são embutidos no binário.

In the code: PRODUCT.md na raiz; interface atual em web/static/tars.css, web/static/tars.js, web/templates/*.html.
