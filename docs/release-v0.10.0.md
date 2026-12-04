# TARS v0.10.0

O chat consulta o histórico, cruza dados de chamados, protocolos e projetos e propõe mudanças para você aprovar.

## O que mudou

- **Buscas e contagens.** Combine filtros de tipo, período, prazo, estado, projeto, setor e campos da fonte. As buscas retornam a contagem exata e oferecem páginas de até 20 itens.
- **Histórico e detalhes.** Pergunte quando uma atividade foi concluída, em que unidade está um protocolo ou o que falta em um projeto. O chat consulta os dados registrados no TARS.
- **E-mails e folha do dia.** O chat pode ler trechos dos e-mails sincronizados, explicar a prioridade e propor itens para a folha. Também pode destacar sugestões na tela Abrir o dia para você escolher.
- **Projetos e tarefas.** Cole uma lista para o chat localizar os projetos existentes e propor criar os que faltam, com suas tarefas. Também é possível propor reordenar tarefas, mudar a cor de um projeto ou alterar o vínculo de um item.
- **Atualizador.** Se o GitHub recusar a consulta à release, o TARS informa que a verificação falhou.

As mudanças nas atividades exigem sua aprovação. Cada plano comporta até 40 ações.

## Como atualizar

A atualização a partir da v0.9.0 dispensa migração de banco. Com uma sessão autorizada no GitHub, baixe o executável da sua plataforma, confira o SHA-256 e substitua o arquivo após fechar o TARS.

- `tars-linux` para Linux amd64.
- `tars-windows.exe` para Windows amd64.
- `SHA256SUMS` e arquivos `.sha256` para conferir os downloads.
