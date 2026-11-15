-- Episódios e lembranças (spec-memoria-aprendizado.md 3.5 e 3.6).

-- Episódios: índice FTS5 sem conteúdo sobre o que já está no banco. Não copia
-- o texto; o rowid aponta a origem: rowid = id * 8 + tipo
-- (1 mensagem do assistente, 2 item, 3 linha do dia com motivo, 4 e-mail).
CREATE VIRTUAL TABLE episodio_fts USING fts5(texto, content='', contentless_delete=1, tokenize='unicode61 remove_diacritics 2');

CREATE TRIGGER episodio_msg_ai AFTER INSERT ON conversa_msg WHEN trim(new.texto) <> '' BEGIN
  INSERT INTO episodio_fts(rowid, texto) VALUES (new.id * 8 + 1, new.texto);
END;
CREATE TRIGGER episodio_msg_ad AFTER DELETE ON conversa_msg BEGIN
  DELETE FROM episodio_fts WHERE rowid = old.id * 8 + 1;
END;

CREATE TRIGGER episodio_item_ai AFTER INSERT ON item BEGIN
  INSERT INTO episodio_fts(rowid, texto) VALUES (new.id * 8 + 2, new.titulo || ' ' || COALESCE(new.resumo, ''));
END;
CREATE TRIGGER episodio_item_au AFTER UPDATE OF titulo, resumo ON item BEGIN
  DELETE FROM episodio_fts WHERE rowid = old.id * 8 + 2;
  INSERT INTO episodio_fts(rowid, texto) VALUES (new.id * 8 + 2, new.titulo || ' ' || COALESCE(new.resumo, ''));
END;
CREATE TRIGGER episodio_item_ad AFTER DELETE ON item BEGIN
  DELETE FROM episodio_fts WHERE rowid = old.id * 8 + 2;
END;

CREATE TRIGGER episodio_escolha_au AFTER UPDATE OF justificativa ON escolha BEGIN
  DELETE FROM episodio_fts WHERE rowid = old.id * 8 + 3;
  INSERT INTO episodio_fts(rowid, texto) SELECT new.id * 8 + 3, new.justificativa WHERE trim(new.justificativa) <> '';
END;
CREATE TRIGGER episodio_escolha_ad AFTER DELETE ON escolha BEGIN
  DELETE FROM episodio_fts WHERE rowid = old.id * 8 + 3;
END;

-- E-mail ligado a item: assunto e os primeiros 800 caracteres do corpo.
CREATE TRIGGER episodio_email_ai AFTER INSERT ON item_email BEGIN
  DELETE FROM episodio_fts WHERE rowid = new.email_id * 8 + 4;
  INSERT INTO episodio_fts(rowid, texto) SELECT e.id * 8 + 4, e.assunto || ' ' || substr(e.corpo_texto, 1, 800) FROM email e WHERE e.id = new.email_id;
END;
CREATE TRIGGER episodio_email_ad AFTER DELETE ON item_email BEGIN
  DELETE FROM episodio_fts WHERE rowid = old.email_id * 8 + 4;
END;

INSERT INTO episodio_fts(rowid, texto) SELECT id * 8 + 1, texto FROM conversa_msg WHERE trim(texto) <> '';
INSERT INTO episodio_fts(rowid, texto) SELECT id * 8 + 2, titulo || ' ' || COALESCE(resumo, '') FROM item;
INSERT INTO episodio_fts(rowid, texto) SELECT id * 8 + 3, justificativa FROM escolha WHERE trim(justificativa) <> '';
INSERT INTO episodio_fts(rowid, texto) SELECT e.id * 8 + 4, e.assunto || ' ' || substr(e.corpo_texto, 1, 800) FROM email e WHERE e.id IN (SELECT email_id FROM item_email);

-- Lembranças: notas atômicas. Só internal/memoria escreve aqui.
CREATE TABLE lembranca (
  id INTEGER PRIMARY KEY,
  texto TEXT NOT NULL CHECK (length(texto) BETWEEN 1 AND 400),
  tipo TEXT NOT NULL CHECK (tipo IN ('preferencia','fato','decisao','pessoa','procedimento')),
  escopo TEXT NOT NULL DEFAULT 'global',
  origem_tipo TEXT NOT NULL CHECK (origem_tipo IN ('conversa','dono','email','evento','documento')),
  origem_id INTEGER,
  criada_em TEXT NOT NULL,
  atualizada_em TEXT NOT NULL,
  usos INTEGER NOT NULL DEFAULT 0,
  calor REAL NOT NULL DEFAULT 0,
  ultimo_uso TEXT,
  estado TEXT NOT NULL DEFAULT 'morna' CHECK (estado IN ('quente','morna','arquivada','substituida')),
  substituida_por INTEGER REFERENCES lembranca(id)
);
CREATE INDEX lembranca_estado ON lembranca(estado, calor);

CREATE VIRTUAL TABLE lembranca_fts USING fts5(texto, content='lembranca', content_rowid='id', tokenize='unicode61 remove_diacritics 2');
CREATE TRIGGER lembranca_ai AFTER INSERT ON lembranca BEGIN
  INSERT INTO lembranca_fts(rowid, texto) VALUES (new.id, new.texto);
END;
CREATE TRIGGER lembranca_ad AFTER DELETE ON lembranca BEGIN
  INSERT INTO lembranca_fts(lembranca_fts, rowid, texto) VALUES ('delete', old.id, old.texto);
END;
CREATE TRIGGER lembranca_au AFTER UPDATE OF texto ON lembranca BEGIN
  INSERT INTO lembranca_fts(lembranca_fts, rowid, texto) VALUES ('delete', old.id, old.texto);
  INSERT INTO lembranca_fts(rowid, texto) VALUES (new.id, new.texto);
END;

-- Cada uso pesa no calor com meia-vida de 21 dias.
CREATE TABLE lembranca_uso (
  lembranca_id INTEGER NOT NULL REFERENCES lembranca(id) ON DELETE CASCADE,
  em TEXT NOT NULL,
  pontos INTEGER NOT NULL
);
CREATE INDEX lembranca_uso_id ON lembranca_uso(lembranca_id, em);

INSERT OR IGNORE INTO config(chave, valor) VALUES ('memoria.orcamento_tokens', '700');
