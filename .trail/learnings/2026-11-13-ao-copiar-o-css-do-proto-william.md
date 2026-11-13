---
title: "Ao copiar o CSS do protótipo, sobrou uma chave solta que derrubou o layout inteiro; agora um teste confere o balanço"
author: William
date: 2026-11-13
branch: main
cost: { minutes: 3, tokens: 140211 }
id: l-625d1b5a
scope: repo
status: active
src: agent
touches:
  - web/static/tars.css
  - docs/spec-interface.md
---

## Decided
O CSS do produto é copiado em blocos do protótipo; ao remover blocos (.tela, .tema), um @keyframes ficou cortado e deixou uma chave de fechamento órfã. O navegador descarta regras seguintes sem avisar (o grid .dia sumiu). Um teste agora falha se as chaves de tars.css não balancearem.

## Tried and ruled out
Confiar só em go vet/test: nenhum pegava CSS quebrado. Reiniciar o servidor de teste com `pkill -f tars-check`: mata o próprio shell (a linha de comando contém o padrão, exit 144); usar `pkill -x tars-check`.

## Watch out
O htmx injeta um <style> de indicadores e a CSP bloqueia; a meta htmx-config com includeIndicatorStyles:false evita o erro. No painel do navegador do app, POST de formulário nativo dá 403 (sem Sec-Fetch-Site); é do ambiente, não do código.

In the code: web/static/tars.css, internal/web/interface_test.go (TestCSSBalanceado), web/templates/_moldura.html.
