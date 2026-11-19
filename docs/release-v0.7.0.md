# TARS v0.7.0

A v0.6.9 foi publicada com a tag no commit errado; esta versão a substitui.

## Atualizar da v0.6.8 ou v0.6.9

Não há migração de banco. Reinicie o TARS e entre com a senha de sempre.

## O que mudou

- **Fechar o dia.** Para justificar uma linha não feita, cada categoria volta a
  ser um botão: um clique registra o motivo. O detalhe opcional, que só você
  vê, fica abaixo dos botões. Preencha-o antes de clicar na categoria.
- **Ícones por tipo.** E-mail, chamado, protocolo, assinatura, reunião, tarefa
  e nota têm ícone ao lado do nome, na folha do Hoje, no fechamento, no modo de
  trabalho, na Entrada, na Fila, no item, no projeto, ao abrir o dia, nas
  seleções em lote e na paleta de busca.
- **Desenvolvimento.** `make run` sobe o TARS com dados de teste em
  `.dados-teste/`; `make check` roda vet, testes e builds.

## Arquivos da release

- `tars-windows.exe` para Windows amd64.
- `tars-linux` para Linux amd64.
- `SHA256SUMS` e arquivos `.sha256` para conferir os downloads.
