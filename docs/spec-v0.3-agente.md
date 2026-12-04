# TARS v0.3 — adendo: a IA que propõe e o TARS que executa

Complementa `docs/spec-v0.3.md` (triagem, prompts agendados, cliente OpenRouter, teto). Decisões do dono em 2026-11-14: a IA **propõe e o dono aprova**; e-mails inúteis **vão para a lixeira do Expresso por IMAP**; tudo pode ir ao OpenRouter, com **retenção zero e máscara**.

Quando algo não estiver aqui nem na spec principal, **pare e pergunte**.

---

## 1. Mudanças de regra (precisam do OK do dono antes de codar)

Texto proposto para o `AGENTS.md`:

> **2. IMAP só leitura na sincronização.** Caixas abertas com `Select(..., ReadOnly: true)` e corpo com `BODY.PEEK`. Ações explícitas do dono podem usar MOVE para Lixeira, arquivo ou spam em `internal/fonte/imap/lixeira.go`, em conexão própria. Por autorização de 14/11/2026, arquivar pode acrescentar somente `\Seen` por UID STORE em `internal/fonte/imap/arquivo.go`, com `StoreFlagsAdd` e `Silent: true`. Outras flags e `Copy`, `Expunge`, `Append`, `Create`, `Delete`, `Rename`, `Subscribe` continuam proibidos. Ver `docs/spec-triagem-revisao.md`.

> **1. O TARS nunca contata ninguém.** (como está) Saídas para a rede: o atualizador (GitHub) e o cliente da IA (`openrouter.ai`), só com provedores de retenção zero.

Na spec principal, a frase "A IA só recebe texto e devolve texto. Ela não tem ferramentas" passa a valer assim: **a IA não executa nada**. Ela pode *pedir* ferramentas; o TARS só as executa depois da aprovação do dono (seção 3).

---

## 2. O que o adendo entrega

1. **Pedir ao TARS:** uma caixa de texto ("Reorganize o projeto do portal e crie as tarefas que faltam", "o que está atrasado?") que gera um **plano de ações** a aprovar.
2. **Catálogo de ferramentas** que cobre as telas de hoje: projetos, tarefas, itens, triagem, lixeira.
3. **Lixeira por IMAP** com lote revisável (seção 5).
4. **Dois modelos** (seção 6) e controle de gasto por finalidade.

---

## 3. Plano de ações

### 3.1 Fluxo

1. O dono escreve o pedido (ou um prompt agendado o gera).
2. O TARS chama o modelo **forte** com `tools` (só neste modo; a triagem continua sem ferramentas).
3. Ferramentas de **leitura** rodam na hora e devolvem dados limitados (seção 3.3). Ferramentas de **escrita** não rodam: viram linhas de `plano_acao` em estado `pendente`.
4. A tela `/ia/plano/{id}` mostra cada ação em português ("Criar tarefa 'Levantar requisitos' em Portal, prazo 20/11"), com caixa marcada e o motivo do modelo. O dono desmarca o que não quer e clica **Aprovar selecionadas**.
5. O TARS executa as aprovadas, **uma por vez, pelos mesmos repositórios das telas** (mesmas validações), com `origem='ia'` no evento. Falha de uma não impede as outras; o resultado de cada uma aparece no plano.
6. Nada executa sem o clique. Plano sem resposta em 7 dias expira.

### 3.2 Banco — `0021_plano.sql`

```sql
CREATE TABLE plano (
  id INTEGER PRIMARY KEY,
  criado_em TEXT NOT NULL,
  pedido TEXT NOT NULL,
  modelo TEXT NOT NULL,
  estado TEXT NOT NULL DEFAULT 'pendente' CHECK (estado IN ('pendente','aplicado','expirado','descartado')),
  resposta TEXT NOT NULL DEFAULT ''       -- texto livre do modelo para o dono
);
CREATE TABLE plano_acao (
  id INTEGER PRIMARY KEY,
  plano_id INTEGER NOT NULL REFERENCES plano(id) ON DELETE CASCADE,
  ordem INTEGER NOT NULL,
  ferramenta TEXT NOT NULL,
  argumentos TEXT NOT NULL,               -- JSON validado
  resumo TEXT NOT NULL,                   -- frase em português gerada pelo TARS, não pelo modelo
  motivo TEXT NOT NULL DEFAULT '',
  estado TEXT NOT NULL DEFAULT 'pendente' CHECK (estado IN ('pendente','aprovada','rejeitada','feita','falhou')),
  resultado TEXT NOT NULL DEFAULT ''
);
```

O `resumo` é montado pelo TARS a partir dos argumentos validados, para o modelo não poder descrever uma ação diferente da que será executada.

### 3.3 Ferramentas

| Ferramenta | Tipo | Faz |
|---|---|---|
| `buscar_itens(q?, tipo?, estado?, projeto_id?, dono?, na_fonte?, campo_fonte?, valor_fonte?, entrada_de?, entrada_ate?, prazo_de?, prazo_ate?, pagina?, limite≤20, ordenar_por?, somente_total?)` | leitura | contagem exata e itens da página, com título, ref, prazo, estado e score |
| `obter_item(id)` | leitura | dados operacionais da fonte, delegação, prazo, posição da tarefa e trecho de até 2 000 caracteres |
| `listar_projetos(q?, estado?, pagina?)` / `obter_projeto(id, estado?, pagina?)` | leitura | lista com contagem ou detalhe com as tarefas na ordem do projeto |
| `criar_projeto(nome, descricao?, cor?, prazo?)` | escrita | |
| `editar_projeto(id, ...)` | escrita | nome, descrição, cor, estado, prazo |
| `criar_tarefa(projeto_id, titulo, prazo?, pronto_quando?)` | escrita | |
| `mover_tarefa(id, direcao)` | escrita | sobe ou desce uma posição no projeto, após aprovação |
| `editar_item(id, prazo?, projeto_id?, pronto_quando?)` | escrita | |
| `mudar_estado(id, estado, aguardando_ate?, aguardando_quem?)` | escrita | só `triado`, `aguardando`, `concluido`, `descartado` |
| `propor_lixeira(item_ids[])` | escrita | marca para o lote da seção 5; **não move nada** |
| `sugerir_foco(item_ids[≤6])` | escrita | após aprovação, destaca os itens ainda abertos na lista de sugestões de Abrir o dia |

Os filtros de datas são inclusivos e usam o calendário local do TARS. O campo `total` traz a contagem exata mesmo quando a página mostra apenas parte dos itens. Quando houver mais resultados, `proxima_pagina` indica como continuar com os mesmos filtros.

**Atualização de 15/11/2026** (`docs/spec-delegacao-assistente.md` 3.4): entraram `delegar`, `mover_documento`, `por_no_dia`, `abrir_dia`, `trocar_linha` e `marcar_feito` (escrita) e `ler_documento`, `buscar_documentos`, `listar_delegados` e `ver_dia` (leitura). Abrir o dia e marcar linha feita saíram da lista abaixo por decisão do dono.

**Fora do catálogo, para sempre:** abrir ou fechar o dia, marcar linha feita ou não feita e escrever justificativa (a prestação de contas é do dono), configuração, senha, chaves, token da extensão, qualquer escrita em fonte externa que não seja a lixeira aprovada.

### 3.4 Limites de gasto (sem desperdício)

- No máximo 6 voltas de ferramenta por pedido; leituras devolvem no máximo 20 linhas.
- Contexto fixo curto: o modelo recebe a lista de ferramentas e um resumo do estado (contagens), não o banco.
- Resultado de leitura mascarado como o resto (spec 4.4).
- Cada pedido mostra, antes de enviar, uma estimativa de custo; passou do teto, não chama.
- Tudo grava `chamada_ia` com `finalidade='agente'` (acrescentar ao CHECK da migração 0020 antes de ela existir).

---

## 4. Triagem por IA (spec 7) com a lixeira

O esquema da resposta da triagem ganha o campo `descartavel` (`true|false`) e `descartavel_motivo`. Um item `descartavel` **não** sai sozinho: entra como sugestão de lixeira na aba **Lixeira proposta** da Triagem. Só e-mails e notas.

---

## 5. Lixeira por IMAP

Pacote `internal/fonte/imap/lixeira.go`: executor de MOVE. O adendo [Triagem com revisão sequencial](spec-triagem-revisao.md), autorizado pelo dono em 14/11/2026, amplia a organização para arquivo/spam e permite Seen exclusivamente ao arquivar. A sincronização permanece só leitura.

- Tela **Lixeira proposta** (aba da Triagem): lista de e-mails (remetente, assunto, data, motivo da IA), com caixa por linha. Botão **Mover para a lixeira**, com um único prompt que repete a quantidade de mensagens, sem outra tela de revisão (ajuste solicitado pelo dono em 14/11/2026). Após o aceite, move e atualiza a mesma lista. A preparação fixa as identidades antes do prompt e a execução confere a assinatura novamente.
- Conexão **própria**, aberta só durante o lote: `Select` em modo de escrita só na caixa de origem do e-mail, depois `UID MOVE` (ou `COPY` + marca na própria implementação do servidor se `MOVE` não existir: **pare e pergunte** antes, porque `Copy` e `Store` seriam necessários).
- Destino: a pasta com o atributo `\Trash`, ou `imap.lixeira` se o servidor não anunciar. Com configuração vazia, usa `INBOX/Lixeira`, padrão do Expresso confirmado pelo dono em 14/11/2026. O destino precisa existir na listagem do servidor; sem destino confirmado, o lote não roda.
- Confere `UIDVALIDITY` guardado; mudou, recusa o lote.
- No máximo 50 mensagens por lote. Nunca `Expunge`, `Delete`, `Store` de flag, nem apagar pasta.
- Cada mensagem movida gera evento `email_lixeira` (item, caixa, UID, destino) e o item vira `descartado`.
- A IA nunca chama isso: só o clique do dono na tela.

**Antes de implementar:** testar `UID MOVE` no Expresso com uma mensagem de teste do próprio dono, e anotar o resultado aqui.

---

## 6. Modelos

### 6.1 Lista pré-aprovada

Só se usa modelo que o dono pôs na lista. Configuração `ia.modelos_aprovados` (um id por linha, editável em Configuração → IA; o dono atualiza quando saem versões novas). Valor inicial:

```
~typesafe/jev-latest
~anthropic/claude-haiku-latest
~anthropic/claude-sonnet-latest
~anthropic/claude-opus-latest
~openai/gpt-luna-latest
~openai/gpt-sol-latest
~openai/gpt-terra-latest
moonshotai/kimi-k3.1-pro
google/gemini-4-argon
google/gemini-4-carbon
google/gemini-4-hydrogen
google/gemini-3.8-flash
```

`ia.modelo_triagem`, `ia.modelo_forte` e o modelo de cada prompt agendado só aceitam ids dessa lista. Id fora da lista: recusa ao salvar. A lista é conferida (aviso, não bloqueio) contra `GET /models` do OpenRouter no máximo uma vez por dia. Os nomes acima vêm do dono e não foram verificados por quem escreveu a spec.

### 6.2 Papéis

| Papel | Uso | Exige |
|---|---|---|
| `ia.modelo_triagem` | um item novo por vez, saída estruturada | `structured_outputs` no OpenRouter, ou o modo de perguntas tipadas do Jev (6.3) |
| `ia.modelo_forte` | plano de ações, perguntas ao TARS, resumos | `tools` |

### 6.3 Jev (TypeSafe)

Achados da documentação em docs.typesafe.ai (lida em 2026-11-14):

- O Jev **não gera texto**. É um modelo "System One": recebe um `state` (texto, JSON ou imagem) e **perguntas tipadas**, e devolve respostas restritas às opções dadas, com probabilidades calibradas. Tipos: `Choice` (uma opção de uma lista), `Score` (nível numa escala ordenada), `Noul` (sim/não de 0 a 1), `Box` (caixa em imagem).
- Serve para **decisões rápidas**, que o código usa direto (roteamento, ordenação, ramificação). Não serve para plano, ferramentas nem prosa: para isso, `ia.modelo_forte`.
- Boas práticas da própria doc: uma pergunta por julgamento; fatores independentes viram perguntas separadas combinadas no código; todas as perguntas sobre o mesmo item vão **na mesma requisição** (avaliadas em paralelo; o cookbook relata ordem de grandeza de economia); `Choice` sem opção "outro" (usar um `Noul` companheiro); confiança como limiar, começando conservador.

Uso no TARS, no lugar de pedir JSON a um modelo de texto, na triagem (spec 7.3):

| Pergunta | Tipo | Alimenta |
|---|---|---|
| Há prazo explícito ou implícito no texto? | `Noul` | só então se pergunta a data a um modelo de texto |
| Quão urgente é? | `Score` (5 níveis) | urgência 0 a 1 (nível/4), entra no score |
| Qual a próxima ação? | `Choice` (responder, decidir, assinar, ler, aguardar, nenhuma) + `Noul` companheiro | `acao` |
| Qual projeto? | `Choice` entre os projetos ativos + `Noul` companheiro | `projeto_id` |
| É descartável (newsletter, aviso automático)? | `Noul` | `descartavel` (seção 4) |

Limiares ficam em configuração (`ia.limiar_sim` 0,7; `ia.limiar_nao` 0,3; faixa do meio vira "sem opinião"); só ações destrutivas (lixeira) exigem confiança alta, e mesmo assim só entram como proposta.

**Como chamar (confirmado pela página do OpenRouter, colada pelo dono em 2026-11-14):**

- O Jev está no OpenRouter como `~typesafe/jev-latest` (alias para o Jev mais novo; hoje `typesafe/jev-1.14`, provedor TypeSafe). Não usa `chat/completions`: usa a **Decisions API**, `POST https://openrouter.ai/api/alpha/decisions`, mesma chave e mesmos cabeçalhos do resto.
- Corpo: `{"model":"~typesafe/jev-latest","state":["<texto do item mascarado>"],"questions":{"<id>":{"type":"noul|choice|score","instructions":"<pergunta>","criteria":...}}}`. `criteria` do `noul` é `{true:"...",false:"..."}`; do `choice` é `{opcao:"descrição",...}`; do `score` é uma lista ordenada de níveis. Resposta: `answers.<id>` com `noul` (0 a 1), `choice` mais `probabilities`, ou `score`.
- Preço: US$ 0,042 por milhão de tokens de entrada e **zero na saída**; contexto de até 262 144 tokens; latência mediana de cerca de 80 ms. Gasto desprezível frente aos modelos de texto.
- Dados: o provedor declara `training=false` e `retainsPrompts=false`, e o endpoint consta como **ZDR** no OpenRouter. Mesmo assim o pedido leva `provider.zdr=true` e `data_collection="deny"` quando a Decisions API aceitar esses campos; se não aceitar, conferir na documentação antes de ligar e **parar e perguntar**.
- Ressalva: o caminho é `/api/alpha/`, ou seja, pode mudar. O cliente trata resposta fora do formato como erro (`json_invalido`), grava a chamada e a triagem cai para o modelo de texto, sem travar nada. Testes com resposta falsa fixam o formato esperado.
- Fora do alcance do Jev (não gera prosa): a data do prazo e o resumo continuam com o modelo de texto, e só quando o `Noul` do prazo passar do limiar.

Isto altera a regra 1 só no detalhe: o cliente da IA fala com `openrouter.ai` em dois caminhos, `/api/v1/chat/completions` e `/api/alpha/decisions`. Nenhum outro host.

### 6.4 Gasto

`ia.teto_dia_usd` e `ia.teto_mes_usd` valem somando todas as finalidades; a tela `/ia` mostra gasto por finalidade e por modelo. Economia: triagem só de item novo; cache por hash do texto mascarado; corpo truncado em `ia.contexto_max`; filtros de ignorar antes de qualquer chamada; plano só sob pedido, nunca em laço.

---

### 6.5 Falha de modelo nunca é silenciosa

Decisão do dono em 2026-11-14: se um modelo falhar, ele precisa ficar sabendo, para não gastar mais sem saber.

- **Sem troca automática de modelo.** Falhou, o item fica sem sugestão da IA (continua utilizável à mão) e a falha é registrada em `chamada_ia` (`status` `erro` ou `json_invalido`). Nada é reenviado a outro modelo por conta própria.
- **Fallback só se o dono ligar** (`ia.fallback_modelo`, vazio por padrão), só para um modelo da lista aprovada e **nunca mais caro por token** que o principal, salvo escolha explícita. Quando roda, a tela diz qual modelo respondeu e quanto custou a mais.
- **Aviso permanente enquanto durar:** faixa no topo de todas as telas, em âmbar, `IA: o modelo <id> falhou N vezes nas últimas 24 h (último erro: ...). Veja em /ia.` Some sozinha depois de 3 chamadas seguidas com sucesso. Com a IA pausada por teto, a faixa é a de teto (spec 4.5).
- A tela `/ia` lista as últimas falhas com data, modelo, erro e item. Preço mudou no OpenRouter (comparado a cada atualização da lista de modelos): aviso na mesma faixa, `o preço do <id> subiu de X para Y`.

### 6.6 Custo sempre à vista, sem destaque

Uma linha discreta no rodapé de todas as telas e no cabeçalho do painel do dono (nunca no painel da chefe): `IA hoje US$ 0,03 · mês US$ 0,41`. Soma `chamada_ia.custo_usd` por dia e por mês no fuso de São Paulo. Clicar leva a `/ia`. Passou de 80% do teto, a linha ganha o tom âmbar; no teto, vermelho e a faixa da spec 4.5. Com a IA desligada, a linha não aparece.

### 6.7 Benchmark para escolher modelo por tarefa

Vale a pena, com custo desprezível, e é a forma de escolher `ia.modelo_triagem` e `ia.modelo_forte` por evidência. Comando `tars ia-benchmark` (e botão em `/ia`), sempre manual:

- **Preços** vêm de `GET /models` do OpenRouter (`pricing.prompt` e `pricing.completion`), nunca de tabela fixa.
- **Conjunto de casos:** primeiro, itens **inventados** com resposta esperada escrita à mão (nenhum dado real), de cada tipo (e-mail, chamado, protocolo, assinatura, nota), cobrindo urgência, ação, projeto, descartável e prazo. Depois, as correções reais do dono (`caso`, spec 7.5) entram no conjunto, sem sair do banco.
- **Tarefas medidas por modelo da lista aprovada que a suporta:** triagem (acerto de ação, projeto e descartável; erro médio da urgência; prazo certo), plano de ações (ferramentas certas, argumento válido, nenhuma ferramenta proibida pedida), e para o Jev a calibração (a confiança acompanha o acerto?).
- **Por modelo:** acerto, taxa de resposta inválida, latência mediana e p95, **custo por mil itens** (do uso real devolvido em `usage.cost`), e a nota por dólar.
- **Relatório** em `/ia/benchmark` e em Markdown na pasta de dados: tabela por tarefa, o melhor por papel e uma recomendação (melhor acerto dentro do orçamento). O dono escolhe; o TARS nunca troca sozinho.
- **Teto próprio:** `ia.teto_benchmark_usd` (padrão 2,00) por execução; passou, para e avisa. Todas as chamadas entram em `chamada_ia` com `finalidade='avaliacao'`.
- Reexecutar quando entrar modelo novo na lista aprovada, comparando só os novos.

### 6.8 Testes com chave real

- Os testes automáticos continuam com transporte falso: nunca gastam dinheiro e nunca precisam de chave.
- Testes reais ficam atrás de `TARS_OPENROUTER_TEST_KEY` (variável de ambiente, nunca arquivo nem repositório) e `-run Real`; sem a variável, `t.Skip`. A chave de teste deve ser descartável, com limite de crédito baixo (US$ 2 a 5) e apagada depois. Ela não passa pelo cofre do app nem pelo banco.
- Usos: confirmar `provider.zdr` e `data_collection` aceitos em `chat/completions` e na Decisions API, medir o formato real da resposta do Jev, e rodar o benchmark da 6.7.

---

### 6.9 Verificado com chave real em 2026-11-14

Chamadas reais, com uma chave descartável do dono (gasto total abaixo de US$ 0,01; a chave não foi gravada em lugar nenhum):

- **Lista de modelos:** `GET https://openrouter.ai/api/v1/models` (sem chave) traz os 11 ids de texto da lista aprovada, com `pricing.prompt` e `pricing.completion` (US$ por token) e `supported_parameters`. Todos aceitam `tools`, `structured_outputs`, `response_format` e `reasoning`. O `~typesafe/jev-latest` **não aparece nessa lista** (modelo de decisões): o validador da 6.1 não pode exigir que o Jev esteja nela.
- **Preços por milhão de tokens (entrada / saída), no dia:** haiku-latest e gpt-luna-latest 0,10 / 0,50; gemini-3.8-flash 0,825 / 4,125; gpt-terra-latest 1,00 / 5,00; gemini-4-hydrogen 1,50 / 7,50; sonnet-latest, gpt-sol-latest, kimi-k3.1-pro, gemini-4-argon e gemini-4-carbon 2,00 / 10,00; opus-latest 4,00 / 20,00; Jev 0,042 / 0. Sempre ler de novo do OpenRouter.
- **Retenção zero:** os 11 modelos de texto responderam com `provider.zdr=true`, `data_collection="deny"`, `require_parameters=true` (atendidos por Amazon Bedrock, Azure, Fireworks e Google). Nenhum falhou por falta de endpoint ZDR. Se algum dia der erro de "nenhum endpoint casa com a política de dados", é o sinal de que o modelo saiu do ZDR: tratar como falha visível (6.5) e **nunca** repetir sem o filtro.
- **Jev na Decisions API:** `POST /api/alpha/decisions` respondeu 200, com e sem `provider.zdr`. Formato real: `answers.<id>` com `noul` (0 a 1); `score` contínuo (ex.: 3,55) mais `legend`, `probabilities` por nível e `confidence`; `choice` mais `probabilities` e `confidence`. Mais `usage.input_tokens`, `usage.output_tokens`, `usage.cost`, `provider` (`TypeSafe`) e `model` (`typesafe/jev-1.14-20261014`). Latência de 400 a 700 ms. Quatro perguntas sobre um e-mail de uma linha custaram US$ 0,000023 (cerca de 550 tokens de entrada, a maior parte é o formato das perguntas): mil itens saem por uns US$ 0,02.
- **Efeito prático da confiança:** num e-mail claramente urgente, a urgência veio 3,55 com confiança 0,62, mas a ação "responder" contra "decidir" ficou 0,49 contra 0,45 (confiança 0,36). Por isso a regra da 6.3: confiança baixa vira "sem opinião" e não preenche campo.
- **Aceitação do `provider` pela Decisions API** não prova que a retenção zero é aplicada ali (o endpoint consta como ZDR na página do OpenRouter, e o provedor declara não reter); anotar como declaração do provedor.
- **Cuidado de custo:** modelos com raciocínio gastam tokens invisíveis mesmo num "ok" (o Kimi custou 10 vezes o Sonnet num pedido igual). Na triagem e nos planos mandar `reasoning` no esforço mínimo e `max_tokens` justo, e deixar o benchmark (6.7) medir.

---

## 7. Invariantes novas (`internal/invariantes_test.go`, só acrescentar)

- Nenhum arquivo fora de `internal/ia` importa `net/http` para chamar `openrouter.ai`.
- `tools` só aparece no código do agente; o cliente da triagem nunca o envia.
- `Move(` só existe em `internal/fonte/imap/lixeira.go`; `Store(` só em `arquivo.go`, em `MarcarLidos`, acrescentando Seen no arquivo aprovado. Os testes limitam a exceção exatamente; `Expunge(`, `Delete(`, `Append(`, `Create(`, `Rename(` e `Subscribe(` continuam proibidos em todo o pacote.
- O executor de ferramentas só é chamado a partir do handler de aprovação (`POST /ia/plano/{id}/aprovar`).
- O catálogo não contém `abrir_dia`, `fechar_dia`, `resolver_escolha` nem escrita em `config`.

---

## 8. Testes obrigatórios

- Cliente com `Transport` falso: pedido com `provider.zdr=true`, `data_collection=deny`; teto recusa sem chamar.
- Plano: ferramenta de escrita nunca executa antes da aprovação; aprovar executa só as marcadas; `resumo` vem dos argumentos, não do texto do modelo; argumento inválido vira ação `falhou` sem derrubar o plano.
- Evento de cada ação com `origem='ia'`.
- Lixeira com servidor IMAP falso: só `UID MOVE`, nunca `Expunge`; `UIDVALIDITY` diferente recusa; mais de 50 recusa.
- Catálogo não contém as ferramentas proibidas.

---

## 9. Ordem de trabalho

1. Spec principal v0.3, etapas do cliente, cofre, teto, tela `/ia` e triagem (como já está escrito).
2. Plano de ações: migração 0021, catálogo, executor, tela de aprovação.
3. Pedir ao TARS (caixa de texto + agente com ferramentas).
4. Lixeira: teste de `UID MOVE` no Expresso, depois `lixeira.go` e a aba.
5. Atualizar `AGENTS.md` (regras 1 e 2), `README.md` e `docs/instalar.md`; release.

## 10. Aceite

1. "Reorganize o projeto X" gera um plano; nada muda até o clique; depois do clique tudo aparece no histórico do item como ação da IA.
2. Dez e-mails de newsletter aparecem em **Lixeira proposta**, e só saem do Expresso depois do clique, indo para a lixeira, não apagados.
3. Uma semana de uso com a tela `/ia` mostrando gasto abaixo do teto e nenhuma ação sem aprovação.
