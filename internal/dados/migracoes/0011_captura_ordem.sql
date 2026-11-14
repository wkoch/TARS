-- Controle persistente da versão aplicada por lista/escopo e detalhe de chamado.
CREATE TABLE captura_versao (
  fonte TEXT NOT NULL REFERENCES fonte(id),
  lista TEXT NOT NULL,
  escopo TEXT NOT NULL,
  chave TEXT NOT NULL DEFAULT '',
  capturada_em TEXT NOT NULL,
  PRIMARY KEY (fonte, lista, escopo, chave)
);
