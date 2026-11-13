# TARS v0.1 — especificação de implementação

Este documento é a ordem de serviço para quem vai escrever o código. Ele foi escrito para ser seguido sem tomar decisões de produto. Quando algo não estiver aqui, **pare e pergunte** em vez de inventar.

Contexto, se precisar: `docs/planta-fase1.html` (o porquê) e `docs/arquitetura.html` (as peças). As regras que nunca podem ser quebradas estão em `AGENTS.md` na raiz.

---

## 1. O que a v0.1 entrega

Um binário único que roda no PC do usuário e oferece, numa interface web local:

1. Sincronização somente leitura do e-mail do Expresso por IMAP.
2. Notas enviadas do celular por e-mail com `[TARS]` no assunto, ou coladas na tela.
3. Projetos e tarefas.
4. Uma fila única de **itens de atenção** com score explicado.
5. O **foco do dia**: escolher 6 itens de manhã e fechar o dia com justificativa para o que não foi feito.
6. Backup diário automático.

**Fora da v0.1** (não implementar, nem deixar esqueleto): extensão do navegador, eProtocolo, Workflow, IA/OpenRouter, prompts agendados, painel da chefe e a porta 7879, biblioteca/RAG, agenda.

---

## 2. Pilha e versões

| Item | Escolha |
|---|---|
| Linguagem | Go 1.23 ou mais recente, `CGO_ENABLED=0` |
| Módulo | `module tars` |
| SQLite | `modernc.org/sqlite` (driver `sqlite`) via `database/sql` |
| IMAP | `github.com/emersion/go-imap/v2` (série v2, pacote `imapclient`) |
| Parse de mensagem | `github.com/emersion/go-message` (`mail`, `charset` registrado) |
| Cofre de senha | `github.com/zalando/go-keyring` |
| HTTP | `net/http` da biblioteca padrão, `http.ServeMux` com padrões `"GET /rota/{id}"` |
| Templates | `html/template` com `embed` |
| Frontend | HTMX 2.0.x, arquivo `htmx.min.js` copiado para `web/static/` (sem CDN, sem npm) |
| Log | `log/slog`, saída em texto para stdout e para `<dados>/tars.log` |
| Leitura de HTML | `github.com/PuerkitoBio/goquery` (traz `andybalholm/cascadia` e `golang.org/x/net/html`; adicionada na v0.2 para os leitores) |

Nenhuma outra dependência sem aprovação. Sem ORM, sem framework web, sem Alpine nesta versão. IDs aleatórios usam `crypto/rand` + `encoding/hex` da biblioteca padrão (`itens.NovoID`, 16 bytes); a v0.1 chegou a usar `github.com/google/uuid`, removido na v0.1.1.

---

## 3. Estrutura do repositório

```
tars/
  AGENTS.md
  go.mod
  cmd/tars/main.go
  internal/
    dados/        abrir banco, migrações, eventos, backup, config
      migracoes/  0001_inicial.sql, ... (embutidos por este pacote)
    fonte/imap/   sincronização IMAP
    fonte/notas/  reconhecer [TARS] e notas coladas
    itens/        modelo, estados, score, encalhados
    foco/         dia, escolhas, fechamento
    projetos/     projetos e tarefas
    agendador/    laços periódicos
    segredo/      wrapper do go-keyring
    web/          rotas, handlers, CSRF, renderização
  web/
    embed.go      package webfs: //go:embed templates static
    templates/    *.html (layout, páginas, fragmentos)
    static/       htmx.min.js, tars.css
  testdata/
  docs/
```

Convenções:
- `//go:embed` só enxerga a própria pasta e as de baixo. Por isso as migrações ficam dentro de `internal/dados/` e os arquivos da interface são expostos pelo pacote `web` (`webfs.Templates`, `webfs.Static`, ambos `embed.FS`).
- Nomes de domínio em português sem acento (`item`, `projeto`, `escolha`, `justificativa`). Termos técnicos de Go no padrão da linguagem.
- Cada pacote de `internal/` recebe um `*sql.DB` (ou uma interface pequena) por construtor. Nada de variável global de banco.
- Erros: retornar com `fmt.Errorf("contexto: %w", err)`. Handler HTTP loga e devolve 500 com mensagem curta em português.

---

## 4. Execução, pasta de dados e plataformas

### 4.1 Linha de comando

```
tars [--dados DIR] [--porta 7878] [--abrir]
```

- `--dados`: padrão `filepath.Join(os.UserConfigDir(), "TARS")`. No Windows fica `%APPDATA%\TARS`; no Linux, `~/.config/TARS`.
- `--porta`: padrão `7878`.
- `--abrir`: abre o navegador padrão na URL depois de subir (`rundll32 url.dll,FileProtocolHandler` no Windows, `xdg-open` no Linux).

### 4.2 Inicialização (nesta ordem)

1. Criar a pasta de dados e `backups/` se não existirem.
2. Abrir `<dados>/tars.db` com `?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)`.
3. Aplicar migrações pendentes (seção 5.1).
4. Iniciar o agendador (seção 10).
5. Escutar **somente** em `127.0.0.1:<porta>`. Se a porta estiver ocupada, sair com erro claro: `porta 7878 em uso; outro TARS já está rodando?`.

### 4.3 Encerramento

`SIGINT`/`SIGTERM` (Ctrl+C no Windows): parar o agendador, esperar a sincronização em andamento terminar (até 10 s), `http.Server.Shutdown`, fechar o banco.

### 4.4 Build

```
CGO_ENABLED=0 go build -o tars ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o tars.exe ./cmd/tars
```

### 4.5 Início com o login (documentar em `docs/instalar.md`, não automatizar)

- Windows: `schtasks /Create /SC ONLOGON /TN TARS /TR "\"C:\TARS\tars.exe\"" /RL LIMITED`
- Linux: unidade systemd de usuário `~/.config/systemd/user/tars.service` com `ExecStart=%h/bin/tars` e `WantedBy=default.target`.

### 4.6 Fuso e datas

- Fuso de referência: `America/Sao_Paulo`, carregado com `time.LoadLocation`. Importar `time/tzdata` no `main` para funcionar no Windows sem base de fusos.
- Instantes: texto RFC 3339 em UTC (`2026-11-11T21:17:00Z`).
- Datas de calendário (prazo, dia do foco): texto `YYYY-MM-DD` no fuso local.
- "Hoje" é sempre a data local no fuso de referência.

---

## 5. Banco de dados

### 5.1 Migrações

- Arquivos `internal/dados/migracoes/NNNN_nome.sql`, embutidos com `embed`, aplicados em ordem numérica.
- Tabela `schema_migracao(versao INTEGER PRIMARY KEY, aplicada_em TEXT NOT NULL)`.
- Cada arquivo roda numa transação. Falha = o binário não sobe.

### 5.2 `0001_inicial.sql`

```sql
CREATE TABLE config (
  chave TEXT PRIMARY KEY,
  valor TEXT NOT NULL
);

CREATE TABLE fonte (
  id TEXT PRIMARY KEY,                -- 'imap', 'notas', 'manual'
  ultima_sync TEXT,                   -- RFC 3339 UTC da última sincronização bem-sucedida
  ultimo_erro TEXT,                   -- mensagem do último erro, NULL se a última deu certo
  ultimo_erro_em TEXT
);

CREATE TABLE projeto (
  id INTEGER PRIMARY KEY,
  nome TEXT NOT NULL,
  descricao TEXT NOT NULL DEFAULT '',
  cor TEXT NOT NULL DEFAULT '#2a55b8',
  estado TEXT NOT NULL DEFAULT 'ativo' CHECK (estado IN ('ativo','pausado','concluido')),
  prazo TEXT,                         -- YYYY-MM-DD
  criado_em TEXT NOT NULL,
  atualizado_em TEXT NOT NULL
);

CREATE TABLE item (
  id INTEGER PRIMARY KEY,
  tipo TEXT NOT NULL CHECK (tipo IN ('email','chamado','protocolo','assinatura','reuniao','tarefa','nota')),
  fonte TEXT NOT NULL REFERENCES fonte(id),
  chave_fonte TEXT NOT NULL,          -- chave natural na fonte (ver 6.4, 7, 8)
  titulo TEXT NOT NULL,
  resumo TEXT NOT NULL DEFAULT '',
  solicitante TEXT NOT NULL DEFAULT '',
  estado TEXT NOT NULL DEFAULT 'novo'
    CHECK (estado IN ('novo','triado','no_foco','aguardando','concluido','descartado')),
  prazo TEXT,                         -- YYYY-MM-DD
  aguardando_ate TEXT,                -- YYYY-MM-DD, "próxima checagem"; só quando estado = 'aguardando'
  aguardando_quem TEXT NOT NULL DEFAULT '',  -- de quem depende (pessoa ou setor); só quando estado = 'aguardando'
  pronto_quando TEXT NOT NULL DEFAULT '',    -- critério de pronto, texto livre até 200 caracteres; vale para qualquer tipo
  projeto_id INTEGER REFERENCES projeto(id) ON DELETE SET NULL,
  ordem INTEGER,                      -- só para tipo = 'tarefa': posição dentro do projeto
  entrou_em TEXT NOT NULL,            -- quando chegou na fonte (data do e-mail, criação da tarefa)
  ultimo_movimento TEXT NOT NULL,     -- última mudança real (novo e-mail na conversa, edição, estado)
  score REAL NOT NULL DEFAULT 0,
  score_detalhe TEXT NOT NULL DEFAULT '{}',  -- JSON, ver 9.3
  encalhado INTEGER NOT NULL DEFAULT 0,
  criado_em TEXT NOT NULL,
  atualizado_em TEXT NOT NULL,
  UNIQUE (fonte, chave_fonte)
);
CREATE INDEX item_estado_score ON item(estado, encalhado, score DESC);
CREATE INDEX item_projeto ON item(projeto_id, ordem);

CREATE TABLE email (
  id INTEGER PRIMARY KEY,
  pasta TEXT NOT NULL,
  uidvalidity INTEGER NOT NULL,
  uid INTEGER NOT NULL,
  message_id TEXT NOT NULL DEFAULT '',
  in_reply_to TEXT NOT NULL DEFAULT '',
  referencias TEXT NOT NULL DEFAULT '',   -- cabeçalho References, separado por espaço
  de TEXT NOT NULL DEFAULT '',            -- "Nome <end@dominio>"
  de_endereco TEXT NOT NULL DEFAULT '',   -- só o endereço, minúsculo
  para TEXT NOT NULL DEFAULT '',
  cc TEXT NOT NULL DEFAULT '',
  assunto TEXT NOT NULL DEFAULT '',
  data TEXT NOT NULL,                     -- RFC 3339 UTC (cabeçalho Date; se faltar, INTERNALDATE)
  corpo_texto TEXT NOT NULL DEFAULT '',   -- texto puro, até 200 000 caracteres
  tamanho INTEGER NOT NULL DEFAULT 0,
  flags TEXT NOT NULL DEFAULT '',         -- ex.: "\Seen \Answered"
  removido INTEGER NOT NULL DEFAULT 0,    -- 1 = sumiu da pasta no servidor
  ignorado INTEGER NOT NULL DEFAULT 0,    -- 1 = casou com filtro de ignorar, sem item
  sincronizado_em TEXT NOT NULL,
  UNIQUE (pasta, uidvalidity, uid)
);
CREATE INDEX email_message_id ON email(message_id);

CREATE TABLE item_email (
  item_id INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  email_id INTEGER NOT NULL REFERENCES email(id) ON DELETE CASCADE,
  PRIMARY KEY (item_id, email_id)
);
CREATE UNIQUE INDEX item_email_unico ON item_email(email_id);

CREATE TABLE imap_estado (
  pasta TEXT PRIMARY KEY,
  uidvalidity INTEGER NOT NULL,
  ultimo_uid INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE evento (
  id INTEGER PRIMARY KEY,
  em TEXT NOT NULL,
  tipo TEXT NOT NULL,                 -- ver 5.4
  item_id INTEGER REFERENCES item(id) ON DELETE SET NULL,
  projeto_id INTEGER REFERENCES projeto(id) ON DELETE SET NULL,
  de TEXT,                            -- valor anterior (estado, prazo...)
  para TEXT,                          -- valor novo
  origem TEXT NOT NULL,               -- 'usuario', 'imap', 'agendador', 'sistema'
  dados TEXT NOT NULL DEFAULT '{}'    -- JSON livre
);
CREATE INDEX evento_item ON evento(item_id, em);
CREATE INDEX evento_tipo_em ON evento(tipo, em);

CREATE TABLE dia (
  data TEXT PRIMARY KEY,              -- YYYY-MM-DD
  aberto_em TEXT NOT NULL,
  fechado_em TEXT
);

CREATE TABLE categoria_justificativa (
  id INTEGER PRIMARY KEY,
  nome TEXT NOT NULL UNIQUE,
  ativa INTEGER NOT NULL DEFAULT 1,
  sistema INTEGER NOT NULL DEFAULT 0  -- 1 = não pode ser apagada nem desativada
);

CREATE TABLE escolha (
  id INTEGER PRIMARY KEY,
  data TEXT NOT NULL REFERENCES dia(data),
  posicao INTEGER NOT NULL CHECK (posicao BETWEEN 1 AND 6),
  item_id INTEGER NOT NULL REFERENCES item(id),
  resultado TEXT CHECK (resultado IN ('feito','nao_feito','trocado')),
  categoria_id INTEGER REFERENCES categoria_justificativa(id),
  justificativa TEXT NOT NULL DEFAULT '',
  substituida_por INTEGER REFERENCES escolha(id),
  criado_em TEXT NOT NULL,
  resolvido_em TEXT
);
CREATE UNIQUE INDEX escolha_posicao_ativa ON escolha(data, posicao)
  WHERE resultado IS NULL OR resultado IN ('feito','nao_feito');
CREATE UNIQUE INDEX escolha_item_dia ON escolha(data, item_id)
  WHERE resultado IS NULL OR resultado IN ('feito','nao_feito');

CREATE TABLE solicitante_peso (
  id INTEGER PRIMARY KEY,
  padrao TEXT NOT NULL UNIQUE,        -- comparação sem diferenciar maiúsculas, por "contém"
  peso REAL NOT NULL CHECK (peso BETWEEN 0 AND 1)
);

CREATE TABLE filtro_ignorar (
  id INTEGER PRIMARY KEY,
  campo TEXT NOT NULL CHECK (campo IN ('de','assunto')),
  padrao TEXT NOT NULL                -- "contém", sem diferenciar maiúsculas
);

INSERT INTO fonte(id) VALUES ('imap'), ('notas'), ('manual');

INSERT INTO categoria_justificativa(nome, sistema) VALUES
  ('Entrou urgente', 1),
  ('Dependia de outra pessoa', 0),
  ('Maior do que eu achava', 0),
  ('Reunião não planejada', 0),
  ('Não priorizei', 0);
```

### 5.3 Configuração padrão

Ao subir pela primeira vez, gravar em `config` (só as chaves que não existem):

| Chave | Padrão | Significado |
|---|---|---|
| `imap.host` | `expresso.pr.gov.br` | servidor IMAP do Expresso (fixo desde a v0.1.1; migração `0002_expresso_fixo.sql`) |
| `imap.porta` | `993` | |
| `imap.tls` | `implicito` | fixo (TLS implícito na porta 993) |
| `imap.usuario` | `` | |
| `imap.pastas` | `INBOX` | lista separada por vírgula |
| `imap.dias_iniciais` | `30` | janela da primeira sincronização |
| `imap.intervalo_min` | `5` | |
| `imap.respondido_conclui` | `true` | flag `\Answered` conclui o item |
| `imap.removido_conclui` | `true` | e-mail que sumiu da pasta conclui o item |
| `notas.remetente` | `` | só informativo na tela; qualquer remetente com o marcador vira nota (decisão do dono) |
| `notas.marcador` | `[TARS]` | |
| `peso.prazo` | `30` | |
| `peso.solicitante` | `25` | |
| `peso.parado` | `20` | |
| `peso.tipo` | `10` | |
| `peso.sinal_ia` | `15` | sempre multiplica 0 na v0.1 |
| `tipo.assinatura` | `1.0` | componente "tipo" por tipo de item |
| `tipo.reuniao` | `0.8` | |
| `tipo.chamado` | `0.7` | |
| `tipo.protocolo` | `0.6` | |
| `tipo.tarefa` | `0.6` | |
| `tipo.email` | `0.4` | |
| `tipo.nota` | `0.3` | |
| `parado.dias_cheio` | `30` | dias parado em que o componente chega a 1 |
| `encalhado.dias` | `90` | |
| `foco.lembrete_abrir` | `09:30` | depois disso, aviso "abra o dia" |
| `foco.lembrete_fechar` | `17:00` | depois disso, aviso "feche o dia" |
| `backup.manter` | `14` | |
| `silencio.inicio` | `22:00` | início do horário de silêncio (ver 10.1) |
| `silencio.fim` | `07:00` | fim do horário de silêncio; pode cruzar a meia-noite |

A senha do IMAP **não** vai para `config`. Ela vai para o cofre: serviço `TARS`, usuário `imap:<imap.usuario>`.

### 5.4 Eventos

Toda mudança de estado, prazo, projeto ou escolha grava uma linha em `evento` **na mesma transação** da mudança. Tipos usados na v0.1:

`item_criado`, `estado`, `prazo`, `projeto`, `titulo`, `pronto_quando`, `aguardando_quem`, `email_anexado`, `encalhou`, `desencalhou`, `voltou_de_aguardando`, `dia_aberto`, `escolha_feita`, `escolha_resultado`, `escolha_trocada`, `dia_fechado`, `projeto_criado`, `projeto_estado`, `sync_ok`, `sync_erro`.

Eventos nunca são alterados nem apagados.

---

## 6. Itens de atenção

### 6.1 Estados e transições permitidas

| De | Para | Quem |
|---|---|---|
| `novo` | `triado`, `aguardando`, `descartado`, `concluido` | usuário |
| `triado` | `no_foco`, `aguardando`, `descartado`, `concluido` | usuário |
| `no_foco` | `triado`, `concluido` | sistema, pela escolha e pelo fechamento (seção 11) |
| `aguardando` | `triado` | usuário, ou agendador quando `aguardando_ate` < hoje |
| `aguardando` | `concluido`, `descartado` | usuário |
| `concluido`, `descartado` | `triado` | usuário ("reabrir") |
| qualquer aberto | `concluido` | imap, pelas regras 7.6 |
| `concluido` | `triado` | imap, quando chega e-mail novo na conversa (7.5) |

"Aberto" = `novo`, `triado`, `no_foco`, `aguardando`. Qualquer transição fora da tabela retorna erro `transição inválida: X → Y` e não grava nada.

Implementar uma função única `itens.MudarEstado(tx, itemID, novo, origem, dados)` que valida, atualiza `estado`, `ultimo_movimento`, `atualizado_em`, grava o evento e recalcula o score do item.

Regras do estado `aguardando`:
- Entrar exige `aguardando_ate` (a próxima checagem, data igual ou posterior a hoje). `aguardando_quem` é opcional. Sem data, a transição falha com `informe a próxima checagem`.
- Sair limpa `aguardando_ate` e `aguardando_quem`. Os valores que tinham vão para o `dados` do evento, para o histórico mostrar "esperou Fulano de 03/11 a 10/11".
- Na tela, `aguardando_ate` se chama **Próxima checagem** e `aguardando_quem` se chama **Aguardando quem**.

`pronto_quando` é editável em qualquer item aberto e não muda o estado nem o score. Ele serve para o usuário saber, ao olhar o item, o que conta como terminado.

### 6.2 Tarefas

Tarefa é um item com `tipo='tarefa'`, `fonte='manual'`, `chave_fonte='tarefa:<uuid>'`, `projeto_id` obrigatório e `ordem` inteiro.
- Nasce em `triado` (o usuário mesmo criou, não precisa de triagem).
- **Próxima tarefa do projeto** = a tarefa aberta de menor `ordem` do projeto, desde que o projeto esteja `ativo`.
- Reordenar: botões "subir" e "descer" trocam a `ordem` com a vizinha. Sem arrastar.

### 6.3 Notas

Item com `tipo='nota'`, `fonte='notas'`, nasce em `novo`.
- Nota colada: `chave_fonte='colada:<uuid>'`, título = primeira linha (até 120 caracteres), resumo = resto.
- Nota por e-mail: seção 7.4.

### 6.4 Item manual

Na triagem, o botão "Novo item" cria item `fonte='manual'`, `chave_fonte='manual:<uuid>'`, tipo escolhido entre `reuniao`, `assinatura`, `chamado`, `protocolo` (até a v0.2 trazer as fontes reais). Nasce em `triado`.

---

## 7. Sincronização IMAP

### 7.1 Regra de ouro

O pacote `fonte/imap` **só pode** usar: `Login`, `Select` com `ReadOnly: true` (envia EXAMINE), `UIDSearch`, `Fetch` com `BODY.PEEK`, `Logout`. Está proibido qualquer uso de `Store`, `Copy`, `Move`, `Expunge`, `Append`, `Create`, `Delete`, `Rename`, `Subscribe`. O teste da seção 14.3 verifica isso.

### 7.2 Uma rodada de sincronização (por pasta configurada)

1. Conectar e autenticar. Erro: gravar em `fonte.ultimo_erro`, evento `sync_erro`, encerrar a rodada.
2. `Select(pasta, ReadOnly: true)`. Ler `UIDValidity`.
3. Se não há linha em `imap_estado` ou o `uidvalidity` mudou: buscar `UID SEARCH SINCE <hoje - imap.dias_iniciais>`. Senão: `UID SEARCH UID <ultimo_uid+1>:*` (desconsiderar o UID devolvido que for ≤ `ultimo_uid`, comportamento conhecido do `*`).
4. Para os UIDs novos, em lotes de 50: `FETCH` de `UID`, `FLAGS`, `INTERNALDATE`, `RFC822.SIZE`, `ENVELOPE` e `BODY.PEEK[]`. Mensagens acima de 5 MB: buscar só `BODY.PEEK[HEADER]` e registrar `corpo_texto = '[mensagem grande, abra no Expresso]'`.
5. Para cada mensagem: extrair campos (7.3), gravar `email`, decidir nota (7.4), conversa (7.5) ou item novo.
6. Atualizar flags dos e-mails já conhecidos que pertencem a itens abertos: `UID FETCH <lista> (FLAGS)`, em lotes de 200. Aplicar 7.6.
7. Detectar removidos: `UID SEARCH ALL` e marcar `removido=1` nos e-mails da pasta (mesmo `uidvalidity`) que não vieram. Aplicar 7.6.
8. Atualizar `imap_estado.ultimo_uid` para o maior UID visto e `fonte.ultima_sync`, limpar `ultimo_erro`, evento `sync_ok` com `{"novos":N}`.

Cada mensagem é gravada na sua própria transação; uma falha numa mensagem é logada e não para a rodada. Uma única rodada roda de cada vez (mutex).

### 7.3 Extração de campos

- `de`, `para`, `cc`, `assunto`, `message_id`, `in_reply_to`, `referencias` do cabeçalho, decodificando MIME (`mime.WordDecoder` com charset do go-message).
- `de_endereco`: só o endereço, em minúsculas.
- `corpo_texto`: a primeira parte `text/plain`; se não houver, a primeira `text/html` convertida para texto (remover tags, decodificar entidades, colapsar espaços). Ignorar anexos. Cortar em 200 000 caracteres.
- `data`: cabeçalho `Date` em UTC; se ausente ou inválido, `INTERNALDATE`.

### 7.4 Notas por e-mail

Se `assunto` contém `notas.marcador` (sem diferenciar maiúsculas), de qualquer remetente (decisão do dono; a chave `notas.remetente` é só informativa):
- Criar item `tipo='nota'`, `fonte='notas'`, `chave_fonte='email:<message_id>'` (se `message_id` vazio, `email:<pasta>:<uidvalidity>:<uid>`).
- Título = assunto sem o marcador e sem espaços nas pontas; se ficar vazio, primeira linha do corpo.
- Resumo = corpo (até 2 000 caracteres).
- Vincular o e-mail em `item_email`.

(Removido na v0.1.1: antes, marcador com outro remetente era tratado como e-mail comum.)

### 7.5 Conversas

Antes de criar um item novo para um e-mail:
1. Juntar `in_reply_to` e cada id de `referencias`.
2. Procurar um `email` com `message_id` em qualquer desses ids que esteja ligado a um item com `tipo='email'`.
3. Se achar: vincular o e-mail novo a esse item, atualizar `ultimo_movimento`, evento `email_anexado`. Se o item estava `aguardando` ou `concluido`, mudar para `triado` (origem `imap`). Não criar item.
4. Se não achar: criar item novo.

### 7.6 Respondido e removido

- Se `imap.respondido_conclui=true` e um e-mail ligado a item aberto ganhou `\Answered`: o item vai para `concluido`, origem `imap`, dados `{"motivo":"respondido"}`.
- Se `imap.removido_conclui=true` e **todos** os e-mails de um item aberto estão `removido=1`: o item vai para `concluido`, origem `imap`, dados `{"motivo":"saiu_da_caixa"}`.
- Itens `no_foco` também seguem estas regras; a escolha correspondente fica `feito` automaticamente (11.4).

### 7.7 Item novo de e-mail

- Se o e-mail casa com algum `filtro_ignorar`: gravar com `ignorado=1` e não criar item.
- Senão: `tipo='email'`, `fonte='imap'`, `chave_fonte='msg:<message_id>'` (sem `message_id`: `uid:<pasta>:<uidvalidity>:<uid>`), título = assunto (ou `(sem assunto)`), `solicitante` = `de`, `resumo` = primeiros 300 caracteres do corpo, `entrou_em` = `data`, estado `novo`.
- Se a `chave_fonte` já existe (o mesmo e-mail em duas pastas), só vincular.

---

## 8. Projetos

- Campos editáveis: nome, descrição, cor (6 opções fixas na tela), estado, prazo.
- Progresso = tarefas `concluido` / tarefas não `descartado`.
- Projeto `pausado` ou `concluido` não oferece próxima tarefa ao foco.
- Concluir um projeto com tarefas abertas: pedir confirmação na própria página (sem `confirm()` do navegador) e oferecer "descartar as tarefas abertas" ou "cancelar".

---

## 9. Score

### 9.1 Componentes (cada um entre 0 e 1)

Sejam `hoje` a data local e `d` = dias de calendário entre `hoje` e `prazo` (negativo se vencido).

| Componente | Cálculo |
|---|---|
| prazo | sem prazo: 0 · `d ≤ 0`: 1,0 · `d = 1`: 0,9 · `d ≤ 3`: 0,7 · `d ≤ 7`: 0,4 · `d > 7`: 0,1 |
| solicitante | maior `peso` de `solicitante_peso` cujo `padrao` está contido em `item.solicitante` (sem diferenciar maiúsculas); nenhum: 0 |
| parado | `min(dias_desde(ultimo_movimento) / parado.dias_cheio, 1)` |
| tipo | `config tipo.<tipo>` |
| sinal_ia | 0 na v0.1 |

### 9.2 Fórmula

```
score = peso.prazo·prazo + peso.solicitante·solicitante + peso.parado·parado
      + peso.tipo·tipo + peso.sinal_ia·sinal_ia
```

Arredondar para 1 casa. Com os pesos padrão vai de 0 a 100. Os pesos não precisam somar 100; a tela de configuração mostra a soma.

### 9.3 `score_detalhe`

JSON exatamente neste formato, usado pela tela para mostrar "por quê":

```json
{"prazo":{"v":0.9,"pts":27,"txt":"vence amanhã"},
 "solicitante":{"v":0,"pts":0,"txt":""},
 "parado":{"v":0.4,"pts":8,"txt":"12 dias parado"},
 "tipo":{"v":0.4,"pts":4,"txt":"e-mail"},
 "sinal_ia":{"v":0,"pts":0,"txt":""}}
```

`txt` em português curto: `vence hoje`, `venceu há 3 dias`, `vence em 5 dias`, `sem prazo` (com `v=0` o texto fica vazio), `pedido de <padrao>`, `N dias parado`, nome do tipo.

### 9.4 Encalhados

Item aberto e não `no_foco` com `dias_desde(ultimo_movimento) > encalhado.dias` → `encalhado=1` e evento `encalhou`. Quando o item se move (qualquer evento que atualize `ultimo_movimento`) → `encalhado=0` e evento `desencalhou`. Encalhados não aparecem na fila nem na sugestão do dia, só na aba "Encalhados".

### 9.5 Quando recalcular

- O item afetado, sempre que ele muda (dentro de `MudarEstado` e das edições).
- Todos os itens abertos: na inicialização, a cada hora e logo depois de virar o dia (primeira execução do agendador com data nova).

Função pura `itens.Calcular(item, cfg, pesosSolicitante, hoje) (score float64, detalhe Detalhe)` sem acesso a banco, para teste de tabela.

---

## 10. Agendador

Uma goroutine com `time.Ticker` de 1 minuto que verifica o que está devido. Sem biblioteca de cron.

| Tarefa | Quando | Detalhe |
|---|---|---|
| Sincronizar IMAP | na inicialização e a cada `imap.intervalo_min` | se `imap.host` vazio ou sem senha no cofre: não tenta, `ultimo_erro = "configure o e-mail"` |
| Recalcular todos os scores e encalhados | inicialização, a cada 60 min, mudança de data | |
| Voltar de aguardando | a cada 60 min e na mudança de data | `aguardando_ate < hoje` → `triado`, evento `voltou_de_aguardando` |
| Backup | na inicialização e a cada 60 min, só roda se o último tem mais de 20 h | `VACUUM INTO '<dados>/backups/tars-YYYYMMDD-HHMM.db'`; apagar os mais antigos além de `backup.manter` |

O botão "Sincronizar agora" da tela dispara a sincronização fora do ciclo (respeitando o mutex).

### 10.1 Horário de silêncio

Entre `silencio.inicio` e `silencio.fim` (no fuso de referência; se `inicio > fim`, o intervalo atravessa a meia-noite):
- a sincronização IMAP automática não roda;
- os avisos de abrir e fechar o dia não aparecem.

Continuam rodando: recálculo de score, volta de aguardando e backup. "Sincronizar agora" funciona sempre. O indicador de frescor mostra `silêncio até 07:00` no lugar da cor âmbar ou vermelha.

---

## 11. Foco do dia

### 11.1 Abrir o dia

`GET /` sem linha em `dia` para hoje mostra a tela de escolha:
- **Sugestão** (até 12 linhas, ordenadas por score): a próxima tarefa de cada projeto ativo mais os itens `triado` não encalhados de maior score. Sem repetir item.
- Ao lado, busca simples por título em todos os itens abertos para escolher algo fora da sugestão.
- O usuário marca de 1 a 6 itens e confirma. Mais de 6: o botão fica desabilitado e a tela diz `escolha no máximo 6`.
- Confirmar: cria `dia`, cria `escolha` com `posicao` 1..N na ordem marcada, move cada item para `no_foco` (itens `novo` passam por `triado` antes, gravando os dois eventos), evento `dia_aberto`.

Se o dia anterior com escolhas não foi fechado, `GET /` mostra primeiro o fechamento pendente desse dia (11.3) e só depois a abertura.

### 11.2 Durante o dia

A tela Hoje mostra as escolhas ativas. Em cada uma:
- **Feito**: `resultado='feito'`, `resolvido_em`, item para `concluido`.
- **Trocar por urgente**: abre a busca; ao escolher o novo item, a escolha antiga fica `resultado='trocado'`, `categoria_id` = "Entrou urgente", `substituida_por` = nova escolha; a nova escolha ocupa a mesma `posicao`; o item antigo volta para `triado`; o novo vai para `no_foco`. Evento `escolha_trocada`.
- Se o dia tem menos de 6 escolhas ativas, o botão "Adicionar" deixa completar até 6.

### 11.3 Fechar o dia

`GET /fechamento` lista as escolhas do dia sem resultado. Para cada uma: "Feito" ou "Não feito". "Não feito" exige categoria (lista das ativas) e aceita texto opcional de até 500 caracteres.
- Botão "Fechar o dia" só habilita com todas resolvidas.
- Não feito: item volta para `triado` (continua na fila, com o mesmo score).
- Grava `dia.fechado_em` e evento `dia_fechado` com `{"feitos":N,"nao_feitos":M,"trocados":K}`.

### 11.4 Automático

Se um item `no_foco` for concluído por outra via (IMAP 7.6, página do item), a escolha ativa dele recebe `resultado='feito'` na mesma transação.

---

## 12. Interface

### 12.1 Regras gerais

- Layout único (`web/templates/layout.html`) com menu: **Hoje · Triagem · Projetos · Configuração**, e à direita o frescor: `e-mail há 3 min` (verde até 15 min, âmbar até 2 h, vermelho depois ou com erro; o erro aparece no `title`).
- Toda ação é um `<form>` com `hx-post` que devolve um fragmento HTML para trocar. Sem JSON na interface.
- Sem JavaScript próprio além de `htmx.min.js` e de um `tars.js` mínimo (só se precisar, até 50 linhas).
- Texto da interface em português, curto. Botões dizem a ação: "Triar", "Aguardar", "Descartar", "Feito".
- Visual: seguir os wireframes da seção 7 da planta. Cores e fontes: copiar os tokens `:root` de `docs/planta-fase1.html` para `web/static/tars.css`, incluindo o tema escuro. Fontes do sistema (sem Google Fonts, o app tem que funcionar sem internet).
- Datas na tela: `dd/mm`, `dd/mm/aaaa` quando não for o ano corrente, horas `HH:MM`.

### 12.2 Rotas

| Método e rota | Faz | Devolve |
|---|---|---|
| `GET /` | Hoje (ou abertura, ou fechamento pendente) | página |
| `POST /dia/abrir` | 11.1 | redireciona para `/` (cabeçalho `HX-Redirect`) |
| `POST /escolha/{id}/feito` | 11.2 | fragmento da linha |
| `POST /escolha/{id}/trocar` | campo `item_id` | fragmento da lista do dia |
| `POST /dia/adicionar` | campo `item_id` | fragmento da lista do dia |
| `GET /fechamento` | 11.3 | página |
| `POST /fechamento/{id}` | campos `resultado`, `categoria_id`, `justificativa` | fragmento da linha |
| `POST /dia/fechar` | 11.3 | `HX-Redirect: /` |
| `GET /triagem?aba=novos\|fila\|aguardando\|encalhados` | listas por score | página; com `HX-Request`, só a lista |
| `POST /item/{id}/estado` | campos `estado`, `aguardando_ate`, `aguardando_quem` | fragmento da linha (ou vazio se saiu da aba) |
| `POST /itens/estado` | vários `id` + `estado` (ação em lote) | fragmento da lista |
| `POST /item/{id}/prazo` | campo `prazo` (vazio = remove) | fragmento da linha |
| `POST /item/{id}/projeto` | campo `projeto_id` | fragmento da linha |
| `POST /item/{id}/pronto` | campo `pronto_quando` (vazio = remove) | fragmento do campo |
| `GET /item/{id}` | detalhe: campos, "por quê" do score, e-mails da conversa (texto), histórico de eventos | página |
| `POST /item/novo` | 6.4 | `HX-Redirect` para a triagem |
| `POST /nota` | campo `texto` (6.3) | fragmento de confirmação |
| `GET /busca?q=` | itens abertos cujo título contém `q`, até 20 | fragmento |
| `GET /projetos` | lista: nome, cor, estado, prazo, próxima tarefa, progresso | página |
| `POST /projetos` | criar | `HX-Redirect` para o projeto |
| `GET /projetos/{id}` | detalhe e tarefas por `ordem` | página |
| `POST /projetos/{id}` | editar campos | fragmento do cabeçalho |
| `POST /projetos/{id}/tarefas` | campo `titulo`; `prazo` e `pronto_quando` opcionais | fragmento da lista de tarefas |
| `POST /tarefas/{id}/subir`, `/descer` | 6.2 | fragmento da lista de tarefas |
| `GET /config` | formulários das seções abaixo | página |
| `POST /config/imap` | host, porta, tls, usuário, senha (vazia = manter), pastas, dias, intervalo, regras 7.6 | fragmento com resultado |
| `POST /config/imap/testar` | conecta, faz EXAMINE em cada pasta, responde `INBOX: 1.234 mensagens` ou o erro | fragmento |
| `POST /config/notas`, `/config/pesos`, `/config/foco`, `/config/silencio` | chaves da seção 5.3 | fragmento |
| `POST /config/solicitantes`, `/config/ignorar`, `/config/categorias` | incluir, editar, remover linha | fragmento da tabela |
| `POST /sync` | sincronizar agora | fragmento do indicador de frescor |
| `GET /static/*` | arquivos embutidos | arquivo |

### 12.3 Telas e o que cada uma mostra

- **Hoje**: data, os 6 com tipo, título, score e motivo principal (o componente de maior `pts`), botões. Se o item tem `pronto_quando`, ele aparece em uma linha menor abaixo do título, precedido de `Pronto quando:`. Contadores no topo: `vencidos`, `novos`, `aguardando`, `encalhados`, cada um com link para a aba da triagem. Avisos de 5.3 (`foco.lembrete_abrir` / `foco.lembrete_fechar`) quando passou da hora.
- **Triagem**: abas com contagem. Linha: caixa de seleção, tipo, título (link para o item), solicitante, prazo, score com `title` listando os componentes, ações. Barra de lote: "Triar", "Descartar". A aba **Aguardando** troca as colunas de prazo e score por **Aguardando quem** e **Próxima checagem**, ordena pela próxima checagem (a mais próxima primeiro) e destaca em âmbar as que são hoje. A ação "Aguardar" abre os dois campos na própria linha. Caixa "Colar nota" e botão "Novo item" no topo.
- **Item**: tudo o que está em 12.2, com `pronto_quando` editável logo abaixo do título e, se estiver aguardando, "Aguardando quem" e "Próxima checagem". O corpo do e-mail é mostrado como texto em `<pre>` com quebra de linha, nunca como HTML.
- **Projetos**: como 12.2. No detalhe, a próxima tarefa vem destacada.
- **Configuração**: uma seção por formulário. A senha nunca volta para a tela; o campo mostra `guardada no cofre` quando existe.

---

## 13. Segurança local

1. Escutar só em `127.0.0.1`.
2. Recusar com 403 qualquer requisição cujo `Host` não seja `127.0.0.1:<porta>` ou `localhost:<porta>` (proteção contra DNS rebinding).
3. Em métodos que não são GET: exigir `Origin` igual a `http://127.0.0.1:<porta>` ou `http://localhost:<porta>`, ou ausente com `Sec-Fetch-Site: same-origin`; e exigir o cabeçalho `X-CSRF-Token` igual ao token gerado na inicialização (32 bytes aleatórios, hex). O layout coloca `hx-headers='{"X-CSRF-Token":"..."}'` no `<body>`.
4. Cabeçalhos em toda resposta: `Content-Security-Policy: default-src 'self'; style-src 'self'; script-src 'self'; frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`.
5. Todo texto vindo de e-mail passa pelo escape do `html/template`. Proibido `template.HTML` com conteúdo de e-mail.
6. Sem login na v0.1 (a porta só é alcançável do próprio PC). O login chega com o painel da chefe.

---

## 14. Testes obrigatórios

### 14.1 Unitários

- `itens.Calcular`: tabela com pelo menos 12 casos, cobrindo cada faixa de prazo, sem prazo, vencido, solicitante com e sem casamento, parado 0/15/30/60 dias, cada tipo. Conferir `score` e cada `txt`.
- `itens.MudarEstado`: todas as transições permitidas passam; pelo menos 6 proibidas falham sem gravar nada; evento gravado em cada sucesso.
- Encalhados: item com 91 dias encalha; ao mudar de estado, desencalha.
- Aguardando: entrar sem data falha; entrar com data passada falha; sair limpa os dois campos e o evento guarda os valores antigos; o agendador devolve para `triado` no dia seguinte à próxima checagem.
- Silêncio: com início 22:00 e fim 07:00, 23:30 e 06:59 estão no silêncio e 07:00 e 21:59 não; com início 12:00 e fim 13:00, o intervalo não atravessa a meia-noite. Função pura `agendador.EmSilencio(agora, inicio, fim) bool`.
- Notas: marcador com remetente certo vira nota; com outro remetente vira e-mail; marcador em minúsculas funciona; título vazio cai na primeira linha do corpo.
- Conversa: resposta com `In-Reply-To` anexa ao item; com só `References` também; item `concluido` volta para `triado`.
- Foco: abrir com 7 falha; trocar mantém a posição e grava "Entrou urgente"; fechar exige todas resolvidas; concluir item `no_foco` por IMAP marca a escolha `feito`.
- Extração de corpo: `text/plain` simples, `multipart/alternative`, só HTML, assunto com `=?UTF-8?B?...?=` e `=?ISO-8859-1?Q?...?=`.

### 14.2 Integração IMAP

Usar o servidor em memória `github.com/emersion/go-imap/v2/imapserver/imapmemserver` (só nos testes). Cenários: primeira sincronização, incremental, `UIDVALIDITY` trocado, flag `\Answered` aparece, mensagem removida, mensagem acima de 5 MB. Ao final de cada cenário, conferir que **nenhuma flag mudou no servidor** (em especial `\Seen` continua ausente).

### 14.3 Invariantes (teste em `internal/invariantes_test.go`)

Percorrer todos os `.go` do repositório (exceto `_test.go`) e falhar se aparecer:
- `"net/smtp"` em qualquer lugar;
- em `internal/fonte/imap/`: `.Store(`, `.Copy(`, `.Move(`, `.Expunge(`, `.Append(`, `.Create(`, `.Delete(`, `.Rename(`, `.Subscribe(`;
- `Select(` sem `ReadOnly: true` na mesma chamada em `internal/fonte/imap/`;
- `net.Listen` ou `ListenAndServe` com endereço que não comece com `127.0.0.1`.

### 14.4 HTTP

- Requisição com `Host: evil.com` → 403.
- POST sem `X-CSRF-Token` → 403; com token certo → 200.
- E-mail com `<script>` no assunto aparece escapado na triagem.

---

## 15. Ordem de trabalho

Cada etapa termina com `go vet ./...` e `go test ./...` passando e com o build para Windows funcionando. Não começar a próxima sem a anterior pronta.

| # | Etapa | Pronta quando |
|---|---|---|
| 1 | Esqueleto: `main`, flags, pasta de dados, banco, migração 0001, config padrão, servidor só com `/` dizendo "TARS" e `/static`, segurança da seção 13, desligamento limpo | `tars --abrir` abre a página; testes 14.3 e 14.4 (exceto o de e-mail) passam |
| 2 | Layout, CSS, menu e indicador de frescor (fixo em "nunca sincronizado") | as 4 páginas do menu abrem, vazias, nos temas claro e escuro |
| 3 | Projetos e tarefas (seções 6.2 e 8) | criar projeto, criar 3 tarefas, reordenar, concluir uma, ver progresso e próxima tarefa |
| 4 | Itens, estados, score, encalhados, triagem, página do item, nota colada, item manual (6, 9, 12) | testes 14.1 de score, estados, encalhados passam; triagem funciona com itens manuais |
| 5 | Configuração completa e cofre (5.3, 12.2) | salvar IMAP, testar conexão, editar pesos e ver o score mudar |
| 6 | Sincronização IMAP (7) | testes 14.1 de notas, conversa e corpo, e 14.2 inteiro passam; com um servidor real, e-mails aparecem em Novos e continuam não lidos no Expresso |
| 7 | Foco do dia (11) | abrir com 6, trocar 1, marcar 3 feitos, fechar com justificativas; testes de foco passam |
| 8 | Agendador e backup (10) | deixar rodando 1 h: sincroniza sozinho, recalcula, cria 1 backup; reiniciar não cria outro backup |
| 9 | `docs/instalar.md` (4.5, configurar e-mail, onde ficam os dados, como restaurar um backup) | o usuário instala no Windows seguindo só o documento |

---

## 16. Critério de aceite da v0.1

1. Uma semana de uso sem que nenhum e-mail apareça como lido no Expresso por causa do TARS.
2. Todo e-mail da caixa de entrada dos últimos 30 dias, fora os filtrados, aparece como item ou anexado a uma conversa.
3. Uma nota enviada do celular com `[TARS]` aparece em Novos em até `imap.intervalo_min` minutos.
4. Abrir e fechar o dia leva menos de 3 minutos cada.
5. Cada item da fila mostra por que está naquela posição.
6. O binário roda no Windows e no Linux a partir do mesmo código.
