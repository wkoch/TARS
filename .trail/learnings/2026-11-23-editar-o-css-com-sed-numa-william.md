---
title: Editar o CSS com sed numa linha que tem várias regras pode quebrar o teste de chaves
author: William
date: 2026-11-23
branch: main
cost: { minutes: 1, tokens: 1841 }
id: l-79eab243
scope: repo
status: active
src: agent
touches:
  - internal/web/interface_test.go
  - web/static/tars.css
---

## Decided
Rodar os testes de interface depois de cada mudança no tars.css, porque o go vet não lê CSS e só o teste de chaves pega o erro.

## Tried and ruled out
Trocar regra por regra com sed em linhas que juntam vários blocos, porque o tars.css é quase todo assim: um sed parcial deixou a linha com chaves desbalanceadas no meio da edição, e o teste falhou com essa linha só naquela rodada.

## Watch out
- O teste conta chaves linha por linha: o desbalanço só precisa existir numa linha para falhar, porque a contagem não espera o fim da edição.
- Não foi possível reproduzir a falha depois, porque a saída da primeira rodada não foi guardada. A causa mais provável é esse estado intermediário.

In the code: internal/web/interface_test.go (TestCSSBalanceado, TestCSSSemRegraSoltaDePainel), web/static/tars.css.
