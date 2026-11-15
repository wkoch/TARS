---
title: "A interface v2 troca a barra superior por barra lateral e abre o secundário por cima, mantendo a folha"
author: William
date: 2026-11-15
branch: codex/transferencia-dados-e-polimento
cost: { minutes: 10, tokens: 241749 }
id: l-21d1f804
scope: repo
status: active
src: agent
touches:
  - docs/prototipo-v2.src.html
  - docs/spec-interface-v2.md
  - docs/design-original/triagem-desktop.png
  - docs/design-original/projeto-desktop.png
  - docs/design-original/tarefa-desktop.png
---

## Decided
Em 14/11/2026 o dono pediu um redesenho de usabilidade (telas com uma atividade só, o resto em painéis e diálogos) e aceitou mudar layout e lugar das funções, mantendo a folhinha. A v2 ("Bloco") troca a barra superior por barra lateral (Hoje, Entrada, Fila, projetos, Biblioteca; IA, Configuração, Fontes e Conta no rodapé), abre o item num painel lateral, o fechamento num diálogo e a busca/ações numa paleta Ctrl K. Tudo que abre por cima ganha a faixa de picote: é a marca da v2.

## Tried and ruled out
Usar shadcn/ui de verdade (React, Tailwind, CDN): fere as regras de sem build, sem CDN e sem dependência nova. Ficou só o vocabulário (sidebar recolhível, sheet, dialog, command, popover, area chart) reescrito em CSS próprio, com popover e dialog nativos.
Faxina, Frescor, Modo trabalho e Fechamento como páginas próprias: viraram aba da Entrada, popover, estado de Hoje e diálogo.

## Watch out
Um dialog com display:flex na classe base aparece mesmo fechado e empurra a página; o display vai só em [open].
Desfazer não existe nas regras: o toast do produto só diz o que foi feito.

In the code: docs/prototipo-v2.html (gabarito), docs/spec-interface-v2.md (13 etapas para a IA programadora), seção 9 da spec com as três perguntas em aberto.
