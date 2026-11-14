-- Prompts agendados (v0.3): textos do dono que rodam numa recorrência, com um contexto
-- escolhido, e cujo resultado vira uma nota na Triagem.
CREATE TABLE prompt (
  id INTEGER PRIMARY KEY,
  nome TEXT NOT NULL,
  texto TEXT NOT NULL,
  recorrencia TEXT NOT NULL,                  -- expressão do pacote cron
  contexto TEXT NOT NULL DEFAULT 'nenhum',    -- nenhum | fila | novos_24h | projeto:<id> | foco_7d
  modelo TEXT NOT NULL DEFAULT '',            -- vazio = ia.modelo_forte
  ativo INTEGER NOT NULL DEFAULT 1,
  proxima TEXT,                               -- RFC 3339 UTC da próxima execução
  criado_em TEXT NOT NULL,
  atualizado_em TEXT NOT NULL
);
CREATE TABLE execucao (
  id INTEGER PRIMARY KEY,
  prompt_id INTEGER NOT NULL REFERENCES prompt(id) ON DELETE CASCADE,
  agendada_para TEXT NOT NULL,
  iniciada_em TEXT,
  concluida_em TEXT,
  status TEXT NOT NULL DEFAULT 'pendente' CHECK (status IN ('pendente','ok','erro','pulada')),
  erro TEXT,
  item_id INTEGER REFERENCES item(id) ON DELETE SET NULL
);
CREATE INDEX execucao_prompt ON execucao(prompt_id, id);
