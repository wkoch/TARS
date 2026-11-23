# TARS v0.8.0

## Atualizar da v0.7.1

Não há migração de banco nem mudança de configuração. Reinicie o TARS depois de
atualizar. Nada do que já funcionava deixa de funcionar.

## O que mudou

- **Seleção em massa.** As telas com lista ganharam checkbox por linha, "marcar
  todos" e uma barra de ações que aparece quando há algo marcado. Cada ação usa
  a mesma regra do item avulso.
  - **Fila:** concluir, descartar (com confirmação) e ligar a projeto.
  - **Delegados:** voltar para mim, cobrar com as datas de sempre e concluir.
  - **Projeto, itens ligados:** tirar do projeto e concluir.
  - **Focar:** marcar como feitas e desmarcar.
  - **Biblioteca:** arquivar, desarquivar e mover para pasta. Apagar continua
    documento por documento, com confirmação.
  - **Prompts agendados:** ativar, pausar e apagar (com confirmação).
  - **Fechamento:** marcar como feitas, ou não feitas com um motivo.
  - **Memória, lembranças:** arquivar, reativar e apagar (com confirmação).
- **Entrada e Lixeira** seguem como estavam; a barra delas não mudou.

## Limites conhecidos

- "Marcar todos" marca só as linhas já carregadas na tela. Quando a lista tem
  mais páginas, use "Mostrar mais" antes.
- Projetos, Planos de IA e Faxina continuam sem seleção em lote.

## Arquivos da release

- `tars-windows.exe` para Windows amd64.
- `tars-linux` para Linux amd64.
- `SHA256SUMS` e arquivos `.sha256` para conferir os downloads.
