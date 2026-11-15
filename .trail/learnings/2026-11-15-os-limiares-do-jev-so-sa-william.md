---
title: "Os limiares do Jev só são aprendidos onde há resposta certa conhecida, e o do projeto pode ficar abaixo do piso"
author: William
date: 2026-11-15
branch: main
cost: { minutes: 7, tokens: 93575 }
id: l-95c58096
scope: repo
status: active
src: agent
touches:
  - docs/spec-memoria-aprendizado.md
  - internal/ia/lembrancas.go
  - internal/ia/lembrancas_test.go
  - internal/memoria/pessoas.go
  - internal/memoria/pessoas_test.go
  - internal/web/memoria.go
  - internal/web/rotas.go
  - web/static/tars.css
  - web/static/tars.js
  - web/templates/_moldura.html
---

## Decided
- Só duas perguntas têm limiar aprendido: o "cabe no projeto" (ia.projeto_cabe_min), comparando o projeto bruto do Jev com o projeto que o item acabou tendo, e o "descartável" (ia.descartavel_min), comparando com o destino que o dono deu ao e-mail (habito_obs). As perguntas da memória (durável?, muda a ficha?) não têm verdade conhecida e ficam em 0,5.
- Para isso a triagem guarda a resposta bruta (sugestao.projeto_bruto, projeto_prob, projeto_cabe); antes só ficava o que passava do limiar, e não dava para medir o que foi cortado.
- A spec manda manter os limiares em [0,5; 0,95], mas o do projeto foi medido em 0,4 com a chave real em 14/11. Ele pode ficar onde está e só sobe; nenhum limiar é empurrado para dentro da faixa só por estar fora.

## Watch out
- A Lixeira proposta passou a ler ia.descartavel_min (era 0,8 fixo no SQL). A chave de significado "descartável" dos hábitos continua em 0,8 fixo, de propósito: é chave de contagem, não decisão de mostrar.

In the code: internal/memoria/semana.go (AprenderLimiares, decisoesDe), internal/ia/triador.go (GravarSugestao), internal/web/lixeira.go.
