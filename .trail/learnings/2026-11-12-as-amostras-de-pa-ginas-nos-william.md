---
title: "As amostras de páginas nos testes são sintéticas, e a do detalhe do chamado foi reconstruída"
author: William
date: 2026-11-12
branch: main
cost: { minutes: 17, tokens: 578715 }
id: l-12ebb4a5
scope: repo
status: active
src: agent
touches:
  - DUVIDAS.md
  - README.md
  - docs/instalar.md
  - internal/agendador/agendador.go
  - internal/agendador/fluxo_test.go
  - internal/dados/dados.go
  - internal/dados/migracoes/0002_expresso_fixo.sql
  - internal/fonte/imap/cliente.go
  - internal/fonte/imap/cobertura_test.go
  - internal/fonte/imap/extrair.go
---

## Decided
As capturas reais do eProtocolo e do Workflow foram apagadas (tinham nomes, CPF e cookies). As amostras de teste foram geradas com a mesma marcação das páginas reais e dados inventados. Capturas reais, quando precisar conferir um leitor, ficam numa pasta que o git ignora, e os testes que dependem delas são pulados quando ela não existe.

## Tried and ruled out
Versionar capturas reais "anonimizadas à mão": arriscado demais, porque o script da página do eProtocolo embute o CPF e os títulos dos ícones trazem nomes de colegas.

## Watch out
- A amostra do detalhe do chamado não veio de uma página real: rótulos, ordem e imagens de marcação são os reais, mas as tabelas em volta foram reconstruídas. O leitor dela deve achar os campos pelo rótulo, não pela posição, e a amostra precisa ser trocada pela marcação real antes de fechar a v0.2.
- O nome do usuário nas amostras é "Usuário Teste"; os testes do conciliador dependem dele em usuario.nome.

In the code: testdata/eprotocolo/*.html, testdata/workflow/inbox.html, testdata/workflow/detalhe_984_aproximado.html; capturas reais em testdata/local/ (no .gitignore); etapa 0 da docs/spec-v0.2.md.
