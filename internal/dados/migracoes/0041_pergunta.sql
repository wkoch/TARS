-- Resultado local para salvar uma nota sem repetir a chamada paga.
CREATE TABLE pergunta_biblioteca (
 chamada_id INTEGER PRIMARY KEY REFERENCES chamada_ia(id),
 pergunta TEXT NOT NULL, resposta TEXT NOT NULL, fontes TEXT NOT NULL,
 item_id INTEGER REFERENCES item(id)
);
