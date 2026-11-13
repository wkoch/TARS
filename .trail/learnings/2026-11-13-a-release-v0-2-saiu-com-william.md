---
title: "A release v0.2 saiu com a interface Folhinha, mesmo sem a validação da extensão no sistema real"
author: William
date: 2026-11-13
branch: main
cost: { minutes: 2, tokens: 8131 }
id: l-7a168ee6
scope: repo
status: active
src: agent
touches:
  - README.md
  - internal/web/config.go
  - internal/web/foco.go
  - internal/web/folha.go
  - internal/web/interface_test.go
  - internal/web/rotas.go
  - internal/web/web.go
  - web/embed.go
  - web/static/OFL-atkinson-mono.txt
  - web/static/OFL-atkinson-next.txt
---

## Decided
Em 2026-11-13 o dono mandou publicar a v0.2 como release final (tag v0.2), incluindo v0.1.1, extensão, Faxina e a interface Folhinha. Binários: tars-windows.exe e tars-linux, sem tars.db.

## Tried and ruled out
Pré-release "v0.2.0-folhinha": oferecida porque o README condiciona a v0.2 à validação da extensão no eProtocolo/Workflow reais; o dono preferiu a v0.2 direta. A validação continua pendente do dono e está dito nas notas da release.

## Watch out
Se a validação achar problema na extensão, a correção vira v0.2.1, não nova v0.2.

In the code: README.md (linha "Release final"), docs/roteiro.md (regra de release), GitHub release v0.2.
