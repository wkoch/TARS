ALTER TABLE avaliacao RENAME TO avaliacao_anterior;
CREATE TABLE avaliacao (
 id INTEGER PRIMARY KEY, rodada TEXT NOT NULL, tarefa TEXT NOT NULL CHECK(tarefa IN ('triagem','plano','prazo','casos')),
 modelo TEXT NOT NULL,n INTEGER NOT NULL,acerto REAL NOT NULL,invalidas INTEGER NOT NULL DEFAULT 0,
 lat_p50_ms INTEGER NOT NULL DEFAULT 0,lat_p95_ms INTEGER NOT NULL DEFAULT 0,custo_total REAL NOT NULL DEFAULT 0,
 custo_mil REAL NOT NULL DEFAULT 0,detalhe TEXT NOT NULL DEFAULT '{}'
);
INSERT INTO avaliacao SELECT * FROM avaliacao_anterior;
DROP TABLE avaliacao_anterior;
CREATE INDEX avaliacao_rodada ON avaliacao(rodada);
