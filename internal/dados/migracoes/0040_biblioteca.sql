CREATE TABLE documento (
  id INTEGER PRIMARY KEY,
  titulo TEXT NOT NULL,
  descricao TEXT NOT NULL DEFAULT '',
  cor TEXT NOT NULL DEFAULT '#2a55b8',   -- uma das 6 cores dos projetos
  versao_atual INTEGER,                  -- versao.id
  arquivado INTEGER NOT NULL DEFAULT 0,
  criado_em TEXT NOT NULL,
  atualizado_em TEXT NOT NULL
);

CREATE TABLE versao (
  id INTEGER PRIMARY KEY,
  documento_id INTEGER NOT NULL REFERENCES documento(id) ON DELETE CASCADE,
  numero INTEGER NOT NULL,
  nome_original TEXT NOT NULL,
  extensao TEXT NOT NULL,
  tamanho INTEGER NOT NULL,
  sha256 TEXT NOT NULL,
  nota TEXT NOT NULL DEFAULT '',         -- "o que mudou", escrito por você
  aviso TEXT NOT NULL DEFAULT '',        -- aviso da conversão
  criado_em TEXT NOT NULL,
  UNIQUE (documento_id, numero),
  UNIQUE (documento_id, sha256)
);

CREATE TABLE tag (
  id INTEGER PRIMARY KEY,
  nome TEXT NOT NULL UNIQUE,
  cor TEXT NOT NULL DEFAULT '#0e7482'
);

CREATE TABLE documento_tag (
  documento_id INTEGER NOT NULL REFERENCES documento(id) ON DELETE CASCADE,
  tag_id INTEGER NOT NULL REFERENCES tag(id) ON DELETE CASCADE,
  PRIMARY KEY (documento_id, tag_id)
);

CREATE VIRTUAL TABLE trecho USING fts5(
  titulo, secao, texto,
  documento_id UNINDEXED, versao_id UNINDEXED, ordem UNINDEXED,
  tokenize = 'unicode61 remove_diacritics 2'
);
INSERT INTO config(chave,valor) VALUES ('biblioteca.pdftotext',''),('biblioteca.trecho_max','1200'),('biblioteca.sobreposicao','150');
