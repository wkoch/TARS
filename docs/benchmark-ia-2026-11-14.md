# Benchmark de triagem, 2026-11-14

Medido com `tars` (tela IA → Benchmark, ou `go test -run RealBenchmark` com chave de teste): **12 casos inventados**, cada um com a resposta certa escrita à mão (urgência dentro de uma faixa, prazo, descartável, próxima providência e projeto). Acerto = média de cinco campos por caso. O Jev é medido do jeito que o app o usa (com os limiares de confiança da configuração); os modelos de texto respondem JSON. Preços e custos reais devolvidos pelo OpenRouter, todos com retenção zero. **Repita quando entrar modelo novo na lista aprovada**: 12 casos é pouco, serve para escolher o ponto de partida e para pegar modelos que não funcionam, não para decidir por uma diferença de dois pontos.

| Modelo | Acerto | Inválidas | p50 / p95 | US$ por mil itens |
|---|---|---|---|---|
| `~anthropic/claude-haiku-latest` | 95% | 0/12 | 1,1 s / 1,5 s | 0,61 |
| `~anthropic/claude-sonnet-latest` | 93% | 0/12 | 1,1 s / 1,3 s | 1,70 |
| `~openai/gpt-terra-latest` | 93% | 0/12 | 2,9 s / 4,6 s | 0,78 |
| `google/gemini-4-argon` | 93% | 0/12 | 3,9 s / 37 s | 0,98 |
| `~openai/gpt-sol-latest` | 92% | 0/12 | 3,2 s / 5,2 s | 1,04 |
| `~typesafe/jev-latest` | 90% | 0/12 | 0,4 s / 0,7 s | **0,036** |
| `~openai/gpt-luna-latest` | 90% | 0/12 | 2,6 s / 3,5 s | 0,080 |
| `google/gemini-3.8-flash` | 85% | 1/12 | 4,2 s / 5,1 s | 1,17 |
| `google/gemini-4-carbon` | 83% | 1/12 | 5,1 s / 8,2 s | 1,93 |
| `moonshotai/kimi-k3.1-pro` | 75% | 2/12 | 2,2 s / 6,4 s | 2,93 |
| `google/gemini-4-hydrogen` | 38 a 57% | 5 a 7/12 | 2,4 s / 3,5 s | 2,8 a 3,1 |

(Opus não teve a rodada repetida depois da correção do parâmetro `temperature`.)

## O que isso diz

- **Jev na triagem** acerta quase o mesmo que os melhores modelos de texto por cerca de **1/17 do custo do Haiku**, em 0,4 s. Os 10 pontos que lhe faltam estão quase todos no campo *projeto* (67%): é de propósito, o app só sugere projeto com probabilidade alta e companheiro de relevância, e prefere calar a sugerir errado.
- **Para ganhar recall de projeto**, o Haiku é o melhor modelo de texto desta rodada (95%, US$ 0,61 por mil itens), mas hoje a triagem do app é só com o Jev.
- **Planos e prompts** (modelo forte) não foram medidos aqui; o plano real com o Sonnet custou ~US$ 0,07 por pedido (várias voltas de ferramenta).
- `gemini-4-hydrogen` e `kimi-k3.1-pro` erraram o formato JSON com frequência: não servem para triagem como estão.
- `gemini-4-argon` tem cauda lenta (p95 de 37 s).

## Armadilhas achadas na medição

- Com `provider.require_parameters=true`, enviar `temperature` fazia Opus, os GPT e o Gemini 3.8 Flash retornarem "nenhum endpoint": o TARS não envia mais `temperature`.
- Chamadas sem item (benchmark) eram descartadas em silêncio pelo banco (chave estrangeira com `item_id=0`): agora vão sem item.
