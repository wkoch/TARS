---
version: 1
slug: "docs-prototipo-interface-html"
primary_target: "docs/prototipo-interface.html"
related_targets: ["web/templates/hoje.html"]
---

# Interface do TARS (todas as telas)

Modo: Operate. Usuário único, sessão de manhã (Abrir o dia, Triagem), relances ao longo do dia, sessão no fim (Fechamento). Prova: dados inventados. Restrições: HTMX, sem build, sem CDN, fontes embutidas no binário, Windows e Linux.

## Direction contract

THESIS: Cada dia é uma folha de folhinha de mesa com no máximo seis compromissos; fechar o dia destaca a folha. Recusa o app de tarefas genérico de barra lateral cinza com um azul.

OWN-WORLD: Fundo de mesa cinza frio, folha branca com picote no topo e duas bordas de folhas por baixo, barra superior preta como a faixa do mês, numeral do dia enorme em grotesca pesada, vermelho de folhinha só para domingo, feriado, prazo vencido e prazo de hoje. Atkinson Hyperlegible Next na interface, Atkinson Hyperlegible Mono para números de protocolo e refs. Botão principal em tinta preta cheia.

STORY: De manhã o usuário vê a folha vazia, aceita ou ajusta a sugestão de seis e abre o dia. Ao longo do dia marca Feito e vê o que falta. No fim, justifica o não feito e destaca a folha; a próxima já está embaixo.

FIRST VIEWPORT: Barra preta no topo (TARS, navegação, frescor das capturas à direita). Esquerda, 26rem: a folha do dia, dia da semana, numeral grande, mês, seis linhas de compromisso e Fechar o dia ao pé. Direita, fluida: a fila com abas e contagens, cada linha com magnitude do score, ref, título, prazo e "Pôr no dia".

FORM: Folhinha de mesa, segunda da lista ordenada (IMPECCABLE'S PICK escolhido pelo usuário). seed:d2e4e750ba6e866a
Assinatura: a folha se destaca no picote ao fechar o dia; item da fila voa para a linha livre da folha (View Transitions); Feito traça o risco à tinta.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
