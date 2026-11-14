-- Triagem pela IA: uma sugestão atual por item. Nada aqui altera o item sozinho, exceto a
-- urgência, que entra no score (peso.sinal_ia). Projeto e ação só valem com o aceite do dono.
CREATE TABLE sugestao (
  id INTEGER PRIMARY KEY,
  item_id INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  criada_em TEXT NOT NULL,
  modelo TEXT NOT NULL,
  urgencia REAL NOT NULL DEFAULT 0 CHECK (urgencia BETWEEN 0 AND 1),
  urgencia_conf REAL NOT NULL DEFAULT 0,
  acao TEXT NOT NULL DEFAULT '' CHECK (acao IN ('','responder','decidir','assinar','ler','aguardar')),
  acao_conf REAL NOT NULL DEFAULT 0,
  projeto_id INTEGER REFERENCES projeto(id) ON DELETE SET NULL,
  projeto_conf REAL NOT NULL DEFAULT 0,
  descartavel REAL NOT NULL DEFAULT 0,
  tem_prazo REAL NOT NULL DEFAULT 0,
  estado TEXT NOT NULL DEFAULT 'pendente' CHECK (estado IN ('pendente','aceita','corrigida','ignorada')),
  projeto_estado TEXT NOT NULL DEFAULT '' CHECK (projeto_estado IN ('','aceita','ignorada'))
);
CREATE UNIQUE INDEX sugestao_item ON sugestao(item_id);

-- O que o dono escolheu diante de cada sugestão: serve para medir o acerto e comparar modelos.
CREATE TABLE caso (
  id INTEGER PRIMARY KEY,
  sugestao_id INTEGER NOT NULL REFERENCES sugestao(id) ON DELETE CASCADE,
  criado_em TEXT NOT NULL,
  campo TEXT NOT NULL CHECK (campo IN ('projeto','acao','urgencia','descarte')),
  sugerido TEXT NOT NULL,
  escolhido TEXT NOT NULL
);
