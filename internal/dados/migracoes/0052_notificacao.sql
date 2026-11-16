-- Sino de avisos (15/11/2026): os avisos são calculados na hora; aqui fica só
-- o que o dono dispensou. Cada aviso tem uma chave que muda quando o fato muda
-- (nova falha, nova versão, nova proposta), e aí ele volta a aparecer.
CREATE TABLE notificacao_dispensada (
  chave TEXT PRIMARY KEY,
  em TEXT NOT NULL
);
