---
title: Expresso usa INBOX/Lixeira como padrão e a aba de lixeira fica visível
author: William
date: 2026-11-14
branch: codex/transferencia-dados-e-polimento
id: l-b26f6827
scope: repo
status: active
src: agent
touches:
  - docs/instalar.md
  - docs/spec-v0.3-agente.md
  - internal/fonte/imap/lixeira.go
  - internal/fonte/imap/lixeira_test.go
  - internal/web/lixeira_test.go
  - web/templates/config.html
  - web/templates/triagem.html
---

## Decided

Em 14/11/2026 o dono confirmou que INBOX/Lixeira funcionou no Expresso e pediu esse caminho fixo para a próxima versão. Quando não há atributo Trash nem configuração explícita, usar esse padrão somente se a pasta existir no LIST. O atributo do servidor continua prioritário e a configuração manual continua disponível.

## Tried and ruled out

Não adivinhar INBOX/Trash: o servidor pode ter ambas as pastas. Esconder a aba enquanto a permissão estava desligada impedia o dono de encontrar Lixeira proposta após testar. A aba agora permanece visível e aponta para ativação; testar não habilita MOVE.

## Watch out

A visibilidade não autoriza mover: os botões e executores continuam bloqueados até testar, ligar e salvar, e cada lote exige confirmação. Não reutilizar respostas reais do webmail em testes.

In the code: internal/fonte/imap/lixeira.go, TestDestinoLixeiraExpresso, web/templates/triagem.html e TestLixeiraDesligadaPorPadraoENada.
