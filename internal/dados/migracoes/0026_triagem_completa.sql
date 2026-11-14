ALTER TABLE sugestao ADD COLUMN contexto TEXT NOT NULL DEFAULT '';
ALTER TABLE sugestao ADD COLUMN prazo TEXT NOT NULL DEFAULT '';
ALTER TABLE sugestao ADD COLUMN prazo_trecho TEXT NOT NULL DEFAULT '';
ALTER TABLE sugestao ADD COLUMN prazo_estado TEXT NOT NULL DEFAULT '';
ALTER TABLE sugestao ADD COLUMN resumo TEXT NOT NULL DEFAULT '';
ALTER TABLE sugestao ADD COLUMN urgencia_motivo TEXT NOT NULL DEFAULT '';
ALTER TABLE caso RENAME TO caso_anterior;
CREATE TABLE caso (
 id INTEGER PRIMARY KEY, sugestao_id INTEGER NOT NULL REFERENCES sugestao(id) ON DELETE CASCADE,
 criado_em TEXT NOT NULL, campo TEXT NOT NULL CHECK(campo IN ('projeto','prazo','acao','urgencia','descarte')),
 sugerido TEXT NOT NULL, escolhido TEXT NOT NULL
);
INSERT INTO caso SELECT * FROM caso_anterior;
DROP TABLE caso_anterior;
ALTER TABLE caso ADD COLUMN contexto TEXT NOT NULL DEFAULT '';
CREATE TRIGGER caso_prazo AFTER UPDATE OF prazo ON item
WHEN COALESCE(NEW.prazo,'') <> COALESCE(OLD.prazo,'') AND json_extract(NEW.extra,'$.prazo_manual')=1
BEGIN
 INSERT INTO caso(sugestao_id,criado_em,campo,sugerido,escolhido,contexto)
 SELECT id,strftime('%Y-%m-%dT%H:%M:%SZ','now'),'prazo',prazo,COALESCE(NEW.prazo,''),contexto FROM sugestao
 WHERE item_id=NEW.id AND estado<>'ignorada' AND criada_em>=strftime('%Y-%m-%dT%H:%M:%SZ','now','-7 days');
 UPDATE sugestao SET prazo_estado=CASE WHEN prazo=COALESCE(NEW.prazo,'') THEN 'aceita' ELSE 'corrigida' END,
 estado=CASE WHEN prazo<>COALESCE(NEW.prazo,'') THEN 'corrigida' ELSE estado END
 WHERE item_id=NEW.id AND estado<>'ignorada' AND criada_em>=strftime('%Y-%m-%dT%H:%M:%SZ','now','-7 days');
END;
CREATE TRIGGER caso_descarte AFTER UPDATE OF estado ON item WHEN NEW.estado='descartado' AND OLD.estado<>'descartado'
BEGIN
 INSERT INTO caso(sugestao_id,criado_em,campo,sugerido,escolhido,contexto)
 SELECT id,strftime('%Y-%m-%dT%H:%M:%SZ','now'),'descarte',CAST(urgencia AS TEXT),'descarte',contexto FROM sugestao
 WHERE item_id=NEW.id AND urgencia>=0.6 AND estado<>'ignorada' AND criada_em>=strftime('%Y-%m-%dT%H:%M:%SZ','now','-7 days');
 UPDATE sugestao SET estado='corrigida' WHERE item_id=NEW.id AND urgencia>=0.6 AND estado<>'ignorada';
END;
CREATE TRIGGER sugestao_triagem AFTER UPDATE OF estado ON item WHEN NEW.estado='triado'
BEGIN
 UPDATE sugestao SET estado='aceita' WHERE item_id=NEW.id AND estado='pendente'
 AND (prazo='' OR prazo_estado='aceita') AND (projeto_id IS NULL OR projeto_estado='aceita');
END;

CREATE TRIGGER caso_projeto AFTER UPDATE OF projeto_id ON item
WHEN COALESCE(NEW.projeto_id,0)<>COALESCE(OLD.projeto_id,0)
BEGIN
 INSERT INTO caso(sugestao_id,criado_em,campo,sugerido,escolhido,contexto)
 SELECT s.id,strftime('%Y-%m-%dT%H:%M:%SZ','now'),'projeto',COALESCE(CAST(s.projeto_id AS TEXT),''),COALESCE(CAST(NEW.projeto_id AS TEXT),''),s.contexto
 FROM sugestao s WHERE s.item_id=NEW.id AND s.estado<>'ignorada' AND s.criada_em>=strftime('%Y-%m-%dT%H:%M:%SZ','now','-7 days')
 AND NOT EXISTS(SELECT 1 FROM caso c WHERE c.sugestao_id=s.id AND c.campo='projeto' AND c.escolhido=COALESCE(CAST(NEW.projeto_id AS TEXT),''));
 UPDATE sugestao SET estado='corrigida' WHERE item_id=NEW.id AND COALESCE(projeto_id,0)<>COALESCE(NEW.projeto_id,0)
 AND estado<>'ignorada' AND criada_em>=strftime('%Y-%m-%dT%H:%M:%SZ','now','-7 days');
END;
