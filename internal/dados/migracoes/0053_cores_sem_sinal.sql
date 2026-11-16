-- Cores de projeto fora dos tons de sinal (16/11/2026, decisão do dono depois
-- da crítica): azul é só foco, vermelho é prazo, ocre é aviso, verde é fonte em
-- dia. Projetos, documentos e tags trocam cada cor antiga pela equivalente nova.
UPDATE projeto SET cor = CASE lower(cor)
  WHEN '#2a55b8' THEN '#5f6d7d' WHEN '#22643e' THEN '#727645' WHEN '#8f4d08' THEN '#807262'
  WHEN '#a3221b' THEN '#a2567c' WHEN '#6d28a8' THEN '#7a62a9' WHEN '#0e7482' THEN '#227982' ELSE cor END;
UPDATE documento SET cor = CASE lower(cor)
  WHEN '#2a55b8' THEN '#5f6d7d' WHEN '#22643e' THEN '#727645' WHEN '#8f4d08' THEN '#807262'
  WHEN '#a3221b' THEN '#a2567c' WHEN '#6d28a8' THEN '#7a62a9' WHEN '#0e7482' THEN '#227982' ELSE cor END;
UPDATE tag SET cor = CASE lower(cor)
  WHEN '#2a55b8' THEN '#5f6d7d' WHEN '#22643e' THEN '#727645' WHEN '#8f4d08' THEN '#807262'
  WHEN '#a3221b' THEN '#a2567c' WHEN '#6d28a8' THEN '#7a62a9' WHEN '#0e7482' THEN '#227982' ELSE cor END;
