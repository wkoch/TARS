---
title: Sugestão de IA criava uma coluna implícita na leitura da Triagem
author: William
date: 2026-11-15
branch: codex/transferencia-dados-e-polimento
id: l-ab1969d4
scope: repo
status: active
src: agent
touches:
  - web/static/tars.css
  - web/static/tars.js
---

## Decided
A leitura expandida da Triagem deve declarar uma única coluna, inclusive quando contém sugestão de IA. A conferência visual precisa conter essa sugestão e texto longo.

## Tried and ruled out
A classe ia-sug herdava grid-column:2 do layout compacto. Dentro da leitura expandida isso criava uma coluna implícita e apertava o conteúdo. Os testes Go e uma fixture sem sugestão não mostravam a falha. Foi corrigido o posicionamento dos filhos da leitura e validado em 1440, 1280 e 390 pixels.

## Watch out
Cor herdada de links em contêineres novos precisa ser conferida no tema escuro; a biblioteca exigiu aplicar o token de tinta explicitamente nos nomes e navegação. FormData no overlay de projeto não atende o handler antigo com ParseForm: esse editor envia URLSearchParams, preservando o contrato existente.

In the code: web/static/tars.css (.tri-leitura, .ia-sug, .bib-nome), web/static/tars.js (data-projeto-editar). Usar fixture sintética, sem dados reais.
