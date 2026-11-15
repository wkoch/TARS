# TARS: memória e aprendizado que funcionam sozinhos

Spec de 15/11/2026, com as decisões do dono dessa data (seção 11). Vale junto com `docs/spec-v0.3-agente.md` e `docs/spec-delegacao-assistente.md`. Onde esta spec não responder, **pare e pergunte**.

## 1. O que o dono quer

- O TARS deve melhorar sozinho: lembrar o que importa, aprender hábitos e responder cada vez melhor.
- Deve gastar o mínimo de tokens e manter uma precisão razoável.
- Deve funcionar **como o bater do coração**: sem botão, sem rotina, sem o dono se preocupar.
- **Autonomia**: o TARS grava, resume, revisa, arquiva e corrige a própria memória e os próprios aprendizados sem pedir nada. Qualquer outra ação que mexa nas atividades do dono é uma **proposta** e espera aprovação: minuta, pesquisa, mudança em item, e-mail ou ordem. A regra 1 do `AGENTS.md` não muda.

## 2. Princípios (o que torna a memória barata e precisa)

1. **A memória guarda só o que o banco não sabe.** Prazos, estados, quem pediu e o que está na folha são lidos do banco na hora; não se resumem em texto, que envelhece. A memória guarda o significado: decisões, preferências, contexto, porquês e ligações.
2. **Estatística antes de IA.** Hábitos são contagens sobre os eventos (custo zero). A IA só serve para **comprimir texto**: fichas, resumos de conversa e lembranças.
3. **Incremental, nunca do zero.** Cada resumo novo nasce do resumo anterior mais o que mudou (o delta). O custo acompanha o que aconteceu, não o tamanho do histórico.
4. **Puxar em vez de empurrar.** Cada chamada leva um bloco de memória pequeno e com teto. O resto, a IA busca quando precisa, com a ferramenta `lembrar`.
5. **Guardar é de graça; resumir vem depois.** (ideia do paper do Memorilla, seção 15) O que acontece é guardado e indexado na hora, sem IA (os "episódios", 3.6). A IA só consolida mais tarde, no ciclo. A memória fica disponível no mesmo instante, e o custo de escrita é zero.
6. **O Jev decide, o modelo de texto escreve.** Toda pergunta de sim ou não, de escolha ou de nota passa pelo Jev (seção 16), que é quase de graça e calibrado. O modelo de texto só é chamado quando o Jev diz que há algo para escrever.
7. **Tudo tem evidência e volta atrás.**
   - Cada hábito mostra "12 de 13 vezes".
   - Cada lembrança diz de onde veio.
   - Cada mudança vira evento.
   - Nada some: o que fica velho é arquivado.

## 3. As camadas

### 3.1 Ficha de projeto (uma por projeto)

- **O que é.** Um texto curto, com teto de cerca de 250 tokens, e cinco partes:
  - **Resumo**: até 80 palavras.
  - **Decisões**: até 5 linhas.
  - **Riscos ou bloqueios**: até 3.
  - **Pessoas-chave e o papel de cada uma**.
  - **Vocabulário**: siglas e nomes próprios do projeto, para a busca.
  - Não guarda tarefas, prazos nem estados, porque esses vêm do banco na hora de usar.
- **Quando atualiza.** No ciclo diário (seção 6), quando o projeto acumulou pelo menos 5 eventos novos ou passou 7 dias com algum evento.
- **Entrada da atualização.**
  - A ficha anterior.
  - Os eventos novos do projeto: tarefas criadas, concluídas e delegadas, itens ligados, decisões nas conversas.
  - Títulos de documentos novos.
  - Até 8 e-mails novos dos itens do projeto, limpos de citação e assinatura e cortados em 800 caracteres.
  - Tudo mascarado.
- **Modelo e saída.** O modelo de memória (seção 7) devolve a ficha nova em JSON com as mesmas partes.
- **Versões.** Cada versão fica guardada, então dá para ver e voltar a anterior.

### 3.2 Mapa de projetos (sem IA)

- **O que é.** Um grafo calculado a partir do banco.
- **Arestas.** Ligam dois projetos que têm:
  - pessoas em comum (solicitante, remetente, `aguardando_quem`);
  - documentos ou tags em comum;
  - um item de um que cita o nome ou a sigla do outro.
  - O peso da aresta é a contagem.
- **O que mostra.** Para cada projeto, as 3 ligações mais fortes, com o motivo ("4 pedidos da Ana nos dois"), e a primeira frase da ficha.
- **Onde aparece.** No Projetos, como uma vista "Mapa". O assistente lê pela ferramenta `mapa_projetos`.

### 3.3 Ficha de pessoa (quase sem IA)

- **O que é.** Para cada pessoa que aparece com frequência (solicitante, remetente ou delegado):
  - quantos pedidos ela fez e de quais tipos;
  - o tempo médio até a resposta ou o retorno de uma delegação;
  - os projetos em que aparece.
- **Como se calcula.** Tudo por contagem.
- **Anotação.** Uma linha opcional, escrita pela extração de lembranças ("prefere ser cobrada por telefone"), que é uma lembrança de escopo `pessoa`.
- **Uso.** Alimenta a delegação: o popover sugere quem já recebeu tarefas desse tipo.

### 3.4 Memória de conversa: curto prazo

- **O que vai para o modelo.**
  - As **últimas 6 mensagens** literais.
  - Um **resumo rolante** da conversa, com até 120 palavras.
  - Isso substitui as 12 mensagens de hoje e corta tokens em conversas longas.
- **Como o resumo se atualiza.** De forma incremental: o resumo anterior mais as mensagens que saem da janela.
- **Quando roda.** Na hora em que a janela passa de 6 mensagens, junto com a resposta, sem esperar o ciclo.

### 3.5 Lembranças: longo prazo

- **O que é.** Notas atômicas de até 200 caracteres, uma ideia por nota.
- **Tipos.** `preferencia`, `fato`, `decisao`, `pessoa` e `procedimento` ("como o dono faz X").
- **Escopo.** `global`, `projeto:<id>` ou `pessoa:<nome>`.
- **Origem.** Toda lembrança registra de onde veio: a conversa, o evento, o e-mail ou o documento.

**De onde nascem**:

| Fonte | Quando | Como |
|---|---|---|
| Conversa com o assistente | 30 min sem mensagens, ou "Nova conversa" | O modelo de memória lê só as mensagens ainda não extraídas, mais as 20 lembranças mais parecidas (FTS). Devolve até 5 operações: `criar`, `reforcar(id)`, `corrigir(id, texto)` ou `substituir(id, texto)`. Uma lembrança contradita é marcada `substituida` e fica guardada. |
| "Lembre que…" / "esqueça…" | na hora | Ferramentas `memorizar` e `esquecer` do assistente. São escrita interna, então valem **sem aprovação**. |
| E-mails | no ciclo diário, só de itens concluídos ou de conversas com mais de 3 mensagens | No máximo 10 e-mails por dia, mascarados e cortados. Extrai só fatos duráveis (uma decisão comunicada, um combinado com uma pessoa), nunca o conteúdo. |
| Fechar o dia | quando o motivo de "não feito" se repete | Nenhuma lembrança: vira estatística de hábito (seção 4). |

**Calor: o que o dono chamou de curto e longo prazo, por uso**

- `calor = Σ usos × 2^(−dias/21)`: cada uso pesa menos com o tempo (meia-vida de 21 dias).
- Pontos por uso:
  - +1 quando a lembrança aparece no contexto;
  - +2 quando a ferramenta `lembrar` a devolve;
  - +3 quando o plano daquela conversa é aprovado;
  - +3 quando o dono a edita.
- Faixas:
  - **Quente**: as 12 de maior calor. Vão **sempre**, em linhas compactas, no máximo 150 tokens.
  - **Morna**: o resto ativo. Entram por relevância.
  - **Arquivada**: 180 dias sem uso. Sai da busca normal e só volta com `lembrar(..., incluir_arquivo=true)` ou na tela Memória. **Nunca é apagada** (decisão do dono). Só a duplicada ou contradita é marcada `substituida`, e continua guardada.
- O recálculo é diário, em SQL puro.

### 3.6 Episódios: o bruto, guardado na hora e sem IA

- **O que é.** Um índice FTS5 único, `episodio_fts`, sobre o que já está no banco. Ele não copia o texto: guarda a origem e o id de cada coisa:
  - as mensagens do assistente (`conversa_msg`);
  - título e resumo dos itens e as notas;
  - as decisões do dono que têm texto (motivo de "não feito" e anotação, nota de delegação);
  - o assunto dos e-mails e os primeiros 800 caracteres limpos do corpo dos e-mails ligados a itens.
  - Os trechos de documentos já têm o índice `trecho` da Biblioteca, que a busca usa junto.
- **Quando é atualizado.** Por gatilhos nas tabelas de origem, ou no ciclo de sincronização para os e-mails. Custo de IA: zero.
- **Como é usado.** É a segunda camada da ferramenta `lembrar`. Quando nenhuma lembrança consolidada responde, ela devolve até 4 trechos brutos de episódios, com a data e a origem. Assim, uma conversa de 5 minutos atrás já pode ser lembrada antes de o ciclo extrair lembranças dela.
- **Esquecer.** Os episódios seguem a vida da origem: se o item ou a mensagem é apagado, o trecho sai do índice.

## 4. Aprendizados (hábitos)

### 4.1 Observação (custo zero, a cada sincronização)

Um cursor no `evento` (o último id processado) alimenta contadores por sinal e chave:

| Sinal | Chaves | Conta |
|---|---|---|
| Destino do e-mail | remetente, domínio, palavras do assunto (normalizadas), pasta | lixeira, arquivo, spam, descartado, concluído, virou tarefa |
| Prioridade | solicitante, tipo, projeto, remetente | ao abrir o dia: cada item escolhido com score **menor** que um não escolhido conta +1 para as características dele e −1 para as do preterido; "Pôr no dia" vindo do fundo da fila e trocas por urgente também contam |
| Projeto | remetente, domínio, palavras do assunto | o item foi ligado ao projeto P |
| Prazo | tipo, solicitante | prazo sugerido aceito, corrigido (e por quanto) ou posto à mão |
| Delegação | tipo, palavras do título, projeto | para quem; quanto tempo até voltar |
| Correções da IA | já existem em `caso` | acerto por campo |
| Destino por **significado** | as respostas que a triagem do Jev já dá a cada item novo: `acao`, `descartavel`, nível de urgência, projeto sugerido | o mesmo que "destino do e-mail" e "prioridade", agrupado pelo significado em vez do remetente. É assim que nasce "você apaga os avisos automáticos" quando cada aviso vem de um remetente diferente. Custo extra: zero, porque a triagem já roda. |

**Estatística.** É Beta-Bernoulli com prior 1/1, e o limite inferior de Wilson (90%) mede a confiança. Uma chave só vira **candidata** quando:

- tem **n ≥ 6**;
- o limite inferior passa de **0,75**;
- a última evidência tem menos de 60 dias.

### 4.2 Proposta (uma vez) e regra ativa (decisão do dono)

- **A proposta.** A candidata aparece **onde o hábito se aplica**, uma por vez e sem insistir. Exemplo, no item da Entrada daquele remetente: "Aprendi: você manda à lixeira os e-mails de *boletim@x* (12 de 12). Aplicar sempre?". As respostas são **Aplicar sempre**, **Não** e **Agora não**.
- **Na tela Memória.** A mesma proposta aparece na aba Hábitos.
- **Recusa.** Uma proposta recusada só volta depois de 90 dias **e** com o dobro da evidência.

**O que uma regra ativa faz sozinha** (sempre visível, no porquê ou num selo, e desfeita com um clique):

| Hábito | Efeito automático depois de aprovado |
|---|---|
| Destino do e-mail | Entra direto na **Lixeira proposta**, ou chega à Entrada com a ação pré-selecionada e a dica "hábito". **Mover o e-mail continua exigindo o seu clique** (regra 2 do `AGENTS.md`): a regra prepara, não executa. |
| Prioridade | Um fator novo no score, **"hábito"**, limitado a ±15 pontos e mostrado no porquê ("hábito: Ana +8"). |
| Projeto | Um item novo daquele remetente ou assunto já chega ligado ao projeto, com evento e Desfazer. |
| Prazo | O prazo sugerido usa o padrão aprendido para o tipo ou o solicitante, ainda como sugestão. |
| Delegação | O popover Delegar já traz a pessoa provável primeiro. |

**Sem aprovação nenhuma.** Mudar a ordem das sugestões de preenchimento (nomes no popover, projetos no menu) é interno e de baixo impacto, então vale direto.

### 4.3 Autocorreção

- **Pausa automática.** Se uma regra ativa é contrariada em 3 das últimas 10 vezes (você fez outra coisa), ela é **pausada sozinha**. O TARS avisa uma vez, na tela onde aconteceu: "Parei de aplicar X: você fez diferente 3 vezes." Ela pode voltar a ser proposta com evidência nova.
- **Ajuste dos limiares.** Se um tipo de proposta tem menos de 50% de aceite em 20 propostas, o limiar daquele tipo sobe 0,05, até 0,9. O ajuste é autônomo e fica registrado no Diário (seção 8).

## 5. Como a memória chega à IA (o orçamento)

**Leitura pela pergunta** (ideia do Memorilla, feita com o Jev):

1. O FTS5 junta até 30 candidatas mornas, ligadas ao pedido e ao contexto.
2. **Uma única** chamada ao Jev dá a cada candidata uma nota de relevância (`Score` de 4 níveis) para *este* pedido, com todas as perguntas na mesma requisição.
3. Entram as de maior nota até completar o teto.

O custo é de cerca de 2 mil tokens de entrada no Jev (≈ US$ 0,0001) por pedido, em ~80 ms. A troca é boa: entra menos texto irrelevante no modelo forte, que custa centenas de vezes mais por token. Sem o Jev (desligado ou com falha), vale a ordem do FTS5 × calor, como antes.

**O empacotador.** Em toda chamada de texto das finalidades `agente`, `pergunta` e `prompt`, o `internal/memoria` monta um bloco "MEMÓRIA", nesta ordem e com estes tetos:

| Parte | Teto |
|---|---|
| Lembranças quentes | 150 tokens |
| Ficha do projeto em foco (da tela ou do item aberto), se houver | 250 |
| Hábitos ativos ligados ao pedido | 100 |
| Lembranças mornas mais relevantes (FTS5, reordenadas pelo Jev) | 200 |
| **Total** | **≤ 700 tokens** (`memoria.orcamento_tokens`) |

- **Cache.** O bloco é guardado por hash dos ids, então não é recalculado dentro de uma conversa.
- **Medição.** `chamada_ia` ganha a coluna `memoria_tokens`, o que permite medir o custo real da memória.
- **A triagem não recebe texto de memória.** O Jev responde perguntas tipadas; os hábitos entram pelo score. Isso mantém a triagem quase de graça.

**Ferramentas novas do agente** (leitura, rodam na hora):

- `lembrar(q, escopo?, incluir_arquivo?)`: até 8 lembranças e trechos de fichas, no máximo 600 caracteres.
- `ficha_projeto(id)`.
- `mapa_projetos()`.
- `ficha_pessoa(nome)`.

**Escrita interna** (sem aprovação):

- `memorizar(texto, tipo, escopo)`.
- `esquecer(id)`, que arquiva.

O prompt do sistema passa a dizer: "Use `lembrar` antes de dizer que não sabe; não repita o que já está no bloco de memória."

## 6. O coração: ciclos automáticos

São jobs novos no `internal/agendador`. Cada um tem um cursor próprio em `memoria_cursor`, então é idempotente e retoma depois de queda.

| Ritmo | O quê | Tokens |
|---|---|---|
| A cada sincronização (5 min) | Contadores de hábitos; propostas candidatas; pausa automática | zero |
| Ocioso há 30 min | Extração de lembranças das conversas paradas. Antes, o Jev responde "há algo durável aqui (preferência, decisão, fato sobre pessoa ou projeto)?" (`Noul`). Só com sim o modelo de texto é chamado. | baixo |
| Diário (primeiro momento ocioso fora do horário de silêncio) | Fichas de projeto com delta, só onde o Jev disser que os eventos novos "mudam algo importante no projeto" (`Noul`); lembranças vindas de e-mails, só nos que o Jev marcar como "têm fato durável"; calor e faixas; mapa e fichas de pessoa | médio |
| Semanal | Revisão: para cada par parecido (FTS), o Jev responde `Choice` igual, reforça, contradiz ou diferente. Só os pares "igual" e "contradiz" vão ao modelo de texto, que reescreve a nota (a mais nova vence). Também compacta as fichas que passaram do teto e escreve o Diário da semana. | médio |

**Teto e falhas**:

- **Teto próprio.** É de `memoria.teto_dia_usd = 0,15` (decisão do dono), dentro do teto geral da IA.
- **Prioridade quando falta orçamento.** Primeiro as conversas, depois os projetos ativos e por último a revisão. O que não coube fica para o dia seguinte.
- **Falhas.** Seguem a regra 6.5 da v0.3: aparecem em `/ia`, nunca em silêncio.
- **IA desligada.** A parte estatística continua funcionando; a parte de texto espera.

## 7. Modelo da memória

- **Configuração nova:** `ia.modelo_memoria`. O padrão é o modelo de texto mais barato da lista aprovada que passar no benchmark de memória.
- **Benchmark.** É feito sobre casos inventados de extração e de atualização de ficha, com a saída esperada escrita à mão, como no benchmark atual.
- **Saída.** Sempre JSON validado. Resposta fora do formato é descartada, registrada e não muda nada.

## 8. Tela Memória (IA → Memória)

- **Lembranças** (feita na etapa 3).
  - Busca, com filtro quente, morna ou arquivada, e escopo.
  - Cada lembrança mostra a origem, com link.
  - Dá para editar, arquivar (esquecer) ou **apagar de verdade**, que pede confirmação e é o único apagamento.
- **Projetos** (feita na etapa 4). As fichas, com as versões e um "voltar a esta", e o mapa.
- **Pessoas** (feita na etapa 5). As fichas de pessoa.
- **Hábitos.** Os ativos (com a evidência e o efeito), os propostos, os pausados e os recusados, com os botões pausar, desfazer e reativar.
- **Diário** (feita na etapa 6). O que o TARS aprendeu e mudou na semana, o custo da memória e as métricas da seção 9.
- **Interruptor geral.** "Pausar memória e aprendizado". O dono não precisa tocar nele; existe para a confiança.

## 9. Como saber se está melhorando (métricas semanais)

- **Aceite.** Taxa de aceite das propostas de hábito, dos planos do assistente e das sugestões da triagem.
- **Prioridade certa.** Fração das linhas escolhidas para o dia que já estavam entre as 6 primeiras do score. Deve subir à medida que o fator "hábito" aprende.
- **Custo.** Tokens médios de memória por chamada e custo da memória por dia.
- **Correções.** Quantas correções o dono fez nas sugestões da IA. Deve cair.

## 10. Dados (migrações `0047`–`0049`)

- `lembranca`:
  - campos: id, texto, tipo, escopo, origem_tipo, origem_id, criada_em, atualizada_em, usos, calor, ultimo_uso, estado (`quente`, `morna`, `arquivada`, `substituida`), substituida_por;
  - índice de texto: `lembranca_fts` (FTS5, com gatilhos).
- `ficha_projeto`: projeto_id, versao, texto_json, criada_em, eventos_ate. Cada versão é uma linha nova, só acrescentada.
- `habito` (migração `0047`, feita): id, sinal, campo, valor, resultado, n, k, limite_inferior, efeito (pontos, na prioridade), estado (`observando`, `proposto`, `ativo`, `recusado`, `pausado`), proposto_em, decidido_em, adiado_ate, n_decisao, ultima_evidencia, recentes (as últimas 10 observações de um ativo), contrarias, aviso. Um hábito por (sinal, campo, valor).
- `habito_conta` (sinal, campo, valor, resultado, k, ultima) e `habito_obs` (sinal, item_id: cada item conta uma vez por sinal), também na `0047`.
- `episodio_fts`: FTS5 com (origem_tipo, origem_id, data, texto), alimentado por gatilhos e pelo ciclo (3.6).
- `jev_limiar`: pergunta, limiar, atualizado_em e acerto medido (seção 16).
- `memoria_cursor`: job, ultimo_id, rodou_em.
- `conversa.resumo`, `conversa.extraida_ate`, `chamada_ia.memoria_tokens`.
- Fichas de pessoa e mapa: **visões calculadas**, sem tabela.
- **Eventos.** Toda mudança de memória ou hábito vira um evento (`memoria_*`, `habito_*`). A tabela `evento` continua só de acréscimo.

## 11. Decisões do dono (15/11/2026)

- **Hábitos: pede uma vez, depois vale.** Aprovado, o hábito age sozinho, sempre visível e reversível. Ações de e-mail continuam exigindo o clique.
- **Orçamento: até US$ 0,15 por dia** para a memória.
- **Fontes: também o texto dos e-mails**, mascarado, cortado e só de itens relevantes (3.1 e 3.5).
- **Esquecer: arquivar, nunca apagar** automaticamente.
- **Autonomia:** só ações internas de memória e aprendizado. O resto é proposta.

## 12. Regras e invariantes

- O painel da chefe nunca lê `lembranca`, `ficha_projeto` nem `habito`. `TestPainelSoLeitura` ganha esses nomes.
- **A IA nunca executa ações externas.** Os efeitos de hábito são aplicados pelo **código do TARS** a partir de regras aprovadas, não pela IA.
- **O que a memória nunca guarda:**
  - senhas, chaves e tokens;
  - corpo de e-mail inteiro;
  - números de documento pessoal. O texto passa por `Mascarar` **antes** de ir ao modelo e de novo antes de ser gravado.
- **Teste de invariantes novo:** só `internal/memoria` escreve em `lembranca`, `ficha_projeto` e `habito`, e nada em `internal/memoria` chama MOVE, Store ou rede, a não ser pelo cliente da IA.

## 13. Ordem de trabalho (cada etapa entrega valor sozinha)

1. **Hábitos sem IA**, já com as chaves de significado da triagem do Jev.
   - Migração `habito`.
   - Contadores, candidatas, proposta inline, regras ativas e fator "hábito" no score.
   - Aba Hábitos.
   - Benefício: o maior ganho percebido, sem gastar nada.
   - **Feito em 15/11/2026** (`internal/memoria`, aba IA → Memória). Sinais: destino do e-mail (remetente, domínio, "descartável" e ação da triagem), prioridade (solicitante, tipo, projeto, a partir dos preteridos guardados em cada `escolha_feita`) e projeto (remetente, domínio). O ciclo roda a cada minuto pelo agendador e só conta o que já passou da janela de desfazer (3 min). Na prática, a evidência mínima é 9 de 9 ou 12 de 13: com o limite de Wilson a 90%, 6 de 6 dá 0,69.
   - **Ficou para depois:** palavras do assunto como chave, os sinais de prazo e de delegação (pessoa provável primeiro no popover) e o Diário (o ajuste de limiar já grava o evento `habito_limiar`).
2. **Curto prazo.** Resumo rolante da conversa e janela de 6 mensagens.
   - **Feito em 15/11/2026** (migração `0048`). O assistente manda as 6 últimas mensagens literais e o resumo (até 120 palavras) no prompt do sistema. Depois de cada resposta, em segundo plano, as mensagens que saíram da janela entram no resumo (só o delta vai ao modelo). Se o resumo atrasar (IA desligada, falha ou teto), as mensagens que ele ainda não cobre continuam indo literais, até 12 no total, como antes.
   - A chamada tem a finalidade nova `memoria`, com o teto próprio `memoria.teto_dia_usd` (0,15). O modelo é `ia.modelo_memoria`, se aprovado; sem ele, o modelo de texto aprovado mais barato. O benchmark de memória (etapa 6) é que vai escolher de vez.
   - `chamada_ia.memoria_tokens` e `conversa.extraida_ate` já existem, mas só passam a ser preenchidos na etapa 3.
3. **Episódios e lembranças.** O índice de episódios (3.6) entra primeiro. Tabela, FTS, extração das conversas, calor e faixas, `lembrar`/`memorizar`/`esquecer`, empacotador com teto e aba Lembranças.
   - **Feito em 15/11/2026** (migração `0049`, `internal/memoria/lembrancas.go` e `consolidar.go`). `episodio_fts` é FTS5 sem conteúdo (`contentless_delete`): o rowid é `id × 8 + tipo` (1 mensagem, 2 item, 3 motivo do dia, 4 e-mail ligado a item), e os gatilhos mantêm o índice. O texto é lido da origem na hora de responder.
   - O empacotador vai no agente (assistente e "Pedir ao TARS") e nas chamadas `prompt` e `biblioteca`, e grava `chamada_ia.memoria_tokens`. O cabeçalho do bloco também conta no teto. O Jev só reordena quando as mornas candidatas não cabem nos 200 tokens.
   - A extração roda pelo laço da IA, a cada minuto, numa conversa parada há 30 minutos ou encerrada. O Jev responde "há algo durável?" antes do modelo de texto. Ids que o modelo cita só valem se estavam entre as parecidas mostradas a ele.
   - A IA fala com a memória pela interface `ia.Memoria`. O ciclo dos hábitos entra no agendador como função ligada no `main`, porque `internal/ia` importa o agendador.
   - **Ficou para depois:** os +3 pontos quando o plano da conversa é aprovado (falta ligar o plano às lembranças que estavam no bloco) e o cache do bloco por conversa.
4. **Fichas de projeto e mapa.** Inclui os e-mails mascarados.
   - **Feito em 15/11/2026** (migração `0050`, `internal/memoria/fichas.go`, `mapa.go` e `emails.go`). O ciclo diário roda uma vez por dia, no primeiro minuto fora do silêncio sem mensagem ao assistente nos últimos 10 minutos: primeiro as fichas dos projetos ativos, depois os e-mails. Cada parte para quando a memória chega ao teto.
   - Quando o Jev diz que as novidades não mudam nada importante, a ficha não é reescrita, mas o cursor do projeto avança (`memoria_cursor`, job `ficha:<id>`), para os mesmos eventos não serem relidos. "Voltar a esta" grava uma versão nova igual à antiga, com origem `volta`.
   - **Mapa.** Quem aparece em mais da metade dos projetos (com 4 ou mais projetos) não conta como pessoa em comum: o próprio dono ou uma caixa de equipe ligariam tudo com tudo.
   - **E-mails.** `email_memoria` garante que cada e-mail seja lido uma vez. Se a chamada ao modelo falha, os e-mails voltam a ser candidatos no dia seguinte.
   - **Telas.** IA → Memória → Projetos (fichas e versões) e Projetos → Mapa. Ferramentas novas do agente: `ficha_projeto` e `mapa_projetos`.
5. **Fichas de pessoa e delegação inteligente.**
   - **Feito em 15/11/2026** (`internal/memoria/pessoas.go`), sem tabela e sem IA. Entra quem aparece 3 vezes ou mais, como solicitante, remetente do primeiro e-mail ou pessoa que recebeu delegação. A ficha mostra:
     - os pedidos e os tipos mais comuns;
     - os dias até concluir;
     - as delegações, os dias até voltar e as que estão em aberto;
     - os 3 projetos mais frequentes;
     - a anotação, que é a lembrança mais quente de escopo `pessoa:<nome>`.
   - **Delegar.** O popover mostra até 3 pessoas que já receberam itens parecidos. A pontuação é 3 por palavra do título em comum, 2 por mesmo projeto e 1 por mesmo tipo. Isso só muda a ordem, sem aprovação (4.2), e um clique preenche o nome.
   - **Ferramenta e tela.** A ferramenta é `ficha_pessoa`; a aba é IA → Memória → Pessoas.
   - **Ficou para depois:** a classificação do tipo de tarefa pelo Jev (seção 16), porque a contagem por tipo, projeto e palavras já cobre o caso. Ela volta quando a etapa 6 medir o acerto com a chave real.
6. **Revisão semanal, Diário e métricas,** com o benchmark do modelo de memória e as perguntas do Jev (seção 16), medidas com a chave real.
   - **Feito em 15/11/2026** (migração `0051`, `internal/memoria/semana.go` e `benchmark.go`). O trabalho semanal roda no laço da memória, uma vez a cada 7 dias:
     - revisão das lembranças: até 30 pares parecidos, classificados numa só chamada ao Jev; sem o Jev, só as idênticas se juntam;
     - os limiares aprendidos;
     - a foto do Diário, em `diario_semana`.
   - **Limiares aprendidos.** A triagem passou a guardar a resposta bruta do Jev (`sugestao.projeto_bruto`, `projeto_prob`, `projeto_cabe`). São aprendidas duas perguntas com resposta certa conhecida:
     - `ia.projeto_cabe_min`, pelo projeto que o item acabou tendo;
     - `ia.descartavel_min`, pelo destino que o dono deu ao e-mail, registrado nos hábitos. A Lixeira proposta passou a usar esse limiar; antes era 0,8 fixo.
   - **Regras do ajuste.** São precisas 30 decisões no mínimo. O limiar move no máximo 0,1 por semana e fica entre 0,5 e 0,95. Exceção: o limiar do projeto, medido em 0,4 em 14/11, pode ficar onde está, mas só sobe. Cada ajuste fica em `jev_limiar` e num evento.
   - **Benchmark de memória.** São 5 casos inventados, com a resposta certa escrita à mão: extração, extração sem nada durável, contradição, ficha e e-mail. Só roda quando o dono pede, na aba Diário, e para em US$ 0,30 por rodada. Sem `ia.modelo_memoria` escolhido, vale o mais barato que acertou 80% ou mais.
   - **Ainda não medido:** nada desta etapa rodou com a chave real.
7. **Jev no resto do app**: triagem personalizada, roteador do assistente e reordenação da Biblioteca.
   - **Feito em 15/11/2026**, sem migração (`internal/memoria/perfil.go`, `internal/ia/roteador.go`, `internal/web/roteador.go`).
   - **Triagem personalizada.** O estado do Jev leva, antes do item, até 250 tokens com:
     - os hábitos ativos de remetente, domínio ou solicitante que são deste item;
     - os hábitos de significado (descartável, ação, tipo), que valem para qualquer item;
     - as lembranças quentes de escopo global.
     Os hábitos de projeto ficam fora, porque a triagem ainda não sabe o projeto. Essas linhas não marcam uso: a triagem roda em todo item novo e esquentaria as lembranças sozinha. O benchmark e a avaliação da triagem não levam o perfil, para medir só o modelo.
   - **Roteador do assistente.** Antes do agente, numa chamada ao Jev (finalidade `agente`), vão a rota (consulta, ação, conversa ou lembrar), o Noul "uma lista pronta basta?", a consulta (vence, falta ou quem) e o tipo da nota. Ele só roda com o Jev como modelo da triagem, sem documento entregue e em pedido de até 300 caracteres. A resposta anterior do assistente vai no estado, para que "e o segundo?" seja conversa.
     - **Consulta direta**, com rota ≥ 0,8, Noul ≥ 0,8 e consulta ≥ 0,7. É respondida com SQL pronto: o que vence em 7 dias e os atrasados; o que falta na folha de hoje; e quem está com o quê. A resposta diz que veio direto dos dados.
     - **Nota**, com rota "lembrar" ≥ 0,8 e o pedido começando com "lembre que", "anote que", "guarde que" e afins. Vira `memorizar` de escopo global. "Lembre-me de…" fica de fora, porque é lembrete.
     - **Na dúvida**, ou com falha, segue para o agente como antes.
   - **Biblioteca.** O FTS traz até 16 trechos. O Jev dá uma nota a cada um, e vão ao modelo forte os 6 melhores, cortando os que não ajudam, mas nunca menos de 3. Sem o Jev, valem os 8 primeiros do FTS, como antes.
   - **Ainda não medido:** os limiares do roteador (0,8, 0,8 e 0,7) e o corte da Biblioteca (nota 0,5) são altos de propósito, mas não rodaram com a chave real. A etapa 8 mede.
8. **Aceite.** Uma semana de uso real: medir tokens por chamada e aceite das propostas e ajustar os tetos.
   - **Preparado em 15/11/2026.** O guia é [aceite-memoria.md](aceite-memoria.md).
     - Testes com a chave real (`TestRealRoteador`, `TestRealBibliotecaTrechos`) medem os limiares da etapa 7 antes da semana.
     - O Diário passou a contar as respostas diretas do roteador e as que o dono refez em até 2 minutos. Cada resposta direta grava o evento `assistente_direto`.
   - **Medido com a chave real em 15/11/2026** (chave descartável; cerca de US$ 0,45 em tudo).
     - **Roteador.** A pergunta "uma lista pronta basta?" dava 0,2 a 0,6 às consultas de verdade e barrava todas. Foi trocada por "só pede para ver uma lista, sem opinião, explicação, conselho, texto ou mudança?". Agora dá 0,70 a 0,97 às consultas e no máximo 0,55 aos pedidos que só parecem consulta ("quanto falta para terminar o projeto?"). Limiares: rota 0,8, "direta" 0,65, tipo da consulta 0,55. Resultado: 19 a 20 de 21 certos, **nenhum desvio errado**. As perdidas ("o que está com a Ana?", às vezes "o que vence esta semana?") só custam o modelo forte.
     - **Biblioteca.** O trecho que responde veio primeiro e o alheio saiu.
     - **Triagem.** Os 3 casos passaram. Benchmark de todos os modelos: o Jev acerta 92% a US$ 0,04 por mil itens; os modelos de texto vão de 87% a 95%.
     - **Modelo de memória.** 11 de 11 modelos aprovados no benchmark (5 casos). O mais barato, `~openai/gpt-luna-latest`, acertou 5 de 5 por US$ 0,0003 a rodada, e é o que o TARS usa sem `ia.modelo_memoria`.
     - **Defeito achado e corrigido.** O Haiku 5.5 gastava os 500 tokens de saída raciocinando e cortava o JSON da triagem no meio. As extrações curtas com formato fixo (triagem, avaliação e todas as chamadas da memória) passaram a pedir o raciocínio desligado (`Pedido.SemRaciocinio`): JSON completo, com cerca de 60% a menos de custo. Os Gemini recusam o raciocínio desligado; para eles, o cliente tenta de novo uma vez, com esforço baixo e o triplo de saída.
   - **Falta:** a semana de uso e os números dela, a anotar aqui.

## 14. Testes que precisam existir

- **Hábitos.** Contagem incremental pelo cursor, sem contar duas vezes. A candidata só aparece com n ≥ 6 e limite ≥ 0,75. A recusa respeita 90 dias e o dobro da evidência. A pausa automática acontece com 3 contrárias em 10.
- **Fator "hábito".** Limitado a ±15 pontos e mostrado no porquê.
- **Regra de e-mail aprovada.** Põe o item na Lixeira proposta e **não move nada** (o teste falha se houver MOVE).
- **Empacotador.** Nunca passa de `memoria.orcamento_tokens`, e as quentes vêm sempre.
- **Lembranças.** Extração com resposta simulada cria, reforça e substitui. A substituída continua guardada. A arquivada sai da busca normal.
- **Ficha de projeto.** É incremental (recebe só o delta). Uma versão nova não apaga a anterior.
- **Orçamento.** A memória para no teto do dia e retoma no dia seguinte.
- **Invariantes.** As da seção 12.
- **Episódios.** Uma mensagem nova do assistente é encontrada por `lembrar` no mesmo instante, sem chamada à IA. Um item apagado sai do índice.
- **Jev**, com respostas simuladas:
  - o "não há nada durável" impede a chamada ao modelo de texto;
  - a reordenação muda a ordem das candidatas;
  - sem o Jev, vale a ordem do FTS5 × calor;
  - o roteador responde uma consulta direta sem chamar o modelo forte.
- **Limiares aprendidos.** Não mudam mais de 0,1 por semana nem saem de [0,5; 0,95].

## 15. O que veio do Memorilla (avaliado em 15/11/2026)

O Memorilla (Stanford, arXiv 2610.21375) **não** serve como a memória do TARS:

- ele exige um modelo local com acesso às embeddings de entrada, GPU de 80 GB e Python;
- o TARS só fala com a IA por texto, pelo OpenRouter;
- a memória dele é latente, então não dá para mostrá-la, editá-la nem esquecê-la nota a nota;
- e ele perde detalhe fino.

Três ideias dele entram neste plano:

1. **Escrita sem IA**: os episódios (3.6) e a consolidação depois.
2. **Teto fixo de contexto, qualquer que seja o tamanho da memória**: o empacotador (5).
3. **Leitura condicionada à pergunta**: a reordenação pelo Jev (5).

O híbrido memória + busca, que os autores propõem como próximo passo, já é o desenho daqui: lembranças consolidadas mais episódios brutos.

## 16. O Jev na memória, no aprendizado e no resto do app

Por que o Jev serve aqui:

- responde perguntas de escolha, de nota e de sim ou não sobre um texto, com probabilidade calibrada;
- custa US$ 0,042 por milhão de tokens de entrada e **zero na saída**;
- responde em ~80 ms, tem retenção zero e já está ligado (`/api/alpha/decisions`, spec v0.3 6.3);
- **não escreve texto**.

A regra de uso: o Jev filtra, classifica e ordena; o modelo de texto escreve só o que passou pelo filtro.

**Onde entra**:

| Parte | Pergunta ao Jev | Tipo | Ganho |
|---|---|---|---|
| Extração de lembranças (3.5) | "Há algo durável nesta conversa?" | `Noul` | evita chamar o modelo de texto em conversas sem nada novo (a maioria) |
| Tipo e escopo da lembrança | tipo (preferência, fato, decisão, pessoa, procedimento) e projeto entre os ativos | `Choice` + `Noul` companheiro | o modelo de texto só escreve a frase |
| Ficha de projeto (3.1) | "Os eventos novos mudam algo importante?" | `Noul` | pula reescritas inúteis |
| Revisão semanal (6) | par parecido: igual, reforça, contradiz ou diferente | `Choice` | revisão quase de graça |
| Leitura (5) | relevância de cada candidata para o pedido | `Score` | menos texto no modelo forte |
| Hábitos (4.1) | nenhuma pergunta nova: usa as respostas que a triagem já dá como chave de significado | — | hábitos que generalizam além do remetente |
| Triagem personalizada | o `state` do Jev passa a levar, antes do item, as linhas dos **hábitos ativos** e das lembranças quentes de escopo global ("pedidos da Diretoria são urgentes para o dono") | — | a triagem aprende o dono; custo de entrada desprezível |
| Assistente: roteamento | antes do modelo forte: "é uma consulta direta aos dados (o que vence, quanto falta, quem está com o quê)?" | `Choice` (consulta, ação, conversa, lembrar/esquecer) + `Noul` | consultas diretas são respondidas por SQL pronto, sem o modelo forte; "lembre que…" vira `memorizar` direto |
| Biblioteca: perguntar | relevância de cada trecho do FTS antes de ir ao modelo forte | `Score` | respostas com menos trechos e mais certos |
| Delegação | tipo de tarefa (lista fixa) para casar com a ficha de pessoa | `Choice` | sugestão de pessoa melhor no popover |

**Onde o Jev não entra** (e por quê):

- **A decisão do hábito.** Quem diz "você faz isso 12 de 13 vezes" é a contagem do próprio dono, não um modelo que não o conhece. O Jev só dá as chaves de significado.
- **Escrever lembrança, ficha ou resumo**: ele não gera texto.
- **O motivo do fechamento do dia.** A prestação de contas é do dono: nem sugestão pré-selecionada.

**Aprender os limiares sozinho.** Os limiares de hoje (projeto ≥ 0,8 com companheiro ≥ 0,4; ação com companheiro ≥ 0,8 e escolha ≥ 0,6) vieram de medição real em 14/11.

- Com as correções do dono (`caso`), o ciclo semanal recalcula, **por pergunta**, o limiar que maximiza acertos nas últimas 200 decisões.
- Ele só move o limiar até 0,1 por semana e dentro de [0,5; 0,95].
- Cada mudança vai para o Diário.
- Mesmo assim, ao mudar o pedido ao Jev, vale o aprendizado de 14/11: medir com a chave real antes de confiar.

**Custo.** Todas as chamadas ao Jev da memória somadas ficam na ordem de US$ 0,01 por dia, dentro do teto de US$ 0,15 (finalidade `memoria`). As do assistente e da Biblioteca contam na finalidade de cada um.
