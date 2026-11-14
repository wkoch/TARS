---
title: "Medir modelos de IA de verdade antes de confiar: limiares do Jev, temperature e item_id=0 pegaram erros que os testes falsos não pegavam"
author: William
date: 2026-11-14
branch: main
cost: { minutes: 55, tokens: 560530 }
id: l-3f103f83
scope: repo
status: active
src: agent
touches:
  - README.md
  - internal/dados/migracoes/0023_prompt.sql
  - internal/prompts/prompts.go
  - internal/prompts/prompts_test.go
  - internal/web/ia_test.go
  - internal/web/ia_triagem.go
  - internal/web/prompts.go
  - internal/web/rotas.go
  - internal/web/web.go
  - web/templates/ia.html
---

## Decided
Os limiares da triagem do Jev saíram de medição real (2026-11-14): o Noul "companheiro" é o que separa item relacionado do alheio; a probabilidade da escolha sozinha engana (com um só projeto candidato ela dá 1,0 até para propaganda). Projeto exige probabilidade >= 0,8 e companheiro >= 0,4; ação exige companheiro >= 0,8 e probabilidade >= 0,6; confiança baixa vira "sem opinião". Benchmark guardado em docs/benchmark-ia-2026-11-14.md.
## Tried and ruled out
Companheiro com limiar único de 0,7: bloqueava até o item óbvio do projeto (companheiro deu 0,28 a 0,45 nos casos certos). Enviar temperature: com provider.require_parameters=true, Opus, GPT e Gemini 3.8 Flash devolvem "nenhum endpoint" (o TARS não manda mais temperature). Fallback automático de modelo: só se o dono configurar, nunca mais caro por token, sem isso a falha aparece na faixa.
## Watch out
Chamada de IA sem item (benchmark) gravava item_id=0 e a chave estrangeira derrubava o INSERT em silêncio, sumindo da contagem de custo: registrar sem item é nil. Testes com transporte falso não pegam nada disso: rodar os testes reais (TARS_OPENROUTER_TEST_KEY) ao mudar pedido, parâmetros ou limiares.
In the code: internal/ia/triagem.go (limiares), internal/ia/ia.go (pedido sem temperature), internal/ia/benchmark.go, docs/benchmark-ia-2026-11-14.md.
