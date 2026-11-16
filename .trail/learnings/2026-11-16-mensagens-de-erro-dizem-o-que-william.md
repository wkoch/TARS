---
title: "Mensagens de erro dizem o que houve e o que fazer, com um só jeito de falar de falha e de recarregar"
author: William
date: 2026-11-16
branch: main
cost: { minutes: 4, tokens: 86308 }
id: l-3f1c5292
scope: repo
status: active
src: agent
touches:
  - web/static/tars.js
  - web/templates/config.html
  - internal/agendador/agendador.go
---

## Decided
Em 15/11/2026 (clarify de todas as telas): o texto de http.Error vai direto para a tela (o handler htmx:responseError põe o corpo em .status ou #erro-acao), então toda mensagem é frase com maiúscula e ponto, diz o que houve e o próximo passo. Falha usa "Não foi possível …", nunca "Não deu para". Quando o remédio é recarregar, diz "Recarregue a página", nunca "Atualize a página/lista": "Atualizar" fica reservado ao RAG e à atualização do TARS. Pedido malformado (id que sumiu, formulário que não leu) vira "X não encontrado. Recarregue a página e tente de novo."

## Tried and ruled out
Mapear códigos genéricos para frases no JavaScript: esconderia mensagens específicas do servidor. A troca foi feita na origem, só nas chamadas http.Error do pacote web; erros de outros pacotes que sobem com err.Error() ficaram como estão.

## Watch out
A Configuração dizia "Fora do horário de silêncio o TARS não confere fontes", o contrário do agendador: durante o silêncio ele só pula a sincronização de e-mail (a extensão continua capturando). O campo "Seu endereço" das notas por e-mail é gravado e nunca lido; o rótulo agora diz que não filtra. Se um dia filtrar, mude o rótulo.
Rótulos de campo em grade de três colunas não podem quebrar linha, senão desalinham o campo do vizinho; confira em 1280 px.

In the code: internal/web/*.go (http.Error), web/static/tars.js (avisar), web/templates/config.html, internal/agendador/agendador.go:111 (EmSilencio).
