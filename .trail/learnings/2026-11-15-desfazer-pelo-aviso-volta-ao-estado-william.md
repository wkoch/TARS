---
title: Desfazer pelo aviso volta ao estado anterior e devolve o e-mail à pasta de origem
author: William
date: 2026-11-15
branch: main
cost: { minutes: 9, tokens: 139327 }
id: l-d1478efd
scope: repo
status: active
src: agent
touches:
  - ".impeccable/critique/2026-11-15T09-39-23Z__web-templates.md"
  - DESIGN.md
  - internal/web/foco.go
  - internal/web/folha.go
  - internal/web/interface_test.go
  - web/static/tars.css
  - web/templates/hoje.html
  - internal/itens/desfazer.go
  - internal/itens/desfazer_test.go
  - internal/fonte/imap/lixeira.go
---

## Decided
Em 15/11/2026 o dono pediu desfazer pelo aviso. Mudança de estado: só a última, feita pelo dono, por até 2 minutos, com o item ainda no estado a que ela levou; volta ao estado anterior (inclusive novo, fora da máquina de estados) e grava um evento novo de estado com {"desfaz": id}. E-mail (arquivar, lixeira, spam): o dono autorizou uma segunda exceção IMAP, devolver a mensagem por MOVE só para a pasta de origem registrada na operação, usando o UID que o servidor informou no MOVE original (COPYUID/UIDPLUS). Sem esse número não há desfazer. O \Seen acrescentado ao arquivar continua (nenhuma flag é retirada).

## Tried and ruled out
Mandar o item de volta para triado (a fila) em vez do estado anterior: não é desfazer para quem estava em Novos. Achar a mensagem devolvida por busca de Message-ID: exigiria SEARCH e mais uma exceção; o COPYUID já dá o número.

## Watch out
Depois de devolver, a linha de email ganha o UID e a UIDVALIDITY novos e removido=0, senão a sincronização importaria a mensagem como item novo. Se o servidor não informar o UID da devolução, a linha fica removida e a conversa volta na próxima sincronização. A operação é marcada desfeita=1 antes do MOVE para não repetir.

In the code: internal/itens/desfazer.go (DesfazerTx, JanelaDesfazer), internal/fonte/imap/lixeira.go (Movidos, voltaDe, DesfazerMovimento, registrarDevolvidas), migração 0044_desfazer_email.sql, rotas POST /item/{id}/desfazer e /triagem/email/desfazer, avisar(texto, desfazer) e Ctrl+Z em web/static/tars.js, TestDesfazerEmailSoDevolveAOrigem em internal/invariantes_test.go.
