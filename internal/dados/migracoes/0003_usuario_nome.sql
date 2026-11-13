INSERT INTO config(chave, valor) VALUES ('usuario.nome', '') ON CONFLICT(chave) DO NOTHING;
