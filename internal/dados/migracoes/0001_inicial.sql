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
