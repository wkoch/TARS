CREATE TABLE IF NOT EXISTS itens (
    id INTEGER PRIMARY KEY,
    fonte TEXT NOT NULL CHECK(fonte IN ('ticktick','eprotocolo','workflow','conecta')),
    referencia TEXT NOT NULL,
    titulo TEXT NOT NULL,
    detalhe TEXT NOT NULL DEFAULT '',
    link TEXT NOT NULL DEFAULT '',
    ocorrido INTEGER NOT NULL DEFAULT 0,
    visto INTEGER NOT NULL,
    presente INTEGER NOT NULL DEFAULT 1,
    concluido INTEGER NOT NULL DEFAULT 0,
    foco TEXT NOT NULL DEFAULT '' CHECK(foco IN ('','normal','agora')),
    marcado INTEGER NOT NULL DEFAULT 0,
    pedido TEXT NOT NULL DEFAULT '',
    tick_id TEXT UNIQUE,
    projeto TEXT NOT NULL DEFAULT '',
    prazo TEXT NOT NULL DEFAULT '',
    UNIQUE(fonte, referencia)
);

CREATE TABLE IF NOT EXISTS delegacoes (
    id INTEGER PRIMARY KEY,
    item INTEGER NOT NULL REFERENCES itens(id),
    pessoa TEXT NOT NULL,
    motivo TEXT NOT NULL,
    criado INTEGER NOT NULL,
    previsto TEXT NOT NULL,
    retornou INTEGER NOT NULL DEFAULT 0,
    resultado TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS delegacao_aberta ON delegacoes(item) WHERE retornou = 0;

CREATE TABLE IF NOT EXISTS mudancas_delegacao (
    id INTEGER PRIMARY KEY,
    delegacao INTEGER NOT NULL REFERENCES delegacoes(id),
    ocorrido INTEGER NOT NULL,
    anterior TEXT NOT NULL,
    novo TEXT NOT NULL,
    motivo TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS projetos (
    id TEXT PRIMARY KEY,
    nome TEXT NOT NULL,
    cor TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS capturas (
    grupo TEXT NOT NULL,
    pagina INTEGER NOT NULL,
    ocorrido INTEGER NOT NULL,
    PRIMARY KEY(grupo, pagina)
);
CREATE TABLE IF NOT EXISTS capturas_itens (
    grupo TEXT NOT NULL,
    item INTEGER NOT NULL REFERENCES itens(id),
    visto INTEGER NOT NULL,
    PRIMARY KEY(grupo, item)
);

CREATE TABLE IF NOT EXISTS config (
    chave TEXT PRIMARY KEY,
    valor TEXT NOT NULL
);
