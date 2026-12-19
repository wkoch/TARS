CREATE TABLE IF NOT EXISTS itens (
    id INTEGER PRIMARY KEY,
    fonte TEXT NOT NULL CHECK(fonte IN ('tars','eprotocolo','workflow','conecta')),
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
    tarefa INTEGER NOT NULL DEFAULT 0 CHECK(tarefa IN (0,1)),
    titulo_tarefa TEXT NOT NULL DEFAULT '',
    descricao_tarefa TEXT NOT NULL DEFAULT '',
    prazo_tarefa TEXT NOT NULL DEFAULT '',
    prioridade INTEGER NOT NULL DEFAULT 0 CHECK(prioridade BETWEEN 0 AND 3),
    secao INTEGER REFERENCES secoes(id) ON DELETE SET NULL,
    removido INTEGER NOT NULL DEFAULT 0,
    projeto TEXT NOT NULL DEFAULT '',
    prazo TEXT NOT NULL DEFAULT '',
    UNIQUE(fonte, referencia)
);

CREATE INDEX IF NOT EXISTS tarefas_recentes ON itens(ocorrido DESC, id DESC) WHERE tarefa=1;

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
    cor TEXT NOT NULL,
    descricao TEXT NOT NULL DEFAULT '',
    arquivado INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS secoes (
    id INTEGER PRIMARY KEY,
    projeto TEXT NOT NULL REFERENCES projetos(id),
    nome TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS subtarefas (
    id INTEGER PRIMARY KEY,
    item INTEGER NOT NULL REFERENCES itens(id),
    titulo TEXT NOT NULL,
    concluida INTEGER NOT NULL DEFAULT 0 CHECK(concluida IN (0,1))
);
CREATE INDEX IF NOT EXISTS subtarefas_item ON subtarefas(item, id);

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

CREATE TABLE IF NOT EXISTS notas_atividade (
    id INTEGER PRIMARY KEY,
    item INTEGER NOT NULL REFERENCES itens(id),
    tipo TEXT NOT NULL CHECK(tipo IN ('nota','parcial','conclusao')),
    texto TEXT NOT NULL,
    criado INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS notas_por_atividade ON notas_atividade(item,id DESC);

CREATE TABLE IF NOT EXISTS correio_triagem (
    item INTEGER PRIMARY KEY REFERENCES itens(id),
    texto TEXT NOT NULL DEFAULT '',
    direto INTEGER NOT NULL DEFAULT 0,
    copia INTEGER NOT NULL DEFAULT 0,
    mencao INTEGER NOT NULL DEFAULT 0,
    ruido INTEGER NOT NULL DEFAULT 0,
    manual TEXT NOT NULL DEFAULT '' CHECK(manual IN ('','ruido','manter','importante'))
);

CREATE TABLE IF NOT EXISTS organizacao_vinculos (
    origem TEXT PRIMARY KEY,
    item INTEGER UNIQUE REFERENCES itens(id),
    titulo TEXT NOT NULL,
    fonte TEXT NOT NULL,
    inicio TEXT NOT NULL DEFAULT '',
    fim TEXT NOT NULL DEFAULT '',
    presente INTEGER NOT NULL DEFAULT 1,
    assinatura TEXT NOT NULL DEFAULT '',
    projeto TEXT REFERENCES projetos(id),
    secao INTEGER REFERENCES secoes(id) ON DELETE SET NULL,
    tarefa INTEGER REFERENCES itens(id),
    movido INTEGER NOT NULL DEFAULT 0,
    bloqueado INTEGER NOT NULL DEFAULT 0,
    motivo TEXT NOT NULL DEFAULT '',
    alterado INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS organizacao_por_projeto ON organizacao_vinculos(projeto);
CREATE TABLE IF NOT EXISTS organizacao_historico (
    id INTEGER PRIMARY KEY,
    origem TEXT NOT NULL REFERENCES organizacao_vinculos(origem),
    ocorrido INTEGER NOT NULL,
    titulo TEXT NOT NULL,
    projeto TEXT NOT NULL,
    tarefa TEXT NOT NULL,
    motivo TEXT NOT NULL,
    acao TEXT NOT NULL CHECK(acao IN ('vincular','desfazer','manual'))
);

CREATE TABLE IF NOT EXISTS delegacoes_equipe (
    delegacao INTEGER PRIMARY KEY REFERENCES delegacoes(id),
    destino TEXT NOT NULL,
    usuario TEXT NOT NULL,
    aceita INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS delegacoes_por_destino ON delegacoes_equipe(destino,delegacao);

CREATE TABLE IF NOT EXISTS notas_delegacao (
    nota INTEGER PRIMARY KEY REFERENCES notas_atividade(id),
    delegacao INTEGER NOT NULL REFERENCES delegacoes(id),
    autor TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS plano_correcoes (
    item INTEGER NOT NULL REFERENCES itens(id),
    delegacao INTEGER NOT NULL,
    dia TEXT NOT NULL,
    acao TEXT NOT NULL CHECK(acao IN ('priorizar','adiar','cobrada')),
    texto TEXT NOT NULL,
    criada INTEGER NOT NULL,
    PRIMARY KEY(item, delegacao, dia)
);

CREATE INDEX IF NOT EXISTS plano_correcoes_por_dia ON plano_correcoes(dia);
CREATE INDEX IF NOT EXISTS plano_mensagens_recentes ON itens(ocorrido DESC,id DESC)
    WHERE fonte='conecta' AND removido=0;

CREATE TABLE IF NOT EXISTS plano_preferencias (
    id INTEGER PRIMARY KEY,
    texto TEXT NOT NULL,
    criada INTEGER NOT NULL,
    revogada INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS plano_decisoes (
    assinatura TEXT PRIMARY KEY,
    decisao TEXT NOT NULL,
    contexto TEXT NOT NULL,
    criada INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS notas_por_delegacao ON notas_delegacao(delegacao,nota);
