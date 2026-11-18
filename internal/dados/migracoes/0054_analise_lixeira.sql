-- Uma análise de descarte não cria uma sugestão de projeto, prazo ou ação.
CREATE TABLE analise_lixeira (
  item_id INTEGER PRIMARY KEY REFERENCES item(id) ON DELETE CASCADE,
  ultimo_email_id INTEGER NOT NULL,
  quantidade INTEGER NOT NULL,
  analisado_em INTEGER NOT NULL,  -- Unix, nanossegundos
  descartavel REAL NOT NULL CHECK (descartavel BETWEEN 0 AND 1)
);

-- Usa a mesma lista de pastas separadas por vírgula da configuração IMAP.
-- Uma pasta retirada da sincronização ou uma numeração antiga não é uma
-- fonte válida para enviar conteúdo à análise manual.
CREATE VIEW email_caixa_lixeira AS
WITH RECURSIVE partes(nome, resto) AS (
  SELECT '', COALESCE((SELECT valor FROM config WHERE chave='imap.pastas'), '') || ','
  UNION ALL
  SELECT trim(substr(resto, 1, instr(resto, ',') - 1), char(9,10,13,32)),
         substr(resto, instr(resto, ',') + 1) FROM partes WHERE resto <> ''
), pastas(nome) AS (
  SELECT nome FROM partes WHERE nome <> ''
  UNION SELECT 'INBOX' WHERE NOT EXISTS (SELECT 1 FROM partes WHERE nome <> '')
)
SELECT ie.item_id, e.id AS email_id
FROM pastas p JOIN email e ON e.pasta=p.nome JOIN item_email ie ON ie.email_id=e.id
LEFT JOIN imap_estado s ON s.pasta=e.pasta
WHERE e.removido=0 AND e.ignorado=0 AND (s.pasta IS NULL OR s.uidvalidity=e.uidvalidity);

CREATE VIEW caixa_lixeira AS
SELECT i.id AS item_id, i.titulo, i.tipo, m.ultimo_email_id, m.quantidade,
       a.analisado_em, COALESCE(g.estado, '') AS estado_sugestao,
       COALESCE(a.ultimo_email_id = m.ultimo_email_id AND a.quantidade = m.quantidade, 0) AS atual,
       CASE WHEN g.estado = 'ignorada' THEN 0
            WHEN a.ultimo_email_id = m.ultimo_email_id AND a.quantidade = m.quantidade
              AND COALESCE(unixepoch(g.criada_em), 0) <= a.analisado_em / 1000000000
            THEN a.descartavel ELSE COALESCE(g.descartavel, 0) END AS descartavel
FROM item i
JOIN (SELECT item_id, MAX(email_id) AS ultimo_email_id, COUNT(*) AS quantidade
      FROM email_caixa_lixeira GROUP BY item_id) m ON m.item_id = i.id
LEFT JOIN sugestao g ON g.item_id = i.id
LEFT JOIN analise_lixeira a ON a.item_id = i.id
WHERE i.tipo IN ('email','nota') AND i.estado IN ('novo','triado','aguardando');
