---
title: "go test não pode abrir janela de navegador: o iniciador de comandos é trocado nos testes"
author: William
date: 2026-11-14
branch: main
cost: { minutes: 2, tokens: 32795 }
id: l-b9568ff5
scope: repo
status: active
src: agent
touches:
  - internal/painel/painel_test.go
  - internal/projetos/projetos.go
  - internal/web/melhorias_test.go
  - internal/web/rotas.go
  - web/static/icones.svg
  - web/static/tars.css
  - web/templates/entrar.html
  - web/templates/faxina.html
  - web/templates/frescor.html
  - web/templates/painel/painel-base.html
---

## Decided
A função que abre o navegador usa um iniciador de comandos que os testes substituem por um que só anota o comando.
## Tried and ruled out
Chamar abrirNavegador("http://127.0.0.1:9/") no teste "só para não travar": no Linux isso roda xdg-open de verdade e abria uma aba em branco no Firefox do dono a cada `go test` (o endereço da porta 9 que ele via aparecer).
## Watch out
Qualquer teste novo que chegue em exec.Command com comando real (abrir navegador, rundll32, xdg-open) tem de passar por iniciarComando.
In the code: cmd/tars/main.go (iniciarComando, abrirNavegador) e cmd/tars/main_test.go.
