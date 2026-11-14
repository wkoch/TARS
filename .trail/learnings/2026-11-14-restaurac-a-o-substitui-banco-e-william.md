---
title: "Restauração substitui banco e biblioteca na abertura, com recuperação e senha nova"
author: William
date: 2026-11-14
branch: codex/transferencia-dados-e-polimento
id: l-a2e09e92
scope: repo
status: active
src: agent
touches:
  - README.md
  - cmd/tars/main.go
  - internal/web/benchmark.go
  - internal/web/config.go
  - internal/web/extensao.go
  - internal/web/rotas.go
  - internal/web/web.go
  - web/static/icones.svg
  - web/static/tars.css
  - web/static/tars.js
---

## Decided

O dono confirmou em 14/11/2026 que importar substitui os dados, exige confirmação e backup prévio, e pede nova senha do TARS. A troca fica para a próxima abertura, depois de reservar a porta e antes de abrir banco, painel e serviços: conexões SQLite precisam estar fechadas para renomear no Windows. O pacote ZIP leva um snapshot e todas as versões da Biblioteca; o cofre nunca participa. A cópia anterior é feita na abertura, incluindo trabalho feito depois de confirmar. Um diário recupera a instalação anterior após interrupção. Ao recuperar ou falhar, a pendência é cancelada para não bloquear a abertura nem repetir a troca sozinha.

## Tried and ruled out

Trocar arquivos com o servidor/painel ativos falha no Windows e pode deixar conexões usando bancos diferentes. Fazer backup só na confirmação perde alterações posteriores. Apenas DELETE de acesso.* pode deixar material de sessão nas páginas livres do SQLite: a cópia exportada usa secure_delete e VACUUM; o teste procura o marcador nos bytes do banco. Manter a pendência depois de rollback deixava a próxima abertura tentando uma pasta parcialmente movida.

## Watch out

Validar hashes antes da prévia e outra vez ao confirmar/aplicar. Não executar SQL do arquivo: comparar sqlite_schema com migrações confiáveis antes das consultas de domínio. O filtro de objetos internos usa GLOB 'sqlite_*'; LIKE trataria o sublinhado como curinga. Abrir URIs SQLite com filepath.Abs para aceitar a pasta relativa documentada. A demonstração mantém integrações desligadas; resultados de benchmark simulados precisam de rótulo explícito e não geram recomendações.

In the code: internal/transferencia, internal/dados/esquema_backup.go, cmd/tars/main.go, internal/demonstracao, docs/spec-dados.md e docs/backup.md. Testes de ida e volta incluem duas versões, eventos, material de autenticação ausente dos bytes, adulteração, caminhos relativos e rollback. O navegador conferiu reinício, senha nova, sessão invalidada, backup com nota criada após confirmar e painel restaurado.
