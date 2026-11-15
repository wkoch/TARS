---
title: "O roteador do assistente só desvia do modelo forte com certeza alta, e uma resposta vazia do Jev derruba a chamada inteira"
author: William
date: 2026-11-15
branch: main
cost: { minutes: 10, tokens: 193530 }
id: l-52b9d5cf
scope: repo
status: active
src: agent
touches:
  - internal/memoria/perfil.go
  - internal/memoria/lembrancas.go
  - internal/ia/roteador.go
  - internal/web/roteador.go
  - internal/web/assistente.go
  - internal/ia/roteador_test.go
---

## Decided
- O roteador (Jev antes do agente) só responde direto quando está seguro: rota ≥ 0,8, "lista basta" ≥ 0,8 e consulta ≥ 0,7. Errar para o lado do agente custa só o modelo forte; errar para o lado da consulta dá ao dono uma resposta que ele não pediu.
- "Lembre que…" só vira nota com o começo explícito ("lembre que", "anote que", "guarde que"…). "Lembre-me de…" é lembrete, não informação, e segue ao agente.
- O perfil do dono no estado da triagem não marca uso das lembranças: a triagem roda em todo item novo e esquentaria tudo sozinha.

## Watch out
- `Decidir` exige resposta válida para TODAS as perguntas; um `choice` vazio em qualquer uma vira "json_invalido" e a chamada inteira falha. Num simulador de teste, dê escolha não vazia a todas as perguntas, mesmo as que o caso não usa.
- Nada disso foi medido com a chave real; medir na etapa 8 antes de confiar nos limiares.

In the code: internal/ia/roteador.go (rotaMin, diretaMin, consultaMin, NotaDoPedido), internal/web/roteador.go (respostaDireta), internal/memoria/perfil.go.
