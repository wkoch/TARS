# TARS v0.9.0

## Atualizar da v0.8.0

Há uma migração de banco automática (`0055`): uma coluna nova em `item`, sem
perda de dados. Reinicie o TARS depois de atualizar. Nada do que já funcionava
deixa de funcionar: sem a pasta de enviados configurada, o TARS só passa a
reconhecer e-mails com seu endereço no Para ou que citam seu nome.

## O que mudou

- **E-mails diretos primeiro.** E-mails dos últimos 5 dias que foram enviados a
  você (seu endereço no Para, Cc não conta), que citam o seu nome ou que
  respondem a um e-mail seu passam à frente de tudo na Entrada (Novos e Fila) e
  no Abrir o dia, do dia mais novo ao mais antigo (hoje, ontem...). No mesmo dia
  vale o score de sempre.
- **Configuração, Caixa de e-mail:** dois campos novos, pasta de enviados e
  seus endereços de e-mail (opcionais). A pasta de enviados é lida em modo
  somente leitura, só para reconhecer respostas a e-mails seus; nada vira item.
  Salvar a configuração recalcula a prioridade.

## Limites conhecidos

- Os hábitos aprendidos e a métrica "prioridade certa" ainda comparam só o
  score, sem olhar a prioridade direta.
- A janela de 5 dias é a chave `prioridade.direta_dias`, sem campo na tela.

## Arquivos da release

- `tars-windows.exe` para Windows amd64.
- `tars-linux` para Linux amd64.
- `SHA256SUMS` e arquivos `.sha256` para conferir os downloads.
