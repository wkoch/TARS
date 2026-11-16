# Auditoria de uso do TARS — 16/11/2026

> **Atualização posterior — R01 corrigida e validada:** 76/76 verificações de navegador e as quatro verificações Go passaram. A pendência abaixo é histórica. [Ver a correção e as evidências](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/correcao-R01/CORRECAO.md).

**Resultado: 10 problemas confirmados, sendo 3 P1 e 7 P2.** As trocas comuns de tela e guia funcionaram com um clique nos percursos válidos testados. Foram encontrados defeitos em prazos, concorrência dos painéis, ordem das escolhas e validação de configurações, além de falhas de feedback.

> **Atualização de 16/11/2026:** os dez problemas foram corrigidos depois desta auditoria. O script `scripts/reproduzir.cjs` passa nas 9 verificações; 02 e 05 foram conferidos no navegador à parte, e 03, 06, 07, 08, 09 e 10 ganharam testes Go (`internal/web/auditoria_ui_test.go`, `TestHabitoAdiadoApareceComData`).

> **Reteste independente de 16/11/2026 (commit `5df906f`):** nove achados confirmados; a correção 04 permanece parcial sob duas edições sobrepostas. O script básico passa 9/9 após adaptar o teste ao novo campo de hora, mas a bateria ampliada reproduziu a pendência R01. [Ler o reteste completo](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/reteste/RETESTE.md).

**Não houve correção do aplicativo nesta auditoria.** Este documento registra o comportamento observado, as reproduções e os pontos de código envolvidos. Nenhum dado real do dono foi usado.

## Ambiente e método

- Código auditado: `b2eed6d`, versão apresentada pela interface `v0.6.6`.
- Microsoft Playwright 1.57.0, Chromium Headless Shell, Linux. A versão efetiva do Playwright está registrada também em `navegacao.json`.
- Servidor separado em `127.0.0.1:7890`, compilado do código do workspace. Painel público testado temporariamente em `127.0.0.1:7891` e desligado ao terminar o teste.
- Banco e arquivos descartáveis em `/tmp/tars-ui-audit-20261116/`. Dados gerados por `internal/demonstracao`, com estados adicionais fictícios para hábitos, lembranças, fichas e planos.
- A instância habitual da porta 7878 e seus dados não foram utilizados. O acesso ao cofre foi isolado nos testes de erro de credenciais. A IA ficou desligada; não houve chamada paga a modelos nem movimentação de e-mail real.
- Navegação por cliques reais do Playwright, sem `force: true` e sem repetição automática de um clique que não produziu o resultado esperado. Asserções conferiram URL, conteúdo, estado visível e, nos fluxos pertinentes, persistência após recarregar.
- Respostas de item/documento foram atrasadas em **1,4 segundo**, sem mudar seu conteúdo, para testar fechar e reabrir durante o carregamento. Isso simula processamento ou transporte lento; não mede a frequência do problema no PC do dono.
- Inspeções em 1440 × 900, 1822 × 1000, temas claro/escuro; teste de toque em 390 × 844; reflow equivalente a 200% de zoom de uma janela de 1440 px, usando 720 px de viewport e escala 2. Movimento reduzido e largura de 320 px também foram examinados.

## Cobertura e interpretação dos números

O conjunto registra **699 verificações automatizadas**, incluindo confirmações e retomadas. Houve **400 percursos válidos de navegação e guias aprovados com um clique**, contados entre a matriz principal e as guias de IA/Memória. O inventário final contém **40 rotas/estados**, 3.887 ocorrências de controles e 814 combinações distintas de controles/rótulos/destinos. Essas combinações incluem links de itens, cópias em diálogos e controles indisponíveis: **inventariado não significa que cada uma dessas 814 combinações foi clicada**.

A bateria exerceu os tipos de ação acessíveis descritos abaixo. Não é uma certificação de todas as combinações de dados, permissões e serviços externos. Os limites constam no fim do relatório.

| Área | Exercícios executados | Resultado relevante |
|---|---|---|
| Navegação principal | Hoje, Entrada, Fila, Delegados, projetos da lateral, Todos os projetos, Biblioteca, Configuração; retornar/avançar do navegador | Percursos válidos aprovados no primeiro clique |
| Guias de Configuração | Matriz entre as dez guias | Trocas aprovadas; validações apresentam problemas 06 e 07 |
| Entrada | Novos, Aguardando, Encalhados, Saíram da fonte, Lixeira proposta; seleção/leitura, filtros, projeto em lote, pôr selecionados na fila | Leitura normal aprovada; teste de resposta antiga preservou a última seleção |
| Hoje e abertura | Prévia, limite de seis, confirmação, marcar/desmarcar, Focar, adicionar item, trocar/cancelar linha | Ordem das escolhas incorreta: problema 05 |
| Fechamento | Motivo de não feito, mudar motivo, voltar, decidir todas as linhas, destacar; dia fechado | Fluxo concluído; dia fechado sem botão de edição na folha |
| Novo | Item, Colar nota, Tarefa de projeto; validação vazia, cancelar, Escape, já pôr no dia | Fluxos válidos aprovados; falha de feedback quando não há dia aberto: problema 08 |
| Item | Painel e página inteira; prazo, pronto quando, projeto, criar projeto com item, delegar, aguardar, concluir | Problemas 01, 03 e 04 |
| Delegados | Pessoa/cobrança, anotação, registrar cobrança, voltou para mim | Fluxos aprovados após correção dos seletores da bateria |
| Projetos | Criar, editar no painel, tarefas, concluir/reabrir, subir/descer, itens ligados, mapa SVG/lista | Fluxos exercitados aprovados |
| Biblioteca | Pastas, renomear, documento digitado, busca, tags, editar conteúdo/dados, mover, versões, baixar, arquivar/desarquivar/apagar | Problema 02 ao sobrepor carregamentos |
| Formatos de documento | MD, TXT, HTML, CSV, DOCX e PDF fictícios; formato não suportado | Importações e leitura aprovadas; formato inválido preservou formulário e explicou erro |
| Pasta do projeto | Conectar pasta temporária, atualizar RAG, editar/substituir/apagar arquivo com confirmação; conferir arquivo no disco | Fluxos exercitados aprovados |
| Dados | Exportar ZIP, download, guardar localmente, baixar cópia, ZIP inválido, prévia válida, preparar e cancelar restauração | Fluxos aprovados; ZIP inválido exibiu página de erro legível |
| IA e assistente | Guias Uso/Prompts/Planos/Memória; assistente, nova conversa, envio com IA desligada; aprovar/descartar plano sintético | Estado sem IA e aprovação local exercitados; chamadas externas não exercitadas |
| Prompts | Criar, editar, prévia, pausar/ativar, apagar; criar agendas semanal e mensal e reabrir editor | Problema de apresentação do editor: 10; cron persistido corretamente |
| Memória | Hábitos: aplicar, pausar, reativar, desfazer, não e agora não; lembranças: editar, buscar, arquivar, reativar, apagar; voltar ficha histórica | Fluxos funcionais aprovados; feedback de adiamento inadequado: problema 09 |
| Avisos e fontes | Sino, dispensar/limpar; menu Fontes, tentativa de sincronização sem credencial | Feedback de erro presente; e-mail real não utilizado |
| Faxina | Copiar números, criar tarefa de lote, cancelar/confirmar descarte local | Aprovados. A API de clipboard foi interceptada com texto fictício para preservar a área de transferência do usuário |
| Autenticação | Criar senha fictícia, sair, proteger configuração, senha errada/correta, troca com divergência e troca válida/reversão | Fluxos exercitados aprovados |
| Painel público | Ligar só em localhost, percorrer guias e projetos disponíveis, conferir ausência de controles de escrita, desligar | Exercícios aprovados; acesso de outro PC continua não verificado |
| Teclado, tema e tamanho | N, Ctrl K, busca/paleta, setas, ?, [, Escape, Tab, foco ao fechar, tema/persistência, gaveta por toque | Amostra funcional aprovada; observações e limites de acessibilidade adiante |

## Problemas confirmados

Prioridades: **P1** = risco relevante de ação/contexto incorreto; **P2** = defeito ou dificuldade com alternativa de uso. Nenhum P0 foi identificado. As recomendações abaixo não foram implementadas.

### 01 — [P1] Resposta antiga substitui o item escolhido por último

**Local:** [abrirPainel, tars.js:607](/var/home/wkoch/Projetos/TARS/web/static/tars.js:607).

**Reprodução:** abrir o item A na Fila; atrasar sua resposta; pressionar Escape enquanto carrega; abrir o item B; aguardar a chegada de A.

**Esperado:** o painel permanece mostrando B, e seus campos/ações pertencem a B.

**Observado:** o painel passou a mostrar A. Na confirmação, o último link era `/item/228`, mas o campo exibido tinha ID `pq-240`. Não foi apenas um título incorreto: o formulário passou a pertencer ao outro item.

**Impacto:** o usuário pode editar prazo, delegar ou concluir um item diferente daquele que acabou de escolher. Repetir o clique pode esconder temporariamente o problema.

**Causa confirmada no código:** cada `fetch` substitui o mesmo `#painel-corpo`, sem cancelar a solicitação anterior nem verificar se ainda corresponde à última abertura. Fechar o diálogo também não invalida a resposta pendente.

**Recomendação:** cancelar/inutilizar carregamentos anteriores ao abrir ou fechar; conferir a identidade da abertura antes de aplicar resposta, erro ou estado de carregamento.

**Evidências:** [captura](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/item-resposta-antiga.png), `complementares.json` e `estados-e-confirmacoes.json`; também reproduzido pelo script entregue.

### 02 — [P1] Biblioteca também troca o documento depois da última escolha

**Local:** [abrirBibliotecaOverlay, tars.js:436](/var/home/wkoch/Projetos/TARS/web/static/tars.js:436).

**Reprodução:** abrir documento A com resposta atrasada; fechar com Escape; abrir documento B; aguardar A.

**Observado:** o último clique foi em “QA documento editado”, mas o painel acabou exibindo “Roteiro de homologação do portal”.

**Impacto:** leitura e operações subsequentes podem ocorrer no documento errado. O carregador também é utilizado por formulários da Biblioteca e edição de projeto; a reprodução desta auditoria comprovou o caso de documentos, sem afirmar que todas as outras variantes foram reproduzidas.

**Causa e recomendação:** a resposta é aplicada incondicionalmente ao painel compartilhado. Usar cancelamento/identidade da solicitação e invalidar carregamentos ao fechar, como no problema 01.

**Evidências:** [captura](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/documento-resposta-antiga.png) e [trace do Playwright](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/confirmacoes-trace.zip).

### 03 — [P1] Atalhos de prazo e “Tirar o prazo” mantêm a data anterior

**Locais:** [formulário do prazo, item.html:14](/var/home/wkoch/Projetos/TARS/web/templates/item.html:14) e [itemPrazo:317](/var/home/wkoch/Projetos/TARS/internal/web/itens_paginas.go:317).

**Reprodução:** salvar manualmente `10/12/2026`; abrir o menu novamente e clicar em **Hoje**; recarregar e conferir. Depois clicar em **Tirar o prazo** e conferir novamente.

**Observado:** ambas as ações mantiveram `10/12/2026`, apesar da resposta de sucesso. O POST de Hoje enviou `prazo=2026-12-10&prazo=2026-11-16`. O POST de remover enviou `prazo=2026-12-10&prazo=`. A data foi conferida novamente após recarregar.

**Causa confirmada:** campo de data e botões submetem o mesmo nome `prazo`. O servidor usa `FormValue("prazo")`, que escolhe o primeiro valor, vindo do campo antigo.

**Impacto:** a prioridade e os indicadores continuam usando um prazo que o usuário acredita ter alterado ou removido.

**Recomendação:** tornar inequívoco o valor submetido pelo botão acionado; evitar parâmetros duplicados e validar o resultado persistido nos testes.

**Alternativa atual:** editar o campo de data e usar **Salvar prazo**; para remover, limpar o campo e salvar.

**Evidências:** [Hoje](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/prazo-hoje.png), [remover](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/prazo-tirar.png), registros dos POSTs nos testes complementares, sem token CSRF no relatório.

### 04 — [P2] Página inteira do item não atualiza o chip depois de salvar prazo

**Local:** [tratamento de htmx:afterRequest, tars.js:632](/var/home/wkoch/Projetos/TARS/web/static/tars.js:632), em combinação com `hx-swap="none"` no formulário.

**Reprodução:** abrir um item em página inteira, inicialmente sem prazo; digitar `21/12/2026`; clicar **Salvar prazo**; fechar o popover.

**Observado:** o chip continuou em **Sem prazo**. Após recarregar, a data passou a ser `21/12/2026`: a gravação ocorreu, mas a interface ficou velha.

**Impacto:** parece que o primeiro clique não salvou. Induz nova tentativa ou recarregamento desnecessário.

**Causa:** o recarregamento ligado a `data-recarrega` ocorre para operações dentro de `#painel`; a página inteira não recebe a mesma atualização.

**Recomendação:** atualizar também chip/score/contexto em página inteira, com feedback coerente com o estado salvo.

**Evidências:** [captura antes do recarregamento](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/prazo-pagina-inteira.png), `ultimas-confirmacoes.json` e script reproduzível.

### 05 — [P2] Abrir o dia não respeita a ordem em que as opções foram marcadas

**Local:** [espelhar, tars.js:40](/var/home/wkoch/Projetos/TARS/web/static/tars.js:40). A [spec-interface.md:285](/var/home/wkoch/Projetos/TARS/docs/spec-interface.md:285) pede guardar a ordem das marcações; a própria tela promete essa ordem.

**Reprodução:** marcar a segunda sugestão, esperar a prévia, marcar a primeira e confirmar **Abrir o dia**.

**Observado:** a sequência marcada foi `[194, 222]`, mas a folha recebeu `[222, 194]`. A prévia também ordenou pela posição na lista, não pela sequência dos cliques. O limite de seis funcionou.

**Causa confirmada:** o espelho obtém os checkboxes selecionados por `querySelectorAll`, em ordem de DOM. Não guarda a sequência de marcação.

**Impacto:** o planejamento confirmado difere da ordem escolhida pelo usuário e do texto de instrução.

**Recomendação:** manter a sequência das seleções na prévia e no envio, incluindo desmarcar e marcar novamente.

**Evidências:** [prévia](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/abrir-ordem-marcacao.png), campo `day` em `dia-e-formatos.json`.

### 06 — [P2] Configuração aceita `NaN` como peso de score

**Local:** [configPesos, config.go:268](/var/home/wkoch/Projetos/TARS/internal/web/config.go:268).

**Reprodução:** Configuração → Prioridade; substituir um peso por `NaN`; salvar.

**Observado:** mensagem **“Pesos salvos. Os scores serão recalculados no próximo ciclo.”** A validação aceita o valor especial do parser de ponto flutuante.

**Impacto:** uma entrada sem significado numérico útil para o score é apresentada como válida. A configuração deixa de expressar um peso finito confiável.

**Limite da conclusão:** não se observou bloqueio imediato da criação de itens. Um teste adicional criou um item depois desse valor; portanto, este relatório **não** afirma que `NaN` derruba a aplicação ou impede toda operação.

**Recomendação:** rejeitar números não finitos no servidor, mantendo o valor anterior e indicando o campo inválido. Os testes restauraram o peso após cada tentativa.

**Evidência:** [captura](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/score-nan.png), `complementares.json` e script reproduzível.

### 07 — [P2] Horário impossível é salvo com confirmação de sucesso

**Locais:** [configFoco, config.go:350](/var/home/wkoch/Projetos/TARS/internal/web/config.go:350), campos de lembrete na guia Dia e feriados.

**Reprodução:** escrever `99:99` em **Lembrar de abrir o dia às** e salvar; recarregar.

**Observado:** apareceu **“Lembretes salvos.”** e `99:99` permaneceu após recarregar.

**Impacto:** o usuário recebe confirmação para uma configuração que não corresponde a nenhum horário válido; não consegue confiar no lembrete configurado.

**Causa confirmada:** o servidor remove espaços e grava o texto, sem validar hora/minuto.

**Recomendação:** campo de hora apropriado e validação obrigatória no servidor; informar o formato correto sem perder a edição. O valor original foi restaurado.

**Evidência:** [captura](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/horario-invalido.png), teste com conferência após recarregar e script reproduzível.

### 08 — [P2] “Já pôr no dia” pode ser ignorado sem explicar o motivo

**Local:** [itemNovo, itens_paginas.go:703](/var/home/wkoch/Projetos/TARS/internal/web/itens_paginas.go:703).

**Reprodução observada:** sem dia aberto, abrir Novo; preencher um item; marcar **Já pôr no dia**; criar.

**Observado:** o item foi criado **na fila**, e a página do item abriu sem explicar que a parte “pôr no dia” não foi realizada. Com um dia aberto e vaga, o mesmo fluxo funcionou.

**Impacto:** uma parte explícita do pedido é descartada silenciosamente. A pessoa precisa perceber a diferença e investigar ou tentar novamente.

**Causa confirmada:** o erro de `Adicionar` é ignorado; o handler prossegue para a página do item. A UI oferece a caixa mesmo quando a operação não pode ocorrer.

**Recomendação:** conservar a criação, mas explicar por que não entrou no dia; ou apresentar a indisponibilidade antes de submeter. Não foi definida nova regra de abertura automática do dia.

**Evidências:** `verificacao-final.json`, teste **Novo: criar item já no dia e persistir na folha**, e o controle positivo em `dia-e-formatos.json` com dia aberto.

### 09 — [P2] “Agora não” adia o hábito, mas a lista não informa que ele foi adiado

**Locais:** [memoriaTela, memoria.go:38](/var/home/wkoch/Projetos/TARS/internal/web/memoria.go:38), [cartão de hábito, memoria.html](/var/home/wkoch/Projetos/TARS/web/templates/memoria.html).

**Reprodução:** em Memória → Hábitos, clicar **Agora não** em uma proposta.

**Observado:** o adiamento foi persistido até `23/11`, mas o cartão continuou em **Para você decidir**, sem mostrar o adiamento ou sua data. O botão Agora não sumiu; Aplicar sempre e Não continuaram disponíveis.

**Impacto:** a ação parece não ter sido atendida, embora tenha funcionado no banco. Pode ser confundida com um clique perdido.

**Distinção importante:** não foi constatada falha de persistência do adiamento. O defeito é de feedback/apresentação.

**Recomendação:** indicar que foi adiado e até quando, ou separar sua apresentação das propostas que aguardam decisão imediata, preservando o funcionamento já existente.

**Evidência:** [cartão adiado](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/habito-adiado.png), `ultimas-confirmacoes.json`.

### 10 — [P2] Editor de prompt recorrente mostra campos que não representam a agenda salva

**Locais:** [agendaAtual, prompts.go:365](/var/home/wkoch/Projetos/TARS/internal/web/prompts.go:365), [formulário, ia_prompts.html:37](/var/home/wkoch/Projetos/TARS/web/templates/ia_prompts.html:37).

**Reprodução:** criar prompt semanal para quarta e sexta às `13:45`, ou mensal no dia 21 às `13:45`; salvar pausado; clicar Editar.

**Observado:** a edição passou para **Avançado (cron)**, com Hora `08:00`, segunda-feira marcada e Dia do mês vazio. Os campos simples continuam visíveis. O cron original foi preservado: respectivamente `45 13 * * 3,5` e `45 13 21 * *`.

**Impacto:** o usuário precisa interpretar cron para continuar uma edição que começou com controles simples. Os campos visíveis sugerem outra agenda. No modo avançado, mexer na Hora não muda a recorrência, pois o envio usa o texto do cron.

**Distinção importante:** a auditoria não constatou perda do agendamento persistido ao simplesmente reabrir. A falha está no editor e nos campos que oferece, não em um suposto apagamento dos horários salvos.

**Recomendação:** repor os controles simples quando o cron for representável por eles; em modo avançado, ocultar/desabilitar campos que não serão utilizados, ou explicar sua independência.

**Evidências:** [semanal](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/prompt-agenda-semana.png), [mensal](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/prompt-agenda-mes.png), `lotes-e-agendas.json`, incluindo o cron preservado no formulário.

## Navegação, UI e acessibilidade: o que a bateria demonstrou

- Nos **400 percursos válidos** de navegação/guias, não foi necessário um segundo clique. Isso não descarta falhas dependentes do ambiente real ou de sequências ainda não reproduzidas.
- As corridas dos problemas 01 e 02 fornecem uma causa concreta para conteúdo que parece não acompanhar a última escolha. O problema 04 e o feedback do problema 09 também podem provocar nova tentativa de clique.
- A Entrada passou na corrida controlada: sua leitura compara o item selecionado antes de substituir o conteúdo.
- Os controles visíveis examinados em nove telas passaram na verificação mecânica de nomes/rótulos. Foram testados foco inicial, Escape, retorno do foco e navegação por Tab na amostra de diálogos. Não se observou foco entrando em controles atrás do modal Novo. Um ciclo passou temporariamente pelo `BODY`, comportamento nativo do navegador, descartado como defeito do TARS.
- A navegação por toque em 390 px e os cinco fluxos amostrados no reflow equivalente a 200% passaram. Capturas iniciais que mudavam apenas a largura foram complementadas com contexto de toque real (`hasTouch`/`isMobile`).
- Na largura extrema de 320 px, observou-se **3 px de overflow** no Hoje. Registrado como observação de baixa prioridade, fora dos dez problemas priorizados. Não foi usado para afirmar quebra geral de responsividade.
- Tema claro/escuro e preferência de tema após recarregar passaram. Movimento reduzido foi exercitado. As capturas não substituem uma auditoria completa de contraste ou uso com leitor de tela.

### Avaliação técnica indicativa

A implementação apresenta um sistema visual coerente com o produto. O detector Impeccable apontou também sombras, faixa de picote e raios previstos no DESIGN.md; esses avisos estéticos não foram promovidos a defeitos. O problema principal é a integridade das atualizações de estado.

| Dimensão | Nota indicativa | Base / limite |
|---|---:|---|
| Acessibilidade | 3/4 | Rótulos e teclado na amostra; falta leitor de tela e contraste integral |
| Desempenho percebido | 3/4 | Navegação local funcional; nenhuma exceção JavaScript capturada; sem perfil completo de CPU/memória |
| Responsividade | 3/4 | Toque e reflow 200% aprovados na amostra; overflow pequeno em 320 px |
| Temas | 3/4 | Claro/escuro e persistência aprovados; contraste integral não certificado |
| Integridade da implementação | 2/4 | Corridas e divergências entre estado salvo e visível confirmadas |
| **Total** | **14/20** | Indicador da amostra técnica; não representa aprovação funcional para release |

## Triagem de falhas da própria bateria

Os JSONs preservam os resultados brutos, inclusive tentativas que falharam por preparação ou seletor. As classificações no resumo explicam por que essas tentativas não viraram defeitos do aplicativo. Exemplos:

- Rádios visualmente ocultos: a bateria inicial tentou clicar o input, em vez do rótulo. O clique no rótulo passou.
- Alguns menus tinham dois botões com o mesmo `popovertarget`: abrir e Cancelar. Seletores ambíguos foram corrigidos nos testes posteriores.
- Uma verificação incluiu `span.marcar` das linhas vazias como se fossem botões. A conferência corrigida do dia fechado passou.
- Lixeira e Biblioteca de projeto têm um link de retorno próprio; não contêm todas as guias da tela anterior. A matriz que supunha as mesmas guias foi descartada; os retornos visíveis passaram.
- O endpoint da extensão `/captura/pendentes` não é uma tela comum de navegação e exige autorização própria. A ausência de `<main>`/resposta 401 não foi tratada como defeito de UI.
- O ZIP inválido exibiu uma página de erro legível, em vez da classe `.status` que uma asserção procurava. O caminho foi conferido e aprovado.
- A falha de gerar token com cofre indisponível apareceu no alerta global; uma asserção que só procurava no contêiner do resultado foi descartada.
- Uma simulação inicial usando `CSS zoom` não representava corretamente o zoom do navegador. Foi substituída pelo viewport/escala apropriados e passou.
- Duas execuções extensas do Chromium encerraram durante a matriz. As retomadas renovaram as páginas por grupo. Não há evidência suficiente para atribuir esses encerramentos ao TARS; não foram contados como defeitos do aplicativo.

## Limites e funcionalidades que ainda precisam de aceite integrado

1. **IMAP real:** leitura/sincronização com conta, Arquivar/Apagar/Spam, MOVE/COPYUID e desfazer em servidor real. As telas e o estado sem credenciais foram examinados; não se executaram essas operações no e-mail do dono.
2. **OpenRouter real:** chave válida, sucesso/falha de provedores, tetos reais, streaming/conversa e geração real de planos, benchmark, perguntas à Biblioteca e memória automática. A aprovação local usou planos sintéticos; isso não valida a qualidade de propostas geradas pela IA.
3. **Cofre real e extensão instalada:** geração/armazenamento do token com cofre funcional, opções da extensão e capturas reais do eProtocolo/Workflow. O teste de erro do cofre foi intencional.
4. **Atualizador:** salvar o modo foi testado; consulta real de releases, download, SHA-256, instalação e reinício não foram exercitados pela UI. Não foi instalado outro binário durante a auditoria.
5. **Restauração efetiva após reiniciar:** foram testados exportação, prévia, preparação e cancelamento. A substituição do banco na abertura não foi executada nesta bateria de navegador; está coberta pelos testes Go pertinentes, com limites próprios.
6. **Plataformas:** a execução de navegador foi no Chromium/Linux. O build Windows passou, mas não equivale a usar a interface no Windows. Firefox, Safari/WebKit, dispositivo físico e painel acessado de outro PC não foram testados.
7. **Acessibilidade completa e carga:** não houve validação integral com leitor de tela, medição completa de contraste, corpus de milhares de documentos, concorrência longa ou todos os limites de tamanho de arquivo.
8. **Casos adicionais de pasta de origem:** edição/substituição/exclusão de arquivo temporário passaram. Renomear/apagar uma pasta na origem, conflitos com outro programa e todos os cenários de permissões de sistema de arquivos não foram exercitados pela UI.

Portanto, o relatório oferece uma bateria ampla e reproduções comprovadas, sem declarar cobertura absoluta de todos os estados ou aprovação das integrações ainda pendentes.

## Prioridade de correção e verificação sugerida

1. Corrigir a identidade/cancelamento dos dois carregadores e repetir os testes com respostas em ordem invertida.
2. Corrigir a submissão dos prazos e a atualização visual também em página inteira.
3. Respeitar a ordem de marcação da abertura do dia.
4. Rejeitar valores não finitos e horários impossíveis, preservando as entradas anteriores em caso de erro.
5. Explicar a inclusão no dia não realizada, o adiamento de hábitos e os campos realmente utilizados pelo editor de agenda.
6. Repetir o script de regressão e depois o aceite das integrações listadas acima. Para ajustes de UI, `$impeccable harden` e `$impeccable clarify` se aplicam; `$impeccable polish` fica como passo final, depois de corrigir o comportamento.

As correções podem ser feitas uma por vez ou em conjunto, na ordem desejada. Uma nova `$impeccable audit` após as correções permite comparar o resultado técnico.

## Verificação do repositório

- `go vet ./...`: passou.
- `go test ./...`: passou, incluindo invariantes. A tentativa inicial na sandbox falhou por restrição de sockets dos servidores de teste; a execução com sockets locais permitidos passou.
- `CGO_ENABLED=0 go build ... ./cmd/tars`: passou.
- `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ... ./cmd/tars`: passou.
- `trail check`: sem conflitos bloqueantes. A ferramenta limitou a análise aos primeiros 400 KB do diff; as correspondências não bloqueantes eram referências documentais ou regras não aplicáveis a estes arquivos.
- Binários foram gerados somente na pasta temporária de auditoria. O executável habitual do dono não foi substituído.

## Artefatos

- [Resumo estruturado e classificações](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/resumo.json)
- [Matriz de navegação e inventário inicial](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/navegacao.json)
- [Fluxos funcionais](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/fluxos.json)
- [Configurações, backup e confirmações](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/complementares.json)
- [Memória, planos, painel e concorrência](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/estados-e-confirmacoes.json)
- [Inventário final de 40 rotas](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/verificacao-final.json)
- [Abertura, troca e formatos](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/dia-e-formatos.json)
- [Página inteira e retornos corrigidos](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/ultimas-confirmacoes.json)
- [Lotes, Faxina e agendas](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/lotes-e-agendas.json)
- [Script reproduzível](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/scripts/reproduzir.cjs) e [instruções](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/scripts/README.md)
- [Resultado da execução do script](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/regressao-reproduzivel.json)
- [Trace do Playwright — somente dados fictícios](/var/home/wkoch/Projetos/TARS/docs/relatorios/ui-2026-11-16/evidencias/confirmacoes-trace.zip)

O trace pode ser aberto com `playwright show-trace <caminho-do-zip>`. Tokens CSRF foram omitidos das mensagens textuais publicadas; o trace é uma gravação da instância descartável, não da instalação real.
