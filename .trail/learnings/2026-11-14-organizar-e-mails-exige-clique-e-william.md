---
title: Organizar e-mails exige clique e arquivar usa Arquivo Geral
author: William
date: 2026-11-14
branch: codex/transferencia-dados-e-polimento
id: l-f13e7d7b
scope: repo
status: active
src: agent
touches:
  - AGENTS.md
  - README.md
  - docs/instalar.md
  - docs/spec-v0.3-agente.md
  - internal/fonte/imap/lixeira.go
  - internal/invariantes_test.go
  - internal/web/itens_paginas.go
  - internal/web/lixeira.go
  - internal/web/melhorias_test.go
  - internal/web/rotas.go
---

## Decided
O dono pediu revisão sequencial na Triagem e autorizou explicitamente ampliar a regra 2: além da Lixeira, MOVE para arquivo e spam e somente acrescentar Seen antes de arquivar. Escolheu INBOX/Arquivo Geral entre duas pastas existentes. Abrir uma prévia continua sem efeito na fonte e não ocupa o foco do dia. A autorização foi obtida após a revisão automática bloquear a implementação sob a regra antiga.

## Tried and ruled out
Não usar INBOX/Archive nem a pasta anunciada como Archive se divergir da escolha do dono. Não apresentar outra tela com o mesmo conteúdo nem confirmação extra nas ações individuais: o clique no botão é a aprovação. A seleção em lote para Lixeira mantém seu prompt e o snapshot exato das mensagens, sem substituir por contagem ou IDs atuais.

## Watch out
Ações de e-mail precisam estar liberadas na configuração; jamais executar sugestões da IA automaticamente. Arquivar preserva outras flags; Spam e Apagar não marcam lido. Sem COPY/EXPUNGE de fallback, sem reenvio automático após resultado incerto. Intenções persistem a ação e a confirmação de Seen para reconciliar só o banco. Itens no foco do dia bloqueiam movimentos até resolver ou trocar a escolha. A revisão em tela não altera essa regra.

## In the code:
AGENTS.md regra 2; docs/spec-triagem-revisao.md; internal/fonte/imap/arquivo.go e lixeira.go; migração 0042; internal/invariantes_test.go restringe o único STORE via AST a UID +FLAGS.SILENT com FlagSeen. Testes usam conexões falsas. A assinatura da revisão inclui ação, pasta configurada e identidades das mensagens.
