---
title: "Extrações curtas pedem o raciocínio do modelo desligado, senão o Haiku corta o JSON no meio"
author: William
date: 2026-11-15
branch: main
cost: { minutes: 27, tokens: 129984 }
id: l-0bdc5ba8
scope: repo
status: active
src: agent
touches:
  - docs/release-v0.6.0.md
  - internal/atualizacao/atualizacao.go
  - docs/aceite-memoria.md
  - docs/spec-memoria-aprendizado.md
  - internal/ia/real_test.go
  - internal/memoria/semana.go
  - internal/web/assistente.go
  - internal/web/roteador.go
  - internal/web/roteador_test.go
  - web/templates/memoria.html
---

## Decided
- As chamadas de texto curtas com formato fixo (triagem com prazo e resumo, avaliação, resumo da conversa, extração de lembranças, fichas, e-mails, revisão e os benchmarks delas) mandam o raciocínio desligado.
- Medido em 15/11/2026: o claude-haiku-5.5 gastava os 500 tokens de saída pensando e devolvia o JSON cortado em 3 de 3 tentativas. Com o raciocínio desligado, o JSON veio completo com ~145 tokens e o custo caiu ~60%. Esforço "low" ainda cortava; subir o limite para 1500 funcionava, mas custava o triplo.
- O agente, a Biblioteca e os prompts continuam com o raciocínio da configuração: eles precisam pensar e têm limite maior.

## Watch out
- Os Gemini respondem 400 "Reasoning is mandatory for this endpoint and cannot be disabled". O cliente tenta de novo uma vez, com esforço baixo e o triplo de saída; sem isso, o benchmark marcava todos eles como inválidos com custo zero.
- Testes com transporte falso não pegam nada disso: o modelo novo muda por trás do "~…-latest". Rodar os testes Real com a chave descartável sempre que um "-latest" mudar.

In the code: internal/ia/ia.go (Pedido.SemRaciocinio, nova tentativa em Chat); usos em internal/ia/prazo.go, avaliar.go, benchmark.go, resumo.go e internal/memoria/*.go. Testes: TestSemRaciocinioNoPedido, TestSemRaciocinioTentaDeNovoQuandoObrigatorio, internal/memoria/real_test.go.
