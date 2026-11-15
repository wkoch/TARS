## O que mudou

Esta versão corrige a v0.6.0. Os dois problemas apareceram ao medir o TARS com uma chave real do OpenRouter.

- **A triagem com o Haiku cortava a resposta no meio.** O modelo que o OpenRouter serve hoje (claude-haiku-5.5) gastava todo o limite de saída raciocinando, e o resumo e o prazo do item vinham cortados.
  - **A correção:** as chamadas curtas, com resposta em formato fixo, agora pedem o raciocínio desligado. São a triagem, a avaliação e as chamadas da memória.
  - **O resultado:** a resposta vem completa e custa cerca de 60% menos.
  - **Gemini:** os modelos do Google exigem raciocínio. Para eles, o TARS tenta de novo uma vez, com esforço baixo.
- **O assistente não respondia nenhuma consulta direto.** A pergunta ao Jev foi reescrita e o limiar, medido de novo.
  - **Agora:** o assistente responde direto "o que vence", "o que falta hoje" e "quem está com o quê".
  - **Teste:** em 21 frases, ele acertou 19 ou 20 e nunca desviou errado.

## Medido com a chave real

| Parte | Resultado |
|---|---|
| Jev na triagem | 92% de acerto, US$ 0,04 por mil itens |
| Modelo de memória (benchmark) | os 11 modelos de texto aprovados passaram; o padrão é o mais barato, `~openai/gpt-luna-latest`, com 5 de 5 casos |
| Biblioteca | o trecho que responde vem primeiro |

Os detalhes estão na etapa 8 de `docs/spec-memoria-aprendizado.md`.

## Baixar e atualizar

- Windows amd64: **tars-windows.exe**.
- Linux amd64: **tars-linux**.
- **SHA256SUMS** e arquivos `.sha256`: para conferir os downloads. O atualizador também exige essa conferência.

Pare o TARS e substitua o executável. Esta versão não tem migração nova.

O guia da semana de aceite continua em `docs/aceite-memoria.md`.
