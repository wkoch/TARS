---
title: Biblioteca de projeto confere a origem só no RAG e exige autorização por escrita
author: William
date: 2026-11-15
branch: codex/transferencia-dados-e-polimento
id: l-ca52a3a5
scope: repo
status: active
src: agent
---

## Decided
O dono confirmou bibliotecas e RAG isolados por projeto, com pasta externa acessível, mas edição/exclusão/renomeação somente com autorização expressa para a operação concreta. A conferência acontece antes de usar o RAG, no máximo uma vez por hora; Atualizar RAG força a conferência. Salvar a conexão e abrir a tela não fazem varredura. Falha de conferência bloqueia o uso silencioso de contexto antigo, sem apagar as cópias.

## Tried and ruled out
Foi descartada a proposta de varredura periódica por minutos e de origem somente leitura: ambas contrariavam a decisão do dono. PDF/DOCX nunca recebem o Markdown convertido como edição; só substituição do mesmo formato. Backup portátil pausa o acesso à origem para não tocar em caminhos de outro PC.

## Watch out
Uma confirmação genérica não autoriza outra revisão ou outra operação. Assinar ação, projeto, caminho e hash; conferir novamente antes da escrita e conservar a versão original. IA e indexador só leem. Pausar deve funcionar mesmo com unidade desconectada.

In the code: docs/spec-biblioteca-projetos.md, internal/biblioteca/monitor.go, internal/biblioteca/arquivos_origem.go, internal/web/biblioteca_origem.go; testes de origem e payload isolado.
