---
title: Aprovações precisam fixar o lote e reservar a execução antes de qualquer efeito
author: William
date: 2026-11-14
branch: main
id: l-8d539a41
scope: repo
status: active
src: agent
touches:
  - README.md
  - cmd/tars/main.go
  - cmd/tars/main_test.go
  - docs/instalar.md
  - docs/roteiro.md
  - docs/spec-v0.3.md
  - docs/spec-v0.4.md
  - extensao/servico.js
  - go.mod
  - go.sum
---

## Decided
A confirmação da lixeira fixa as identidades das mensagens, não apenas a contagem de itens. O formulário leva um hash canônico de email_id, item_id, pasta, UIDVALIDITY e UID, assinado com segredo privado por execução do servidor. O backend confere novamente o lote antes de abrir IMAP; depois usa somente os UIDs já resolvidos. Planos reservam o estado no banco antes de executar, com ações aprovadas/rejeitadas na mesma transação. Uma interrupção vira falha visível ao reiniciar, sem repetição automática de efeitos incertos. A porta local é reservada antes de abrir o banco e recuperar essas ações para uma segunda instância na mesma porta não interferir na primeira.

## Tried and ruled out
Comparar a quantidade de itens não detectava uma resposta nova anexada à conversa, nem troca de mensagens com a mesma contagem. SetMaxOpenConns(1) e o teste de aprovação sequencial não protegiam a sequência inteira de duas requisições: 20 POSTs chegaram a criar 8 projetos para a mesma ação. Usar o token CSRF como segredo de assinatura seria inadequado, porque ele aparece no HTML; a chave do lote fica apenas na memória do servidor.

## Watch out
Não liberar novas ações após uma falha de gravação do resultado: a escrita pode já ter ocorrido. Depois de interrupção o dono precisa conferir o resultado antes de propor outra ação. A migração 0011 passa a guardar a ordem das capturas por lista/escopo e por detalhe; o banco antigo não tinha timestamp por escopo, então a primeira captura depois da migração estabelece a referência. Testes da lixeira usam conexão falsa e nunca movem e-mail real.

In the code: internal/web/plano.go, internal/web/lixeira.go, internal/fonte/imap/lixeira.go, internal/web/web.go, cmd/tars/main.go, internal/dados/migracoes/0011_captura_ordem.sql. Regressões: internal/web/plano_seguranca_test.go, internal/web/lixeira_test.go, internal/fonte/imap/lixeira_test.go, internal/web/captura_ordem_test.go.
