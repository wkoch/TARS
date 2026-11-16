---
title: "A página inteira aplica só a atualização mais recente, inclusive depois de ler o corpo"
author: William
date: 2026-11-16
branch: main
id: l-a88794bd
scope: repo
status: active
replaces: l-c7f3dd36
src: agent
touches:
  - docs/relatorios/ui-2026-11-16/reteste/scripts/confirmar.cjs
  - docs/relatorios/ui-2026-11-16/reteste/scripts/verificar.cjs
  - web/static/tars.js
---

## Decided
A pendência R01 foi resolvida numerando cada recarregamento da página inteira e buscando o nó vivo só na hora de substituí-lo. A identidade e a URL são conferidas depois dos cabeçalhos e depois do corpo: outra gravação pode terminar enquanto res.text() espera. Erros antigos também são ignorados; a falha da atualização atual conserva o recarregamento de recuperação.

## Tried and ruled out
Só buscar novamente o nó permite que a resposta antiga chegue por último e vença. Só conferir depois do fetch deixa escapar o corpo antigo atrasado. O Playwright agora testa as duas ordens, corpo atrasado e erros antigos de HTTP/rede.

## Watch out
Conferir o dado persistido e o chip; ausência de exceção não prova atualização correta. Resultados anteriores são históricos, preservados em separado.

In the code: web/static/tars.js, recarregarItemPagina; docs/relatorios/ui-2026-11-16/reteste/scripts/confirmar.cjs; correcao-R01/CORRECAO.md.
