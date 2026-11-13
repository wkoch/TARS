# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Uma pessoa só: servidor de TIC num órgão público, dono do próprio PC (Windows no trabalho, Linux em casa). Trabalha espalhado entre o e-mail do Expresso, chamados do Workflow, protocolos do eProtocolo e anotações do celular, e se sente soterrado. Usa o TARS de dois jeitos: uma sessão de planejamento de manhã (Hoje, Triagem) e outra no fim do dia (Fechamento), e consultas de relance ao longo do dia com a aba aberta.

Segunda audiência, a partir da v0.4: a chefe, que abre um painel só de leitura pela rede interna.

## Product Purpose

Juntar tudo o que chega numa fila única, priorizada por regras configuráveis, e propor 6 compromissos para o dia, cada um com o motivo da posição. Sucesso: o usuário não é pego de surpresa por um protocolo ou chamado esquecido, e fecha o dia sabendo o que ficou e por quê.

## Positioning

O TARS lê e sugere; nunca age. Não marca e-mail como lido, não recebe protocolo, não responde ninguém. Toda sugestão mostra o porquê (pontos de prazo, solicitante, tempo parado, tipo), e o usuário decide.

## Operating Context

- Navegador do PC do trabalho, servidor local em `127.0.0.1`, monitor de escritório, luz de escritório durante o dia.
- Rituais: abrir o dia (escolher 6), triar novos, fechar o dia com justificativa do que não foi feito, Faxina dos itens que saíram da fonte.
- Fontes: IMAP só leitura, extensão do navegador que captura tabelas do eProtocolo e do Workflow, notas `[TARS]` por e-mail ou coladas.
- Frescor das capturas importa: a interface avisa quando a última captura está velha.

## Capabilities and Constraints

- Go num binário só, SQLite, HTML do servidor com HTMX. Sem framework web, sem build de frontend, sem CDN, sem fontes baixadas de fora. CSS e JS próprios em `web/static/`.
- Conteúdo de e-mail é texto não confiável: sempre escapado, corpo em `<pre>`.
- Funciona igual em Windows e Linux.
- Texto da interface em português, curto, botões que dizem a ação.
- Versões futuras acrescentam telas: IA (v0.3), painel da chefe (v0.4), biblioteca (v0.5).

## Brand Commitments

- Nome: TARS. Personalidade escolhida pelo usuário (2026-11-13): **instrumento calmo** — sóbrio, preciso, muito espaço, cor só para o que exige atenção.
- Tema claro e escuro, seguindo o sistema.

## Evidence on Hand

Nenhum dado real no repositório. Amostras em `testdata/` são sintéticas. Protótipos usam dados inventados e rotulados como tal.

## Product Principles

1. Sugere, não age: toda ação visível é do usuário, e a interface nunca finge ter feito algo por ele.
2. Sempre o porquê: posição na fila sem motivo visível é defeito.
3. Relance antes de leitura: o estado do dia tem de ser entendido em segundos com a aba aberta num canto.
4. Calma por padrão, alarme por exceção: cor e movimento só onde há algo a fazer.
5. Nada surpreende: dados velhos, itens que saíram da fonte e divergências aparecem, não somem.
