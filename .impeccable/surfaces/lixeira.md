# Lixeira — mover a seleção na própria lista

Modo: Operate. Refinamento local do fluxo existente, preservando a Folhinha.

**THESIS** — Selecionar e mover e-mails com um único aceite curto. A lista já contém as informações para decidir; não repeti-las em outra tela.

**OWN-WORLD** — Extensão da Folhinha existente, sem novos tokens, ícones ou animações. Botão de tinta com verbo explícito e recado no padrão de status do produto.

**STORY** — Marcar e-mails → Mover para a lixeira → confirmar a quantidade de mensagens no prompt nativo → atualizar a mesma lista com o resultado. Cancelar preserva a seleção. A Triagem usa o mesmo fluxo.

**FIRST VIEWPORT** — Assunto, remetente, data e motivo permanecem na tabela. A ação se chama Mover para a lixeira. Mensagens e itens são contados separadamente, pois uma conversa pode conter várias mensagens.

**FORM** — Confirmação nativa acessível, foco do navegador, seleção bloqueada enquanto confere/executa, botão com estado de andamento e sem duplo envio. Erros ficam na lista. A assinatura fixa as identidades antes do aceite; mensagem nova exige novo aceite.

**FINISH** — Conferir desktop1440 e mobile390, cancelar, seleção vazia, conversa com duas mensagens, clique duplo, erro de rede/servidor, retorno à mesma URL e feedback após atualizar. Sem novas telas de revisão nem movimentação real nos testes.

Verificação final: desktop1440/mobile390, seleção vazia, cancelamento com seleção preservada, confirmação de duas mensagens em uma conversa, erro inline, alteração do lote recusada, clique duplo com uma execução e ação manual da Triagem. Nenhuma navegação para confirmar/mover e nenhum erro JavaScript. Rolagem horizontal fica dentro da tabela no celular. O sistema visual compartilhado permanece inalterado.
