ALTER TABLE documento ADD COLUMN projeto_id INTEGER REFERENCES projeto(id);
ALTER TABLE documento ADD COLUMN pasta TEXT NOT NULL DEFAULT '';
ALTER TABLE documento ADD COLUMN origem TEXT NOT NULL DEFAULT '';
ALTER TABLE documento ADD COLUMN ausente INTEGER NOT NULL DEFAULT 0 CHECK(ausente IN(0,1));
CREATE TABLE biblioteca_pasta(
 id INTEGER PRIMARY KEY,
 projeto_id INTEGER REFERENCES projeto(id),
 caminho TEXT NOT NULL,
 monitorada INTEGER NOT NULL DEFAULT 0 CHECK(monitorada IN(0,1))
);
CREATE UNIQUE INDEX biblioteca_pasta_escopo ON biblioteca_pasta(COALESCE(projeto_id,0),caminho);
CREATE TABLE projeto_biblioteca(
 projeto_id INTEGER PRIMARY KEY REFERENCES projeto(id),
 diretorio TEXT NOT NULL,
 ativa INTEGER NOT NULL DEFAULT 1 CHECK(ativa IN(0,1)),
 verificado_em TEXT NOT NULL DEFAULT '',
 erro TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX documento_origem_projeto ON documento(projeto_id,origem) WHERE origem<>'';
ALTER TABLE pergunta_biblioteca ADD COLUMN projeto_id INTEGER REFERENCES projeto(id);
