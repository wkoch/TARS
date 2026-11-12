# TARS v0.5 — biblioteca

Ordem de serviço para quem escreve o código. Siga sem tomar decisões de produto; quando algo não estiver aqui, **pare e pergunte**. Vale tudo do `AGENTS.md` e as convenções da v0.1. Roteiro: `docs/roteiro.md`. Pré-requisitos: v0.1.1 para as seções 1 a 5; v0.3 para a seção 6 (perguntas à IA). A v0.2 traz `golang.org/x/net/html`, usado aqui; se a v0.5 vier antes da v0.2, adicionar só `golang.org/x/net` (não o goquery).

---

## 1. O que a v0.5 entrega

1. Uma biblioteca de documentos de trabalho dentro do TARS: você carrega arquivos, eles viram Markdown, ganham título, descrição, cor e tags, e cada novo envio do mesmo documento vira uma versão.
2. Busca por texto em todos os documentos (versão atual), com trechos destacados.
3. Perguntas à IA respondidas **só** com trechos da biblioteca, com as fontes citadas.
4. Os prompts agendados da v0.3 ganham o contexto `biblioteca:<tag>`.

A biblioteca é sua: nunca aparece no painel da chefe.

---

## 2. Formatos

| Extensão | Conversão (pacote `internal/conversor`) |
|---|---|
| `.md`, `.markdown`, `.txt` | como está; se não for UTF-8 válido, ler como ISO-8859-1 |
| `.html`, `.htm` | `golang.org/x/net/html`: `h1`–`h6` → `#`; `p`; `ul`/`ol`/`li` → `-` e `1.`; `a` → `[texto](href)`; `strong`/`b` → `**`; `em`/`i` → `_`; `table` → tabela Markdown; `pre`/`code` → bloco com crases; `br` → quebra; ignorar `script`, `style`, `nav`, `header`, `footer` |
| `.docx` | `archive/zip` + `encoding/xml` sobre `word/document.xml`: parágrafo `w:p`; estilo `w:pStyle` que começa com `Heading`, `Titulo` ou `Título` seguido de número N → `#` × N; `w:numPr` → item de lista; `w:b`/`w:i` → negrito/itálico; `w:tbl` → tabela Markdown; imagens → `[imagem]` |
| `.pdf` | programa externo `pdftotext -layout -enc UTF-8 <arquivo> -` (seção 2.1) |
| `.csv` | tabela Markdown com as primeiras 500 linhas; separador `,` ou `;` (o mais frequente na primeira linha) |

Outros formatos: recusar com `formato não suportado: .xlsx`. Tamanho máximo: 50 MB.

### 2.1 PDF e a regra 8

A regra 8 do `AGENTS.md` passa a dizer: *sem comandos externos, exceto abrir o navegador e o `pdftotext` da biblioteca.*
- Caminho do programa na configuração `biblioteca.pdftotext` (padrão vazio = procurar com `exec.LookPath("pdftotext")`).
- `exec.CommandContext` com timeout de 60 s, argumentos fixos, sem shell.
- Não encontrado: recusar o PDF com `PDF precisa do pdftotext (veja docs/instalar.md)`. A tela de envio também aceita colar o texto do PDF à mão (vira `.txt`).
- PDF que sai vazio (digitalizado, sem texto): aceitar e marcar a versão com o aviso `sem texto: o PDF parece ser imagem`.

---

## 3. Banco — `0040_biblioteca.sql`

```sql
CREATE TABLE documento (
  id INTEGER PRIMARY KEY,
  titulo TEXT NOT NULL,
  descricao TEXT NOT NULL DEFAULT '',
  cor TEXT NOT NULL DEFAULT '#2a55b8',   -- uma das 6 cores dos projetos
  versao_atual INTEGER,                  -- versao.id
  arquivado INTEGER NOT NULL DEFAULT 0,
  criado_em TEXT NOT NULL,
  atualizado_em TEXT NOT NULL
);

CREATE TABLE versao (
  id INTEGER PRIMARY KEY,
  documento_id INTEGER NOT NULL REFERENCES documento(id) ON DELETE CASCADE,
  numero INTEGER NOT NULL,
  nome_original TEXT NOT NULL,
  extensao TEXT NOT NULL,
  tamanho INTEGER NOT NULL,
  sha256 TEXT NOT NULL,
  nota TEXT NOT NULL DEFAULT '',         -- "o que mudou", escrito por você
  aviso TEXT NOT NULL DEFAULT '',        -- aviso da conversão
  criado_em TEXT NOT NULL,
  UNIQUE (documento_id, numero),
  UNIQUE (documento_id, sha256)
);

CREATE TABLE tag (
  id INTEGER PRIMARY KEY,
  nome TEXT NOT NULL UNIQUE,
  cor TEXT NOT NULL DEFAULT '#0e7482'
);

CREATE TABLE documento_tag (
  documento_id INTEGER NOT NULL REFERENCES documento(id) ON DELETE CASCADE,
  tag_id INTEGER NOT NULL REFERENCES tag(id) ON DELETE CASCADE,
  PRIMARY KEY (documento_id, tag_id)
);

CREATE VIRTUAL TABLE trecho USING fts5(
  titulo, secao, texto,
  documento_id UNINDEXED, versao_id UNINDEXED, ordem UNINDEXED,
  tokenize = 'unicode61 remove_diacritics 2'
);
```

Arquivos em disco, dentro da pasta de dados:

```
biblioteca/<documento_id>/<numero>/original.<ext>
biblioteca/<documento_id>/<numero>/conteudo.md
```

O backup diário (`VACUUM INTO`) cobre só o banco. Acrescentar ao backup uma cópia da pasta `biblioteca/` para `backups/biblioteca-YYYYMMDD/`, mantendo só a mais recente (ela pode ser grande).

Configuração nova: `biblioteca.pdftotext` (vazio), `biblioteca.trecho_max` (`1200`), `biblioteca.sobreposicao` (`150`).

---

## 4. Envio, versões e índice (pacote `internal/biblioteca`)

### 4.1 Novo documento

Formulário: arquivo (ou texto colado), título (padrão: nome do arquivo sem extensão), descrição, cor, tags (campo com as existentes e a opção de criar). Ao salvar:
1. calcular `sha256`; converter (2); erro de conversão → nada é gravado e a tela mostra o erro;
2. criar `documento` e `versao` número 1, gravar os dois arquivos, apontar `versao_atual`;
3. indexar (4.3).

### 4.2 Nova versão

No documento: "Enviar nova versão" com arquivo e nota. Mesmo `sha256` de uma versão existente desse documento → recusar com `igual à versão N`. Senão: `numero` = maior + 1, grava, aponta `versao_atual`, apaga os trechos da versão anterior e indexa a nova. As versões antigas continuam baixáveis e visíveis.

### 4.3 Trechos

Dividir o Markdown pelos títulos (`#` a `###`), guardando o caminho da seção (`Contrato > Cláusula 5 > Multas`). Seção maior que `biblioteca.trecho_max` caracteres: cortar em pedaços desse tamanho, nas quebras de parágrafo quando possível, com `biblioteca.sobreposicao` caracteres repetidos entre pedaços. Cada pedaço vira uma linha de `trecho` com o título do documento, a seção, o texto, `ordem` sequencial.

### 4.4 Arquivar e apagar

Arquivar: some da lista e da busca (apaga os trechos), continua acessível pelo filtro "Arquivados"; desarquivar reindexa. Apagar: só documento arquivado, com confirmação na própria página; apaga linhas e a pasta do documento.

---

## 5. Telas

Menu ganha **Biblioteca**.

- **`GET /biblioteca`:** campo de busca, filtros por tag (selos com a cor da tag) e por cor, e a lista: cor, título, tags, versão atual, data, aviso de conversão. Botão "Novo documento".
- **Busca (`GET /biblioteca?q=`):** `trecho MATCH ?` com a consulta montada a partir das palavras digitadas (cada palavra entre aspas, unidas por `OR`; aspas digitadas viram frase exata), filtrada por tag se houver, ordenada por `bm25(trecho)`, até 30 resultados, agrupados por documento. Cada resultado mostra a seção e `snippet(trecho, 2, '[[', ']]', ' … ', 24)`; na tela, escapar o texto e só depois trocar `[[`/`]]` por `<mark>`/`</mark>`.
- **`GET /biblioteca/{id}`:** título, descrição, cor e tags editáveis; versões (número, data, arquivo original, nota, aviso, botões "Ver" e "Baixar original"); o Markdown da versão atual em `<pre>` com quebra de linha. Nesta versão o Markdown não é renderizado como HTML.
- **`GET /biblioteca/{id}/versao/{n}/original`:** devolve o arquivo com `Content-Disposition: attachment`.
- **Tags:** em Configuração → Biblioteca: renomear, mudar cor, apagar (só sem documentos).

---

## 6. Perguntas à biblioteca (precisa da v0.3)

### 6.1 Tela `GET /biblioteca/perguntar`

Campo da pergunta, filtro opcional por tag, botão "Perguntar". Com `ia.ativa=false`, a tela explica que a IA está desligada.

### 6.2 Como responde

1. Buscar até 8 trechos com a consulta de 5 (a pergunta como texto), filtrados pela tag.
2. Nenhum trecho: responder `Não encontrei nada na biblioteca sobre isso.` sem chamar a IA.
3. Montar o pedido (cliente da v0.3, finalidade `biblioteca`, sem `response_format`, com mascaramento):
   - `system`: responda em português, só com base nos trechos numerados; cite cada afirmação com `[n]`; se os trechos não responderem, diga que não encontrou; não invente.
   - `user`: `Pergunta: ...` seguida dos trechos no formato `[n] <título do documento> — <seção>\n<texto>`.
4. Mostrar a resposta em `<pre>` e, abaixo, a lista de fontes `[n] título — seção` com link para o documento.
5. Botão "Salvar como nota": item `nota`, `fonte='ia'`, `chave_fonte='pergunta:<id da chamada>'`, com pergunta, resposta e fontes no resumo.

### 6.3 Contexto nos prompts agendados

O contexto `biblioteca:<tag>` da v0.3 passa a existir: busca até 8 trechos com a tag, usando o texto do prompt como consulta, e manda no mesmo formato de 6.2. No formulário do prompt, a lista de contextos ganha uma opção por tag existente.

---

## 7. Invariantes novas

- `exec.Command`/`exec.CommandContext` só em `internal/conversor` (pdftotext) e no código que abre o navegador.
- Nenhuma visão `painel_*` cita `documento`, `versao`, `tag`, `documento_tag` ou `trecho` (o teste da v0.4 já cobre; acrescentar os nomes à lista).
- O conteúdo dos documentos nunca é escrito em `template.HTML`.

---

## 8. Testes obrigatórios

Amostras sintéticas em `testdata/biblioteca/` (criar nesta versão, com texto inventado): `contrato.md`, `manual.html`, `relatorio.docx` (montado no próprio teste com `archive/zip`, para não versionar binário), `tabela.csv` com `;`.

1. Conversores: títulos, listas, negrito, tabela e link de cada formato chegam ao Markdown esperado (comparar com arquivos `.esperado.md`); `.xlsx` é recusado; CSV com `;` vira tabela de 3 colunas.
2. PDF: sem `pdftotext` no caminho → erro com a mensagem de 2.1; com um `pdftotext` falso (script de teste que imprime texto fixo), o texto entra. O teste do falso usa `t.Skip` no Windows.
3. Versões: mesmo arquivo duas vezes → `igual à versão 1`; arquivo diferente → versão 2, busca encontra só o texto novo; versão 1 continua baixável.
4. Trechos: seção de 3 000 caracteres com `trecho_max=1200` vira 3 pedaços com sobreposição; o caminho da seção fica certo.
5. Busca: `contrato` acha `Contrato` e `contratação` não (sem radical); `multa` acha `Multa`; `"prazo de entrega"` só acha a frase; acento ignorado (`clausula` acha `cláusula`); arquivado não aparece; `snippet` com `<script>` no texto aparece escapado.
6. Perguntas (com o `Transport` falso da v0.3): o pedido leva os trechos numerados e mascarados; sem trechos não há chamada; "Salvar como nota" cria a nota.
7. Backup copia a pasta `biblioteca/`.

---

## 9. Ordem de trabalho

| # | Etapa | Pronta quando |
|---|---|---|
| 1 | Migração 0040, pastas, configuração | `go test ./...` passa; criar FTS5 funciona no modernc |
| 2 | Conversores (2) | testes 8.1 e 8.2 passam |
| 3 | Documentos, versões, trechos, arquivar (4) | testes 8.3 e 8.4 passam |
| 4 | Telas e busca (5) | teste 8.5 passa; um `.docx` real seu aparece na busca |
| 5 | Perguntas e contexto dos prompts (6) | teste 8.6 passa; uma pergunta real cita o documento certo |
| 6 | Backup, AGENTS.md (regra 8), `docs/instalar.md` (pdftotext no Windows e no Linux), README, release | teste 8.7 passa; o usuário carrega 10 documentos reais sem ajuda |

## 10. Critério de aceite da v0.5

1. Arquivos `.docx`, `.pdf`, `.html`, `.md` e `.csv` entram e viram Markdown legível.
2. Um documento enviado de novo vira versão 2, e a anterior continua acessível.
3. A busca acha uma palavra em qualquer documento atual em menos de 1 segundo com 500 documentos.
4. Uma pergunta é respondida com citações dos documentos certos, ou com "não encontrei".
