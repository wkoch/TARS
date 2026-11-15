---
title: "Para conferir a interface, use dados de demonstração num servidor à parte e um navegador headless"
author: William
date: 2026-11-15
branch: interface-v2
cost: { minutes: 25, tokens: 429615 }
id: l-7d12ca0b
scope: repo
status: active
src: agent
touches:
  - internal/web/foco.go
  - web/static/tars.css
  - web/templates/_fila.html
  - web/templates/abrir.html
  - web/templates/fechamento.html
  - web/templates/hoje.html
  - internal/web/grafico_test.go
  - web/static/tars.js
  - DESIGN.md
  - docs/spec-interface-v2.md
---

## Decided
Para ver a interface sem tocar no TARS real do dono (que costuma ocupar a 7878 com os dados de ~/.config/TARS), gera-se uma pasta de demonstração e roda-se um servidor à parte, olhado por um navegador headless com Playwright. As telas largas (1822 px, tema escuro) são as que o dono usa: Hoje precisa ocupar a largura, com a coluna da direita indo até a borda.

## Tried and ruled out
Navegador do painel do app em porta improvisada: ele bloqueia portas fora do padrão. Derrubar o TARS da 7878: são os dados reais do dono.

## Watch out
Depois da meia-noite, a demonstração gerada no dia anterior redireciona / para o fechamento da folha esquecida; para ver a manhã, apague as escolhas e o dia de hoje numa cópia do banco.
Na demonstração a IA vem desligada, então o item IA some da lateral.

In the code: demonstracao.Criar(ctx, pasta, time.Now()) num main temporário; tars -dados <pasta> -porta 7890; playwright-core com executablePath do chrome-headless-shell; login cria a senha na primeira entrada.
