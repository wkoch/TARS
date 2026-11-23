---
title: "Seleção em massa: uma barra por tela, com confirmação fora do formulário e ações escolhidas pelo botão"
author: William
date: 2026-11-23
branch: main
cost: { minutes: 1, tokens: 2417 }
id: l-223ebfe3
scope: repo
status: active
src: agent
touches:
  - web/static/tars.js
  - web/static/tars.css
  - web/templates/fechamento.html
  - internal/web/lote.go
---

## Decided
Cada tela com lista tem uma barra de lote (o mesmo estilo da Entrada). Os checkboxes ficam fora do formulário e apontam para ele pelo atributo form, porque as linhas são tabela, cartão e lista, e o formulário só existe uma vez. Ações destrutivas abrem um popover de confirmação, que também envia o formulário pelo atributo form, porque o popover não pode ser um form dentro de outro form. O motivo do Fechamento vai como formaction com ?resultado=nao_feito, porque os botões de motivo já têm o próprio campo categoria_id e um campo escondido duplicaria resultado.

## Tried and ruled out
Popover com a classe pop-form na própria div: a classe define display e sobrescreve o estado escondido do popover, então ele aparecia aberto ao carregar a página. A classe própria pop-lote resolve, porque respeita :not(:popover-open).
Campo escondido resultado=nao_feito dentro do popover: o navegador o enviaria junto com o botão Feitas, e o servidor leria o primeiro valor. Trocado pelo formaction com query string.

## Watch out
- O formulário tem campo name="id", então form.id devolve a lista de campos: usar getAttribute("id") (ver a nota da Entrada sobre isso).
- Ao inserir uma coluna antes da Item, os seletores td:first-child e th:first-child passam a pegar o checkbox: prefira seletores sem posição.
- "Marcar todos" marca só as linhas carregadas; a Fila tem páginas.
- Celular em 390 px não foi conferido na emulação; a tabela da Fila põe o checkbox antes do item.

In the code: web/static/tars.js (atualizarLotes), web/static/tars.css (.lote-v2[data-lote], .pop-lote), web/templates/fechamento.html (formaction), internal/web/lote.go.
