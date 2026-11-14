-- IA (v0.3): registro de cada chamada ao OpenRouter. Sem texto de pergunta nem de resposta:
-- só quem chamou, qual modelo, quanto custou e se deu certo.
INSERT INTO fonte(id) VALUES ('ia');

CREATE TABLE chamada_ia (
  id INTEGER PRIMARY KEY,
  em TEXT NOT NULL,                       -- RFC 3339 UTC
  finalidade TEXT NOT NULL CHECK (finalidade IN ('teste','triagem','prompt','biblioteca','avaliacao','agente')),
  modelo TEXT NOT NULL,
  provedor TEXT NOT NULL DEFAULT '',      -- quem atendeu (campo "provider" da resposta)
  tokens_entrada INTEGER NOT NULL DEFAULT 0,
  tokens_saida INTEGER NOT NULL DEFAULT 0,
  custo_usd REAL NOT NULL DEFAULT 0,      -- usage.cost da resposta
  duracao_ms INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL CHECK (status IN ('ok','erro','teto','json_invalido')),
  erro TEXT,
  item_id INTEGER REFERENCES item(id) ON DELETE SET NULL,
  prompt_id INTEGER
);
CREATE INDEX chamada_ia_em ON chamada_ia(em);
