-- tars:sem-chaves-estrangeiras
-- Delegar (spec-delegacao-assistente.md, 15/11/2026): o item delegado fica em
-- aguardando com a data em que foi delegado, e a linha da folha delegada
-- ganha o resultado 'delegado', que libera a posição como 'trocado'.
ALTER TABLE item ADD COLUMN delegado_em TEXT;
CREATE TABLE escolha_nova (
  id INTEGER PRIMARY KEY,
  data TEXT NOT NULL REFERENCES dia(data),
  posicao INTEGER NOT NULL CHECK (posicao BETWEEN 1 AND 6),
  item_id INTEGER NOT NULL REFERENCES item(id),
  resultado TEXT CHECK (resultado IN ('feito','nao_feito','trocado','delegado')),
  categoria_id INTEGER REFERENCES categoria_justificativa(id),
  justificativa TEXT NOT NULL DEFAULT '',
  substituida_por INTEGER REFERENCES escolha(id),
  criado_em TEXT NOT NULL,
  resolvido_em TEXT
);
INSERT INTO escolha_nova(id, data, posicao, item_id, resultado, categoria_id, justificativa, substituida_por, criado_em, resolvido_em)
  SELECT id, data, posicao, item_id, resultado, categoria_id, justificativa, substituida_por, criado_em, resolvido_em FROM escolha;
DROP TABLE escolha;
ALTER TABLE escolha_nova RENAME TO escolha;
CREATE UNIQUE INDEX escolha_item_dia ON escolha(data, item_id)
  WHERE resultado IS NULL OR resultado IN ('feito','nao_feito');
CREATE UNIQUE INDEX escolha_posicao_aberta ON escolha(data, posicao) WHERE resultado IS NULL;
