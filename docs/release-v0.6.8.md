# TARS v0.6.8

## Atualizar da v0.6.7

Na primeira abertura, o TARS acrescenta ao banco o registro das análises de
lixeira. Entre com a senha que já usava. A pasta **Extensão**, ao lado do
executável, recebe o leitor 0.2.2. O caminho aparece em **Configuração →
Fontes e extensão**. Carregue essa pasta no navegador na primeira vez. Nas
próximas atualizações, reinicie o TARS e clique em **Recarregar** no leitor.
Se usava outra pasta, deixe a fila de capturas terminar antes de trocar.

## O que mudou

- **Acesso.** Sair encerra a sessão no servidor. As páginas privadas deixam de
  alimentar o histórico local do HTMX. Uploads têm limites antes da leitura e
  prazo de transferência compatível com pacotes de backup.
- **Projetos e dia.** Concluir um projeto grava também os campos editados no
  mesmo envio. É possível limpar descrição e prazo. Fechar a mesma folha de
  novo mantém a hora original e um único evento de fechamento.
- **Dados.** A Biblioteca recupera exclusões interrompidas ao iniciar. O backup
  automático só publica a cópia do banco depois de concluir a cópia da
  Biblioteca. A memória da IA registra lembranças e o avanço da extração juntos.
- **Capturas.** O TARS avisa quando o relógio da captura está mais de cinco
  minutos adiantado. Uma captura válida pode recuperar uma lista com data
  futura gravada por versões anteriores. O leitor separa capturas recusadas
  para revisão e conserva as demais para retentativa.
- **Assistente.** O botão **Arquivo** abre o seletor por teclado. Os limites
  de justificativas e do campo **Pronto quando** contam pontos de código Unicode.
- **Lixeira proposta.** **Sincronizar e analisar** verifica a caixa do Expresso e avalia até 30 conversas por clique, inclusive itens já triados. A movimentação depende de seleção e confirmação.
- **Sincronização e atualização.** O IMAP limita a leitura de corpos de e-mail
  e verifica o resultado do FETCH. O atualizador limpa o estado anterior quando
  a release muda.

## Arquivos da release

- `tars-windows.exe` para Windows amd64.
- `tars-linux` para Linux amd64.
- `SHA256SUMS` e arquivos `.sha256` para conferir os downloads.
