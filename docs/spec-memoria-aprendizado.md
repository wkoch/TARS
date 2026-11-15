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
5. **Tudo tem evidência e volta atrás.**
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

**O empacotador.** Em toda chamada de texto das finalidades `agente`, `pergunta` e `prompt`, o `internal/memoria` monta um bloco "MEMÓRIA", nesta ordem e com estes tetos:

| Parte | Teto |
|---|---|
| Lembranças quentes | 150 tokens |
| Ficha do projeto em foco (da tela ou do item aberto), se houver | 250 |
| Hábitos ativos ligados ao pedido | 100 |
| Lembranças mornas mais relevantes (FTS5 bm25 sobre o pedido e o contexto, × calor) | 200 |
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
| Ocioso há 30 min | Extração de lembranças das conversas paradas | baixo |
| Diário (primeiro momento ocioso fora do horário de silêncio) | Fichas de projeto com delta; lembranças vindas de e-mails; calor e faixas; mapa e fichas de pessoa | médio |
| Semanal | Revisão: junta duplicadas (FTS e um lote único ao modelo), resolve contradições (a mais nova vence), compacta fichas que passaram do teto, escreve o Diário da semana | médio |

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

- **Lembranças.**
  - Busca, com filtro quente, morna ou arquivada, e escopo.
  - Cada lembrança mostra a origem, com link.
  - Dá para editar, arquivar (esquecer) ou **apagar de verdade**, que pede confirmação e é o único apagamento.
- **Projetos.** As fichas, com as versões e um "voltar a esta", e o mapa.
- **Pessoas.** As fichas de pessoa.
- **Hábitos.** Os ativos (com a evidência e o efeito), os propostos, os pausados e os recusados, com os botões pausar, desfazer e reativar.
- **Diário.** O que o TARS aprendeu e mudou na semana, o custo da memória e as métricas da seção 9.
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
- `habito`: id, sinal, chave_json, efeito_json, n, k, limite_inferior, estado (`observando`, `proposto`, `ativo`, `recusado`, `pausado`), proposto_em, decidido_em, ultima_evidencia, contrarias.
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

1. **Hábitos sem IA.**
   - Migração `habito`.
   - Contadores, candidatas, proposta inline, regras ativas e fator "hábito" no score.
   - Aba Hábitos.
   - Benefício: o maior ganho percebido, sem gastar nada.
2. **Curto prazo.** Resumo rolante da conversa e janela de 6 mensagens.
3. **Lembranças.** Tabela, FTS, extração das conversas, calor e faixas, `lembrar`/`memorizar`/`esquecer`, empacotador com teto e aba Lembranças.
4. **Fichas de projeto e mapa.** Inclui os e-mails mascarados.
5. **Fichas de pessoa e delegação inteligente.**
6. **Revisão semanal, Diário e métricas,** e o benchmark do modelo de memória.
7. **Aceite.** Uma semana de uso real: medir tokens por chamada e aceite das propostas e ajustar os tetos.

## 14. Testes que precisam existir

- **Hábitos.** Contagem incremental pelo cursor, sem contar duas vezes. A candidata só aparece com n ≥ 6 e limite ≥ 0,75. A recusa respeita 90 dias e o dobro da evidência. A pausa automática acontece com 3 contrárias em 10.
- **Fator "hábito".** Limitado a ±15 pontos e mostrado no porquê.
- **Regra de e-mail aprovada.** Põe o item na Lixeira proposta e **não move nada** (o teste falha se houver MOVE).
- **Empacotador.** Nunca passa de `memoria.orcamento_tokens`, e as quentes vêm sempre.
- **Lembranças.** Extração com resposta simulada cria, reforça e substitui. A substituída continua guardada. A arquivada sai da busca normal.
- **Ficha de projeto.** É incremental (recebe só o delta). Uma versão nova não apaga a anterior.
- **Orçamento.** A memória para no teto do dia e retoma no dia seguinte.
- **Invariantes.** As da seção 12.
