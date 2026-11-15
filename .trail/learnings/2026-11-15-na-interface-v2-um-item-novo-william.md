---
title: "Na interface v2 um item novo vai da Entrada direto para a folha, a lateral mostra os 5 projetos ativos recentes e a IA pela paleta pede confirmação"
author: William
date: 2026-11-15
branch: codex/transferencia-dados-e-polimento
cost: { minutes: 11, tokens: 16998 }
id: l-9b689bcd
scope: repo
status: active
src: agent
touches:
  - docs/spec-interface-v2.md
  - docs/prototipo-v2.html
  - docs/roteiro.md
  - internal/foco/foco.go
---

## Decided
Em 14/11/2026 o dono decidiu, para a interface v2: (1) a Entrada tem "Pôr no dia" ao lado de "Pôr na fila", e um item novo vai direto para a folha; (2) a barra lateral mostra os 5 projetos ativos mais recentes, sem configuração; (3) pedir à IA pela paleta Ctrl K pede confirmação antes de enviar.

## Tried and ruled out
Só pela fila: obrigaria um passo a mais para algo urgente que acabou de chegar. Projetos fixados à mão: precisaria de coluna nova no banco. Todos os ativos: polui a lateral. Enviar à IA direto pela paleta: cada pedido custa dinheiro. Paleta sem IA: esconderia um atalho útil.

## Watch out
O TARS não tem estimativa de custo por pedido; a confirmação mostra o modelo e o gasto do mês contra o teto. Não inventar estimativa.
Pôr no dia um item novo já funciona: foco.Adicionar muda o estado de novo para triado; o botão só desabilita com a folha cheia ou o dia fechado.

In the code: docs/spec-interface-v2.md seção 9; internal/foco/foco.go Adicionar; projetos por estado = ativo ORDER BY atualizado_em DESC LIMIT 5; POST /dia/adicionar e POST /ia/plano.
