-- Benchmark de modelos (v0.3): resultado de cada modelo em cada tarefa, por rodada.
CREATE TABLE avaliacao (
  id INTEGER PRIMARY KEY,
  rodada TEXT NOT NULL,                  -- RFC 3339 do início da rodada
  tarefa TEXT NOT NULL CHECK (tarefa IN ('triagem','plano')),
  modelo TEXT NOT NULL,
  n INTEGER NOT NULL,                    -- casos executados
  acerto REAL NOT NULL,                  -- 0 a 1
  invalidas INTEGER NOT NULL DEFAULT 0,  -- respostas fora do formato ou com erro
  lat_p50_ms INTEGER NOT NULL DEFAULT 0,
  lat_p95_ms INTEGER NOT NULL DEFAULT 0,
  custo_total REAL NOT NULL DEFAULT 0,
  custo_mil REAL NOT NULL DEFAULT 0,     -- custo por mil casos
  detalhe TEXT NOT NULL DEFAULT '{}'     -- acerto por campo (JSON)
);
CREATE INDEX avaliacao_rodada ON avaliacao(rodada);
