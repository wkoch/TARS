---
title: Depois de uma ação na Entrada a leitura voltava ao primeiro item por causa do swap das abas
author: William
date: 2026-11-15
branch: main
cost: { minutes: 58, tokens: 899967 }
id: l-e99f634e
scope: repo
status: active
src: agent
touches:
  - internal/web/melhorias_test.go
  - internal/web/trabalho.go
  - web/static/tars.css
  - web/templates/biblioteca.html
  - web/templates/config.html
  - web/templates/faxina.html
  - web/templates/frescor.html
  - web/templates/ia_benchmark.html
  - web/templates/ia_plano.html
  - web/templates/lixeira.html
---

## Decided
Na Entrada com leitura ao lado, o item lido é o que tem data-lendo; garantirRevisaoTriagem não pode reabrir a leitura quando já existe um.

## Tried and ruled out
Suspeitar do índice em atualizarTriagem: ele estava certo. O salto para o primeiro item vinha do htmx:afterSwap disparado pelo swap OOB das abas (#abas) que o POST de estado devolve; o handler antigo chamava garantirRevisaoTriagem, que pegava o primeiro .tri-revisao[open] (aberto desde o carregamento) e marcava o item 1 como lido antes do afterRequest calcular o próximo.

## Watch out
Qualquer resposta com hx-swap-oob dispara htmx:afterSwap no documento. Handlers globais de afterSwap precisam conferir o alvo ou o estado antes de mexer na leitura.

In the code: web/static/tars.js (garantirRevisaoTriagem, listener htmx:afterSwap, atualizarTriagem), internal/web/itens_paginas.go (itemEstado devolve as abas OOB).
