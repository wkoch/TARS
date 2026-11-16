---
title: "Na Entrada, Pôr no dia fica ao lado de Pôr na fila; só Descartar vai para o menu Mais"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 16, tokens: 85927 }
id: l-30545bc8
scope: repo
status: active
src: agent
touches:
  - web/templates/_folha.html
  - web/static/tars.css
  - web/templates/ia.html
  - web/templates/ia_planos.html
  - web/templates/ia_prompts.html
  - web/templates/memoria.html
  - web/templates/projeto.html
  - web/templates/_triagem_revisao.html
  - DESIGN.md
  - internal/biblioteca/biblioteca.go
---

## Decided
Em 16/11/2026, depois da crítica de todas as telas, o dono confirmou a decisão de 14/11: "Pôr no dia" fica à vista, logo depois de "Pôr na fila", para um item urgente ir à folha num clique. A barra fica: Pôr na fila (principal), Pôr no dia, Concluir, Delegar e um menu Mais só com Descartar. Descartar volta à vista quando um hábito o recomenda.

## Tried and ruled out
Pôr no dia dentro do Mais (sugestão da crítica, para separar dos nomes parecidos): custava um clique a mais no caso urgente e contrariava a decisão de 14/11; foi desfeito no mesmo dia. Renomear "Pôr no dia" só na Entrada: o termo é o mesmo na Fila, no Hoje e no painel do item.

## Watch out
Quando o item não oferece "Pôr na fila" (já triado, aguardando), Pôr no dia vai para o começo da barra. Antes de mexer na barra da Entrada, leia as decisões da interface v2 nos aprendizados.

In the code: web/templates/_triagem_revisao.html (variáveis $temFila e $descartar no começo da barra).
