---
title: "Mover e-mails pede só um prompt na lista, sem tela repetida"
author: William
date: 2026-11-14
branch: codex/transferencia-dados-e-polimento
id: l-ae9304fb
scope: repo
status: active
src: agent
touches:
  - docs/instalar.md
  - docs/spec-v0.3-agente.md
  - internal/web/lixeira.go
  - internal/web/lixeira_test.go
  - web/static/tars.css
  - web/static/tars.js
  - web/templates/lixeira.html
  - web/templates/lixeira_confirmar.html
  - web/templates/triagem.html
---

## Decided

Em 14/11/2026 o dono rejeitou a tela intermediária que repetia os e-mails já selecionados. A ação agora se chama Mover para a lixeira: prepara o lote em segundo plano, mostra um único prompt nativo com a quantidade de mensagens e, após aceite, move e atualiza a mesma URL com o resultado. Vale também para a seleção manual na Triagem. Cancelar mantém a seleção.

## Tried and ruled out

Não trocar a confirmação por um MOVE direto de ids atuais: mensagens podem chegar entre seleção e execução. A preparação continua fixando as identidades e a assinatura; o executor confere o mesmo lote após o prompt. A tela duplicada foi removida, não a proteção.

## Watch out

Uma conversa pode ter várias mensagens; o prompt usa mensagens, enquanto confirmo vincula os itens assinados. Bloquear controles e duplo envio até terminar a atualização. Falha de rede após MOVE é resultado incerto, sem repetição automática. A mensagem de resultado é exibida uma vez após atualizar a mesma página.

In the code: internal/web/lixeira.go, web/static/tars.js e web/templates/lixeira.html; lixeira_confirmar.html foi removido. Testes cobrem JSON, dois e-mails em uma conversa, rejeição de token/lote alterado e assinatura intacta. Navegador com fixture sintética cobriu cancelar, falha inline, clique duplo e ausência de navegação intermediária.
