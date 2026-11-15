---
title: O painel da chefe abria em branco porque a classe do painel lateral do item colidia com a do corpo do painel
author: William
date: 2026-11-15
branch: interface-v2
cost: { minutes: 3, tokens: 37272 }
id: l-a79a19b3
scope: repo
status: active
src: agent
touches:
  - web/static/tars.css
  - internal/web/interface_test.go
---

## Decided
O <body> do painel da chefe tem a classe "painel". O painel lateral do item na interface v2 se chama "painel-lado" para não colidir; um teste falha se o CSS tiver qualquer regra solta de .painel.

## Tried and ruled out
Chamar o painel lateral do item de "painel": a regra que esconde o dialog fechado (display:none) escondeu a página inteira do painel da chefe, que abria em branco com status 200.

## Watch out
O painel da chefe ainda usa a barra superior antiga (.topo, .nav), agora só sob body.painel, inclusive as regras de celular. Ao mexer no CSS da moldura pessoal, confira o painel em 7879 também.

In the code: web/static/tars.css (bloco "Painel da chefe"), internal/web/interface_test.go TestCSSSemRegraSoltaDePainel, web/templates/painel/.
