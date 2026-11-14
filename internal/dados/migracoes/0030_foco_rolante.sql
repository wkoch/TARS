-- O foco é rolante: no máximo 6 linhas em aberto por vez. Quem concluiu uma linha
-- libera a posição dela para outra. Antes, uma linha feita segurava a posição até o
-- fim do dia e, com 6 posições ocupadas, não dava para acrescentar mais nada.
DROP INDEX IF EXISTS escolha_posicao_ativa;
CREATE UNIQUE INDEX escolha_posicao_aberta ON escolha(data, posicao) WHERE resultado IS NULL;
