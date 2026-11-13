---
title: "O visual do TARS é a folhinha de mesa: cada dia uma folha com seis linhas, fechar o dia destaca a folha"
author: William
date: 2026-11-13
branch: main
cost: { minutes: 25, tokens: 332614 }
id: l-3bce9f9f
scope: repo
status: active
src: agent
touches:
  - docs/prototipo-interface.html
  - docs/spec-interface.md
---

## Decided
Mundo visual escolhido pelo usuário em 2026-11-13: folhinha de mesa. Fundo cinza frio, folha branca com picote preto no topo (o mês vai na faixa do picote), numeral do dia grande, seis linhas de compromisso, barra superior preta. Vermelho só para domingo, feriado, prazo de hoje e prazo vencido; ocre para prazo perto e captura velha. Fonte Atkinson Hyperlegible Next (interface) e Mono (números de protocolo), embutidas no binário. Movimento: Feito traça um risco à tinta; Pôr no dia faz o item voar para a folha (View Transitions); fechar o dia destaca a folha no picote (transição entre documentos, sem JS).

## Tried and ruled out
Agenda de capa dura (a sorteada): o usuário preferiu a folhinha. Painel de partidas e sinalização amarela de aeroporto: claros, mas brigam com o tom de instrumento calmo. App de tarefas genérico: sem identidade.
Rótulo de mês em caixa alta acima do dia da semana: vetado na revisão (sobretítulo); o mês foi para a faixa do picote.
Botão de troca por linha no celular: poluía a folha; no toque virou um botão "Trocar" no rodapé que põe a folha em modo de escolha.

## Watch out
A CSP do servidor proíbe style= e script inline: nada do JS do protótipo vai para o produto, e view-transition-name usa match-element ou classe.
A folha revelada ao fechar o dia é a que a rota / já mostra; o dia 16 do protótipo é só ilustração, não muda a regra de dia.

In the code: docs/prototipo-interface.html (gabarito), docs/spec-interface.md (passos para a IA programadora), PRODUCT.md, .impeccable/surfaces/docs-prototipo-interface-html.md (contrato da direção).
