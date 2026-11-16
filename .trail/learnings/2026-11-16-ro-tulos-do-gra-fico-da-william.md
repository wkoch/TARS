---
title: "Rótulos do gráfico da IA mudam de tamanho por faixa de largura, porque o SVG escala o texto e a CSP impede estilo em linha"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 9, tokens: 105589 }
id: l-f6d3ae72
scope: repo
status: active
src: agent
touches:
  - ".impeccable/design.json"
  - DESIGN.md
  - internal/web/grafico.go
  - web/static/tars.css
  - web/templates/ia.html
---

## Decided
O gráfico de gasto da IA é um SVG com viewBox de 560 de largura que estica com o cartão; o texto dos eixos escala junto (25px na tela a 1440, 5px no celular). Os rótulos ganham font-size em unidades do SVG por faixa de largura da tela (6.5 / 8 / 10 / 14 / 20), o que dá 11 a 14px na tela de 390 a 1822px. Os rótulos do eixo y são desenhados depois das séries e têm halo da cor do cartão (paint-order: stroke), para continuarem legíveis quando passam da margem de 34 e encostam na área.

## Tried and ruled out
Rótulos em HTML posicionados por porcentagem: a CSP do TARS (style-src 'self') bloqueia o atributo style. calc com divisão por largura (12px * 560 / 100cqw): CSS não divide por comprimento. Halo sem mudar a ordem: as séries vinham depois no SVG e cobriam o texto.

## Watch out
Se o viewBox (internal/web/grafico.go, larg 560) ou a largura máxima do cartão mudarem, refaça a medida: tamanho na tela = font-size × largura do SVG ÷ 560.

In the code: web/static/tars.css (.grafico .eixo e os @media logo abaixo), web/templates/ia.html (rótulos depois das séries), internal/web/grafico.go:129.
