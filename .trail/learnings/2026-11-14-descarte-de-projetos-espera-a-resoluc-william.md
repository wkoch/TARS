---
title: Descarte de projetos espera a resolução das tarefas no foco
author: William
date: 2026-11-14
branch: codex/estabilizacao-auditoria-2026-11-14
id: l-c7a9fa72
scope: repo
status: active
src: agent
touches:
  - AGENTS.md
  - README.md
  - cmd/tars/main.go
  - docs/instalar.md
  - docs/roteiro.md
  - internal/conciliador/eprotocolo.go
  - internal/dados/backup.go
  - internal/dados/dados.go
  - internal/foco/foco.go
  - internal/fonte/imap/lixeira.go
---

## Decided
Em 14/11/2026, ao implementar a revisão técnica, o dono escolheu bloquear a conclusão de projeto com descarte enquanto houver tarefa no foco. Também autorizou pdftotext conforme a spec v0.5 e a conclusão do escopo de prazos e avaliações da v0.3. A escolha ativa deve ser resolvida ou trocada pelo próprio dono antes do descarte.
## Tried and ruled out
Foi oferecido manter a escolha pendente para o dono registrar Não feito no fechamento, preservando o descarte. O dono preferiu o bloqueio. Descarte não equivale a Feito e não pode inflar os números do foco.
## Watch out
Não permitir no_foco -> descartado só para contornar esse bloqueio. Conclusão válida, histórico e resultado feito ficam na mesma transação; recebimento de resposta IMAP não resolve escolha.
In the code: internal/projetos/projetos.go, internal/itens/itens.go, internal/projetos/revisao_test.go, AGENTS.md e docs/spec-v0.5.md.
