---
title: "Amostras das páginas do Expresso e do eProtocolo vêm do inspetor, não do Salvar página"
author: William
date: 2026-11-12
branch: main
cost: { minutes: 1, tokens: 0 }
id: l-5623aba7
scope: repo
status: active
src: agent
touches:
  - docs/arquitetura.html
  - docs/spec-v0.1.md
---

## Decided
Para mapear o que a extensão vai ler, as amostras das páginas são copiadas pelo inspetor do navegador (DOM já renderizado), depois de a aba e o filtro certos estarem carregados. Um HAR só é preciso quando se quer ver os parâmetros de uma chamada AJAX, e mesmo assim eles costumam estar no JavaScript da própria página.

## Tried and ruled out
"Salvar página como" no navegador: grava só a casca. O Workflow (eGroupWare) carrega a lista por AJAX depois, e o eProtocolo salvou a mesma aba repetida, sem a tabela que importava. As conclusões tiradas desses arquivos estavam erradas.

## Watch out
- Conferir o filtro antes de analisar: a aba "Protocolos no Local" veio duas vezes em "Arquivo Corrente" em vez de "Normal/Pendente". Nessa aba, o botão "Normal/Pendente" envia o valor T, que em outras abas quer dizer "Todos".
- Sem o campo "Enviado em", a lista mostra só os últimos 12 meses.
- O DOM e o HAR trazem dados pessoais (nomes, CPF no script do eProtocolo, cookies no HAR). Não entram no repositório; amostras em testdata/ precisam ser anonimizadas.

In the code: tabelas lidas — #tabela_minhas_pendencias_protocolos, #tabela_pendencias_documentos_nao_protocolados, #tabela_protocolos_local (eProtocolo, células id="<código>_<campo>") e #table_elements_inbox (Workflow).
