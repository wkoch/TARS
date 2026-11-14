# Transferência, backup manual e demonstração

Complemento da v0.5 solicitado pelo dono em 14/11/2026. Sem dependência nova.

## Decisões confirmadas

- A importação restaura e substitui a instalação; não mescla registros.
- Antes de aplicar, cria uma cópia de segurança dos dados atuais.
- A instalação restaurada pede uma nova senha de entrada. Senhas de e-mail,
  chave da IA e token da extensão continuam no cofre, fora do arquivo.
- A demonstração usa o mesmo formato importável, com 45 dias fictícios e todas
  as áreas populadas. Não é aplicada automaticamente aos dados do dono.
- A interface mantém a Folhinha, usa Phosphor Duotone local e switches acessíveis
  para opções de ligado/desligado. Escolhas de itens continuam checkboxes.

## Arquivo

ZIP com `manifesto.json`, snapshot SQLite `tars.db` e os arquivos das versões da
`biblioteca/`. O manifesto identifica formato, versão, criação, versão do TARS,
quantidades, tamanhos e SHA-256 de cada arquivo. Não inclui logs, executáveis,
backups anteriores nem arquivos de sessão. O snapshot não leva `acesso.*`.
Os eventos são copiados integralmente: nenhuma edição do histórico.

A exportação usa `VACUUM INTO`, sob a trava da biblioteca, para casar banco e
arquivos. Pode ser baixada ou guardada na pasta local de backups pela tela Dados.

## Importação

A tela Dados recebe o ZIP e mostra a prévia com data e quantidades. O usuário
confirma a substituição; a restauração fica preparada para a próxima abertura.
Reiniciar fecha as conexões SQLite, inclusive a do painel, antes da troca; isso
é necessário no Windows. Até reiniciar, os dados atuais continuam em uso.

A leitura confere caminhos, duplicatas, CRC, hashes, tamanho e integridade SQLite,
chaves estrangeiras, migrações conhecidas e esquema idêntico ao produzido pelas
migrações do TARS. Nunca executa SQL vindo do arquivo. Arquivos mais novos que o
programa são recusados. Restauração interrompida tem registro em disco e rollback.
A cópia de segurança é feita na abertura, antes de substituir os dados, incluindo
alterações que ocorreram depois da confirmação. O dono pode cancelar a pendência.

## Aceite

Exportar/importar preserva registros, histórico e arquivos. Uma instalação nova
pede senha nova. ZIP inválido ou falha antes da aplicação não altera os dados.
Reinício durante a troca recupera a instalação anterior. O pacote fictício abre
Hoje, Triagem, Projetos, Faxina, Biblioteca, IA, Prompts, Benchmark e painel com
dados coerentes. Integrações da demonstração ficam desligadas. Passam vet,
testes/invariantes e builds Linux/Windows sem CGO.
