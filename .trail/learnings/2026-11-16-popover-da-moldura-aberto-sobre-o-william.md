---
title: "Popover da moldura aberto sobre o painel do item precisa ir para dentro do diálogo, senão os cliques atravessam"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 21, tokens: 242976 }
id: l-5318375d
scope: repo
status: active
src: agent
touches:
  - docs/release-v0.6.1.md
  - internal/atualizacao/atualizacao.go
  - docs/aceite-memoria.md
  - docs/spec-memoria-aprendizado.md
  - internal/ia/avaliar.go
  - internal/ia/benchmark.go
  - internal/ia/ia.go
  - internal/ia/prazo.go
  - internal/ia/real_test.go
  - internal/ia/resumo.go
---

## Decided
- O painel do item é um <dialog> aberto com showModal(). Com um diálogo modal aberto, o navegador torna inerte tudo fora dele — inclusive popovers que moram na moldura (pop-delegar, pop-sino). Eles aparecem por cima, mas não recebem clique: o clique "atravessa" para o painel.
- A correção é genérica, em tars.js: no clique (fase de captura) em qualquer [popovertarget], se há diálogo modal aberto, o popover é movido para dentro dele; sem diálogo, volta para o body se estiver dentro de um diálogo fechado.

## Watch out
- Um popover dentro de um <dialog> fechado não aparece; por isso a volta para o body.
- Menus feitos com <details> (menu de projeto) não fecham sozinhos: um pointerdown fora fecha todos os details.menu-proj abertos e o assistente.
- Ao matar o servidor de teste, `pkill -f "tars -dados"` casa com a própria linha do comando e derruba o shell (saída 144). Mate pela porta: ss -ltnp 'sport = :7890' e kill do pid.

In the code: web/static/tars.js (fim do arquivo: "Overlays por cima de diálogo modal"), web/static/tars.css (.item-v2 .mp-lista).
