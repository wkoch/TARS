---
title: O painel da chefe se chama Andamento da semana e mostra progresso antes de atrasos
author: William
date: 2026-11-16
branch: main
cost: { minutes: 3, tokens: 24323 }
id: l-b4084a8f
scope: repo
status: active
src: agent
touches:
  - web/templates/painel/painel-geral.html
  - internal/painel/paginas.go
  - internal/painel/painel.go
---

## Decided
Em 16/11/2026, na 4ª crítica, o dono escolheu trocar o tom do painel da chefe: o título deixa de ser "Desempenho de [nome]" e passa a "Andamento da semana", com o nome como subtítulo; os cartões vêm em ordem de progresso (Concluídos na semana, Foco da semana) e só depois Atrasados e Parados; a linha de cima diz em que dia da semana se está ("A semana começou hoje." ou "Nº dia da semana."), para "0 concluídos" numa segunda de manhã não parecer queda. Datas em dd/mm em todo o painel.

## Tried and ruled out
Manter "Desempenho" e só arrumar datas e gráfico: oferecido, recusado; o painel lia como avaliação de desempenho, não como andamento.

## Watch out
O painel continua só leitura e sem e-mail, solicitante ou texto de justificativa (regra 3 e TestPainelSoLeitura). O cartão Atrasados mantém o fio vermelho quando há atraso: é sinal de prazo, permitido.

In the code: web/templates/painel/painel-geral.html, internal/painel/paginas.go (DiaSemana), internal/painel/painel.go (dataBR).
