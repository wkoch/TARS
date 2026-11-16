---
title: "Feito na folha alterna enquanto o dia está aberto, pela máquina de estados e não pelo desfazer de 2 minutos"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 4, tokens: 39000 }
id: l-13b02043
scope: repo
status: active
src: agent
touches:
  - internal/foco/foco.go
  - web/templates/_folha.html
---

## Decided
Em 16/11/2026, depois da 4ª crítica, o dono escolheu que a bolinha de Feito alterna: clicar de novo numa linha feita a reabre, a qualquer momento enquanto o dia está aberto, na folha do Hoje e no Focar. A volta passa pela máquina de estados normal (concluido → triado → no_foco) e grava um evento novo; a linha volta a ficar em aberto. Com o dia fechado a bolinha fica travada; linha "não feito" continua travada (muda-se pelo fechamento).

## Tried and ruled out
Aviso com Desfazer por alguns segundos, como as ações de e-mail: oferecido como recomendado, o dono preferiu a bolinha que alterna. Usar o DesfazerTx: ele é a única saída fora da máquina de estados, limitada a 2 minutos por decisão de 15/11, e não deve ser alargado.

## Watch out
Se o item mudou depois do Feito (por exemplo, reaberto pelo painel), o desmarcar recusa e pede para decidir no item. X numa linha feita agora desmarca.

In the code: foco.Repositorio.DesmarcarFeito; POST /escolha/{id}/desmarcar e /trabalho/{id}/desmarcar; web/templates/_folha.html e trabalho.html (botão .marcar); TestDesmarcarFeito.
