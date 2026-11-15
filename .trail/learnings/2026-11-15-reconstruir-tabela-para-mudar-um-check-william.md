---
title: "Reconstruir tabela para mudar um CHECK: migração sem chaves estrangeiras numa conexão própria"
author: William
date: 2026-11-15
branch: main
cost: { minutes: 16, tokens: 717624 }
id: l-9e1bb109
scope: repo
status: active
src: agent
touches:
  - docs/roteiro.md
  - docs/spec-delegacao-assistente.md
  - web/static/tars.css
  - internal/dados/dados.go
---

## Decided
Para mudar um CHECK (o SQLite não altera CHECK), a migração reconstrói a tabela e começa com a linha "-- tars:sem-chaves-estrangeiras". O executor de migrações roda esse arquivo numa conexão própria com PRAGMA foreign_keys=OFF, como manda a documentação do SQLite (criar tabela_nova, copiar, DROP, RENAME, recriar índices), e só confirma se PRAGMA foreign_key_check vier vazio. A 0045 fez isso com escolha para aceitar resultado delegado.

## Tried and ruled out
RENAME da tabela antiga com as chaves ligadas: o SQLite reescreve a chave da própria escolha (substituida_por) para apontar para a tabela renomeada. DROP com as chaves ligadas dentro da transação: falha pela chave da tabela nova. PRAGMA foreign_keys não muda dentro de transação, por isso a conexão própria.

## Watch out
O banco do TARS tem uma conexão só: abrir outra consulta (ex.: dados.CarregarFeriados) enquanto um rows ainda está aberto trava para sempre, e os testes ficam pendurados sem erro. Carregue o que precisar antes do Query.

In the code: internal/dados/dados.go (marcaSemChaves, migrarSemChaves), internal/dados/migracoes/0045_delegacao.sql, internal/web/delegados.go (delegadosAbertos).
