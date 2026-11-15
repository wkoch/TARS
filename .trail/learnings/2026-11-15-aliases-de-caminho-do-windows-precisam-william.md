---
title: Aliases de caminho do Windows precisam da mesma normalização na origem e nos dados internos
author: William
date: 2026-11-15
branch: codex/transferencia-dados-e-polimento
id: l-b7acf8dc
scope: repo
status: active
src: agent
touches:
  - internal/biblioteca/monitor.go
  - internal/biblioteca/origem_test.go
  - internal/biblioteca/projetos_test.go
---

## Decided
Normalizar tanto a pasta de origem quanto os dados internos antes de comparar os caminhos, porque o Windows pode fornecer Temp por um alias 8.3 e EvalSymlinks devolve o caminho completo. Para pausar uma origem ausente, resolver o ancestral que ainda existe e reaplicar os componentes ausentes, conservando a identidade da pasta configurada.

## Tried and ruled out
Comparar a origem canonicalizada com filepath.Abs dos dados internos passou no Linux mas permitiu selecionar os próprios dados no CI Windows. Comparar o texto original do caminho também impedia pausar uma pasta desconectada. Uma asserção de renomeação esperava o caminho textual informado em vez da raiz canônica efetivamente usada.

## Watch out
Não pular essas verificações no Windows. A normalização precisa aceitar raiz ausente só para comparar e pausar; ativar continua exigindo pasta real disponível. Comparar identidades com a raiz retornada pelo preparador, sem assumir o formato do caminho do runner. Não mudar o design por uma correção de portabilidade.

In the code: internal/biblioteca/monitor.go, ConfigurarOrigem, caminhoCanonico; internal/biblioteca/origem_test.go e projetos_test.go. CI Windows identificou as três falhas antes de publicar design-original.
