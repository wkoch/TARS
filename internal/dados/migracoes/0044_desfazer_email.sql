-- Desfazer uma ação de e-mail (decisão do dono em 15/11/2026): guarda onde
-- cada mensagem foi parar (COPYUID do MOVE) para poder devolvê-la à pasta de
-- origem. Sem esses números o desfazer não é oferecido.
ALTER TABLE lixeira_operacao ADD COLUMN volta TEXT NOT NULL DEFAULT '';
ALTER TABLE lixeira_operacao ADD COLUMN desfeita INTEGER NOT NULL DEFAULT 0 CHECK(desfeita IN (0,1));
