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
- Backups: `<dados>/backups/tars-AAAAMMDD-HH.db` (1 por dia, guarda os 14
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

## 8. Instalar a extensão do navegador (v0.2)

A extensão **só lê** as páginas que você já abriu no eProtocolo e no
Workflow e manda o HTML das tabelas para o TARS no seu PC. Ela não clica,
não preenche nada e não executa nada nos sistemas.

1. Em **Configuração → Extensão**, preencha **Seu nome nos sistemas**
   exatamente como aparece em "Atribuído Para" no eProtocolo e
   "Atribuído a" no Workflow. Sem isso, nenhum item de protocolo ou
   chamado é criado (o indicador mostra `configure seu nome`).
2. Clique em **Gerar token** e copie o token mostrado uma única vez.
3. No Chrome ou Edge, abra `chrome://extensions` (ou `edge://extensions`),
   ative o **modo do desenvolvedor** e clique em **Carregar sem
   compactação**, escolhendo a pasta `extensao/` do repositório.
4. Clique no ícone da extensão (ou abra a página de opções), cole o token
   e clique em **Salvar** e depois em **Testar** (deve responder `ok`).
5. Abra a tela inicial do eProtocolo e a caixa do Workflow. Em até 1
   minuto as pendências, assinaturas e chamados aparecem em Novos no TARS.
6. O indicador de frescor no topo mostra a idade da última captura de
   cada fonte (verde até `frescor.verde_h`, âmbar até `frescor.ambar_h`,
   vermelho depois; `!` quando há erro ou divergência nas últimas 24 h).
   Passe o mouse para ver cada lista com hora, linhas e
   completa/parcial/divergente.

## 9. Senha de acesso

Na primeira abertura o TARS mostra "Crie sua senha" (mínimo de 8 caracteres).
Depois disso todas as telas pedem a senha. Trocar: **Configuração → Acesso e
painel → Sua senha**. Esqueceu? Pare o TARS e apague as quatro chaves `acesso.*`
da tabela `config` do `tars.db` (ou restaure um backup); na próxima abertura ele
pede uma senha nova.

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
arquivo baixado bater com o publicado na release. O executável antigo fica como
`tars.antigo` até a próxima abertura. Reinicie o TARS para usar a nova versão.

Para publicar uma release que se atualiza:

```
CGO_ENABLED=0 go build -ldflags "-X tars/internal/atualizacao.Versao=v0.2.2" -o tars-linux ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-X tars/internal/atualizacao.Versao=v0.2.2" -o tars-windows.exe ./cmd/tars
```

Anexe `tars-linux` e `tars-windows.exe` à release (o GitHub calcula o SHA-256).

## 12. Lixeira do Expresso (opcional)

Desligada por padrão. Em **Configuração → E-mail → Lixeira do Expresso**:

1. Clique em **Testar a lixeira**. O TARS conecta, confere se o servidor oferece o comando `MOVE` e descobre qual é a pasta de lixeira. **Não move nada.** Se o servidor não indicar a lixeira, informe o nome da pasta e teste de novo.
2. Marque **Permitir mover e-mails marcados e confirmados para a lixeira** e salve.
3. Na **Triagem**, a aba **Lixeira proposta** lista o que a IA acha descartável. Marque, clique em **Revisar os marcados**, confira a contagem e confirme. Também dá para marcar itens na lista da Triagem e usar **Marcados para a lixeira…**.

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
- A fila da extensão é persistida antes do envio e só é removida após confirmação
  do servidor. Recarregue a extensão no navegador para usar o código atualizado.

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
