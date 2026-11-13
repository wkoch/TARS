INSERT INTO fonte(id) VALUES ('eprotocolo'), ('workflow');

ALTER TABLE item ADD COLUMN referencia TEXT NOT NULL DEFAULT '';   -- número do protocolo, do chamado ou do documento
ALTER TABLE item ADD COLUMN do_setor INTEGER NOT NULL DEFAULT 0;   -- 1 = está na fila do setor, sem dono
ALTER TABLE item ADD COLUMN extra TEXT NOT NULL DEFAULT '{}';      -- JSON com os campos da fonte (8.x)
ALTER TABLE item ADD COLUMN saiu_da_fonte TEXT;                    -- RFC 3339; NULL = está na lista da fonte

CREATE TABLE captura (
  id INTEGER PRIMARY KEY,
  fonte TEXT NOT NULL REFERENCES fonte(id),
  lista TEXT NOT NULL,          -- ver 6.2
  escopo TEXT NOT NULL,         -- chave estável do escopo, ex.: 'local=APPA/COSIST;sit=T;tipo=D;ano='
  pagina INTEGER NOT NULL DEFAULT 1,
  paginas INTEGER NOT NULL DEFAULT 1,
  total INTEGER,                -- "Total de N registros" quando a página informa
  linhas INTEGER NOT NULL,      -- linhas lidas
  completa INTEGER NOT NULL,    -- 1 = a lista inteira veio nesta captura
  divergente INTEGER NOT NULL DEFAULT 0,  -- 1 = linhas lidas ≠ total informado
  erro TEXT,                    -- leitura falhou; nada foi aplicado
  recebida_em TEXT NOT NULL
);
CREATE INDEX captura_lista ON captura(fonte, lista, escopo, recebida_em);

CREATE TABLE captura_html (     -- HTML já limpo (sem script), guardado por 7 dias para reprocessar
  captura_id INTEGER NOT NULL REFERENCES captura(id) ON DELETE CASCADE,
  parte TEXT NOT NULL,          -- id da tabela ou 'detalhe'
  html TEXT NOT NULL,
  PRIMARY KEY (captura_id, parte)
);

CREATE TABLE registro (         -- última versão conhecida de cada linha de cada lista
  id INTEGER PRIMARY KEY,
  fonte TEXT NOT NULL,
  lista TEXT NOT NULL,
  escopo TEXT NOT NULL,
  chave TEXT NOT NULL,          -- número do protocolo, iid do chamado, id do trâmite
  dados TEXT NOT NULL,          -- JSON da linha lida (8.x)
  visto_primeiro TEXT NOT NULL,
  visto_ultimo TEXT NOT NULL,
  ausente_desde TEXT,           -- preenchido quando some de uma captura completa
  UNIQUE (fonte, lista, escopo, chave)
);
CREATE INDEX registro_presentes ON registro(fonte, lista, escopo, ausente_desde);

CREATE TABLE faxina_lote (
  id TEXT PRIMARY KEY,          -- ex.: 'arquivar:APPA/COSIST'
  tarefa_item_id INTEGER REFERENCES item(id) ON DELETE SET NULL,
  criado_em TEXT NOT NULL
);
