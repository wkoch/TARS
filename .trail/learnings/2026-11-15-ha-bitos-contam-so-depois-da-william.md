---
title: Hábitos contam só depois da janela de desfazer e a prioridade usa os preteridos gravados na escolha
author: William
date: 2026-11-15
branch: main
cost: { minutes: 25, tokens: 313166 }
id: l-1f89dde8
scope: repo
status: active
src: agent
touches:
  - docs/spec-memoria-aprendizado.md
  - internal/dados/migracoes/0047_habito.sql
  - internal/memoria/habitos.go
  - internal/memoria/consulta.go
  - internal/memoria/habitos_test.go
  - internal/web/memoria.go
  - internal/foco/foco.go
---

## Decided
- O ciclo dos hábitos (internal/memoria) só lê eventos com mais de 3 minutos. Assim uma decisão desfeita pelo aviso (janela de 2 min) nunca vira evidência; e ainda assim confere se houve `{"desfaz":id}` ou `email_devolvido` depois.
- Cada item conta uma vez por sinal (habito_obs): a primeira decisão do dono. Mover o e-mail gera email_* e depois um evento de estado com `motivo`; o de estado é ignorado para não contar duas vezes.
- Hábito de prioridade compara o escolhido com os itens de score maior que ficaram de fora. Isso é gravado no próprio evento `escolha_feita` (`{"score","acima":[ids]}`) na hora da escolha, porque depois o estado dos itens já mudou. No AbrirDia os eventos são gravados depois de todas as escolhas, para "acima" não listar quem também foi escolhido.
- O vínculo de projeto feito por hábito usa origem "habito" e não é evidência.

## Watch out
- Com Wilson a 90% e limiar 0,75, 6 de 6 dá 0,69: a evidência mínima real é 9 de 9 (ou 12 de 13). O n ≥ 6 da spec é só piso.
- Uma proposta que repete uma regra ativa (mesmo sinal e resultado, ex.: domínio depois do remetente) não aparece na Entrada.

In the code: internal/memoria/habitos.go (observar, preferencia, Wilson), internal/foco/foco.go (preteridos), internal/memoria/consulta.go (ParaItem).
