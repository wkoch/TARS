---
title: Release em repositório privado não aparece na consulta pública e o 404 precisa indicar falha
author: William
date: 2026-12-03
branch: main
cost: { minutes: 1, tokens: 13628 }
id: l-5cd09701
scope: repo
status: active
src: agent
touches:
  - README.md
  - docs/instalar.md
  - docs/release-v0.9.0.md
  - internal/atualizacao/atualizacao.go
  - web/templates/config.html
---

## Decided
Em 03/12/2026, a v0.8.0 informava que estava atualizada mesmo com a v0.9.0 publicada. A diferença era de acesso: o repositório de origem era privado. Com autenticação, a API retornava a v0.9.0 como release estável e mais recente; sem autenticação, a mesma rota retornava 404. Um 404 deve informar falha de consulta na interface, sem marcar que a versão foi conferida.

## Tried and ruled out
A versão 0.9.0 não era rascunho ou pré-release, já estava marcada como latest e tinha os binários Linux e Windows com SHA-256. A comparação entre as versões também já funcionava. Autenticação no TARS e alterações na visibilidade do repositório não fazem parte da correção, pois o atualizador só faz consultas públicas.

## Watch out
Enquanto as releases estiverem disponíveis apenas com autenticação, a instalação passa pelo download manual da página do GitHub com uma sessão autorizada e conferência do SHA-256 publicado.

In the code: `internal/atualizacao/atualizacao.go`, `Verificar`, usa `GET /repos/wkoch/TARS/releases/latest`; `web/templates/config.html`, `cfg-atualizacao-estado`, deve suprimir a indicação de versão mais recente quando a consulta falhar. `gh api repos/wkoch/TARS/releases/latest` consulta com autenticação; `curl https://api.github.com/repos/wkoch/TARS/releases/latest` reproduz a consulta pública.
