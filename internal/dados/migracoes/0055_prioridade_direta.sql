-- Prioridade direta (docs/spec-prioridade-direta.md): dia local (AAAA-MM-DD)
-- do e-mail mais recente da conversa que foi enviado diretamente ao dono,
-- que cita o nome dele ou que responde a um e-mail dele. NULL = nenhum.
ALTER TABLE item ADD COLUMN direto_dia TEXT;
CREATE INDEX item_direto ON item(direto_dia) WHERE direto_dia IS NOT NULL;
