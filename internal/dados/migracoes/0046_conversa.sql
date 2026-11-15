-- Assistente (spec-delegacao-assistente.md 3.2, 15/11/2026): a conversa do
-- painel flutuante. Uma conversa ativa; "Nova conversa" arquiva a atual.
CREATE TABLE conversa (
  id INTEGER PRIMARY KEY,
  criada_em TEXT NOT NULL,
  arquivada INTEGER NOT NULL DEFAULT 0 CHECK (arquivada IN (0,1))
);
CREATE TABLE conversa_msg (
  id INTEGER PRIMARY KEY,
  conversa_id INTEGER NOT NULL REFERENCES conversa(id),
  em TEXT NOT NULL,
  autor TEXT NOT NULL CHECK (autor IN ('dono','tars')),
  texto TEXT NOT NULL DEFAULT '',
  documento_id INTEGER REFERENCES documento(id) ON DELETE SET NULL,
  plano_id INTEGER REFERENCES plano(id) ON DELETE SET NULL
);
CREATE INDEX conversa_msg_conversa ON conversa_msg(conversa_id, id);
