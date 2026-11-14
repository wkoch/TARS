---
title: Testes no Windows exigem LF nas amostras e fechamento explícito do SQLite
author: William
date: 2026-11-14
branch: codex/estabilizacao-auditoria-2026-11-14
id: l-61e75978
scope: repo
status: active
src: agent
touches:
  - docs/release-v0.5.0.md
  - internal/atualizacao/atualizacao_test.go
  - internal/dados/dados_test.go
---

## Decided
Fixar LF no checkout dos arquivos esperados; conferir bit de execução apenas em Unix; fechar o banco no teste antes de remover TempDir. Reason: Windows CI failed because Git autocrlf rewrote golden files, Unix executable bits are not Windows permissions, and an unclosed SQLite handle prevented deletion.
## Tried and ruled out
Cross-build Windows e suíte Linux verdes não demonstravam esses comportamentos. O primeiro CI Windows falhou por CRLF nas amostras, exigência de FileMode executável e conexão descartada em TestAbrirErros. Não se deve pular o job Windows nem alterar a máquina de estados por causa disso.
## Watch out
O teste do atualizador no Windows ainda confere bytes instalados, reserva e estado pronto. Usar pai inexistente dentro de TempDir em vez de /proc para testar erro de abertura. Os invariantes de rede e IMAP continuam integrais.
In the code: .gitattributes, internal/atualizacao/atualizacao_test.go, internal/dados/dados_test.go, testdata/biblioteca/*.esperado.md. CI original: 43608351838.
