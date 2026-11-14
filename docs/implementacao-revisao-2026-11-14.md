# Implementação da revisão técnica — 14/11/2026

Base: `d747b6a`. Relatório de origem: `revisao-tecnica-2026-11-14.md`.
A revisão original permanece como registro dos achados anteriores.

## Correções dos 11 achados

| # | Correção | Regressão ou verificação |
|---|---|---|
| 1 | IMAP conclui por uma transição nova de `\\Answered`; flags antigas não fecham novamente uma conversa reaberta | `TestAuditoriaRespostaReabreRespondido` |
| 2 | Anexar resposta não resolve escolha do foco | `TestAuditoriaRespostaNoFocoNaoConcluiEscolha` |
| 3 | Horário de envio preservado em `extra.envio`, separado da data do score; retorno no mesmo dia reabre protocolo | `TestAuditoriaReaberturaProtocoloNoMesmoDia` |
| 4 | Intenção de MOVE persistida; atualização local, eventos e descarte transacionais; falhas propagadas; resultado incerto exige conferência do dono | `TestAuditoriaFalhaEventoLixeira`, `TestAuditoriaFalhaMarcaLixeira`, `TestReconciliarLixeiraSemRepetirMove`, `TestResultadoIncertoExigeConferenciaDoDono` |
| 5 | Concluir por detalhe, folha, lote, IMAP ou plano usa a transição que resolve escolhas e registra eventos na mesma transação | `TestAuditoriaConcluirItemResolveEscolha`, `TestConclusaoReverteQuandoEscolhaFalha` e testes existentes de foco/planos |
| 6 | Descarte de tarefas usa o domínio, atualiza movimento e registra histórico; tarefa no foco bloqueia a conclusão do projeto | `TestAuditoriaDescarteGravaEvento`, `TestConcluirProjetoBloqueiaTarefaNoFoco` |
| 7 | `dia_aberto` integra a transação de abertura do dia | `TestAuditoriaAbrirDiaEventoAtomico` |
| 8 | Edição preserva a recorrência em cron avançado (ou data de execução única) e o projeto selecionado, inclusive pausado | `TestAuditoriaEditarPromptPreservaRecorrencia`, `TestEditarPromptPreservaProjetoMesmoPausado`, Chromium |
| 9 | Respostas inválidas preservam custo e duração; o benchmark contabiliza o gasto antes de continuar | `TestAuditoriaBenchmarkFalhaPaga` e testes de teto |
| 10 | Cada ação do plano tem detalhes expansíveis com todos os argumentos e todos os itens envolvidos | Testes de plano existentes; Chromium com nove itens e valores contendo HTML |
| 11 | A limitação de seis afeta somente checkboxes de itens; CSRF e busca continuam habilitados | Chromium: seis escolhas, POST sem `Sec-Fetch-Site` aceito pelo token |

As reproduções que estavam em `/tmp` foram incorporadas aos arquivos
`revisao_test.go` dos respectivos pacotes, com dados inventados.

A validação em navegador revelou mais um bloqueio: a lista de prompts consultava
nomes de projetos antes de fechar seu cursor. Com uma conexão SQLite, a página
esperava pela própria conexão. A consulta dos nomes agora acontece depois de
fechar as linhas; o teste com contexto de projeto cobre esse caminho.

O arquivo de rotas foi separado dos handlers de itens e projetos. Os helpers
transacionais de prazo/projeto são compartilhados com o aceite da IA. Nenhuma
regra de rede, evento ou leitura do painel foi afrouxada; não houve dependência
nova em `go.mod` ou `go.sum`.

## IA e biblioteca

Decisões do dono nesta implementação:

- Seguir a spec v0.3 para prazos com citação e aceite, avaliação por CLI e contexto
  das três mensagens mais recentes com data atual.
- Autorizar `pdftotext` conforme a spec v0.5.
- Bloquear descarte de projeto enquanto uma tarefa estiver no foco.

A triagem preserva os limiares medidos do Jev e acrescenta resumo/motivo com o
modelo de texto; só pede a data quando há sinal de prazo. Citação inventada ou
data inválida é recusada e a cobrança continua registrada. O prazo e o projeto
só são escritos após aceite, com evento `origem='ia'`; prazo aceito é manual para
a conciliação. O contexto salvo é mascarado e cada correção guarda seu retrato, preservado mesmo ao pedir uma nova sugestão. Falha semântica não é repetida
indefinidamente: no máximo duas tentativas para o item na seleção automática.

`--avaliar <modelo> --limite 50` compara correções com seu contexto salvo, sem
alterar itens ou sugestões. `ia-benchmark` e a tela medem triagem, datas citadas,
propostas sintéticas de plano e correções disponíveis. Há erro médio de urgência,
Brier para calibração do Jev, custos, latências e nota por dólar. Ferramentas de
benchmark nunca são executadas. O relatório Markdown fica na pasta de dados.
Os casos antigos sem contexto salvo não podem ser reconstituídos e são omitidos.

A biblioteca inclui envio de Markdown/texto/HTML/DOCX/CSV/PDF ou texto colado,
versões com hash e arquivos anteriores, tags e cores, arquivamento, exclusão
confirmada, trechos por seção, busca FTS5, perguntas com fontes, salvar resposta
como nota e contexto `biblioteca:<tag>` nos prompts. O conteúdo é mostrado como
texto escapado; destaques de busca são segmentos de template, sem converter
conteúdo do documento em `template.HTML`.

O backup passa a copiar a biblioteca sob a mesma trava das alterações de
arquivos. Há teste que restaura banco e pasta numa instalação temporária e
confere conteúdo e busca. Veja `instalar.md` para Poppler e restauração.

Migrações novas: `0025`–`0027` e `0040`–`0041`. Migrações já existentes não foram
renumeradas nem reescritas. O SQLite interpreta o script inteiro dentro da
transação de migração, preservando os corpos de triggers.

Para bancos antigos, o horário de envio de protocolo já perdido não pode ser
recuperado: a primeira captura posterior à atualização estabelece `extra.envio`.
As capturas seguintes distinguem movimentos no mesmo dia.

## Verificação desta implementação

- `go vet ./...`, `go test ./...`, race e builds Linux/Windows amd64 sem CGO.
- `govulncheck@v1.9.0`: nenhuma vulnerabilidade encontrada.
- Testes JavaScript do worker: 90,86% de linhas e 80% de ramos.
- Cobertura Go: aproximadamente 75,9% após incluir os novos pacotes. A queda em
  relação aos 79,4% anteriores reflete a ampliação do código; não foi usada como
  prova de correção. Ver `cobertura-testes.md`.
- Chromium headless: biblioteca, documento, busca, perguntas, prompts e plano;
  temas claro/escuro, larguras 1440/390 px, zoom 200% e foco inicial por teclado.
  A confirmação não apresentou estouro horizontal nem erros JavaScript.
  Conteúdo do documento e tabela de prompts foram corrigidos após a primeira
  rodada mostrar estouro no celular.
- Detector Impeccable: 24 avisos consultivos (17 de cor, 6 de raio, 1 de tamanho),
  nenhum achado não consultivo. Templates isolados não reproduzem a composição;
  o navegador foi usado para conferir as telas reais.
- Busca de frase em 500 documentos sintéticos: cerca de **0,905 ms/consulta**,
  100 repetições, Linux amd64, Intel Core Ultra 5 245KF. Essa medida não estima
  todos os formatos, tamanhos, discos ou o PC do trabalho.
- `trail check`: sem conflitos; os alertas consultivos de correspondência textual
  com documentos históricos não indicam reintrodução daqueles comportamentos.

Artefatos locais: `/tmp/tars-revisao-final/` (builds e cobertura),
`/tmp/tars-ui-capturas/` (capturas e resultado da rodada). São temporários.
Os testes usaram cofre/servidores/transportes falsos; não houve chamada paga à IA,
MOVE real, envio a terceiros ou abertura do navegador do dono.

## Aceites que dependem do ambiente

| Pendente | Por que permanece pendente |
|---|---|
| Windows real: cofre, PDF e mudanças recentes | Cross-build Linux não executa Windows nem o cofre desse PC |
| Workflow: amostra real saneada e uso no trabalho | A marcação real precisa ser fornecida/conferida no ambiente autenticado |
| Painel em outro PC, liga/desliga e dados visíveis | Requer a rede prevista e a decisão de acesso já tomada pelo dono |
| Prompts e IA em operação por uma semana | Os testes simulados não demonstram qualidade de modelos reais nem agenda real |
| Biblioteca com DOCX/PDF e dez documentos reais | Os exemplos desta implementação são sintéticos |
| Acessibilidade completa | Foco inicial e zoom não equivalem a auditoria de navegação/leitor de tela |
| CI das alterações e release | O workflow local não foi publicado nesta implementação |

A consulta ao GitHub encontrou execuções antigas verdes, por exemplo
https://github.com/wkoch/TARS/actions/runs/43395713997, do commit `351d1ac`.
O workflow local `verificar.yml` não estava disponível com esse nome no remoto;
isso não valida as alterações locais desta revisão. Nenhum push ou release foi
feito automaticamente.
