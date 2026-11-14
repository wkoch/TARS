---
title: Prompts com projeto travavam por consultar o banco antes de fechar as linhas
author: William
date: 2026-11-14
branch: codex/estabilizacao-auditoria-2026-11-14
id: l-78517de6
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
Carregar primeiro as linhas da lista de prompts, fechar o cursor e só então consultar nomes de projeto e últimas execuções. O banco usa uma conexão: consulta aninhada enquanto rows está aberto fica esperando a própria conexão e trava a página.
## Tried and ruled out
A regressão inicial de edição usava contexto nenhum e os testes passavam. A primeira rodada no Chromium com contexto de projeto travou em GET /ia/prompts. Não era Playwright nem cron: nomeContexto consultava projeto dentro do loop de rows da lista de prompts.
## Watch out
Uma suíte verde com contexto nenhum não cobre contexto de projeto. Repetir a edição com um projeto pausado também: ele precisa continuar no seletor, para o contexto não mudar silenciosamente. Evitar aumentar SetMaxOpenConns como remendo; a disciplina de leitura e transações é deliberada.
In the code: internal/web/prompts.go (listaPrompts e promptsTela), internal/web/revisao_test.go (TestEditarPromptPreservaProjetoMesmoPausado), internal/dados/dados.go (SetMaxOpenConns).
