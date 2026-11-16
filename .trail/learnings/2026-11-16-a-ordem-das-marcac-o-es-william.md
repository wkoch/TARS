---
title: "A ordem das marcações ao abrir o dia é reescrita no envio pelo evento formdata, e form.id não serve porque os campos se chamam id"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 11, tokens: 206500 }
id: l-6e0e7ee0
scope: repo
status: active
src: agent
touches:
  - internal/web/auditoria_ui_test.go
  - web/static/tars.js
  - internal/web/itens_paginas.go
  - docs/relatorios/ui-2026-11-16/scripts/reproduzir.cjs
---

## Decided
Auditoria de uso de 16/11/2026 corrigida (10 problemas). Abrir o dia guarda a sequência das marcações num array (ordemAbrir) e, no evento formdata do #f-abrir, troca os campos "id" pela ordem marcada, sem repetidos. A prévia da folha usa o mesmo array. Os painéis do item e da Biblioteca numeram cada abertura e cancelam o fetch anterior (AbortController); fechar o diálogo também invalida, e a resposta só entra se ainda for a da última abertura. Os atalhos de prazo enviam "atalho", que vale sobre o campo de data "prazo".

## Tried and ruled out
Conferir o formulário por ev.target.id: no #f-abrir os checkboxes têm name="id", e form.id devolve o campo, não o atributo. O listener nunca casava e o envio seguia a ordem da lista, embora a prévia estivesse certa. Use getAttribute("id"). Trocar para captura não resolvia.

## Watch out
Ao reiniciar o servidor de teste, espere a porta liberar: o novo processo sai com "porta em uso" e o antigo continua servindo o JS velho embutido, o que parece um conserto que não funciona.

In the code: web/static/tars.js (ordemAbrir, marcadosAbrir, listener formdata; cancelarPainel; cancelarBiblioteca; recarregarItemPagina), internal/web/itens_paginas.go itemPrazo e itemNovo (fora_do_dia), internal/web/auditoria_ui_test.go. Regressão: docs/relatorios/ui-2026-11-16/scripts/reproduzir.cjs passa 9/9.
