---
title: Respostas atrasadas dos painéis podem substituir a última escolha do usuário
author: William
date: 2026-11-16
branch: main
cost: { minutes: 4, tokens: 17713 }
id: l-f08f1825
scope: repo
status: active
src: agent
touches:
  - ".impeccable/critique/2026-11-16T04-25-44Z__web-templates.md"
  - docs/release-v0.6.6.md
  - internal/atualizacao/atualizacao.go
  - web/static/tars.js
---

## Decided
A auditoria de uso de 16/11/2026 confirmou uma corrida reproduzível nos painéis de item e da Biblioteca: atrasar a resposta A em 1,4 s, fechar com Esc e abrir B permite que A chegue depois e substitua B. A identidade dos formulários também passa a ser de A. A correção deve invalidar a requisição anterior, inclusive ao fechar, e conferir a identidade antes de renderizar. O relatório documenta o defeito; esta sessão não o corrigiu.

## Tried and ruled out
A matriz de navegação comum não reproduziu a necessidade de dois cliques. O problema aparece com solicitações sobrepostas, e um segundo clique pode apenas mascará-lo. A Entrada passou no mesmo teste de atraso: ela compara o item selecionado antes de substituir o conteúdo. Falhas de seletor do Playwright e quedas do Chromium foram separadas dos defeitos do produto.

## Watch out
Não concluir que o problema geral de navegação acabou só porque as guias passaram. Reproduzir fechar/reabrir com títulos e IDs diferentes; conferir o ID dos campos e das ações, além do título. Atrasar a resposta local real, sem trocar seu conteúdo, basta.

In the code: web/static/tars.js, abrirPainel (607–623), abrirBibliotecaOverlay (436–458), carregarLeitura (241–268). Evidências em docs/relatorios/ui-2026-11-16/RELATORIO.md e evidencias/confirmacoes-trace.zip. Banco de demonstração separado; nenhum dado real.
