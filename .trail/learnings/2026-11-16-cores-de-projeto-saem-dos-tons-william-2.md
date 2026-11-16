---
title: Cores de projeto saem dos tons de sinal; projeto parado é ocre na capa e o vermelho fica numa contagem só no topo
author: William
date: 2026-11-16
branch: main
cost: { minutes: 5, tokens: 45012 }
id: l-a9f0bca5
scope: repo
status: active
replaces: l-11fd0373
src: agent
touches:
  - internal/painel/paginas.go
  - web/static/tars.css
  - web/templates/painel/painel-foco.html
  - internal/projetos/projetos.go
  - internal/web/projetos_paginas.go
  - web/templates/painel/painel-geral.html
---

## Decided
Em 16/11/2026 o dono escolheu: projetos continuam com marca de cor, em seis tons que não lembram sinal (azul de foco, vermelho de prazo, ocre de aviso, verde de fonte em dia); a migração 0053 remapeou os existentes. Na 4ª crítica, com 6 de 7 capas em vermelho, o dono aprovou tirar o vermelho das capas: o selo "parado há N dias" vai no máximo a ocre (o último nível com contorno ocre), e o alarme aparece uma vez só, no cabeçalho de Projetos: "N projetos parados há X dias ou mais", com o número em vermelho. No painel da chefe, a medida de itens sem movimento chama "Itens encalhados", para não se confundir com projeto parado.

## Tried and ruled out
Tirar a cor dos projetos (inicial ou forma em tinta) e manter a paleta antiga como exceção: recusados em 16/11. Vermelho no selo do último nível: saiu do código antigo, não de decisão do dono, e virava papel de parede.

## Watch out
O gráfico da IA não usa ocre como série; a contagem de novos da Entrada é tinta. Os níveis (3, 14 e 30 dias) continuam configuráveis em projeto.envelhece_1..3.

In the code: internal/projetos/projetos.go (Cores, NormalizarCor, Envelhecer), internal/web/projetos_paginas.go (NParados), web/static/tars.css (.velho-3, .n-parados), web/templates/painel/painel-geral.html.
