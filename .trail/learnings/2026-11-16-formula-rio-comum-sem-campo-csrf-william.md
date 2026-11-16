---
title: "Formulário comum sem campo csrf falha sempre, porque o TARS faz o navegador mandar Origin null"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 11, tokens: 116189 }
id: l-0f8dd318
scope: repo
status: active
src: agent
touches:
  - web/static/tars.js
  - internal/web/formularios_test.go
  - internal/web/web.go
  - web/templates/projetos.html
  - web/static/tars.css
---

## Decided
Todo formulário POST sem htmx leva o campo escondido csrf. Um teste percorre os templates e falha se faltar. Foi assim que se achou o "Criar projeto" da tela Projetos quebrado: devolvia 403 em todo clique.

## Tried and ruled out
Contar com a conferência por origem (Sec-Fetch-Site + Origin local) como reserva: o TARS manda Referrer-Policy no-referrer, então o navegador envia Origin: null no POST de formulário e a reserva nunca aceita. Os testes de handler não pegavam porque montam o pedido já com o token.

## Watch out
overflow-wrap:anywhere dentro de tabela de layout automático reduz a largura mínima da célula e a tabela espreme a coluna até uma letra por linha. Na Fila, dê larguras de partida às colunas (item 44% com mínimo de 14rem) e use anywhere só nas colunas estreitas (origem, projeto).
O guarda de envio duplo usa data-enviado, não data-enviando: este já é do interruptor (data-enviar-alternancia), que marca o form antes do requestSubmit; reusar o nome bloqueava o próprio envio.
Para ver o pior caso, copie a pasta de demonstração e altere títulos, referências, nomes de projeto e solicitantes por SQL na cópia; procure elementos com scrollWidth maior que clientWidth e a página com rolagem horizontal.

In the code: internal/web/formularios_test.go (TestFormulariosPostTemCSRF), internal/web/web.go checarCSRF e Referrer-Policy, web/templates/projetos.html, web/static/tars.js (fim do arquivo), web/static/tars.css (.tabela td:first-child).
