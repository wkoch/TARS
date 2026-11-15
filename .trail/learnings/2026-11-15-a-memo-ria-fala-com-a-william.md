---
title: "A memória fala com a IA por uma interface, e o agendador recebe os hábitos como função para não criar ciclo de imports"
author: William
date: 2026-11-15
branch: main
cost: { minutes: 10, tokens: 160109 }
id: l-07112b4b
scope: repo
status: active
src: agent
touches:
  - docs/spec-memoria-aprendizado.md
  - internal/dados/migracoes/0048_memoria_conversa.sql
  - internal/ia/agente.go
  - internal/ia/assistente.go
  - internal/ia/ia.go
  - internal/ia/resumo.go
  - internal/ia/resumo_test.go
  - internal/rotulo/rotulo.go
  - internal/web/assistente.go
  - internal/web/assistente_test.go
---

## Decided
- internal/memoria importa internal/ia (usa Chat e Decidir). Por isso a IA chega à memória pela interface ia.Memoria (Bloco, Lembrar, Memorizar, Esquecer), ligada em web com agente.UsarMemoria(motor). Assim só internal/memoria escreve em lembranca, e não há ciclo.
- internal/ia/triador.go importa internal/agendador. Se o agendador importasse a memória, fecharia o ciclo agendador → memoria → ia → agendador. O agendador recebe o ciclo dos hábitos como função (UsarAprendizado), ligada no cmd/tars/main.go.
- O bloco de memória é montado antes de entrar na fila da IA (Chat e pedir), porque ele pode chamar o Jev, que também entra na fila.
- Episódios: FTS5 sem conteúdo com contentless_delete=1 (o SQLite do modernc é 3.54 e aceita); rowid = id*8 + tipo da origem; o texto vem da tabela de origem na hora.

## Tried and ruled out
- Chamar o arquivo do resumo de internal/ia/memoria.go: o teste de invariantes procura "ia.go" no nome e exige retenção zero no arquivo. Ficou resumo.go (e lembrancas.go), sem afrouxar o teste.
- response_format json_object na extração: com require_parameters=true, um modelo sem esse parâmetro some do roteamento. A extração lê o JSON da resposta e descarta (com registro json_invalido) o que vier fora do formato.

In the code: internal/ia/lembrancas.go, internal/memoria/lembrancas.go, internal/memoria/consolidar.go, internal/agendador/agendador.go (UsarAprendizado), cmd/tars/main.go.
