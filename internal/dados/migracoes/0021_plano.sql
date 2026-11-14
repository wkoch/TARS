-- Plano de ações: a IA propõe, o dono aprova. Nada aqui executa por conta própria.
CREATE TABLE plano (
  id INTEGER PRIMARY KEY,
  criado_em TEXT NOT NULL,
  pedido TEXT NOT NULL,
  modelo TEXT NOT NULL,
  estado TEXT NOT NULL DEFAULT 'pendente' CHECK (estado IN ('pendente','aplicado','expirado','descartado')),
  resposta TEXT NOT NULL DEFAULT ''
);
CREATE TABLE plano_acao (
  id INTEGER PRIMARY KEY,
  plano_id INTEGER NOT NULL REFERENCES plano(id) ON DELETE CASCADE,
  ordem INTEGER NOT NULL,
  ferramenta TEXT NOT NULL,
  argumentos TEXT NOT NULL,                 -- JSON já validado pelo TARS
  resumo TEXT NOT NULL,                     -- frase montada pelo TARS a partir dos argumentos, nunca pelo modelo
  motivo TEXT NOT NULL DEFAULT '',
  estado TEXT NOT NULL DEFAULT 'pendente' CHECK (estado IN ('pendente','aprovada','rejeitada','feita','falhou')),
  resultado TEXT NOT NULL DEFAULT ''
);
CREATE INDEX plano_acao_plano ON plano_acao(plano_id, ordem);
ALTER TABLE chamada_ia ADD COLUMN plano_id INTEGER;
