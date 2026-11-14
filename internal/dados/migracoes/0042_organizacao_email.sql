-- Ações explicitamente aprovadas pelo dono; preservam o diário antes dos efeitos.
ALTER TABLE lixeira_operacao ADD COLUMN acao TEXT NOT NULL DEFAULT 'lixeira'
 CHECK(acao IN ('lixeira','arquivar','spam'));
ALTER TABLE lixeira_operacao ADD COLUMN lido INTEGER NOT NULL DEFAULT 0 CHECK(lido IN (0,1));
INSERT OR IGNORE INTO config(chave,valor) VALUES
 ('imap.arquivo','INBOX/Arquivo Geral'),('imap.spam','INBOX/Spam');
