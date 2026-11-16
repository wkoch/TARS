---
name: TARS
description: Assistente pessoal de trabalho que lê e sugere; cada dia é uma folha de folhinha de mesa.
colors:
  mesa: "#e7e9ec"
  folha: "#ffffff"
  folha-2: "#f5f6f7"
  tinta: "#16171a"
  tinta-2: "#55585f"
  tinta-3: "#62656c"
  fio: "#dcdfe3"
  fio-forte: "#c3c7cd"
  barra: "#16171a"
  picote: "#16171a"
  barra-tinta: "#f3f4f5"
  barra-2: "#a6a9b0"
  vermelho: "#c0262d"
  vermelho-suave: "#fbe7e6"
  ocre: "#85560a"
  ocre-suave: "#f8edd8"
  foco: "#1f5fd1"
  aviso-topo: "#f0c27a"
  erro-topo: "#ff8a80"
  mesa-escuro: "#121315"
  folha-escuro: "#1d1f22"
  folha-2-escuro: "#25272b"
  tinta-escuro: "#eceef1"
  tinta-2-escuro: "#a7abb3"
  tinta-3-escuro: "#8e929b"
  fio-escuro: "#2d3035"
  fio-forte-escuro: "#3b3f45"
  barra-escuro: "#0a0b0c"
  picote-escuro: "#3a3d43"
  barra-tinta-escuro: "#eceef1"
  barra-2-escuro: "#8d919a"
  vermelho-escuro: "#ff7066"
  vermelho-suave-escuro: "#3a1b1a"
  ocre-escuro: "#e3ad52"
  ocre-suave-escuro: "#33280f"
  foco-escuro: "#7aa7ff"
  lateral: "#dfe2e6"
  lateral-escuro: "#0d0e10"
  verde: "#2f6b3f"
  verde-escuro: "#7cc48f"
typography:
  display:
    fontFamily: "Atkinson Hyperlegible Next, system-ui, Segoe UI, Roboto, sans-serif"
    fontSize: "6rem"
    fontWeight: 800
    lineHeight: 0.82
    letterSpacing: "-0.04em"
  headline:
    fontFamily: "Atkinson Hyperlegible Next, system-ui, Segoe UI, Roboto, sans-serif"
    fontSize: "1.728rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.015em"
  title-lg:
    fontFamily: "Atkinson Hyperlegible Next, system-ui, Segoe UI, Roboto, sans-serif"
    fontSize: "1.44rem"
    fontWeight: 700
    lineHeight: 1.15
  title:
    fontFamily: "Atkinson Hyperlegible Next, system-ui, Segoe UI, Roboto, sans-serif"
    fontSize: "1.2rem"
    fontWeight: 700
    lineHeight: 1.2
  body:
    fontFamily: "Atkinson Hyperlegible Next, system-ui, Segoe UI, Roboto, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
    fontFeature: "tnum"
  label:
    fontFamily: "Atkinson Hyperlegible Next, system-ui, Segoe UI, Roboto, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 500
    lineHeight: 1
  caption:
    fontFamily: "Atkinson Hyperlegible Next, system-ui, Segoe UI, Roboto, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 400
    lineHeight: 1.5
  counter:
    fontFamily: "Atkinson Hyperlegible Next, system-ui, Segoe UI, Roboto, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 700
    lineHeight: 1
    fontFeature: "tnum"
  mono:
    fontFamily: "Atkinson Hyperlegible Mono, ui-monospace, Cascadia Mono, Consolas, monospace"
    fontSize: "0.8125rem"
    fontWeight: 400
    letterSpacing: "0"
rounded:
  r: "0.375rem"
  pilula: "999px"
  circulo: "50%"
spacing:
  xs: "0.35rem"
  sm: "0.5rem"
  md: "0.75rem"
  lg: "1rem"
  xl: "1.5rem"
  xxl: "2rem"
  xxxl: "2.5rem"
components:
  button:
    backgroundColor: "{colors.folha}"
    textColor: "{colors.tinta}"
    typography: "{typography.label}"
    rounded: "{rounded.r}"
    padding: "0 0.95rem"
    height: "2.25rem"
  button-hover:
    backgroundColor: "{colors.folha-2}"
  button-tinta:
    backgroundColor: "{colors.tinta}"
    textColor: "{colors.folha}"
    typography: "{typography.label}"
    rounded: "{rounded.r}"
    padding: "0 0.95rem"
    height: "2.25rem"
  button-tinta-hover:
    backgroundColor: "{colors.tinta-2}"
  button-leve:
    backgroundColor: "transparent"
    textColor: "{colors.tinta-2}"
    rounded: "{rounded.r}"
  button-leve-hover:
    backgroundColor: "{colors.folha-2}"
    textColor: "{colors.tinta}"
  button-peq:
    padding: "0 0.65rem"
    height: "1.875rem"
    typography: "{typography.caption}"
  input:
    backgroundColor: "{colors.folha}"
    textColor: "{colors.tinta}"
    rounded: "{rounded.r}"
    padding: "0.45rem 0.65rem"
    height: "2.25rem"
  topo:
    backgroundColor: "{colors.barra}"
    textColor: "{colors.barra-tinta}"
    height: "3.25rem"
  picote:
    backgroundColor: "{colors.picote}"
    textColor: "{colors.barra-tinta}"
    height: "2rem"
    padding: "0 1.5rem"
  folha:
    backgroundColor: "{colors.folha}"
    textColor: "{colors.tinta}"
    width: "26rem"
  secao:
    backgroundColor: "{colors.folha}"
    rounded: "{rounded.r}"
    padding: "1.25rem 1.5rem"
  selo:
    backgroundColor: "{colors.folha-2}"
    textColor: "{colors.tinta-2}"
    typography: "{typography.caption}"
    rounded: "{rounded.pilula}"
    padding: "0.05rem 0.45rem"
  selo-aviso:
    backgroundColor: "{colors.ocre-suave}"
    textColor: "{colors.ocre}"
  selo-alerta:
    backgroundColor: "{colors.vermelho-suave}"
    textColor: "{colors.vermelho}"
  icon:
    size: "1em"
  switch:
    backgroundColor: "{colors.folha-2}"
    width: "2.5rem"
    height: "1.5rem"
  switch-checked:
    backgroundColor: "{colors.tinta}"
  switch-knob:
    backgroundColor: "{colors.tinta-2}"
    rounded: "{rounded.circulo}"
    size: "1.125rem"
  switch-knob-checked:
    backgroundColor: "{colors.folha}"
  fonte-status:
    textColor: "{colors.barra-tinta}"
    width: "2.25rem"
    height: "2.75rem"
  fonte-status-tooltip:
    backgroundColor: "{colors.folha}"
    textColor: "{colors.tinta}"
    rounded: "{rounded.r}"
    padding: "0.55rem 0.75rem"
  custo-topo:
    textColor: "{colors.barra-2}"
    typography: "{typography.caption}"
  bib-gestor:
    backgroundColor: "{colors.folha}"
    rounded: "{rounded.r}"
  bib-overlay:
    backgroundColor: "{colors.folha}"
    textColor: "{colors.tinta}"
    width: "min(52rem, 100vw)"
    height: "100dvh"
    padding: "0"
---

# Design System: TARS

## Overview

**Creative North Star: "A Folhinha de Mesa"**

Cada dia é uma folha de um bloco de folhinha sobre a mesa: papel branco com picote no topo, o mês numa faixa escura, o numeral do dia enorme e no máximo seis linhas de compromisso. A mesa é cinza fria e quieta; a folha é o único objeto com corpo. Fechar o dia destaca a folha no picote e revela a próxima, que já estava embaixo. O sistema existe para que o estado do dia seja lido de relance, com a aba aberta num canto da tela.

A personalidade é de instrumento calmo: sóbrio, preciso, com espaço. Tinta preta faz o trabalho de hierarquia; a cor aparece só onde há algo a fazer. O vermelho é o vermelho da folhinha (domingo, feriado, prazo de hoje, prazo vencido); o ocre avisa sem alarmar. Não há acento decorativo, nem azul de marca: o único azul é o anel de foco.

O movimento é físico e curto. Feito traça um risco à tinta sobre o texto; um item da fila voa para a linha livre da folha; a folha se destaca e cai ao fechar o dia. Fora desses três momentos, as transições são trocas rápidas de cor e opacidade, com deslocamento curto do botão do switch para comunicar ligado/desligado. Com movimento reduzido, tudo é instantâneo.

Recusado de forma explícita na direção: o app de tarefas genérico, de barra lateral cinza com um azul.

**Key Characteristics:**
- Mesa cinza fria, folha branca, faixa preta: três planos, nada mais.
- Uma só família tipográfica (Atkinson Hyperlegible Next) com a Mono para números de protocolo e refs.
- Numeral do dia em 6rem, peso 800: a única tipografia de exibição.
- Cor como alarme: vermelho e ocre só com significado de prazo ou estado.
- Botão principal em tinta preta cheia; o resto em contorno fino ou sem contorno.
- Tema claro e escuro definidos nos mesmos tokens, seguindo o sistema.
- Ícones Phosphor Duotone locais; opções binárias em switches de tinta e papel.

## Colors

Paleta de papel e tinta em cinzas frios, com dois sinais (vermelho e ocre) e um azul reservado ao foco. Os tokens de papel e tinta têm par escuro com o sufixo `-escuro` no frontmatter; no código, o mesmo nome de variável é redefinido em `prefers-color-scheme: dark` e em `[data-theme="dark"]`. Os sinais `aviso-topo` e `erro-topo` são os valores implementados sobre a faixa sempre escura, iguais nos dois temas.

### Primary
- **Tinta Preta** (`tinta`): texto principal, botão principal (`.btn.tinta`), bolinha de Feito preenchida, risco do Feito, barra do `meter`, magnitude m3. É a cor que faz a hierarquia.

### Secondary
- **Vermelho de Folhinha** (`vermelho`): numeral e dia da semana de domingo e feriado, prazo de hoje e prazo vencido, magnitude máxima do score (m4), selo de alerta e o realce na nota do dia. Fundo associado: **Rosa de Alerta** (`vermelho-suave`), só sob o selo de alerta.

### Tertiary
- **Ocre de Aviso** (`ocre`): prazo perto, selo de aviso, a mensagem de limite de seis ao abrir o dia. Fundo associado: **Creme de Aviso** (`ocre-suave`).
- **Azul de Foco** (`foco`): exclusivamente anel de foco, campo em foco, linha-alvo da troca e o aviso de troca. Nunca preenche botão nem marca estado.
- **Aviso na Faixa** (`aviso-topo`) e **Erro na Faixa** (`erro-topo`): estado das fontes e aviso/teto do gasto de IA, exclusivamente sobre a barra escura. O nome acessível e o texto do estado acompanham a cor.

### Neutral
- **Mesa Cinza-Fria** (`mesa`): fundo da página; também a cor dos furos do picote, para que pareçam vazados.
- **Papel** (`folha`): a folha do dia, a lista da fila, cartões e seções.
- **Papel Sombreado** (`folha-2`): hover de linhas e botões, trilho do segmentado e do `meter`, fundo do corpo de e-mail.
- **Tinta Cinza** (`tinta-2`): metadados, legendas, abas inativas, botão leve.
- **Tinta Apagada** (`tinta-3`): texto riscado de Feito, linha vazia, placeholder, o porquê da fila, magnitude m1.
- **Fio** (`fio`) e **Fio Forte** (`fio-forte`): divisórias entre linhas; contorno de botão e campo, e as bordas das folhas de baixo.
- **Faixa do Mês** (`barra`, `barra-tinta`, `barra-2`): barra superior sempre escura, com texto claro e navegação inativa em cinza.
- **Picote** (`picote`): faixa do mês no topo de cada folha. No claro é igual à barra; no escuro sobe para um grafite (`picote-escuro`) para se separar da mesa escura.

### Named Rules
**The Vermelho de Folhinha Rule.** O vermelho só aparece onde a folhinha de papel o usaria ou onde o prazo exige: domingo, feriado, prazo de hoje, prazo vencido, score máximo, selo de alerta. Nunca em botão, link, ícone decorativo ou título.

**The Azul É Foco Rule.** O azul (`foco`) existe só para dizer onde o teclado ou a escolha está. Se uma tela tem azul fora de foco ou alvo de troca, está errada.

### Cores de projeto
Seis tons de identificação, todos fora dos sinais (decisão do dono em 16/11/2026): **Ardósia** `#5f6d7d` (padrão), **Oliva** `#727645`, **Areia** `#807262`, **Ameixa** `#a2567c`, **Violeta** `#7a62a9`, **Petróleo** `#227982`. Valem para projeto, documento e tag da Biblioteca; aparecem só como ponto, faixa da capa ou traço do cabeçalho, sempre ao lado do nome. Todos passam 3:1 contra a folha e a mesa nos dois temas. Os valores antigos (azul, verde, ocre, vermelho, roxo, petróleo vivo) foram trocados pela migração 0053 e continuam aceitos como sinônimo na entrada.

**The Projeto Não É Sinal Rule.** Nenhuma cor de projeto pode lembrar azul de foco, vermelho de prazo, ocre de aviso ou verde de fonte em dia. Contagem de itens novos é tinta, não vermelho; segunda série de gráfico é cinza tracejado, não ocre.

## Typography

**Display Font:** Atkinson Hyperlegible Next (com system-ui, Segoe UI, Roboto, sans-serif)
**Body Font:** Atkinson Hyperlegible Next
**Label/Mono Font:** Atkinson Hyperlegible Mono (com ui-monospace, Cascadia Mono, Consolas, monospace)

**Character:** Uma grotesca de legibilidade alta, usada do peso 400 ao 800; a hierarquia vem do tamanho e do peso, não de troca de família. A Mono marca o que é identificador da fonte (número de protocolo, ref), nunca texto corrido. O produto hospeda as duas famílias localmente; o carregamento pelo Google Fonts é só do protótipo.

### Hierarchy
- **Display** (800, 6rem, 0.82, -0.04em): só o numeral do dia na folha. Cai para 4.5rem abaixo de 44rem.
- **Headline** (700, 1.728rem, 1.2, -0.015em): título de tela (`h1`), título do item.
- **Title Large** (700, 1.44rem, 1.15): dia da semana na folha, total do score (este em 800).
- **Title** (700, 1.2rem, 1.2): `h2` de seção como "Fila". Títulos de cartão e seção descem para 1rem 700.
- **Body** (400, 1rem, 1.5): texto corrente, com algarismos tabulares em toda a página. Parágrafos de seção limitados a 68ch; corpo de e-mail a 72ch, em `<pre>` com a mesma família.
- **Label** (500, 0.875rem, 1): botões, abas, navegação, títulos de linha usam 500 no tamanho do corpo.
- **Caption** (400–500, 0.8125rem): metadados, selos, contagens, datas do histórico.
- **Mono** (400, 0.8125rem, sem espaçamento extra): refs e números de protocolo, sempre em `tinta-2`.
- **Rótulo de seção** (700, 0.8125rem, `tinta-2`, sem caixa alta): nome de bloco dentro de painel, lateral, menu, paleta e cabeçalho de tabela ("Resumo", "Projetos", "Nos próximos dias"). Um só jeito em todas as telas.
- **Descrição** (400, 0.875rem, `tinta-2`): subtítulo de tela, texto explicativo de cartão e contagem de lista ("22 itens · mais importantes primeiro").
- **Contador** (700, 0.75rem, `--fs-mini`): só número dentro de pílula (lateral, sino, idade) e `kbd`. Nunca texto corrido nem metadado.

A escala é modular de razão 1.2 a partir de 1rem (`--fs-2` a `--fs-5`), com dois degraus abaixo (`--fs-0`, `--fs-1`), o degrau de contador (`--fs-mini`) e o numeral (`--fs-num`, com `--fs-num-m` 4.5rem no celular e `--fs-num-p` 3.5rem no fechamento) fora da escala. Nenhum tamanho literal fora desses tokens, exceto os rótulos dos gráficos em SVG.

Pesos: 400 texto, 500 rótulo e título de linha, 700 títulos, rótulos de seção e ênfase, 800 numeral e marca. O 600 não é usado: ao lado do 700 ele não separa papel nenhum.

### Named Rules
**The Um Numeral Rule.** Só existe um elemento de exibição: o numeral do dia. Nenhum outro texto passa de 1.728rem.

**The Mono É Identificador Rule.** A Mono é para números que o usuário copia ou confere na fonte. Score, contagens e datas usam a Next com algarismos tabulares.

## Layout

Coluna centrada de no máximo 84rem, com 2rem de margem lateral (1rem no celular). A tela Hoje é uma grade de duas colunas: a folha com 26rem fixos à esquerda, presa no topo (`sticky`, 5.25rem abaixo do topo da janela) e a fila fluida à direita, com 2.5rem de vão. A tela do item usa conteúdo fluido e uma coluna lateral de 22rem com 2rem de vão.

Abaixo de 64rem tudo vira uma coluna e a folha deixa de ser presa, limitada a 34rem. Abaixo de 44rem a barra superior quebra em duas linhas, a navegação rola na horizontal com fade na borda direita, o seletor de tema some e o "há" do frescor é omitido; a linha da fila empilha as ações sob o título.

O ritmo vertical é denso por dentro e generoso entre blocos: linhas de 0.7–0.85rem de respiro interno, seções separadas por 1.25rem, telas com 2rem de topo. Linhas da folha têm altura mínima de 3.6rem, para que seis linhas vazias ainda pareçam uma folha.

A biblioteca acrescenta uma superfície contínua de papel: lateral de 14rem e lista fluida, separadas por fio, com altura mínima de 34rem. A lateral organiza bibliotecas e pastas; a navegação principal continua no topo. Abaixo de 44rem, a lateral passa para cima da lista com navegação horizontal. O painel sobreposto ocupa a borda direita; no celular, toda a largura. Tarefa e projeto mantêm a grade existente: acompanhamento na área principal da tarefa e ações do projeto junto ao cabeçalho.

Em dispositivos sem hover, as ações de cada linha da folha aparecem só no modo de troca, estáticas sob o título, com alvos de 2.25rem.

## Elevation & Depth

Híbrido: a página é plana e a profundidade pertence à folha. A folha carrega uma sombra ambiente longa e duas bordas de 1px empilhadas por baixo, que desenham as folhas seguintes do bloco. Listas, cartões e seções ficam no plano do papel com uma linha de 1px de `fio` sob o fundo, sem sombra.

### Shadow Vocabulary
- **Sombra da Folha** (`--sombra`): sombra ambiente da folha do dia; no escuro fica mais densa.
- **Folhas de Baixo** (pilha de `box-shadow` de 0 e 1px deslocados 2px e 5px, alternando `folha` e `fio-forte`): as bordas das duas folhas sob a do dia. Só na folha.
- **Base de Papel** (`box-shadow: 0 1px 0 var(--fio)`): fio inferior de lista, cartão e seção.
- **Botão Pressionado do Segmentado** (`box-shadow: 0 1px 2px rgb(0 0 0 / .12)`): a opção ativa do controle segmentado.
- **Anel Interno de Alvo** (`box-shadow: inset 0 0 0 2px var(--foco)`): linha da folha escolhida para troca e aviso de troca.

### Named Rules
**The Só a Folha Tem Corpo Rule.** Sombra ambiente é exclusiva da folha do dia. Qualquer outro contêiner fica no papel, com no máximo um fio de 1px.

## Shapes

Cantos discretos de 0.375rem (`--r`) em botões, campos, cartões, seções e lista. A folha é a exceção formal: cantos de baixo arredondados, topo quadrado sob o picote, que tem os cantos de cima arredondados; a borda inferior do picote é uma fileira de furos circulares (raio de 2px a cada 10px) na cor da mesa. Formas de pílula (999px) em selos e no `meter`; switches têm trilho arredondado (1rem). Círculos na bolinha de Feito, nos pontos de magnitude e frescor e no botão do switch. Ícones Phosphor Duotone preenchidos, em 1em, com dois planos de tinta (o secundário em 20% de opacidade) e `viewBox` de 256 × 256.

## Components

### Buttons
Contorno fino e calmo; a tinta cheia é reservada à ação principal.
- **Shape:** cantos discretos (0.375rem), altura mínima 2.25rem, texto 500 em 0.875rem.
- **Principal (`.btn.tinta`):** fundo `tinta`, texto `folha`. No hover clareia para `tinta-2`. Um por contexto: "Pôr no dia", "Guardar nota", "Fechar o dia".
- **Padrão (`.btn`):** fundo `folha`, contorno `fio-forte`; no hover o contorno escurece para `tinta-3` e o fundo vai a `folha-2`.
- **Leve (`.btn.leve`):** sem contorno nem fundo, texto `tinta-2`; hover em `folha-2`.
- **Pequeno (`.btn.peq`):** 1.875rem de altura, 0.8125rem.
- **Estados:** pressionado encolhe para 0.97; desabilitado em 45% de opacidade; carregando esconde o texto e mostra um anel girando na cor do texto.
- **Foco:** anel de 2px em `foco`, afastado 2px.

### Chips
- **Selo (`.selo`):** pílula com fundo `folha-2`, texto `tinta-2`, fio de 1px, 0.8125rem 500. Variantes de aviso (ocre sobre creme) e de alerta (vermelho sobre rosa) perdem o fio.
- **Controle segmentado (`.seg`):** trilho `folha-2` com fio e 2px de respiro; a opção ativa vira papel com sombra mínima.

### Cards / Containers
- **Corner Style:** 0.375rem.
- **Background:** `folha` sobre a `mesa`.
- **Shadow Strategy:** só a Base de Papel (ver Elevation & Depth).
- **Internal Padding:** cartão 1.25rem; seção 1.25rem × 1.5rem (1.1rem no celular).

### Inputs / Fields
- **Style:** fundo `folha`, contorno 1px `fio-forte`, cantos 0.375rem, 0.875rem, altura mínima 2.25rem. Hover escurece o contorno para `tinta-3`.
- **Focus:** contorno e anel de 2px em `foco`, sem afastamento.
- **Textarea:** cresce com o conteúdo (5rem a 16rem), sem alça de redimensionar.
- **Select:** seta desenhada com dois gradientes em `tinta-2`, sem aparência nativa.

### Switches
Opções ligado/desligado usam checkbox nativo com `role="switch"`; o rótulo inteiro é clicável. Confirmações continuam checkboxes.
- **Forma e tamanho:** trilho de 2.5rem × 1.5rem, cantos de 1rem, botão circular de 1.125rem. A linha tem altura mínima de 2.75rem e texto de 0.875rem.
- **Desligado:** fundo `folha-2`, contorno `tinta-3`, botão `tinta-2`. **Ligado:** fundo e contorno `tinta`, botão `folha`, deslocado 1rem.
- **Estados:** hover escurece o contorno; foco de 2px em `foco`; desabilitado em 45% de opacidade. A variante compacta reduz o vão para 0.5rem e retira a divisória.
- **Movimento e acesso:** fundo e deslocamento em `--t-rapido`; deslocamento com `--sair`. Movimento reduzido retira a transição; `forced-colors` devolve a aparência nativa.

### Icons
Phosphor Icons Duotone, servidos pelo sprite SVG local `web/static/icones.svg`, com licença MIT em `web/static/phosphor-LICENSE.txt` e origem fixada no commit `2b75f3ad12b420c9504ef05df8d2564a28f8500e`.
- **Tinta:** `fill: currentColor`, sem traço; o plano secundário conserva opacidade 0.2. Tamanho padrão 1em; títulos de cartão usam 1.25rem.
- **Rótulos:** ícones acompanham texto de ação ou de navegação e ficam ocultos da árvore acessível quando decorativos. Botões só com ícone conservam nome acessível.

### Navigation
- **Topo (`.topo`):** faixa `barra` presa no topo, 3.25rem como base no desktop, com a marca TARS em 800 e espaçamento de 0.14em, navegação, estado das fontes, gasto de IA e Sair. A altura cresce conforme a quebra dos controles no celular.
- **Navegação:** ícones Duotone junto dos rótulos, ocultos até 64rem; links em `barra-2`, 0.875rem 500; o ativo fica em `barra-tinta` com um traço de 3px na base. Contagens em 0.8125rem.
- **Estado das fontes:** ícones Duotone de 1.15rem em alvos de 2.25rem × 2.75rem; nome e idade acessíveis, com tooltip no hover e no foco visível. Sem dados usa `barra-2` a 70%; aviso usa `aviso-topo` e erro usa `erro-topo`. No celular, a largura do alvo passa a 2rem.
- **Gasto de IA:** caption em `barra-2`, valores de hoje e mês juntos na faixa presa; aviso e teto usam os mesmos sinais das fontes. No celular, ocupa uma linha própria, alinhada à direita. Sair usa ícone com nome acessível, título nativo e alvo de 2.75rem.
- **Abas (`.abas`):** texto 500 em `tinta-2` sobre um fio `fio-forte`; a ativa em `tinta` com traço de 2px. A contagem entra com um pequeno tique vertical quando muda. Quando há rolagem horizontal, a aba ou o link atual é trazido para a área visível sem animação.

### Gestor de biblioteca
Papel contínuo, sem sombra ambiente. Lateral e lista se separam por fio; seleção e hover usam `folha-2`, com peso 700 na pasta atual. Nome do arquivo em `tinta`, metadados em caption, linhas separadas por fio. Cabeçalhos da tabela usam papel sombreado; os botões reutilizam as variantes existentes. Caminhos e nomes longos podem quebrar sem alargar a página.

### Painel sobreposto
O mesmo painel atende documento, formulários, origem e edição de projeto. Dialog nativo com nome acessível, foco contido, Escape e devolução do foco ao abridor; erros preservam o formulário. Sem animação de entrada inventada.
- **Forma:** encostado à direita, largura e altura do componente `bib-overlay`, cantos retos, fio forte na borda esquerda e rolagem interna. O fundo da página fica coberto por preto a 35%, sem sombra ambiente.
- **Cabeçalho:** preso no topo do painel, papel, fio inferior e botão Fechar com alvo de 2.75rem. Corpo com 1.5rem de respiro, reduzido a 1rem no celular; seções internas planas, separadas por fio.
- **Estados:** carregamento anuncia Abrindo; envio anuncia Salvando, desabilita o submit e evita duplicação. Erro anuncia a falha no próprio painel; salvar atualiza o contexto de origem.

### A Folha (assinatura)
O objeto central do sistema.
- **Picote:** faixa de 2rem em `picote` com o nome do mês em 0.875rem 700 e furos na borda inferior.
- **Cabeça:** numeral (Display) ao lado do dia da semana (Title Large) e da nota do dia em caption. Domingo e feriado pintam numeral e dia da semana de `vermelho`.
- **Linhas (`.slot`):** até seis, cada uma com a bolinha de Feito (1.6rem, contorno 1.5px `tinta-3`), título 500 e metadados. O "Pronto quando" não aparece na folha do Hoje (fica no título do link, para leitores de tela e no painel do item); aparece no Focar, onde a linha é trabalhada. Assim a folha inteira, com o pé e "Fechar o dia", cabe em 1440 × 900. Linha vazia tem bolinha tracejada e texto `tinta-3`. Ações aparecem no hover ou foco, sobre fundo `folha-2`.
- **Pé:** contagem ("**4** de 6 feitos") e ações, separados por fio.

### Linha da Fila
Grade de magnitude, conteúdo e lado. A magnitude é um ponto de quatro tamanhos fixos (5, 8, 11, 14px): m1 `tinta-3`, m2 `tinta-2`, m3 `tinta`, m4 `vermelho`. Os cortes são relativos aos itens abertos, não ao valor do score: os 10% de maior score (no máximo 5 itens) são m4, os 20% seguintes m3, os 30% seguintes m2 e o resto m1 (`cortesMagnitude` em `internal/web/folha.go`). Na coluna de Hoje, os prazos da semana vêm à vista e os vencidos ficam recolhidos sob um contador vermelho (aberto quando são até 2). Abaixo do título vêm tipo (caption 700 em minúsculas), ref em Mono, prazo e selos; abaixo, o porquê em `tinta-3`. O lado tem score e "Pôr no dia".

### Movimento
- **Tokens:** `--t-rapido` para cor e hover, `--t-medio` para entradas, colapsos e a entrada do check, `--t-lento` para o risco à tinta e a chegada na folha, `--t-destacar` para a folha que cai. `--sair` desacelera ao chegar; `--mover` acelera e desacelera em deslocamentos.
- **Feito:** a bolinha enche de `tinta`, o check Phosphor preenchido aparece por opacidade e escala e um risco de 2px atravessa o texto da esquerda para a direita, com pequeno atraso.
- **Voo para a folha:** o item da fila voa para a linha livre por View Transitions; a linha recebe uma chegada curta (desliza 6px e acende).
- **Destacar:** ao fechar o dia, a folha gira um pouco no picote, cai em diagonal e some; a de baixo já está no lugar.
- **Saída da fila:** a linha colapsa a altura e some em `--t-medio`.

### Named Rules
**The Três Gestos Rule.** O sistema tem três gestos com corpo: o risco à tinta, o voo para a folha e o destacar. Todo o resto é troca de cor ou opacidade em `--t-rapido` ou `--t-medio`, além do deslocamento de 1rem do botão do switch em `--t-rapido`.

**The Movimento Reduzido Rule.** Com `prefers-reduced-motion`, nada se desloca: painéis, janelas e menus só esmaecem em 150ms, a folha apenas some e a View Transition não roda.

## Do's and Don'ts

### Do:
- **Do** manter a folha do dia com 26rem, picote com o mês, numeral em 6rem 800 e no máximo seis linhas.
- **Do** usar `.btn.tinta` para a única ação principal de cada contexto e contorno fino para o resto.
- **Do** usar `vermelho` só para domingo, feriado, prazo de hoje, prazo vencido, score máximo e selo de alerta; `ocre` para prazo perto e avisos.
- **Do** pôr refs e números de protocolo em Atkinson Hyperlegible Mono, 0.8125rem, `tinta-2`.
- **Do** definir toda cor nova como token com par claro e escuro.
- **Do** usar os tokens de duração e curva (`--t-rapido`, `--t-medio`, `--t-lento`, `--t-destacar`, `--sair`, `--mover`) e respeitar movimento reduzido.
- **Do** mostrar o porquê de cada posição na fila, em caption `tinta-3`, sob o título.
- **Do** reutilizar Phosphor Duotone do sprite local, com a tinta do contexto e rótulos acessíveis.
- **Do** usar switches nativos para ligado/desligado, com rótulo clicável, foco visível e estados legíveis nos dois temas.

### Don't:
- **Don't** criar barra lateral cinza com acento azul: a navegação vive na faixa preta do topo.
- **Don't** usar o azul de `foco` para preencher botão, link, selo ou estado.
- **Don't** dar sombra ambiente a nada além da folha do dia.
- **Don't** introduzir uma segunda família tipográfica ou um segundo tamanho de exibição.
- **Don't** pôr sobretítulo em caixa alta acima de títulos; a marca TARS é o único texto espaçado.
- **Don't** carregar fontes de fora no produto: Atkinson Hyperlegible Next e Mono são servidas localmente.


## Interface v2 "Bloco" (15/11/2026)

Barra lateral recolhível no lugar da barra superior preta; cada tela faz uma coisa e o secundário abre por cima. Tudo que abre por cima (painel do item, diálogos, paleta) tem a faixa de picote no topo, como uma folha arrancada do bloco: é a única decoração forte além da própria folha. Popovers nativos (`popover`) para prazo, projeto, filtros, fontes e conta; `dialog` para painel e janelas. Verde só para fonte em dia e linha feita no fechamento. Gabarito: `docs/prototipo-v2.html`; regras: `docs/spec-interface-v2.md`.
