---
title: Atualizar um item depois de salvar ainda pode perder a última data quando dois saves se sobrepõem
author: William
date: 2026-11-16
branch: main
cost: { minutes: 1, tokens: 8349 }
id: l-c7f3dd36
scope: repo
status: active
src: agent
touches:
  - docs/relatorios/ui-2026-11-16/RELATORIO.md
  - internal/memoria/consulta.go
  - internal/web/auditoria_ui_test.go
  - internal/web/config.go
  - internal/web/itens_paginas.go
  - internal/web/memoria.go
  - internal/web/memoria_test.go
  - internal/web/prompts.go
  - web/static/tars.css
  - web/static/tars.js
---

## Decided
O reteste independente do commit 5df906f confirmou os casos sequenciais da auditoria, mas achou uma falha remanescente no recarregamento da página inteira: duas gravações de prazo, 11/12 e depois 22/12, podem deixar o chip em 11/12 embora o servidor já tenha 22/12. As duas respostas GET são fotografias reais do servidor, retidas pelo Playwright e liberadas na ordem 11/12, 22/12. O defeito foi confirmado duas vezes. Coordenar a identidade das atualizações da página inteira, além dos carregadores dos diálogos, é necessário antes de dar aceite à correção 04.

## Tried and ruled out
O script original de nove cenários, depois de adaptar o caso de horário ao novo input type=time, passa integralmente e não pega esta sobreposição. Edições sequenciais e respostas liberadas na ordem inversa passam: não bastam como teste. A falha bruta de vírgula era só formatação localizada (30,5 na tela, 30.5 no banco); a de toque era ausência de espera de navegação. Ambas foram verificadas com asserções corretas.

## Watch out
recarregarItemPagina captura o elemento .item-pagina antes de esperar o fetch. As duas atualizações retêm o mesmo elemento. A primeira troca esse nó; a segunda chama replaceWith no nó já desconectado e não faz nada, sem lançar exceção JavaScript. Conferir o elemento vivo e a geração da última solicitação antes de substituir; só uma dessas medidas não protege todas as ordens de resposta. Não declarar regressão nova em comparação ao código anterior sem o controle correspondente: aqui é uma correção incompleta sob concorrência.

In the code: web/static/tars.js, recarregarItemPagina (692–704); docs/relatorios/ui-2026-11-16/reteste/scripts/verificar.cjs e confirmar.cjs; evidencias/R01-trace.zip. Somente demonstração em 127.0.0.1:7892 e dados fictícios; nenhuma correção do aplicativo foi aplicada no reteste.
