# Instalar o TARS

## 1. Baixar o HTMX (uma vez, antes de compilar)

A interface usa HTMX 2.0.x vendorizado, sem CDN (§2 da spec). Baixe o arquivo
oficial e salve como `web/static/htmx.min.js`:

```
curl -sSL -o web/static/htmx.min.js https://github.com/bigskysoftware/htmx/releases/download/v2.0.8/htmx.min.js
```

Confira o sha256 (deve ser
`22283ef68cb7545914f0a88a1bdedc7256a703d1d580c1d255217d0a50d31313`):

```
sha256sum web/static/htmx.min.js
```

## 2. Compilar

```
go vet ./...
go test ./...
CGO_ENABLED=0 go build -o tars ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o tars.exe ./cmd/tars
```

## 3. Rodar

```
./tars --abrir
```

Flags:

- `--dados DIR`: pasta de dados. Padrão: `%APPDATA%\TARS` no Windows,
  `~/.config/TARS` no Linux.
- `--porta 7878`: porta local (sempre em `127.0.0.1`).
- `--abrir`: abre o navegador sozinho.

Na primeira execução o TARS cria a pasta, `tars.db`, `backups/` e `tars.log`.
Cada servidor reserva sua pasta de dados enquanto estiver aberto. Para abrir dois servidores em portas diferentes, use uma pasta de dados para cada um. Se o processo terminar de forma inesperada, o sistema operacional libera a reserva. Os comandos de avaliação da IA continuam disponíveis com o servidor em uso. Durante a restauração, eles informam que a pasta está ocupada e podem ser repetidos após a abertura.

## 4. Configurar o e-mail

1. Abra `http://127.0.0.1:7878/config`.
2. O servidor já vem fixo: `expresso.pr.gov.br:993`, TLS implícito
   (decisão do dono, `DUVIDAS.md` item 1). Preencha **usuário**
   (login do Expresso) e pastas (`INBOX`).
3. Informe a senha e salve — ela vai para o cofre do sistema
   (Gerenciador de Credenciais no Windows, Secret Service no Linux) com o
   serviço `TARS`, nunca para o banco.
4. Clique em **Testar conexão**: deve responder `INBOX: N mensagens`.

## 5. Onde ficam os dados

- Banco: `<dados>/tars.db` (SQLite, WAL).
- Backups: `<dados>/backups/tars-*.db` (1 por dia, guarda os 14
  mais novos — `backup.manter`).
- Log: `<dados>/tars.log`.

## 6. Restaurar um backup

1. Feche o TARS (Ctrl+C).
2. Copie o backup para fora da pasta, por segurança.
3. Substitua `<dados>/tars.db` pelo backup escolhido
   (renomeie o backup para `tars.db`).
4. Apague `<dados>/tars.db-wal` e `<dados>/tars.db-shm` se existirem.
5. Abra o TARS de novo.

## 7. Iniciar com o login

Windows (Agendador de Tarefas):

```
schtasks /Create /SC ONLOGON /TN TARS /TR "\"C:\TARS\tars.exe\"" /RL LIMITED
```

Linux (systemd de usuário, `~/.config/systemd/user/tars.service`):

```
[Unit]
Description=TARS

[Service]
ExecStart=%h/bin/tars
Restart=on-failure

[Install]
WantedBy=default.target
```

Ative com `systemctl --user enable --now tars`.

## 8. Instalar a extensão do navegador

A extensão **só lê** as páginas que você já abriu no eProtocolo e no
Workflow e manda o HTML das tabelas para o TARS no seu PC. Ela não clica,
não preenche nada e não executa nada nos sistemas.

Ao iniciar, o TARS instala os arquivos da extensão ao lado do executável. Com `C:\TARS\tars.exe`, a pasta é `C:\TARS\Extensão`. No Linux, o nome também é `Extensão`. A opção `--dados` escolhe o local do banco e dos backups.

1. Em **Configuração → Geral**, preencha **Seu nome**
   exatamente como aparece em "Atribuído Para" no eProtocolo e
   "Atribuído a" no Workflow. Sem isso, nenhum item de protocolo ou
   chamado é criado (o indicador mostra `configure seu nome`).
2. Em **Configuração → Fontes e extensão**, confira o caminho da pasta e clique em **Gerar novo token** na primeira configuração. Copie o token mostrado uma única vez.
3. No Chrome ou Edge, abra `chrome://extensions` (ou `edge://extensions`),
   ative o **modo do desenvolvedor** e clique em **Carregar sem
   compactação**, escolhendo a pasta **Extensão** mostrada pelo TARS.
4. Clique no ícone da extensão (ou abra a página de opções), cole o token
   e clique em **Salvar** e depois em **Testar** (deve responder `ok`).
5. Abra a tela inicial do eProtocolo e a caixa do Workflow. Em até 1
   minuto as pendências, assinaturas e chamados aparecem em Novos no TARS.
6. O indicador de frescor no topo mostra a idade da última captura de
   cada fonte (verde até `frescor.verde_h`, âmbar até `frescor.ambar_h`,
   vermelho depois ou quando há erro/divergência nas últimas 24 h).
   Passe o mouse ou dê foco ao ícone para ler o estado; clique nele para
   conferir as listas com hora, linhas e completa/parcial/divergente.

### Atualizar e diagnosticar a extensão

Após instalar uma atualização, reinicie o TARS. A nova versão atualiza os arquivos na mesma pasta **Extensão**. Na página de extensões do navegador, clique em **Recarregar** no leitor do TARS e recarregue as abas abertas do eProtocolo e do Workflow.

Se você carregava o leitor de outra pasta, aguarde o envio das capturas pendentes antes de trocar. Desative a cópia antiga, carregue a pasta **Extensão** indicada em Configuração e confira o token nas opções do novo leitor. Se o TARS avisar que não conseguiu preparar a extensão, confira a permissão de escrita na pasta do executável e reinicie.

O eProtocolo troca as listas por AJAX sem mudar o endereço. Abra **Minhas Pendências** ou pesquise o local desejado em **Protocolos no Local** e aguarde alguns segundos. A coleta tem espera limitada mesmo com mudanças contínuas no DOM. Trocar o local/filtros participa da identidade da captura.

Se uma lista não aparecer, abra as opções da extensão → **Atualizar diagnóstico** → **Copiar diagnóstico**. O diagnóstico inclui IDs conhecidos das tabelas, contagens e estados. `401` pede conferir o token. Falhas de acesso e indisponibilidade mantêm a captura na fila para nova tentativa. Em **Capturas em quarentena**, é possível tentar reenviar ou excluir uma captura recusada. Se o problema foi o relógio do navegador, ajuste-o e abra a lista de novo para coletar uma captura atual.

Listas parciais continuam parciais: percorra as páginas e confira os filtros/ano no próprio eProtocolo. O leitor nunca altera esses campos ou executa ações no sistema.

## 9. Senha de acesso

Na primeira abertura o TARS mostra "Crie sua senha" (mínimo de 8 caracteres).
Depois disso todas as telas pedem a senha. Trocar: **Configuração → Acesso e
painel → Sua senha**. Esqueceu? O procedimento local de redefinição usa as chaves
`acesso.*` do `tars.db` com o TARS fechado. A restauração de um backup ZIP pela
interface também pede uma nova senha. Backups automáticos `.db` preservam a
senha que estava em uso quando foram criados.

## 10. Painel de desempenho para a chefe

Uma página só de leitura, **sem senha**, para quem estiver na mesma rede. Fica
ligada por padrão em `http://<nome do PC>:7879`; o endereço exato aparece em
**Configuração → Acesso e painel**. A conexão é sem criptografia (HTTP), então
use só na rede interna. Para outros PCs alcançarem a porta no Windows, rode uma
vez no PowerShell como administrador:

```
New-NetFirewallRule -DisplayName "TARS painel" -Direction Inbound -Protocol TCP -LocalPort 7879 -Action Allow -Profile Domain,Private -RemoteAddress LocalSubnet
```

Para desligar, desmarque **Painel ligado**. Para mostrar só o PC local, troque o
endereço de rede para `127.0.0.1`.

## 11. Atualização automática

O TARS consulta `api.github.com/repos/wkoch/TARS/releases/latest` a cada 6 horas
(nada seu vai junto). Em **Configuração → Atualização** você escolhe entre
instalar sozinho, só avisar ou não verificar. A troca só acontece se o SHA-256 do
arquivo baixado bater com o publicado na release. O TARS prepara uma reserva do
executável atual com o sufixo `.antigo` e então substitui o arquivo usado pelo
atalho. Reinicie o TARS para usar a nova versão. Se o sistema impedir a troca
em uso, o executável atual continua disponível. A abertura bem-sucedida remove a reserva.

Para publicar uma release que se atualiza:

```
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-X tars/internal/atualizacao.Versao=vX.Y.Z" -o tars-linux ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-X tars/internal/atualizacao.Versao=vX.Y.Z" -o tars-windows.exe ./cmd/tars
```

Anexe `tars-linux` e `tars-windows.exe` à release (o GitHub calcula o SHA-256).

A v0.6.7 corrige os problemas da auditoria de uso e a atualização concorrente do
prazo na página inteira do item. Não acrescenta migração ao banco. Para trocar
manualmente, feche o TARS, substitua o executável e abra novamente; dados e
credenciais permanecem nos seus locais habituais. Notas em
[release-v0.6.7.md](release-v0.6.7.md).

A v0.10.0 amplia as consultas e as ações do chat. A atualização a partir da v0.9.0 dispensa migração. Veja [as notas da v0.10.0](release-v0.10.0.md).

A v0.9.0 prioriza e-mails diretos recentes (notas em [release-v0.9.0.md](release-v0.9.0.md)); há uma migração de banco automática, sem perda de dados. A v0.8.0 traz a seleção em massa nas telas com lista (notas em [release-v0.8.0.md](release-v0.8.0.md)). Não há migração de banco. A v0.7.1 renova a tela de opções do leitor (notas em [release-v0.7.1.md](release-v0.7.1.md)). Não há migração de banco; a v0.7.0 trouxe a justificativa do fechamento em botões e os ícones por tipo ([release-v0.7.0.md](release-v0.7.0.md)).

## 12. Lixeira do Expresso (opcional)

Desligada por padrão. Em **Configuração → E-mail → Lixeira do Expresso**:

1. Clique em **Testar a lixeira**. O TARS conecta, confere se o servidor oferece o comando `MOVE` e descobre qual é a pasta de lixeira. **Não move nada.** Se o servidor não indicar a lixeira, informe o nome da pasta e teste de novo.
2. Ative **Permitir arquivar, mover para a lixeira e spam após meu clique** e salve.
3. Na **Triagem**, a aba **Lixeira proposta** lista o que a IA acha descartável. Marque e clique em **Mover para a lixeira**. Um prompt curto informa a quantidade de mensagens; confirme para mover e atualizar a própria lista. Não há uma segunda tela de revisão. A mesma ação está disponível para os itens marcados na lista da Triagem.

A aba **Lixeira proposta** permite consultar recomendações mesmo com a movimentação desligada. Clique em **Sincronizar e analisar** para ler novamente as pastas de e-mail configuradas e procurar mensagens ausentes no período de leitura. Para incluir e-mails mais antigos, aumente os dias de leitura em **Configuração → E-mail** e use o botão novamente.

Com a IA ligada e o Jev configurado para a triagem, cada clique avalia até 30 conversas dentro dos tetos de gasto. As novas ou alteradas têm prioridade, inclusive as já triadas. A tela informa o progresso, quantas foram analisadas e quantas aguardam outro clique. Quando todas já passaram pela análise manual, outro clique reavalia as que estão há mais tempo sem revisão. O envio de mensagens à lixeira exige selecionar e confirmar o lote.

Se o servidor não identificar automaticamente a lixeira, o TARS usa `INBOX/Lixeira` como padrão, conferindo que essa pasta existe. Para outra pasta, informe seu nome em **Configuração → E-mail**, salve com a permissão desligada e teste antes de liberar.

O TARS só move, nunca apaga: o e-mail fica na lixeira do Expresso e pode ser recuperado lá. No máximo 50 mensagens por vez. Se a numeração da caixa (UIDVALIDITY) mudou desde a última sincronização, o lote daquela pasta é recusado: sincronize e tente de novo.

## 13. IA (opcional)

A IA usa o OpenRouter, só por provedores de **retenção zero**, com CPF, CNPJ, e-mail e telefone mascarados antes de sair do PC. Ela só propõe; nada muda sem o seu clique (exceto a urgência sugerida, que entra no score).

1. Crie uma chave em openrouter.ai/keys, **com limite de crédito** (comece com US$ 5).
2. Em **Configuração → IA**: cole a chave (vai para o cofre do sistema, nunca para o banco), confira a lista de modelos aprovados (edite quando saírem versões novas), escolha o **modelo da triagem** (`~typesafe/jev-latest`, o Jev) e o **modelo forte** (para planos e prompts; veja `docs/benchmark-ia-2026-11-14.md`), defina os **tetos** de gasto por dia e por mês e clique em **Testar**.
3. Depois do teste, marque **IA ligada**. O custo do dia e do mês aparece no rodapé de todas as telas; se um modelo falhar, uma faixa avisa em todas as telas (o TARS não troca de modelo sozinho, a menos que você configure um modelo de reserva).
4. Use: a triagem sugere urgência, providência, projeto e "descartável" nos itens novos (**Triagem**); **IA → Pedir ao TARS** monta planos que você aprova; **IA → Prompts agendados** roda textos seus numa recorrência e devolve notas; **IA → Benchmark** compara modelos com casos inventados.

Nada disso funciona sem a chave, e com a IA desligada o TARS é o mesmo de antes.

## 14. Estabilização de 14/11/2026

- Ao iniciar, a migração `0011` cria o controle de ordem das capturas. Capturas
  atrasadas são ignoradas por lista/escopo e por chamado, sem recuar o estado.
  A primeira captura aplicada depois da migração estabelece essa referência;
  bancos antigos não guardavam esse horário por escopo.
- A confirmação da lixeira é vinculada às mensagens revisadas. Se uma mensagem
  chegar, sair ou mudar de numeração, revise e confirme de novo. Reiniciar o TARS
  também exige uma nova confirmação.
- Planos aprovados não são repetidos por dois cliques ou requisições simultâneas.
  Uma execução interrompida aparece como falha ao reiniciar: confira o resultado
  antes de propor outra ação. Planos com mais de sete dias não são executados.
- O mascaramento da IA é obrigatório. Se o gasto não puder ser somado ou registrado,
  a IA desliga e a tela avisa. Confira o uso no OpenRouter, resolva a falha do banco,
  reinicie e só então ligue novamente. Reiniciar sozinho não liga a IA.
- No Linux, a pasta de dados e backups fica privada (0700), e banco, log e novos
  backups usam 0600. No Windows, continuam valendo as permissões da pasta do usuário.
- A extensão guarda a fila antes do envio. Capturas recusadas podem ser tratadas
  nas opções do leitor. Recarregue a extensão para usar o código atualizado.

Verificações adicionais para desenvolvimento:

```
node --test extensao/servico_test.cjs
go test -race ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
```

Node é necessário somente para os testes JavaScript; o produto continua sem npm
ou build de frontend. O workflow em `.github/workflows/verificar.yml` executa os
comandos obrigatórios em Linux e Windows, além dos testes da extensão e da análise
de vulnerabilidades. A execução remota depende de publicar a alteração no GitHub.

## 15. Biblioteca e PDF

A biblioteca fica em **Biblioteca**. Aceita Markdown, texto, HTML, DOCX, CSV e
PDF (até 50 MB). Você pode colar o texto de um PDF sem instalar conversor.
Cada envio diferente vira uma versão; os arquivos anteriores continuam disponíveis.

Para converter PDF, instale o Poppler:

- Linux: instale `poppler-utils` pelo gerenciador de pacotes da distribuição.
  O executável `pdftotext` precisa estar no PATH; alternativamente informe seu
  caminho em **Configuração → Biblioteca**.
- Windows: obtenha uma distribuição do Poppler para Windows aprovada para seu
  ambiente e extraia a pasta completa, incluindo as DLLs. Em **Configuração →
  Biblioteca**, informe o caminho completo de `pdftotext.exe`. Não informe uma
  linha de comando nem acrescente argumentos.

O TARS chama somente `pdftotext -layout -enc UTF-8 <arquivo> -`, sem shell, com
limite de 60 segundos. Um PDF digitalizado sem texto entra com aviso; não há OCR.
O conteúdo original e o Markdown ficam em
`<dados>/biblioteca/<documento>/<versão>/`.

O backup agora inclui `backups/biblioteca-AAAAMMDD/`, mantendo só a cópia mais
recente dessa pasta. Para restaurar a biblioteca, com o TARS fechado, restaure
**o banco do mesmo backup** e copie essa pasta para `<dados>/biblioteca/`.
Se você precisar conservar backups antigos completos, copie também a pasta da
biblioteca para outro local antes que o próximo backup a substitua.

## 16. Avaliar a IA sem aplicar sugestões

As avaliações são manuais, usam a chave do cofre e respeitam os tetos. Elas têm
custo no OpenRouter; os testes automáticos usam apenas transportes falsos.

```sh
tars --dados /caminho/dos/dados --avaliar '~typesafe/jev-latest' --limite 50
tars ia-benchmark --dados /caminho/dos/dados --modelos '~typesafe/jev-latest,~anthropic/claude-sonnet-latest'
```

`--avaliar` usa as correções com contexto salvo no banco. Sugestões anteriores à
migração `0026` não têm esse contexto e são omitidas. `ia-benchmark` mede triagem,
calibração do Jev, datas com citação e propostas de plano nos modelos de texto,
além das correções disponíveis. Salva o relatório Markdown na pasta de dados;
também há resultados em **IA → Benchmark**. Nenhuma avaliação executa propostas
nem troca o modelo escolhido.

## 17. Recuperar uma operação de lixeira interrompida

O TARS registra a intenção antes do MOVE. Se o servidor confirmar, mas a escrita
local falhar, a tela **Triagem → Lixeira proposta** tenta completar apenas o
banco, sem repetir MOVE. Falhas de persistência são exibidas.

Se a conexão cair antes de confirmar o resultado, o próximo lote fica bloqueado.
Confira as mensagens no Expresso e use a conferência da tela para informar que
todas foram movidas ou que nenhuma foi movida. Se o resultado for parcial ou
você não tiver certeza, mantenha a operação pendente e confira mensagem por
mensagem. Nunca confirme um resultado que não verificou.

## 18. Revisar a Triagem de um item por vez

O primeiro item vem aberto com resumo salvo (ou uma prévia local) e a mensagem.
Clique no título de outra linha para abrir sua leitura. A prévia não chama a IA,
não marca como lido e não altera a fonte.

Com as ações de e-mail liberadas em **Configuração → E-mail**:

- **Arquivar** marca como lido e move para `INBOX/Arquivo Geral`, conforme a
  escolha do dono. Outras flags são preservadas.
- **Apagar** move para a Lixeira do Expresso; a mensagem pode ser recuperada lá.
- **Spam** move para `INBOX/Spam`.

Os botões têm ícones e rótulos. O clique aprova a ação sobre as mensagens da
conversa mostradas na prévia; não abre uma tela repetida nem outro diálogo na
revisão individual. O item sai da lista após o sucesso e o próximo abre, mantendo
os filtros. Erro mantém o item e explica o resultado.

As pastas de arquivo/spam podem ser alteradas na configuração. Itens que estão no
foco do dia exigem resolver ou trocar a escolha antes de mover. A seleção em lote
da Lixeira continua com um prompt curto e o limite de 50 mensagens.

Se a leitura for marcada, mas a movimentação não for confirmada, confira o Expresso
e a operação pendente em **Lixeira proposta** antes de repetir. A reconciliação só
completa o registro local; não repete STORE nem MOVE automaticamente.

## Biblioteca de um projeto

No cabeçalho do projeto, abra **Biblioteca do projeto**. **Pasta do projeto** permite conectar um caminho completo neste PC. Salvar a conexão ou abrir a biblioteca não varre arquivos. **Atualizar RAG** importa e atualiza as cópias imediatamente; perguntas e prompts do projeto conferem a origem antes de usar seus trechos, no máximo uma vez por hora. Não há varredura periódica nem chamada à IA durante essa atualização.

Biblioteca principal e cada projeto têm arquivos e buscas separados. Pastas ficam na lateral; documentos abrem em painel com edição e histórico. Em **Novo documento** ou **Nova pasta**, escolha guardar somente no TARS ou criar na pasta conectada.

Para alterar uma origem, abra a cópia → **Editar ou apagar na origem**. Cada edição, substituição, exclusão ou renomeação exige autorização expressa para aquela operação. O TARS confere novamente a identidade antes da escrita e preserva a versão anterior. Pastas só podem ser apagadas vazias. PDF/DOCX são substituídos por arquivo do mesmo formato. A IA nunca escreve na origem.

Um backup mantém as cópias, versões e vínculos, mas pausa o acesso externo na cópia exportada. No PC de destino, confira o caminho e ative a pasta novamente.
