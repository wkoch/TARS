---
title: Memorilla não serve como memória do TARS; ficam só algumas ideias do paper
author: William
date: 2026-11-15
branch: main
cost: { minutes: 18, tokens: 62459 }
id: l-b663f0fe
scope: repo
status: active
src: agent
touches:
  - docs/roteiro.md
  - docs/spec-memoria-aprendizado.md
  - AGENTS.md
  - docs/spec-v0.3-agente.md
  - internal/dados/migracoes/0046_conversa.sql
  - internal/ia/agente.go
  - internal/ia/agente_test.go
  - internal/ia/assistente.go
  - internal/web/assistente.go
  - internal/web/assistente_test.go
---

## Decided
Em 15/11/2026, avaliado o Memorilla (snap-stanford/memorilla, arXiv 2610.21375, "Latent Semantic Memory for LLMs") como memória do TARS: não serve. A memória do TARS segue a spec de memória e aprendizado (lembranças em texto com FTS5, calor de uso, fichas por delta, hábitos por estatística).

## Tried and ruled out
Memorilla injeta 16 vetores latentes direto na camada de embeddings de um decodificador local congelado (Qwen3-8B + Qwen3-Embedding-4B + módulo treinado de ~194M parâmetros), em Python/PyTorch/vLLM com GPU de 80 GB. O TARS só fala com modelos pelo OpenRouter (regra 1), que não aceita embeddings de entrada; é um binário Go sem CGO e sem dependências novas, em PC comum Windows/Linux. A memória latente também não pode ser mostrada, editada nem esquecida nota a nota (a tela Memória e a evidência dos hábitos exigem isso), perde detalhe fino (números de protocolo, datas) segundo o próprio paper, e não trata hábitos nem procedimentos.

## Watch out
Ideias aproveitáveis do paper: teto fixo de contexto independente do tamanho da memória; escrita sem chamada de LLM (guardar o bruto indexado e só comprimir depois); leitura condicionada à pergunta; e o híbrido memória + busca que os próprios autores propõem como próximo passo. Reavaliar só se o TARS um dia rodar um modelo local com acesso às embeddings de entrada.

In the code: docs/spec-memoria-aprendizado.md.
