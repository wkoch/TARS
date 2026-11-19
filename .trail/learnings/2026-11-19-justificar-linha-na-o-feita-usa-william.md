---
title: "Justificar linha não feita usa um botão por categoria, e o release não pode seguir se o commit falhar"
author: William
date: 2026-11-19
branch: main
cost: { minutes: 3, tokens: 82922 }
id: l-8a269be2
scope: repo
status: active
src: agent
touches:
  - DESIGN.md
  - Makefile
  - PRODUCT.md
  - README.md
  - docs/instalar.md
  - docs/prototipo-fechar.html
  - docs/prototipo-interface.html
  - docs/prototipo-v2.html
  - docs/release-v0.6.9.md
  - docs/spec-interface-v2.md
---

## Decided
Em 18/11/2026 o dono pediu de volta o formato da release anterior ao fechar o dia: cada categoria de justificativa é um botão (um clique registra), com o detalhe opcional abaixo. Botão "Não feito" + seletor + "Registrar" foi descartado. Cada tipo de item (e-mail, chamado, protocolo, assinatura, reunião, tarefa, nota) ganhou ícone Phosphor ao lado do nome.

## Tried and ruled out
Painel da chefe sem ícones por ora: é tabela de contagens com outro conjunto de templates.

## Watch out
- git add -A -- . ':!.impeccable' falha (pasta ignorada) e, encadeado com &&, pula o commit; a tag v0.6.9 foi criada e enviada no commit antigo. Usar git add -A && git reset -q .impeccable, e conferir git log antes de taguear.
- Enter no campo de detalhe envia com a primeira categoria (primeiro botão submit).
In the code: web/templates/fechamento.html (fech-justificar), internal/web/folha.go (iconeTipoItem), web/static/icones.svg.
