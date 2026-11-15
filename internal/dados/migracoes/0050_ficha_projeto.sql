-- Fichas de projeto e e-mails lidos pela memória (spec-memoria-aprendizado.md 3.1 e 3.5).
-- Cada versão da ficha é uma linha nova: nada é sobrescrito. Só internal/memoria escreve aqui.
CREATE TABLE ficha_projeto (
  id INTEGER PRIMARY KEY,
  projeto_id INTEGER NOT NULL REFERENCES projeto(id) ON DELETE CASCADE,
  versao INTEGER NOT NULL,
  texto_json TEXT NOT NULL,
  criada_em TEXT NOT NULL,
  eventos_ate INTEGER NOT NULL DEFAULT 0,
  origem TEXT NOT NULL DEFAULT 'ciclo' CHECK (origem IN ('ciclo','volta')),
  UNIQUE (projeto_id, versao)
);

-- Cada e-mail é lido uma vez pela memória; resultado diz o que deu.
CREATE TABLE email_memoria (
  email_id INTEGER PRIMARY KEY REFERENCES email(id) ON DELETE CASCADE,
  em TEXT NOT NULL,
  resultado TEXT NOT NULL CHECK (resultado IN ('nada','lembranca','pulado'))
);
