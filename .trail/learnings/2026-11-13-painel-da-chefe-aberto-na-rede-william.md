---
title: "Painel da chefe aberto na rede sem senha, login só do dono, atualização só com SHA-256 conferido"
author: William
date: 2026-11-13
branch: main
cost: { minutes: 19, tokens: 498542 }
id: l-0eb8521d
scope: repo
status: active
src: agent
touches:
  - internal/acesso/acesso.go
  - internal/web/login.go
  - internal/painel/painel.go
  - internal/painel/paginas.go
  - internal/atualizacao/atualizacao.go
  - AGENTS.md
  - docs/roteiro.md
  - internal/web/web.go
  - internal/web/rotas.go
---

## Decided
Em 2026-11-13 o dono pediu: senha só para ele (todas as telas), painel de desempenho aberto na rede sem login para a chefe, modo trabalho só com as 6 linhas do dia e atualização automática por release do GitHub. O painel é um servidor próprio (porta 7879, 0.0.0.0, ligado por padrão), só GET, com conexão SQLite mode=ro, e mostra só números e títulos de projeto/tarefa; título de protocolo/chamado só se painel.mostrar_titulos=true (padrão false, porque não há login). A senha do dono fica como hash PBKDF2 no banco (chaves acesso.*); a sessão é cookie HMAC de 30 dias. O atualizador só instala se o SHA-256 da release bater (campo digest do GitHub ou arquivo .sha256) e só baixa de hosts do GitHub.
## Tried and ruled out
Afrouxar TestSomenteLocalhost para pular o painel: era desnecessário (a linha de escuta usa o endereço configurado, sem literal 0.0.0.0) e o AGENTS.md proíbe afrouxar; só foram acrescentadas verificações (TestPainelSoLeitura, TestSaidasParaARede). Views SQL do painel (spec v0.4): trocadas por consultas diretas na conexão somente leitura, com teste que proíbe tabelas e colunas sigilosas.
## Watch out
Formulários comuns dependem do campo escondido csrf: o painel embutido do navegador do app não manda Sec-Fetch-Site e o login dava 403. Toda tela com <form method="post"> precisa do campo (checarCSRF aceita header, campo ou Sec-Fetch-Site). AGENTS.md regras 1, 3, 4 e 8 ainda descrevem o código antigo: aguardam o dono aprovar o texto novo.
In the code: internal/painel, internal/acesso, internal/atualizacao, internal/web/login.go, internal/web/trabalho.go.
