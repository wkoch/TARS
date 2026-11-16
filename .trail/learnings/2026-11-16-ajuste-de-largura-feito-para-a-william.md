---
title: Ajuste de largura feito para a tabela larga vaza para o cartão do celular; e nome ao lado de selo não pode encolher abaixo da palavra
author: William
date: 2026-11-16
branch: main
cost: { minutes: 4, tokens: 63026 }
id: l-44ca59bc
scope: repo
status: active
src: agent
touches:
  - web/static/tars.css
  - web/templates/config.html
---

## Decided
Larguras de coluna da Fila (item 44% e mínimo de 14rem, origem, projeto) ficam dentro de @media (min-width:860.02px): abaixo de 860px a mesma tabela vira cartões em grade e a largura de 44% espremia o título a meia coluna. Na capa do projeto, o selo (parado há N dias, pausado) desce para a linha de baixo quando o nome precisa de espaço (flex-wrap, nome com flex 1 1 9rem, selo flex none), em vez de o nome encolher e partir palavras.

## Tried and ruled out
overflow-wrap:anywhere com min-width:0 no nome da capa ao lado do selo: o nome encolhia até a menor largura e partia "conhecimento" ao meio em todo cartão de 4 colunas. Só o nome sem espaço deve quebrar dentro da palavra.

## Watch out
Toda correção de quebra (harden) precisa ser conferida com dados normais em 1440 e 390 px, não só com o pior caso: as duas regressões acima passaram no teste de rolagem horizontal e só apareceram olhando a tela.
No formulário da configuração, texto solto e <span> dentro de label.campo viram linhas separadas da grade: envolva o texto do rótulo num único <span>.

In the code: web/static/tars.css (.tabela td:first-child dentro do @media, .capa-topo, .config-grade .cartao form>*+.campo), web/templates/config.html (Chave do OpenRouter).
