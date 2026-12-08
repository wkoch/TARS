-- Preserva as chaves usadas pelas delegações e pelas capturas institucionais.
CREATE TEMP TABLE delegacoes_v1 AS SELECT * FROM delegacoes;
CREATE TEMP TABLE mudancas_v1 AS SELECT * FROM mudancas_delegacao;
CREATE TEMP TABLE capturas_itens_v1 AS SELECT * FROM capturas_itens;
DROP TABLE mudancas_delegacao;
DROP TABLE delegacoes;
DROP TABLE capturas_itens;
ALTER TABLE itens RENAME TO itens_v1;
ALTER TABLE projetos ADD COLUMN descricao TEXT NOT NULL DEFAULT '';
ALTER TABLE projetos ADD COLUMN arquivado INTEGER NOT NULL DEFAULT 0;

-- recriar tabelas
INSERT INTO itens(
    id,fonte,referencia,titulo,detalhe,link,ocorrido,visto,presente,concluido,
    foco,marcado,pedido,tarefa,titulo_tarefa,descricao_tarefa,prazo_tarefa,projeto,prazo,removido
)
SELECT id,CASE fonte WHEN 'ticktick' THEN 'tars' ELSE fonte END,
    referencia,titulo,detalhe,link,ocorrido,visto,presente,concluido,foco,marcado,pedido,
    fonte='ticktick' OR tick_id IS NOT NULL,
    CASE WHEN fonte='ticktick' OR tick_id IS NOT NULL THEN titulo ELSE '' END,
    CASE WHEN fonte='ticktick' OR tick_id IS NOT NULL THEN detalhe ELSE '' END,
    CASE WHEN fonte='ticktick' OR tick_id IS NOT NULL THEN prazo ELSE '' END,
    CASE WHEN EXISTS(SELECT 1 FROM projetos p WHERE p.id=i.projeto) THEN projeto ELSE '' END,
    prazo,
    CASE WHEN fonte='ticktick' AND presente=0 AND concluido=0 AND foco=''
      AND NOT EXISTS(SELECT 1 FROM delegacoes_v1 d WHERE d.item=i.id AND d.retornou=0) THEN 1 ELSE 0 END
FROM itens_v1 i;
INSERT INTO delegacoes SELECT * FROM delegacoes_v1;
INSERT INTO mudancas_delegacao SELECT * FROM mudancas_v1;
INSERT INTO capturas_itens SELECT * FROM capturas_itens_v1;
DROP TABLE itens_v1;
DROP TABLE delegacoes_v1;
DROP TABLE mudancas_v1;
DROP TABLE capturas_itens_v1;
DELETE FROM config WHERE chave='sync/ticktick';
