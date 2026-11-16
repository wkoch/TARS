# TARS — especificação da interface v2 ("Bloco")

Redesenho da navegação e das telas pedido pelo dono em 14/11/2026: **cada tela faz uma coisa**, e o que é secundário abre por cima (painel lateral, diálogo, popover, paleta). A folhinha continua no centro do dia. Não muda regra de produto, tabela nem migração. Onde esta spec não responder, **pare e pergunte**.

- Gabarito visual e de comportamento: [`docs/prototipo-v2.html`](prototipo-v2.html). Abra no navegador; a barra amarela no canto troca estados (manhã, tema). Aceita `?estado=manha`, `?tema=dark`, `?abrir=dlg-item|dlg-fechar|dlg-novo|dlg-paleta`, `?lote=1`, `?foco=1`, `?recolhida=1` e as âncoras `#hoje #entrada #fila #projeto #biblioteca #ia #config`.
- O JavaScript do protótipo **só simula o servidor**. Não copie. Copie o CSS (seção 4).
- Base anterior: [`spec-interface.md`](spec-interface.md) e `DESIGN.md`. Os tokens de cor, as fontes e a folha continuam os mesmos.
- Regras fixas: `AGENTS.md`. Todas continuam valendo.

## 1. Por que mudou

| Problema na v1 | Na v2 |
|---|---|
| Barra superior com 7 destinos, ícones de fonte, gasto e sair disputando a mesma linha | Barra lateral com 3 destinos de trabalho (Hoje, Entrada, Fila), os projetos e a Biblioteca. IA, Configuração, Fontes e Conta no rodapé dela |
| Triagem misturava decidir o novo, a fila inteira, filtros, lote, colar nota e novo item na mesma página | **Entrada** só decide o novo, em lista + leitura. Filtros num popover, lote numa barra flutuante, Novo num diálogo global |
| A fila aparecia dentro de Hoje e de Triagem | **Fila** tem a sua tela (tabela). Hoje mostra só os 3 próximos |
| Item abria uma página com 6 cartões (prazo, projeto, estado...) e um botão Salvar para cada | Item abre num **painel lateral** de qualquer lugar; prazo e projeto são chips que abrem popover e salvam no clique |
| Faxina, Lixeira proposta, Frescor, Modo trabalho e Fechamento eram páginas próprias | Faxina e Lixeira viram filtros da Entrada; Frescor vira popover; Modo trabalho vira "Só a folha" em Hoje; Fechamento vira diálogo sobre a folha |
| Busca e ações espalhadas | **Paleta** (Ctrl K): ações, ir para, itens, projetos, documentos e pedido à IA |

## 2. Mapa de telas e camadas

### 2.1 Barra lateral (todas as páginas pessoais)

Ordem exata, de cima para baixo:

1. `TARS` + botão recolher (atalho `[`). Recolhida, mostra só ícones (3,5 rem). Estado lembrado em `localStorage` chave `tars.lateral` (`"recolhida"` ou ausente), lido em `tars.js`; sem JS fica aberta.
2. Botão **Novo** (tinta, atalho `N`) → diálogo Novo (2.4).
3. Campo falso **Buscar** com `Ctrl K` → Paleta (2.5).
4. Grupo sem título: **Hoje** (contador `feitos/total` da folha), **Entrada** (contador de novos; fundo vermelho quando > 0, como o `NovosNav` atual), **Fila** (contador da fila).
5. Grupo "Projetos": os projetos **ativos** por ordem de atualização, até 5, cada um com o quadradinho da cor e o número de tarefas abertas. Depois, "Todos os projetos" → `/projetos`.
6. **Biblioteca**.
7. Rodapé, separado por fio: **Fontes** (três pontos coloridos: verde em dia, ocre velha, vermelho parada, mesma regra de `selosFrescor`) → popover de fontes; **IA** com o gasto do dia (só se `IAAtiva`); **Configuração**; **Conta e tema** → popover com alternar tema e Sair.

Não existe mais a barra superior preta (`.topo`). Os avisos de versão nova e de IA (`AvisoAtualizacao`, `AvisoIA`) passam a ser uma faixa no topo da área de conteúdo, acima do cabeçalho da página, com o mesmo texto e botão.

Abaixo de 860 px a lateral vira gaveta: botão de menu no cabeçalho de cada página, abre por cima com sombra, fecha ao navegar ou ao tocar fora.

### 2.2 Cabeçalho de página

Uma linha de 3,5 rem, presa no topo, fundo da mesa translúcido: título (`h1`), uma frase curta em `.sub` e, à direita, no máximo **duas** ações da página. Nada de parágrafos explicativos abaixo do título; o "Para que serve a Triagem?" sai.

### 2.3 Telas

| Rota | Tela | Atividade principal | Ações secundárias (onde ficam) |
|---|---|---|---|
| `/` | **Hoje** | Marcar linhas da folha | Ações da linha: menu `⋯` por linha (Abrir, Trocar por outro da fila, Devolver à fila). Ações da folha: menu `⋯` no cabeçalho da folha (Trocar uma linha por urgente, Fechar o dia). "Fechar o dia" também no pé da folha. "Só a folha" no cabeçalho (atalho `F`) |
| `/` de manhã (sem dia aberto) | **Hoje / abrir** | Escolher até 6 | A coluna do lado mostra "Sugestões para hoje" com caixas de marcar (comportamento atual de `abrir.html`); o pé da folha tem "Abrir o dia" |
| `/` com dia fechado | **Hoje / fechado** | Ver a folha fechada | Igual à v1 (`dia-fechado`), dentro da coluna do lado |
| `/trabalho` | Hoje com `.app.foco` | Só a folha, sem lateral nem coluna | Botão "Mostrar tudo". A rota continua existindo e passa a renderizar `hoje.html` com `Foco=true` |
| `/triagem` | **Entrada** | Decidir um item novo por vez | Abas viram segmentos: Novos, Aguardando, Encalhados, Saíram da fonte (antiga Faxina), Lixeira proposta. Filtros no popover. Lote na barra flutuante. Detalhes do item no painel |
| `/fila` (nova, só GET) | **Fila** | Escolher o que pôr no dia | Filtros no popover. Clique no título abre o painel do item |
| `/projetos` | **Projetos** | Lista dos projetos | "Novo projeto" abre o diálogo de projeto |
| `/projetos/{id}` | **Projeto** | Tarefas | Abas: Tarefas, Itens ligados, Biblioteca (a biblioteca do projeto entra como aba, mesma marcação de `/biblioteca?projeto={id}`). "Editar" abre diálogo; `⋯` com Pausar, Concluir, Descartar |
| `/biblioteca` | **Biblioteca** | Achar um documento | Coluna de pastas à esquerda; campo único "Buscar nos documentos ou fazer uma pergunta" com dois botões (Buscar, Perguntar). Escolha de biblioteca (Principal ou de projeto) num popover no cabeçalho. "Adicionar" abre diálogo. Ações do documento no menu `⋯` da linha |
| `/biblioteca/{id}` | **Documento** | Ler | Dados, versões e mover em painel lateral "Detalhes"; editar conteúdo continua na própria página |
| `/ia` | **IA** | Acompanhar uso e gasto | Segmentos: Uso, Prompts agendados (`/ia/prompts`), Planos (`/ia/plano`). Benchmark entra como link dentro de Uso. Gráfico de área do gasto diário (seção 6) |
| `/config` | **Configuração** | Ajustar uma seção | Sub-navegação à esquerda, uma seção por vez via `?aba=` (as abas que já existem) |
| `/faxina`, `/frescor`, `/fechamento`, `/triagem/lixeira` | — | Redirecionam (303) para o destino novo: `/triagem?aba=sairam`, `/` , `/?fechar=1`, `/triagem?aba=lixeira`. Os POST continuam iguais |

### 2.4 Camadas (o que abre por cima)

Toda camada tem no topo a **faixa de picote** (1,75 rem, cor `--picote`, borda serrilhada), como uma folha arrancada do bloco. É a marca visual da v2; não use faixa de picote em mais nada além da folha e das camadas.

| Camada | Elemento | Abre com | Conteúdo |
|---|---|---|---|
| **Painel do item** | `<dialog class="painel" id="painel">` à direita, 38 rem (100 % no celular, subindo de baixo) | qualquer link de item que tenha `data-painel` | Picote: tipo + referência. Corpo: título; chips Prazo, Projeto, Solicitante; campo "Pronto quando" (salva ao sair do campo); frase "Score N. motivo"; `<details>` Como o score foi calculado, Na fonte (conversa de e-mail com corpo em `<pre>`, como hoje), Sugestão da IA, Histórico. Pé: Pôr no dia (tinta), Concluir, `Mais` → popover com Aguardando alguém, Pedir sugestão à IA, Abrir em página inteira, Descartar |
| **Fechar o dia** | `<dialog class="janela" id="dlg-fechar">` | botão Fechar o dia; `/?fechar=1` | Linhas feitas com "Feito"; linhas abertas com chips dos motivos de "não feito" (vêm de `config` categorias). Pé: "Faltam N motivos" + Voltar + **Fechar e destacar a folha** (desabilitado até não faltar motivo). Cada chip faz o mesmo POST de hoje: `/fechamento/{id}` |
| **Novo** | `<dialog class="janela" id="dlg-novo">` | botão Novo, tecla `N`, paleta | Segmentos Item / Colar nota / Tarefa de projeto. Item: título + chips Tipo, Prazo, Projeto + caixa "Já pôr no dia". Nota: textarea. Tarefa: projeto + título. Usa `POST /item/novo`, `POST /nota`, `POST /projetos/{id}/tarefas` |
| **Paleta** | `<dialog class="paleta" id="dlg-paleta">` | Ctrl K / Cmd K, campo Buscar | Campo + resultados agrupados: Ações, Ir para, Itens, Projetos, Documentos. Setas escolhem, Enter abre, Tab prepara o texto como pedido à IA e pede confirmação (seção 9.3; só se `IAAtiva`) |
| **Editar projeto**, **Adicionar documento** | `<dialog class="janela">` | botões das telas | Os formulários atuais (`projeto_editar.html`, `biblioteca_formulario.html`) dentro do diálogo |
| **Popovers** | `<div popover>` nativo | `popovertarget` | Prazo (atalhos Hoje, Amanhã, Sexta, +5 dias úteis, campo data, Tirar o prazo), Projeto (lista + Novo projeto + Desligar), Tipo, Filtros, Fontes, Conta, menus `⋯` |

### 2.5 Paleta: o que ela busca

`GET /busca?q=…&formato=paleta` devolve o fragmento dos grupos Itens, Projetos e Documentos (até 6 de cada). Itens: `itens.Buscar` (já existe). Projetos: nome com `LIKE`. Documentos: a busca FTS5 da biblioteca principal (já existe). Ações e Ir para são fixos no template, filtrados no cliente por texto. Sem `formato`, `/busca` responde exatamente como hoje (a tela de abrir o dia usa).

## 3. Como implementar sem quebrar a CSP

A CSP não muda: nada de `style=`, `<style>`, script inline ou `onclick=`.

1. **Popover**: atributo `popover` + botão com `popovertarget="id"`. Não precisa de JS. Posicionamento: `tars.js` posiciona o popover abaixo do botão que o abriu no evento `toggle` (ler `getBoundingClientRect()` do invocador e gravar `top`/`left` via `el.style.setProperty`, que a CSP permite por ser CSSOM, não atributo). Sem JS, ele abre centrado; aceitável.
2. **Diálogos**: botões com `data-abre="id-do-dialogo"`; `tars.js` chama `showModal()`. Botões com `data-fecha` chamam `close()`. Clique no véu fecha. Sem JS, o botão é um `<a href>` para a página inteira equivalente (ex.: `/item/{id}`, `/fechamento`).
3. **Painel do item**: o link é `<a href="/item/{id}" data-painel hx-get="/item/{id}?painel=1" hx-target="#painel-corpo" hx-swap="innerHTML" hx-push-url="false">`. `tars.js`, em `htmx:afterSwap` com alvo `#painel-corpo`, abre o `#painel`. O handler `itemDetalhe` com `painel=1` renderiza só o template `item-painel` (novo bloco em `item.html`), sem moldura. Sem `painel=1`, renderiza a página inteira, que usa o mesmo bloco dentro da moldura.
4. **Chips que salvam**: o popover de prazo é um `<form hx-post="/item/{id}/prazo" hx-target="#painel-corpo">`; cada atalho é um `<button name="prazo" value="AAAA-MM-DD">`. O servidor calcula as datas dos atalhos (Amanhã, Sexta, +5 dias úteis com `dados.SomarDiasUteis`). Mesmo padrão para projeto (`/item/{id}/projeto`) e tipo. A resposta re-renderiza o painel.
5. **Pronto quando**: `hx-post="/item/{id}/pronto" hx-trigger="change"`.
6. **Atalhos de teclado** (todos em `tars.js`, ignorados quando o foco está em campo ou com diálogo aberto): `Ctrl/Cmd K` paleta; `N` novo; `[` recolher lateral; `F` só a folha (em `/`); na Entrada `J`/`K` próximo e anterior, `T` pôr na fila, `E` arquivar (só e-mail com ações liberadas), `X` marcar. Cada atalho só clica no botão visível correspondente (`[data-tecla="t"]`); não chama rota diretamente.
7. **Entrada lista + leitura**: cada linha é `<a href="/triagem?aba=novos&sel={id}" hx-get="/triagem/{id}/revisao" hx-target="#leitura">`. O fragmento de leitura já existe (`_triagem_revisao.html`, rota `GET /triagem/{id}/revisao`); acrescente nele a barra `.decisao`. Depois de uma decisão, o servidor responde com a leitura do próximo item e um `HX-Trigger: entrada-mudou` que faz a lista recarregar (`hx-trigger="entrada-mudou from:body"`).
8. **Barra de lote**: aparece com `:has()` — `.entrada:has(.linha-e input:checked) .lote{transform:translate(-50%,0)}`. Sem JS. O contador usa `counter-reset`/`counter-increment` em `input:checked` e `content: counter(...)`. Os botões enviam o formulário que envolve a lista (`POST /itens/estado`, `/itens/projeto`, `/triagem/lixeira/mover`, como hoje).
9. **Toast**: o servidor responde às ações com `HX-Trigger: {"aviso":"Arquivado"}`; `tars.js` mostra `.aviso` por 3,2 s. O texto é sempre o particípio da ação ("Arquivado", "Posto no dia", "Movido para a Lixeira"). Não tem botão Desfazer no produto (o protótipo mostra, mas desfazer não existe nas regras).

`tars.js` sobe de 80 para **até 200 linhas** para caber 1, 2, 3, 6 e 9. Nada além disso.

## 4. CSS

Reescreva `web/static/tars.css` a partir do `<style>` do protótipo, nesta ordem de blocos: Fontes (com `url("/static/…")`), Tokens, Base, Botões e campos, Moldura, Hoje, A folha, Lado de Hoje, Listas, Entrada, Barra de lote, Fila, Projeto, Biblioteca, Configuração, IA, Camadas, Popover, Paleta, Fechar o dia, Toast, Responsivo, Movimento reduzido.

**Não copie**: `.prot` e `body>svg:first-of-type` (são do protótipo).

Mantenha do CSS atual: transições da folha (`view-transition-name:match-element`, risco do Feito, destacar a folha ao fechar), `.htmx-request` com o giro no botão, `TestCSSBalanceado` passando.

Tokens novos: `--lateral`, `--verde`, `--veu`, `--sombra-alta`, `--r-peq`, `--lat-l`, `--lat-c`, `--cab`, `--picote-tinta` (renomeia `--barra-tinta`). `--r` sobe de .375 para .5 rem. Tokens que saem: `--barra`, `--barra-2`, `--aviso-topo`, `--erro-topo`. Atualize `DESIGN.md` com isso.

Ícones novos em `web/static/icones.svg` (Phosphor, mesma licença, peso duotone): `pontos` (DotsThree) e `lista` (List). O protótipo traz as duas formas.

## 5. Moldura e dados

1. `_moldura.html`: o bloco `inicio` passa a abrir `<div class="app" id="app"><aside class="lateral">…</aside><div class="area">` e o `fim` fecha. Os avisos entram no começo de `.area`. As camadas globais (`#painel`, `#dlg-novo`, `#dlg-paleta`, popovers de Fontes e Conta) ficam no `fim`, uma vez por página.
2. `dadosBase` ganha: `ContHoje` (`"2/6"` ou vazio sem dia aberto), `ContFila`, `ProjetosLateral` (até 5 ativos: `ID, Nome, Cor, Abertas`), `FontesPontos` (o que `selosFrescor` já devolve, mais o texto de idade), `GastoHoje` (de `CustoIA.Dia`). Use as consultas que já existem em `itens`, `projetos` e `foco`; não escreva SQL novo se houver função.
3. `navDe` passa a devolver: `hoje`, `entrada`, `fila`, `projeto:{id}`, `projetos`, `biblioteca`, `ia`, `config`. O item do projeto atual fica com `aria-current="page"` na lateral.
4. Classe do corpo: `foco` em `/trabalho`; `recolhida` aplicada por `tars.js` lendo `localStorage`.
5. Templates novos: `fila.html`, blocos `item-painel` (em `item.html`), `dlg-fechar` (em `fechamento.html`, incluído por `hoje.html`), `dlg-novo` e `paleta` (em `_moldura.html`). Templates que viram redirecionamento ou bloco: `faxina.html` (vira aba da Entrada), `frescor.html` (vira popover), `trabalho.html` (apagar), `abrir.html` (vira estado de `hoje.html`).

## 6. Gráficos

Sem biblioteca. O servidor gera `<svg>` com `<path>` de área e linha (padrão do "area chart" do shadcn: área com 12–16 % de opacidade, linha de 2 px, grade horizontal em `--fio`, rótulos em `--tinta-3` a 10 px). Função pura `web.Area(series [][]float64, larg, alt int) (pontos []string)` em `internal/web/grafico.go`, com teste de tabela. Usos: gasto diário da IA no mês (`/ia`, duas séries: triagem e o resto) e, no painel da chefe, itens resolvidos por dia (já tem os dados). Cores: série 1 `--tinta`, série 2 `--ocre`. Cada `<svg>` tem `role="img"` e `aria-label` com a frase do que mostra.

## 7. Ordem de trabalho

Uma etapa por vez; cada uma termina com os quatro comandos do `AGENTS.md` e `trail check`.

1. **CSS e ícones**: novo `tars.css`, `icones.svg` com `pontos` e `lista`, `DESIGN.md` atualizado. Telas ainda com a marcação velha podem ficar feias; não importa.
2. **Moldura**: lateral, cabeçalho de página, avisos, `dadosBase`, `navDe`. Atualize `TestMolduraNav` (seção 8).
3. **Camadas base em `tars.js`**: diálogos, popover posicionado, toast, atalhos globais (`Ctrl K`, `N`, `[`), `localStorage` da lateral.
4. **Painel do item**: `?painel=1`, bloco `item-painel`, chips de prazo/projeto/tipo, pronto quando. Todos os links de item ganham `data-painel`.
5. **Hoje**: coluna do lado (Entrada, Prazos da semana, Próximos da fila), menus `⋯`, "Só a folha", estados manhã e fechado, `/trabalho`.
6. **Fechar o dia em diálogo** e redirecionamento de `/fechamento`.
7. **Entrada**: lista + leitura, segmentos (incluindo Saíram da fonte e Lixeira proposta), filtros em popover, barra de lote, atalhos J/K/T/E/X, redirecionamentos de `/faxina` e `/triagem/lixeira`.
8. **Fila** em `/fila`.
9. **Novo e Paleta**, com `/busca?formato=paleta`.
10. **Projeto** com abas e diálogo de edição; **Projetos** lista.
11. **Biblioteca e Documento**.
12. **IA** (segmentos + gráfico) e **Configuração** (sub-navegação).
13. Passe final: tema escuro, 390 px, zoom de 200 %, só teclado. Compare cada tela com o protótipo.

## 8. Testes que precisam existir

- `TestMolduraNav`: para `/`, `/triagem`, `/fila`, `/projetos`, `/projetos/{id}`, `/biblioteca`, `/config`, exatamente um `aria-current="page"` **dentro de `.lateral`**, no item certo.
- `TestPainelItem`: `GET /item/{id}?painel=1` não contém `<aside class="lateral"` e contém o título escapado; `GET /item/{id}` contém os dois.
- `TestRedirecionamentosV2`: `/faxina`, `/frescor`, `/fechamento`, `/triagem/lixeira`, `/trabalho` respondem como a seção 2.3 diz.
- `TestBuscaPaleta`: `formato=paleta` devolve os três grupos; sem `formato`, a resposta é byte a byte a de antes.
- `TestSemEstiloInline`: nenhum template contém `style=`, `onclick=` ou `<script>` com conteúdo (já existe uma versão; mantenha).
- `TestGraficoArea`: série vazia, série de um ponto, duas séries de tamanhos iguais.
- `TestCSSBalanceado` continua.
- `internal/invariantes_test.go` intacto.

## 9. Decisões do dono (14/11/2026)

1. **Pôr no dia direto da Entrada: sim.** A barra de decisão tem "Pôr na fila" (tinta, tecla `T`) e "Pôr no dia" lado a lado. O botão chama `POST /dia/adicionar` com o `item_id`; `foco.Adicionar` já passa o item de `novo` para `triado` e recusa com folha cheia ou dia fechado. Com folha cheia ou dia fechado, o botão fica `disabled` com `title` "A folha está cheia" ou "O dia já foi fechado".
2. **Projetos da lateral: os 5 ativos mais recentes**, `WHERE estado = 'ativo' ORDER BY atualizado_em DESC LIMIT 5`. Nada para configurar, sem coluna nova.
3. **IA na paleta: confirmar antes.** Tab não envia: troca a lista da paleta por uma confirmação com o texto do pedido, o modelo forte configurado e o gasto do mês (`CustoIA.Mes`, de "US$ X de US$ teto"). Só um segundo Enter (ou o botão "Pedir ao TARS") faz `POST /ia/plano`; Esc volta à busca. Não existe estimativa de custo por pedido no TARS; não invente uma. Sem `IAAtiva`, a dica "Tab pedir à IA" não aparece.

## 10. Implementação (15/11/2026, branch `interface-v2`)

Implementado: barra lateral e camadas globais (painel do item, Novo, paleta Ctrl K, popovers de Fontes e Conta, toast), Hoje com coluna lateral e Fechar o dia em diálogo, manhã (abrir o dia) no mesmo layout, Entrada em lista + leitura com atalhos J/K/T/E/X e barra de lote, Fila em `/fila`, painel do item (`?painel=1`), `/busca?formato=paleta`, Projeto com abas, IA com segmentos e gráfico de área, tema escolhido na conta (`tema.js`).

Diferenças em relação às seções 2 a 7, decididas na implementação:

- **Sem redirecionamentos.** `/faxina`, `/frescor`, `/fechamento`, `/triagem/lixeira` e `/trabalho` continuam como páginas. O fechamento de dia esquecido (`exigirFechamento`) depende de `/fechamento?data=`; a Faxina tem ações próprias (copiar números, pôr no foco); `/trabalho` é o "Só a folha" (sem lateral). Todas saíram da navegação principal e são alcançadas pela paleta, pelos popovers ou por botões contextuais.
- **`/triagem` abre em Novos.** `/triagem?aba=fila` continua existindo (lista com projeto e lote), mas a navegação leva à tabela de `/fila`.
- **Configuração mantém as abas horizontais** que já existiam (uma seção por vez via `?aba=`), em vez da sub-navegação lateral.
- **Fechar na folha (15/11/2026, substitui o diálogo; protótipo em `docs/prototipo-fechar.html`).** "Fechar o dia" troca a folha pelo modo *fechando* (`GET /fechamento?formato=folha`, ou `/?fechar=1`). Só a linha ativa mostra os motivos (teclas 1–9); as outras dizem "Ficou por quê?" e se ativam com um clique. Cada motivo faz `POST /fechamento/{id}` com `painel=folha` e devolve a folha; o motivo fica escrito na linha com "mudar" (`POST /fechamento/{id}/reabrir`, só antes de fechar o dia). Feito continua sendo a bolinha. Com tudo decidido, "Destacar a folha" envia `/dia/fechar`; a transição entre páginas faz a folha cair e, por baixo, o Hoje fechado mostra a folha do próximo dia útil (`folha-amanha`) e, ao lado, o motivo de cada linha que ficou. O fechamento de uma folha esquecida (`/fechamento?data=`) continua na página própria.
- **Ícones novos:** `pontos` e `lista` em `web/static/icones.svg`.
- **Documento sem painel lateral.** A página do documento também abre dentro da camada da Biblioteca (`documento-painel`), e um painel lateral por cima dela empilharia duas camadas. Em vez disso, o conteúdo da versão vem logo abaixo do título e todo o resto fica recolhido numa seção "Detalhes": editar conteúdo, editar dados e organização, enviar nova versão, histórico e arquivar ou apagar.
- **Datas na tela em dd/mm/aaaa.** A função de template `data` (`dataLegivel` em `internal/web/prompts.go`) aceita RFC 3339, `AAAA-MM-DD HH:MM:SS` e `AAAA-MM-DD`. Valores de formulário (`value=`, `hx-vals`) continuam em ISO.

## 11. Pedidos do dono (15/11/2026, noite)

- **Sino de avisos.** As faixas do topo (falha da IA, nova versão, hábito pausado) viraram um sino, na lateral e na barra do celular.
  - **Origem:** os avisos são calculados na hora. Só o que o dono dispensou fica guardado (`notificacao_dispensada`, migração `0052`).
  - **Volta a aparecer:** cada aviso tem uma chave que muda quando o fato muda (nova falha, nova versão, nova proposta, novo dia), e aí ele volta.
  - **Cores:** sério em vermelho (contabilização, teto, fonte com erro); falha de IA em ocre; comum em azul (atualização, hábitos propostos ou pausados, hora de abrir ou fechar o dia). O número fica com a cor do aviso mais urgente.
  - **Propostas de hábito:** continuam na própria tela; o sino só aponta para elas.
- **Overlays.**
  - **Dentro do painel do item:** o painel é um diálogo modal. Um popover da moldura (Delegar) aberto sobre ele vai para dentro do diálogo, senão fica inerte e os cliques atravessam.
  - **Fechar:** todo overlay fecha com um clique fora, inclusive o assistente e o menu de projeto. O menu de projeto abre para dentro do painel, com rolagem.
- **Hoje.**
  - **Feito:** marcar uma linha troca a folha sem transição de visualização, que piscava a lista vazia.
  - **Largura:** a mesma das outras telas (80rem).
  - **Destacar:** a folha só se destaca no envio de "Destacar a folha", e Voltar não anima.
- **Focar** (era "Só a folha").
  - **Moldura:** usa a moldura inteira com a lateral recolhida, então Ctrl K, o assistente e o sino funcionam.
  - **Sair:** o botão "Voltar para Hoje" tem ícone, e o rótulo "Só a folha" saiu.
- **Lateral recolhida.** O CSS também lê a marca que o `tema.js` põe no `<html>` antes da pintura, e a barra não aparece aberta por um instante.
- **Entrada.** Ao abrir um item aparecem o projeto sugerido pela IA ("Usar este", que registra o aceite como antes) e o seletor manual, com todos os projetos ativos.
- **Projetos.**
  - **Abas:** "Em andamento" e "Concluídos" separadas.
  - **Envelhecimento:** nos ativos, conta os dias desde o último item de serviço concluído (e-mail, chamado, protocolo, assinatura, reunião ou tarefa). Nota, arquivo e edição do projeto não contam; sem nenhum, vale a criação.
  - **Níveis:** 3, 14 e 30 dias, configuráveis em Configuração → Dia e feriados (`projeto.envelhece_1..3`).
  - **Mapa:** mostra as ligações com projetos concluídos em cinza, com selo, sem cartão próprio.
  - **Fica para depois:** relações manuais no mapa.
- **Biblioteca.** A do menu e do Ctrl K é só a principal. A de um projeto se abre pelo projeto, mostra só o que é dele e tem "Voltar ao projeto".
- **Pôr no dia** (pela coluna de Hoje) também troca a folha sem transição de visualização; a linha nova ganha a animação de chegada (`.slot.chegou`).
- **Mapa como grafo** (estilo Obsidian, sem biblioteca):
  - **Desenho:** cada projeto é um círculo, ligado aos outros pelas mesmas ligações automáticas do mapa. A posição sai de uma simulação de forças.
  - **Tamanho:** é um degrau por posição do grau entre os graus distintos (`memoria.Grafo`, `NoGrafo.Nivel`): 5, 6, 7 e 15 relações dão quatro tamanhos seguidos, e graus iguais têm o mesmo tamanho.
  - **Interação:** o hover mostra uma dica com o nome e o número de relações, e destaca os vizinhos. Arrastar move, a roda aproxima e o clique abre o projeto.
  - **Concluídos:** aparecem cinza e tracejados.
  - **Acessibilidade:** a lista antiga fica em "Ver em lista", e o teclado percorre os nós.
- **Revisão de movimento** (15/11/2026, visão de design engineering):
  - **Sem animação no que é repetido pelo teclado:** a paleta (Ctrl K) e o recolher da lateral (`[`, que também animava o layout).
  - **Popovers:** nascem do botão, com origem e sentido conforme abram abaixo ou acima, em 150ms.
  - **Tempos:** o painel do item abre em 240ms e a linha que chega anima em 260ms.
  - **Clique:** botões encolhem para 0,97.
  - **Hover:** só com mouse (`hover:hover` e `pointer:fine`), para não ficar preso no toque.
  - **Menos movimento:** quem o pede vê um esmaecimento curto, não um corte seco.
- **Distill de todas as telas** (15/11/2026). O que saiu e por quê:
  - **Hoje:**
    - os cartões "hora de abrir/fechar o dia", porque estão no sino;
    - o cartão "N novos na Entrada", porque o número já está na lateral, em vermelho;
    - a linha de atalhos sob a folha, porque estão no diálogo `?`.
  - **Textos sob os títulos que só explicavam a tela:** Configuração, Frescor (e a legenda encurtada), Projetos, Biblioteca, Uso da IA. A introdução da Memória ficou com uma frase.
  - **Fila:** "Pôr no dia" e "Delegar" aparecem na linha sob o mouse ou com foco; no toque, sempre.
  - **Uso da IA:** "Últimas chamadas" fica recolhida, com a contagem no título.
  - **Prompts:** a lista vem primeiro e "Novo prompt" é uma dobra, aberta ao editar ou quando não há prompt. A tabela não corta mais as linhas numa rolagem interna.
  - **IA desligada:** em Prompts, Pedir ao TARS e benchmark, vira uma linha com o link, como no Uso, no lugar do bloco grande com botão preto.
  - **Sino:** o aviso comum passou de azul para tinta (o azul é só foco, DESIGN.md).
  - **Bordas:** saiu a borda grossa colorida à esquerda do "Aprendi" e dos blocos de porquê.
