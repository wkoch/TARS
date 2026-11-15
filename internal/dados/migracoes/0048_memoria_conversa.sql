-- tars:sem-chaves-estrangeiras
-- Memória de conversa de curto prazo (spec-memoria-aprendizado.md 3.4): o
-- resumo rolante da conversa e até onde ele já cobre. A chamada à IA ganha a
-- finalidade 'memoria' (teto próprio, memoria.teto_dia_usd) e a medida dos
-- tokens de memória. O CHECK só muda reconstruindo a tabela.
ALTER TABLE conversa ADD COLUMN resumo TEXT NOT NULL DEFAULT '';
ALTER TABLE conversa ADD COLUMN resumido_ate INTEGER NOT NULL DEFAULT 0;
ALTER TABLE conversa ADD COLUMN extraida_ate INTEGER NOT NULL DEFAULT 0;

CREATE TABLE chamada_ia_nova (
  id INTEGER PRIMARY KEY,
  em TEXT NOT NULL,
  finalidade TEXT NOT NULL CHECK (finalidade IN ('teste','triagem','prompt','biblioteca','avaliacao','agente','memoria')),
  modelo TEXT NOT NULL,
  provedor TEXT NOT NULL DEFAULT '',
  tokens_entrada INTEGER NOT NULL DEFAULT 0,
  tokens_saida INTEGER NOT NULL DEFAULT 0,
  custo_usd REAL NOT NULL DEFAULT 0,
  duracao_ms INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL CHECK (status IN ('ok','erro','teto','json_invalido')),
  erro TEXT,
  item_id INTEGER REFERENCES item(id) ON DELETE SET NULL,
  prompt_id INTEGER,
  plano_id INTEGER,
  memoria_tokens INTEGER NOT NULL DEFAULT 0
);
INSERT INTO chamada_ia_nova(id, em, finalidade, modelo, provedor, tokens_entrada, tokens_saida, custo_usd, duracao_ms, status, erro, item_id, prompt_id, plano_id)
  SELECT id, em, finalidade, modelo, provedor, tokens_entrada, tokens_saida, custo_usd, duracao_ms, status, erro, item_id, prompt_id, plano_id FROM chamada_ia;
DROP TABLE chamada_ia;
ALTER TABLE chamada_ia_nova RENAME TO chamada_ia;
CREATE INDEX chamada_ia_em ON chamada_ia(em);

INSERT OR IGNORE INTO config(chave, valor) VALUES ('memoria.teto_dia_usd', '0.15');
