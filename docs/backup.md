# Backup, transferência e demonstração

Na versão com transferência, abra **Configuração → Dados**.

## Guardar seus dados

- **Exportar backup** baixa um ZIP para você guardar onde preferir.
- **Guardar neste PC** cria o mesmo ZIP na pasta `backups` dos dados do TARS.

A cópia só aparece para download quando a gravação termina. Se já houver um arquivo com o nome de destino, o TARS preserva essa cópia.
  A tela lista essas cópias e permite baixá-las.

O pacote inclui itens, projetos, e-mails, foco e justificativas, eventos,
configurações, histórico de IA, prompts e todos os arquivos e versões da
Biblioteca. O banco é uma cópia consistente, mesmo com o TARS em uso.

Senhas do cofre e material de autenticação do TARS não entram no arquivo.
O conteúdo do backup é privado: guarde-o como guardaria seus documentos de trabalho.
O ZIP não é criptografado.

O backup diário preserva a senha local e exige um novo login se for restaurado.
O arquivo `.db` passa a aparecer na pasta de backups após a cópia da Biblioteca,
com a retenção configurada para as cópias diárias.
As cópias manuais em ZIP e as anteriores a uma restauração não são podadas pela
retenção diária. Os antigos arquivos `.db` diários não são pacotes de transferência.

## Restaurar ou mudar de instalação

1. Na instalação de destino, abra **Configuração → Dados**.
2. Em **Trazer um backup**, escolha o ZIP e clique em **Conferir backup**.
3. Confira a data e as quantidades. Marque a confirmação de substituição e
   clique em **Preparar restauração**.
4. Feche o processo do TARS (fechar só a aba do navegador não basta) e abra-o novamente.
5. Crie uma **nova senha do TARS**. Em outro computador, cadastre as credenciais
   de e-mail e IA no cofre e gere um novo token para a extensão.

**Descartar prévia** libera imediatamente a cópia extraída e preserva o ZIP original. Se fechar a aba, você ainda pode reabrir o link enquanto a sessão estiver válida, inclusive após reiniciar o TARS. Na abertura e na virada do dia, o TARS libera o espaço das prévias de sessões vencidas ou revogadas. Para prévias de versões anteriores, usa os 30 dias de validade da sessão contados da conclusão da prévia. Uma restauração já confirmada é preservada até ser aplicada ou cancelada.

A importação substitui os dados; não mistura duas instalações. Até o reinício,
os dados atuais continuam em uso e a restauração pode ser cancelada pela tela.
Na abertura seguinte, o TARS cria `backups/antes-da-importacao-*.zip` com o estado
mais recente da instalação, antes de trocar banco e Biblioteca. Esse ZIP também
pode ser importado para voltar ao estado anterior.

ZIP inválido, caminhos indevidos, arquivos ausentes/adulterados e esquema SQLite
incompatível são recusados antes da confirmação. Se a troca for interrompida,
o diário de restauração recupera os dados anteriores na próxima abertura; uma
nova confirmação será necessária. Se a aplicação falhar, mantenha a pasta de
dados e o backup prévio para recuperação.

## Explorar com dados fictícios

O arquivo **`dist/tars-demonstracao-45-dias.zip`** é um backup importável igual
àqueles gerados pela tela. Simula 45 dias corridos, com 33 dias de foco na amostra
terminada em 14/11/2026, 291 itens, 8 projetos, 23 mensagens, 8 documentos e 12
versões, 4 prompts, sugestões/correções, planos, custos e benchmark simulados.
Todos os nomes, mensagens, protocolos e resultados são inventados.

Importe em uma instalação separada para explorar sem substituir seu trabalho:

```sh
./tars --dados ./dados-demonstracao --porta 7888
```

No Windows, use `tars.exe --dados .\dados-demonstracao --porta 7888`.
Crie a senha inicial, importe o ZIP pela tela Dados, encerre e abra o mesmo
comando. A restauração pedirá outra senha, como em qualquer transferência.

Explore Hoje, Triagem, Projetos, Faxina e Biblioteca. Os históricos da IA ficam
em `/ia`, `/ia/plano`, `/ia/prompts` e `/ia/benchmark`. IA, e-mail, atualizador e
painel ficam desligados na demonstração; os resultados são fictícios, sem chamadas
pagas. Para ver o painel, ligue-o em **Configuração → Acesso e painel**, preferindo
`127.0.0.1` enquanto experimenta.

Para gerar uma amostra com datas atuais, a ferramenta de desenvolvimento é:

```sh
go run ./cmd/tars-demo -saida ./tars-demonstracao.zip
# Ou fixe o último dia:
go run ./cmd/tars-demo -data 2026-11-14 -saida ./tars-demonstracao.zip
```

Ela usa uma pasta temporária, não acessa a rede nem o cofre e recusa sobrescrever
um ZIP existente. O diretório `dist` é local e não entra no Git; a ferramenta
permite reproduzir o pacote.

## Ícones

A interface incorpora SVGs Phosphor Duotone do projeto Phosphor Icons, sob MIT,
sem CDN nem dependência de frontend. A revisão de origem está registrada no
sprite `web/static/icones.svg`; a licença acompanha `web/static/phosphor-LICENSE.txt`.
