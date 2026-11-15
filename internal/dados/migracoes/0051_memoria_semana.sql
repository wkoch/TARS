-- Etapa 6 da memória (spec-memoria-aprendizado.md 6, 7, 9 e 16).

-- O que o Jev respondeu antes do limiar, para aprender o limiar depois.
ALTER TABLE sugestao ADD COLUMN projeto_bruto TEXT NOT NULL DEFAULT '';
ALTER TABLE sugestao ADD COLUMN projeto_prob REAL NOT NULL DEFAULT 0;
ALTER TABLE sugestao ADD COLUMN projeto_cabe REAL NOT NULL DEFAULT 0;

-- Cada ajuste de limiar do Jev: só acrescentado.
CREATE TABLE jev_limiar (
  id INTEGER PRIMARY KEY,
  pergunta TEXT NOT NULL,
  limiar REAL NOT NULL,
  anterior REAL NOT NULL,
  acerto REAL NOT NULL,
  n INTEGER NOT NULL,
  atualizado_em TEXT NOT NULL
);

-- Diário: a foto da semana (métricas e o que mudou), uma por semana.
CREATE TABLE diario_semana (
  semana TEXT PRIMARY KEY,
  texto_json TEXT NOT NULL,
  criado_em TEXT NOT NULL
);

-- Benchmark do modelo de memória: uma linha por modelo por rodada.
CREATE TABLE memoria_benchmark (
  id INTEGER PRIMARY KEY,
  rodada TEXT NOT NULL,
  modelo TEXT NOT NULL,
  casos INTEGER NOT NULL,
  acertos INTEGER NOT NULL,
  invalidas INTEGER NOT NULL DEFAULT 0,
  custo_usd REAL NOT NULL DEFAULT 0,
  em TEXT NOT NULL
);

INSERT OR IGNORE INTO config(chave, valor) VALUES ('ia.descartavel_min', '0.8');
