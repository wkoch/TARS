-- Hábitos (spec-memoria-aprendizado, seção 4). Só internal/memoria escreve aqui.
-- Contadores por sinal e chave, alimentados pelo cursor no evento.
CREATE TABLE habito_conta (
  sinal TEXT NOT NULL CHECK (sinal IN ('destino','prioridade','projeto')),
  campo TEXT NOT NULL,
  valor TEXT NOT NULL,
  resultado TEXT NOT NULL,
  k INTEGER NOT NULL DEFAULT 0,
  ultima TEXT NOT NULL,
  PRIMARY KEY (sinal, campo, valor, resultado)
);

-- Cada item conta uma vez por sinal (a primeira decisão do dono sobre ele).
CREATE TABLE habito_obs (
  sinal TEXT NOT NULL,
  item_id INTEGER NOT NULL,
  resultado TEXT NOT NULL,
  em TEXT NOT NULL,
  PRIMARY KEY (sinal, item_id)
);

-- Um hábito por chave. O resultado é o que o dono mais faz com ela.
CREATE TABLE habito (
  id INTEGER PRIMARY KEY,
  sinal TEXT NOT NULL CHECK (sinal IN ('destino','prioridade','projeto')),
  campo TEXT NOT NULL,
  valor TEXT NOT NULL,
  resultado TEXT NOT NULL,
  n INTEGER NOT NULL,
  k INTEGER NOT NULL,
  limite_inferior REAL NOT NULL,
  efeito REAL NOT NULL DEFAULT 0,
  estado TEXT NOT NULL CHECK (estado IN ('observando','proposto','ativo','recusado','pausado')),
  proposto_em TEXT,
  decidido_em TEXT,
  adiado_ate TEXT,
  n_decisao INTEGER NOT NULL DEFAULT 0,
  ultima_evidencia TEXT NOT NULL,
  recentes TEXT NOT NULL DEFAULT '',
  contrarias INTEGER NOT NULL DEFAULT 0,
  aviso INTEGER NOT NULL DEFAULT 0 CHECK (aviso IN (0,1)),
  UNIQUE (sinal, campo, valor)
);
CREATE INDEX habito_estado ON habito(estado, sinal);

CREATE TABLE memoria_cursor (
  job TEXT PRIMARY KEY,
  ultimo_id INTEGER NOT NULL DEFAULT 0,
  rodou_em TEXT NOT NULL DEFAULT ''
);
