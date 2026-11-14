-- Intenção persistida antes do MOVE. Operações incertas nunca são repetidas.
CREATE TABLE lixeira_operacao (
 id INTEGER PRIMARY KEY,
 alvos TEXT NOT NULL,
 destino TEXT NOT NULL,
 estado TEXT NOT NULL CHECK(estado IN ('preparada','movida','concluida','cancelada')),
 criado_em TEXT NOT NULL
);
