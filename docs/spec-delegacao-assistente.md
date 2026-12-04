# TARS: delegar em dois toques e o assistente em qualquer tela

Spec de 15/11/2026, com as decisões do dono tomadas nessa data (seção 6). Vale junto com `docs/spec-interface-v2.md` e `docs/spec-v0.3-agente.md`. Onde esta spec não responder, **pare e pergunte**.

## 1. Por que

1. **Delegar** já existe pela metade: "Aguardando alguém", escondido no menu "Mais" do item. O dono não achou. Ele precisa delegar rápido, de qualquer lugar onde a tarefa aparece, e ver num lugar só tudo o que está com outras pessoas, com quem e há quanto tempo.
2. **O assistente** existe como "Pedir ao TARS", uma tela da IA. O dono quer chamá-lo de qualquer tela, conversar, entregar um arquivo e pedir, por exemplo, "converta isto e monte um projeto com a lista de tarefas". A IA continua sem executar nada sozinha (regra 1 do `AGENTS.md`): ela propõe, o dono aprova, o TARS executa.

## 2. Delegar

### 2.1 Modelo de dados

Delegar é um jeito de **Aguardando**: o item fica em `estado = 'aguardando'`, com `aguardando_quem` = a pessoa e `aguardando_ate` = quando cobrar. O que distingue é uma coluna nova.

Migração `0045_delegacao.sql`:

- `ALTER TABLE item ADD COLUMN delegado_em TEXT;`: RFC 3339 do momento em que o dono delegou. `NULL` quando o item não está delegado. Ao sair de `aguardando` por qualquer caminho, volta a `NULL`.
- Reconstruir `escolha` para aceitar `resultado = 'delegado'`. O SQLite não altera `CHECK`, então é preciso criar `escolha_nova` com o mesmo esquema e `CHECK (resultado IN ('feito','nao_feito','trocado','delegado'))`, copiar, apagar a antiga, renomear e recriar os dois índices únicos, **sem** `delegado` no predicado (como `trocado`: a linha fica livre para outra tarefa). Tudo numa transação, e `PRAGMA foreign_key_check` vazio no fim (teste).
- Nenhuma tabela de pessoas. Os nomes sugeridos vêm de `SELECT aguardando_quem, COUNT(*) FROM item WHERE delegado_em IS NOT NULL OR aguardando_quem <> '' GROUP BY 1 ORDER BY 2 DESC LIMIT 30`.

### 2.2 A ação "Delegar"

Uma função só, `itens.DelegarTx(tx, db, itemID, quem, cobrarEm, nota)`:

- Aceita item em `novo`, `triado`, `aguardando` (redelegar ou trocar a data) e `no_foco`. É o **único** caminho de `no_foco` para `aguardando`; a máquina de estados geral não muda.
- `quem` é obrigatório (1 a 80 caracteres). `cobrarEm` é uma data igual ou posterior a hoje. A `nota` é opcional (até 500 caracteres) e só o dono a vê: fica nos `dados` do evento, nunca no painel da chefe.
- Grava `estado`, `aguardando_quem`, `aguardando_ate`, `delegado_em` (mantém o original ao só trocar a data para a mesma pessoa) e um evento `estado` com `dados = {"delegado": true, "quem": ..., "nota": ..., "mov_antes": ...}`.
- Se o item está numa linha **aberta** da folha de hoje, na mesma transação a escolha vira `resultado = 'delegado'`, `resolvido_em = agora`, e um evento `escolha_resultado` com `para = 'delegado'`. A linha sai da folha e libera a posição.
- O Desfazer do aviso (`internal/itens/desfazer.go`) passa a reverter também a escolha quando o evento desfeito tem `delegado: true` e havia linha: `resultado = NULL`, `resolvido_em = NULL`, item de volta a `no_foco`, `delegado_em = NULL`.

Rota `POST /item/{id}/delegar` com `quem`, `cobrar_em`, `nota`. Responde como `/item/{id}/estado`: devolve `X-Desfazer` e as abas por OOB em HTMX, ou faz redirect sem JS.

### 2.3 Onde aparece (o "dois toques")

Em todo lugar onde se decide sobre um item, **Delegar** é um botão visível, não fica num menu, e tem a tecla **D**:

| Onde | Como |
|---|---|
| Entrada (barra de decisão da leitura) | botão "Delegar" depois de "Pôr na fila"; tecla D |
| Painel do item e página do item | botão "Delegar" no pé, ao lado de "Pôr no dia" |
| Folha do Hoje | item "Delegar" no menu ⋯ da linha; tecla D na linha focada |
| Fila | botão leve "Delegar" na linha, ao lado de "Pôr no dia" |
| Paleta Ctrl+K | ação "Delegar…" quando há item aberto no painel (não feito na 1ª entrega: no painel a tecla D já delega) |

Todos abrem o **mesmo popover** (`popover` nativo, template `delegar-pop` em `_moldura.html` ou `item.html`):

- **Para quem**: `<input list="pessoas">` com autofoco, e um `datalist` com os nomes da seção 2.1.
- **Cobrar em**: chips de rádio "Amanhã", "Em 3 dias úteis" (marcado), "Sexta", "Em 1 semana" e "Outra data" (abre o `<input type="date">`). Dias úteis usam os feriados (`dados.SomarDiasUteis`).
- **O que combinou** (opcional, recolhido em "Anotar", como no Fechar na folha).
- Botão "Delegar" (Enter envia). Aviso: "Delegado a Fulano · cobrar em 18/11", com **Desfazer**.

### 2.4 Tela Delegados

Rota `GET /delegados`, item novo na barra lateral, logo abaixo de Fila: "Delegados", com contagem. A contagem fica em ocre se alguma cobrança venceu.

- Agrupada **por pessoa**. Os grupos vêm ordenados pela cobrança mais atrasada e, depois, pelo nome. Cabeçalho do grupo: "Fulano · 3".
- Cada linha mostra:
  - título (abre o painel), ref e projeto;
  - **"há N dias"**: dias corridos desde `delegado_em`, em `tinta-2`;
  - **"cobrar em dd/mm"**: em vermelho "cobrar hoje" ou "cobrança atrasada há N dias" quando `aguardando_ate <= hoje`, e em ocre quando faltam até 2 dias úteis.
- Ações por linha:
  - **Cobrei**: popover com nova data, padrão +3 dias úteis. Evento `cobrado`; muda só `aguardando_ate`.
  - **Voltou para mim**: `aguardando → triado`, `delegado_em = NULL`, e o item volta à fila.
  - **Concluído**: `aguardando → concluido`.
- Alternância no cabeçalho: "Por pessoa" ou "Por data de cobrança" (`?ordem=cobranca`).
- Vazio: "Nada delegado. Delegue pela Entrada, pela folha ou pelo painel do item (tecla D)."
- A aba **Aguardando** da Entrada continua com tudo. Ali, os delegados mostram "delegado a Fulano há N dias".

### 2.5 Hoje, fechamento e painel da chefe

- **Hoje**: quando houver delegados com `aguardando_ate <= hoje`, a coluna lateral ganha o bloco "Cobrar hoje", acima de "Próximos da fila". Ele lista até 4 itens e tem o link "Ver delegados". Mesmo tom calmo do resto: o vermelho fica só na contagem.
- **Folha e Fechar na folha**: uma linha delegada **sai da folha**, como a trocada (`EscolhasDoDia` ignora `trocado` e `delegado`), e a posição fica livre. Ela não conta como feita nem como não feita nem como pendente. O `FecharDia` grava `delegados` no evento `dia_fechado`. (Implementação de 15/11: mais simples que mostrar a linha resolvida, e coerente com "sai da folha".)
- **Painel da chefe**: mostra só a **contagem** de linhas delegadas por dia ("2 delegadas"), nunca o nome da pessoa nem a nota. `TestPainelSoLeitura` ganha a checagem de que `aguardando_quem` e `delegado_em` não são lidos pelo `internal/painel`.

## 3. O assistente

### 3.1 O painel flutuante

- **O que é**: um `<dialog class="assistente" id="assistente">` **não modal** (`show()`, não `showModal()`), no canto inferior direito, com cerca de 26rem × 70vh. A tela de baixo continua usável. Tem o picote no topo ("TARS") e os botões Fechar e "Nova conversa". No celular, abaixo de 860 px, vira folha de tela cheia.
- **Como abre**:
  - tecla **A** fora de campos;
  - item **"Falar com o TARS"** no topo da paleta Ctrl+K: o que estava digitado vira o rascunho da primeira mensagem, e isso substitui o "pedir à IA" com confirmação de custo, que passa a viver no envio (3.3);
  - botão "TARS" na barra lateral, abaixo de "Novo".
- **Fechar**: Esc fecha o painel e mantém a conversa.
- **Estado entre páginas**: as telas são HTML do servidor, então trocar de página recarrega. Aberto/fechado fica em `localStorage` (`tars.assistente`), e o `tema.js` reabre o painel no carregamento. O conteúdo vem de `GET /assistente` (fragmento). A rolagem vai para a última mensagem.
- **Contexto da tela**: o pedido leva junto, sem o dono digitar, a rota atual e o item aberto no painel, se houver ("contexto: item #123"). Assim "delegue isto para a Ana" funciona.

### 3.2 A conversa

Migração `0046_conversa.sql`:

- `conversa(id, criada_em, titulo)`;
- `conversa_msg(id, conversa_id, em, autor CHECK IN ('dono','tars'), texto, documento_id NULL, plano_id NULL, custo_usd)`.

Fica uma conversa ativa; "Nova conversa" arquiva a atual. O histórico mandado ao modelo é limitado às últimas 12 mensagens e a `ia.contexto_max`.

- O dono escreve: Enter envia, Shift+Enter quebra linha.
- O TARS responde em texto curto. Quando quer mudar algo, a resposta traz um **cartão de plano** dentro da conversa: a lista de ações com caixa por linha, o motivo de cada uma e os botões **Aprovar** (as marcadas) e **Recusar**.
  - Reaproveita `plano` e `plano_acao` e o executor de `internal/web/plano.go`. A tela `/ia/plano/{id}` continua existindo para quem quiser revisar com calma.
  - Depois de executar, o cartão mostra o resultado de cada ação, com links para o que foi criado.
- O custo de cada resposta aparece pequeno, em `tinta-3`, sob a mensagem.
- Com a IA desligada, o painel diz isso e mostra o link para Configuração → IA. Nada é enviado.

### 3.3 Arquivos

- **Como entrar**: arrastar para o painel ou clicar no clipe (`<input type="file">`). São aceitos os formatos do `internal/conversor` (PDF, DOCX, HTML, CSV, MD, TXT), no limite de tamanho da Biblioteca.
- **Ao soltar o arquivo**, sem IA ainda: o TARS guarda na **Biblioteca principal** (`biblioteca.Adicionar`) e converte (`internal/conversor`; `pdftotext` só pelo caminho já autorizado). A mensagem do dono mostra o documento como anexo, com link.
- **Ao enviar a mensagem**: se o texto convertido passar de 4 000 tokens estimados, o botão vira "Enviar (≈ US$ 0,0x)" e mostra o custo antes (a confirmação de custo que existia na paleta).
- **O que a IA recebe**: o texto já **mascarado** como todo o resto, e só aos pedaços, pela ferramenta `ler_documento` (3.4). O arquivo original nunca sai do PC.
- **Exemplo de pedido**: "converta e monte um projeto com a lista de tarefas". O plano esperado é `criar_projeto` + N × `criar_tarefa` (com `pronto_quando` e prazo quando o texto disser) + `mover_documento` para a biblioteca do projeto novo.

### 3.4 Ferramentas: o que muda no catálogo (`internal/ia/agente.go`)

Novas ferramentas de **leitura** (rodam na hora e devolvem dados curtos):

- `ler_documento(documento_id, parte)`: até 6 000 caracteres por parte, mascarados, com o total de partes.
- `buscar_documentos(q)`: a busca FTS5 da Biblioteca, até 10 resultados.
- `listar_delegados(quem?)`.
- `ver_dia()`: a folha de hoje com as linhas e o estado de cada uma.
- `buscar_historico(q?, item_id?, de?, ate?, conclusoes?, pagina?)` consulta os eventos com a data e a hora locais, inclusive a conclusão de itens que voltaram à fila.
- `buscar_mensagens(de?, ate?, q?, pagina?)` consulta os e-mails sincronizados pela data da mensagem no fuso do TARS. Sem data, usa hoje. O resultado tem prazo, prioridade, id da mensagem para leitura e id do item para a folha.
- `ler_mensagem(mensagem_id)` lê até 2 000 caracteres mascarados da mensagem.
- `listar_projetos(q?, pagina?)` permite localizar projetos pelo nome antes de propor novas criações.

Ao priorizar e-mails, o assistente pode propor os itens mais importantes nas vagas da folha ou propor abrir o dia com esses itens. A aprovação vale para o dia indicado no plano.

Para listas coladas, o chat aceita mensagens até o limite configurado em `ia.contexto_max`, com mínimo de 2 000 caracteres. O plano usa os ids dos projetos existentes e aliases dos novos para vincular cada tarefa. Cada ação tem sua caixa de aprovação. Ao atingir o limite de 40 ações do plano ou 6 chamadas do agente, a resposta pede que o dono confira as propostas antes de continuar.

Novas ferramentas de **escrita** (só propõem e executam depois da aprovação):

- `delegar(item_id, quem, cobrar_em, nota?)`, que usa `itens.DelegarTx`.
- `mover_documento(documento_id, projeto)`, que aceita id ou alias de projeto criado no mesmo plano.
- `por_no_dia(item_id)`.
- `abrir_dia(item_ids[≤6])`: só quando o dia não está aberto.
- `trocar_linha(escolha_id, item_id)`.
- `marcar_feito(escolha_id)`.

**Continuam fora do catálogo, para sempre**:

- fechar o dia, motivo de não feito e justificativa (a prestação de contas é do dono);
- configuração, senha, chaves e token da extensão;
- qualquer contato com alguém (regra 1);
- mover ou arquivar e-mail (a lixeira segue só como proposta, `propor_lixeira`);
- apagar qualquer coisa.

### 3.5 Mudança de regra (texto para o `AGENTS.md` e para `docs/spec-v0.3-agente.md` 3.3)

> Por decisão do dono em 15/11/2026, a IA pode **propor** abrir o dia, pôr item no dia, trocar linha e marcar linha feita; o TARS só executa o que o dono aprovar. Continuam fora do alcance da IA: fechar o dia, motivos e justificativas, configuração, senhas, chaves, contatar alguém, ações de e-mail e apagar.

O teste de invariantes que confere o catálogo (`executarAcaoPlano`) ganha os nomes novos e continua recusando os proibidos.

## 4. Testes que precisam existir

- `TestDelegarDeQualquerEstadoAberto`: novo, triado, aguardando e no_foco; a linha da folha vira `delegado` e libera a posição.
- `TestDesfazerDelegacaoDaFolha`: a linha e o item voltam.
- `TestMigracaoEscolhaDelegado`: dados antigos preservados, índices únicos iguais, `foreign_key_check` vazio.
- `TestTelaDelegados`: grupos por pessoa, "há N dias", cobrança atrasada em primeiro, Cobrei, Voltou e Concluído.
- `TestPainelNaoVePessoaDelegada`.
- `TestAssistenteSemIA`: com a IA desligada, nada é enviado e o painel diz como ligar.
- `TestArquivoNoAssistenteVaiParaBiblioteca`: sem chamar a IA.
- `TestCatalogoAgente`: as novas ferramentas existem e as proibidas continuam fora; o plano com `abrir_dia` só executa depois da aprovação.
- Teste de interface: a tecla D e a tecla A em cada tela; o popover de delegar com Enter; o painel não modal reabre depois de navegar.

## 5. Ordem de trabalho

1. Migração 0045, `itens.DelegarTx`, rota `/item/{id}/delegar`, desfazer.
2. Popover "Delegar" e a tecla D nos cinco lugares da tabela 2.3.
3. Tela `/delegados`, item da barra lateral, bloco "Cobrar hoje" e o fechamento.
4. Painel da chefe (só a contagem) e o teste de invariantes.
5. Migração 0046 e o painel flutuante com a conversa, sem arquivos.
6. Arquivos: Biblioteca, `ler_documento` e confirmação de custo.
7. Ferramentas novas do dia e da delegação, mudança no `AGENTS.md`.
8. Aceite: os quatro comandos do `AGENTS.md`, conferência em 1440 e 390 px, claro e escuro, só teclado.

## 6. Decisões do dono (15/11/2026)

- Delegado pode ser um tipo de Aguardando, mas **tem de ser bem fácil e rápido delegar**; hoje ele não achou a função.
- Linha da folha delegada **sai da folha como delegada**: não conta como feita nem como não feita, e libera a linha.
- O assistente abre por **atalho ou pela paleta Ctrl+K** num **painel flutuante** de conversa.
- Alcance: a IA pode propor também **o dia** (abrir, pôr no dia, trocar linha, marcar feito). Fechamento, justificativas, configuração e senhas continuam só do dono.
- Escolhas desta spec que o dono ainda pode mudar:
  - a tecla **A** do assistente (Ctrl+J abre downloads no Chrome, e Ctrl+I abre informações da página no Firefox);
  - o prazo padrão de cobrança, 3 dias úteis;
  - o painel da chefe mostrar só a contagem de delegadas.
