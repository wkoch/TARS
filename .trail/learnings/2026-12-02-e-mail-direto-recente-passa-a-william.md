---
title: E-mail direto recente passa à frente de tudo; a pasta de enviados fica fora de imap.pastas
author: William
date: 2026-12-02
branch: main
cost: { minutes: 9, tokens: 155098 }
id: l-e06824a1
scope: repo
status: active
src: agent
touches:
  - docs/spec-prioridade-direta.md
  - internal/dados/dados.go
  - internal/dados/migracoes/0055_prioridade_direta.sql
  - internal/foco/foco.go
  - internal/foco/foco_test.go
  - internal/fonte/imap/sync.go
  - internal/fonte/imap/sync_test.go
  - internal/itens/direto.go
  - internal/itens/direto_test.go
  - internal/itens/fila.go
---

## Decided
Em 02/12/2026 o dono pediu que e-mails dos últimos 5 dias enviados a ele, que citam o nome dele ou respondem a e-mail dele, venham primeiro na Entrada e no Abrir o dia (hoje, depois ontem). Para reconhecer resposta a e-mail dele, escolheu sincronizar a pasta de enviados (opcional).

## Tried and ruled out
Heurística "Re:" sem a pasta de enviados: pega respostas a e-mails de outras pessoas. Pôr Enviados em imap.pastas: a view email_caixa_lixeira usa essa lista e a pasta viraria fonte da lixeira.

## Watch out
A janela de 5 dias é aplicada na consulta sobre item.direto_dia, que só é refeito em RecalcularTx e RecalcularTodos. As preteridas dos hábitos e a métrica "prioridade certa" ainda comparam só o score.

In the code: internal/itens/direto.go, internal/itens/fila.go (ordemDireta), internal/foco/foco.go (Sugestao), config imap.enviados e usuario.enderecos.
