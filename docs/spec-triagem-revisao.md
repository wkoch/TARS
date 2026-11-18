# Triagem com revisão sequencial — 14/11/2026

Pedido e autorização explícitos do dono: primeiro item expandido, resumo e leitura
na própria lista, botões com ícones e avanço ao próximo após uma ação concluída.
O mundo Folhinha e os ícones Phosphor Duotone locais continuam valendo.

## Ações de e-mail

O dono escolheu `INBOX/Arquivo Geral` para Arquivar e autorizou ampliar a regra 2
para essas ações, exclusivamente após clique:

- Arquivar: acrescentar a flag `\Seen`, sem substituir outras flags, e mover para
  `INBOX/Arquivo Geral`. Ao completar, concluir o item no TARS.
- Apagar: mover para a Lixeira já configurada, permitindo recuperar no Expresso.
- Spam: mover para `INBOX/Spam`. Não prometer treinamento do filtro do servidor.
- Lixeira e spam descartam o item local após o MOVE confirmado.

Pastas de arquivo e spam podem ser configuradas; na ausência de configuração,
usam os caminhos acima, validados com LIST. Não escolher outra pasta só porque
o servidor anuncia um atributo especial diferente da escolha do dono.

A liberação de ações de e-mail em Configuração continua desligada por padrão.
A permissão existente de lixeira passa a cobrir a organização de e-mail; a tela
explicita as três ações. Cada ação exige clique e lote assinado para sua finalidade.
A prévia, por si só, não marca como lido nem move mensagem e não chama a IA.

Só arquivar pode usar STORE: UID set fixo, +FLAGS.SILENT, somente Seen. MOVE
continua na conexão própria do lote. A sincronização permanece EXAMINE/PEEK.
Não adicionar COPY, EXPUNGE, flag Deleted, envio ou outras escritas.

## Sincronizar as recomendações de lixeira

Na Lixeira proposta, o botão **Sincronizar e analisar** consulta as pastas do Expresso em modo de leitura, inclusive lacunas no período configurado. Depois, avalia o descarte de até 30 conversas por clique. A ação está disponível com a movimentação desligada e com a triagem automática pausada. As chamadas exigem IA ligada, modelo de decisões aprovado e saldo nos tetos habituais.

A ordem privilegia conversas novas ou alteradas. Uma rodada posterior pode reavaliar as mais antigas. A análise usa até três mensagens da conversa nas pastas sincronizadas e exclui mensagens removidas ou ignoradas e sugestões recusadas pelo dono. O resultado alimenta a lista e a contagem de propostas. Projeto, prazo e providência seguem a triagem existente. A página acompanha uma única rodada por vez e o usuário confirma a movimentação em separado.

## Segurança e resultados

A assinatura fixa ação, item e identidades das mensagens antes do clique. O
executor confere o lote e UIDVALIDITY, limita a 50 mensagens e recusa itens no
foco do dia até que a escolha seja resolvida. Uma conversa pode conter várias
mensagens; a interface informa essa abrangência.

O diário existente recebe ação e confirmação da marcação como lido. A intenção
é gravada antes de efeitos externos. Falha ou interrupção não repete escrita
automaticamente. Reconciliação conclui apenas o registro local de operações
confirmadas, respeitando a ação original. Se a marcação como lido suceder e o MOVE
falhar, manter o item na Triagem e informar o resultado incompleto.

Só remover a linha após o resultado confirmado; abrir o próximo item da ordem
filtrada. Em erro ou resultado incerto, manter o item e mostrar o recado na lista.
Eventos são só inseridos. Nunca editar o histórico para simular sucesso.

## Interface

Primeiro item aberto no carregamento; um único item expandido por vez. Resumo
salvo da IA, quando disponível, ou resumo/prévia de texto local identificado.
Conteúdo de e-mail sempre escapado em pre. Abrir outra linha carrega sua prévia
sem navegar para outra tela. Preservar busca, filtros, seleção em lote, paginação,
projetos e sugestões. O foco visual da revisão não altera o foco do dia.

Os botões de e-mail só aparecem para itens ligados a mensagens. Outros tipos
mantêm as ações de estado existentes. Ícones acompanham rótulos e nomes acessíveis.
Arquivar/apagar/spam na revisão individual são aprovados pelo clique no botão;
o lote da Lixeira mantém seu prompt único com contagem.

## Aceite

Testar ordem de STORE/MOVE, flags preservadas, destino exato, ausência de escrita
na leitura, lote alterado, falhas parciais, reconciliação e bloqueio do foco do dia.
Conferir resumo, primeiro aberto, avanço, teclado, filtros e mobile. Passam vet,
testes/invariantes e builds Linux/Windows sem CGO. Sem dependência nova.
