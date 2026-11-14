# TARS v0.3 — IA e prompts agendados

Ordem de serviço para quem escreve o código. Siga sem tomar decisões de produto; quando algo não estiver aqui, **pare e pergunte**. Vale tudo do `AGENTS.md` e as convenções da v0.1. Roteiro: `docs/roteiro.md`. Pré-requisito: v0.1.1.

---

## 1. O que a v0.3 entrega

1. Conexão com o OpenRouter **só por provedores com retenção zero**, com chave no cofre, teto de gasto e registro de cada chamada.
2. **Triagem pela IA:** para cada item novo, uma sugestão de resumo, prazo, urgência, projeto e próxima ação. A urgência entra no score sozinha; prazo e projeto só com o seu aceite.
3. **Correções viram casos de teste**, e um comando compara modelos com esses casos.
4. **Prompts agendados:** textos seus que rodam numa recorrência, com um contexto escolhido, e cujo resultado vira nota.

A IA **só recebe texto e devolve texto**. Ela não tem ferramentas, não age, não manda nada para ninguém.

---

## 2. Sem dependência nova

HTTP com `net/http`, JSON com `encoding/json`, cron com parser próprio (seção 9).

---

## 3. Banco — `0020_ia.sql`

```sql
INSERT INTO fonte(id) VALUES ('ia');

CREATE TABLE chamada_ia (
  id INTEGER PRIMARY KEY,
  em TEXT NOT NULL,
  finalidade TEXT NOT NULL CHECK (finalidade IN ('teste','triagem','prompt','biblioteca','avaliacao')),
  modelo TEXT NOT NULL,
  provedor TEXT NOT NULL DEFAULT '',     -- campo "provider" da resposta
  tokens_entrada INTEGER NOT NULL DEFAULT 0,
  tokens_saida INTEGER NOT NULL DEFAULT 0,
  custo_usd REAL NOT NULL DEFAULT 0,     -- usage.cost da resposta
  duracao_ms INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL CHECK (status IN ('ok','erro','teto','json_invalido')),
  erro TEXT,
  item_id INTEGER REFERENCES item(id) ON DELETE SET NULL,
  prompt_id INTEGER
);
CREATE INDEX chamada_ia_em ON chamada_ia(em);

CREATE TABLE sugestao (
  id INTEGER PRIMARY KEY,
  item_id INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  chamada_id INTEGER REFERENCES chamada_ia(id),
  criada_em TEXT NOT NULL,
  modelo TEXT NOT NULL,
  resumo TEXT NOT NULL DEFAULT '',
  prazo TEXT,                         -- YYYY-MM-DD
  prazo_trecho TEXT NOT NULL DEFAULT '',
  urgencia REAL NOT NULL DEFAULT 0 CHECK (urgencia BETWEEN 0 AND 1),
  urgencia_motivo TEXT NOT NULL DEFAULT '',
  projeto_id INTEGER REFERENCES projeto(id) ON DELETE SET NULL,
  acao TEXT NOT NULL DEFAULT 'nenhuma'
    CHECK (acao IN ('responder','decidir','assinar','ler','aguardar','nenhuma')),
  estado TEXT NOT NULL DEFAULT 'pendente' CHECK (estado IN ('pendente','aceita','corrigida','ignorada')),
  contexto TEXT NOT NULL              -- o texto exato enviado à IA (já mascarado), para virar caso de teste
);
CREATE INDEX sugestao_item ON sugestao(item_id, criada_em);

CREATE TABLE caso (
  id INTEGER PRIMARY KEY,
  sugestao_id INTEGER NOT NULL REFERENCES sugestao(id) ON DELETE CASCADE,
  criado_em TEXT NOT NULL,
  campo TEXT NOT NULL CHECK (campo IN ('prazo','projeto','urgencia','acao','descarte')),
  sugerido TEXT NOT NULL,
  escolhido TEXT NOT NULL
);

CREATE TABLE prompt (
  id INTEGER PRIMARY KEY,
  nome TEXT NOT NULL,
  texto TEXT NOT NULL,
  recorrencia TEXT NOT NULL,          -- expressão de 9.1
  contexto TEXT NOT NULL DEFAULT 'nenhum',   -- 8.2
  modelo TEXT NOT NULL DEFAULT '',    -- vazio = ia.modelo
  ativo INTEGER NOT NULL DEFAULT 1,
  proxima TEXT,                       -- RFC 3339 UTC da próxima execução
  criado_em TEXT NOT NULL,
  atualizado_em TEXT NOT NULL
);

CREATE TABLE execucao (
  id INTEGER PRIMARY KEY,
  prompt_id INTEGER NOT NULL REFERENCES prompt(id) ON DELETE CASCADE,
  agendada_para TEXT NOT NULL,
  inicio TEXT,
  fim TEXT,
  status TEXT NOT NULL CHECK (status IN ('ok','erro','teto','pulada')),
  erro TEXT,
  item_id INTEGER REFERENCES item(id) ON DELETE SET NULL,
  chamada_id INTEGER REFERENCES chamada_ia(id)
);
```

Configuração nova:

| Chave | Padrão | Uso |
|---|---|---|
| `ia.ativa` | `false` | liga tudo da IA |
| `ia.modelo` | `` | id do modelo no OpenRouter; obrigatório para ligar |
| `ia.teto_dia_usd` | `1.00` | |
| `ia.teto_mes_usd` | `20.00` | |
| `ia.mascarar` | `true` | Legada; o mascaramento de 4.4 é obrigatório, inclusive se um banco antigo contiver `false` |
| `ia.triagem` | `true` | 7 |
| `ia.triagem_tipos` | `email,nota,protocolo,assinatura,chamado` | |
| `ia.contexto_max` | `8000` | caracteres de texto do item enviados |

Chave do OpenRouter no cofre: serviço `TARS`, usuário `openrouter`.

---

## 4. Cliente da IA (pacote `internal/ia`)

### 4.1 A única porta para fora

- `const BaseOpenRouter = "https://openrouter.ai/api/v1"`. A única URL chamada é `BaseOpenRouter + "/chat/completions"`.
- `http.Client` com `Timeout` de 90 s e um `Transport` que recusa qualquer host diferente de `openrouter.ai` (erro `host não permitido: X`). Os testes trocam o `Transport` inteiro por um falso; nunca a URL.

### 4.2 Corpo do pedido

```json
{
  "model": "<ia.modelo ou o do prompt>",
  "messages": [{"role":"system","content":"..."},{"role":"user","content":"..."}],
  "temperature": 0.2,
  "max_tokens": 800,
  "response_format": {"type":"json_schema","json_schema":{"name":"...","strict":true,"schema":{...}}},
  "provider": {"zdr": true, "data_collection": "deny", "require_parameters": true, "allow_fallbacks": true},
  "usage": {"include": true}
}
```

- `response_format` só na triagem (7). Prompts agendados e perguntas pedem texto livre (sem `response_format`, `max_tokens` 1500).
- **Nunca** enviar `tools`, `tool_choice`, `functions` nem `plugins`.
- Cabeçalhos: `Authorization: Bearer <chave>`, `Content-Type: application/json`, `X-Title: TARS`.

**Antes de implementar:** conferir na documentação atual do OpenRouter (Provider Routing) que os campos `provider.zdr` e `provider.data_collection` existem com esses nomes. Se algum mudou de nome ou não existe, **pare e pergunte**. Sem garantia de retenção zero no pedido, a IA não pode ser ligada.

### 4.3 Resposta e registro

- Ler `choices[0].message.content`, `provider`, `usage.prompt_tokens`, `usage.completion_tokens`, `usage.cost`.
- Toda chamada, com sucesso ou não, grava uma linha em `chamada_ia`.
- Erro HTTP 429 ou 5xx: até 2 novas tentativas, com espera de 5 s e 20 s. 4xx: sem nova tentativa.
- Uma chamada por vez no programa todo (fila interna). Prompts agendados passam na frente da triagem que estiver esperando; não interrompem uma chamada em andamento. Dentro da mesma prioridade, vale a ordem de chegada. Cancelar na espera remove o pedido sem chamar a IA nem registrar custo.

### 4.4 Mascaramento

O mascaramento é obrigatório pela regra 1 do AGENTS.md. Antes de enviar o pedido, inclusive mensagens e argumentos de ferramentas reapresentados ao modelo, trocar no texto enviado:

| Padrão | Troca por |
|---|---|
| CPF `\b\d{3}\.?\d{3}\.?\d{3}-?\d{2}\b` | `[CPF]` |
| CNPJ `\b\d{2}\.?\d{3}\.?\d{3}/?\d{4}-?\d{2}\b` | `[CNPJ]` |
| e-mail `\b[\w.+-]+@[\w-]+\.[\w.-]+\b` | `[EMAIL]` |
| telefone `\(?\b\d{2}\)?\s?9?\d{4}-?\d{4}\b` | `[TELEFONE]` |

O número do protocolo (`99.001.234-5`) **não** pode virar CPF: aplicar CNPJ e CPF só a sequências que não estejam no formato `\d{2}\.\d{3}\.\d{3}-\d` exato. Teste com os dois formatos.

### 4.5 Teto

Falha ao somar ou registrar gastos não pode virar zero nem sucesso silencioso.
A chamada devolve erro, novas chamadas do mesmo cliente são barradas e a IA é
desligada na configuração para não retomar ciclos automaticamente após reiniciar.
O custo de uma chamada já enviada pode exigir conferência no OpenRouter; só voltar
a ligar a IA após essa conferência e depois de resolver a falha de armazenamento.


Antes de cada chamada: somar `custo_usd` de hoje e do mês (fuso de referência). Passou de algum teto → não chama, grava `chamada_ia` com `status='teto'`, e o layout mostra a faixa `IA pausada: teto do dia atingido (US$ 1,00)`. Avaliação (7.4) também respeita o teto.

---

## 5. Configuração → IA

- Ligar/desligar, modelo (campo de texto com a dica `ex.: anthropic/claude-haiku-4.5`), chave (vai para o cofre; depois só `guardada no cofre`), tetos, triagem e tipos. A tela informa o mascaramento obrigatório, sem opção de desligá-lo.
- **Testar:** pedido curto (`Responda apenas: ok`), mostra o modelo, o provedor que atendeu, o custo e o tempo. Só com teste ok a chave `ia.ativa` pode virar `true`.

---

## 6. Tela de uso (`GET /ia`)

Menu ganha **IA**. Abas:
- **Uso:** custo hoje e no mês com os tetos, chamadas por finalidade e por modelo, últimas 50 chamadas (quando, finalidade, modelo, provedor, tokens, custo, status).
- **Prompts:** seção 8.
- **Acerto:** nos últimos 30 dias, por campo (prazo, projeto, ação): sugestões aceitas sem mudança ÷ sugestões resolvidas. Total de casos guardados.

---

## 7. Triagem pela IA

### 7.1 Quando

Com `ia.ativa` e `ia.triagem`: depois de cada sincronização ou captura, e a cada 10 min, pegar até 30 itens em `novo`, de tipo listado em `ia.triagem_tipos`, sem `sugestao`, do mais recente para o mais antigo. Respeita o horário de silêncio.

### 7.2 Contexto enviado

Mensagem `system` fixa (constante `promptTriagem` no código, em português), que diz: você classifica itens de trabalho de um servidor público; responda só com o JSON pedido; não invente prazo: use `null` quando o texto não trouxer data ou prazo claro; `prazo_trecho` é a citação curta do texto que justifica o prazo; urgência 0 a 1 considerando prazo, quem pede e consequência de atraso.

Mensagem `user`, montada em texto simples:

```
Hoje: quinta-feira, 12/11/2026
Tipo: e-mail
Título: ...
Solicitante: ...
Prazo já definido: nenhum
Projetos ativos: 3=Migração do PSP; 7=Faxina; 9=Contrato de suporte
Texto:
<resumo e corpo; para e-mail, as 3 mensagens mais recentes da conversa, da mais nova para a mais velha; cortado em ia.contexto_max>
```

Esse texto, depois do mascaramento, é gravado em `sugestao.contexto`.

### 7.3 Esquema da resposta

```json
{"type":"object","additionalProperties":false,
 "required":["resumo","prazo","prazo_trecho","urgencia","urgencia_motivo","projeto_id","acao"],
 "properties":{
   "resumo":{"type":"string","maxLength":240},
   "prazo":{"type":["string","null"],"pattern":"^\\d{4}-\\d{2}-\\d{2}$"},
   "prazo_trecho":{"type":"string","maxLength":160},
   "urgencia":{"type":"number","minimum":0,"maximum":1},
   "urgencia_motivo":{"type":"string","maxLength":120},
   "projeto_id":{"type":["integer","null"]},
   "acao":{"type":"string","enum":["responder","decidir","assinar","ler","aguardar","nenhuma"]}}}
```

Validar no Go mesmo com `strict`: data válida e não anterior a hoje − 30 dias; `projeto_id` de projeto ativo (senão vira `null`); textos cortados nos limites. JSON inválido → `chamada_ia.status='json_invalido'`, sem sugestão; o item volta a ser tentado só uma vez.

### 7.4 Efeitos

- **Urgência:** o componente `sinal_ia` do score passa a ser a `urgencia` da sugestão mais recente que não esteja `ignorada`. `itens.Calcular` ganha o parâmetro `sinalIA float64` e o `txt` `IA: <urgencia_motivo>`. Atualizar os testes da v0.1 (com 0 o resultado não muda).
- **Resumo:** aparece na triagem e no item abaixo do título, com o selo `IA`. Não substitui o `resumo` do item.
- **Prazo e projeto sugeridos:** aparecem na linha da triagem como selos com botão: `Prazo 14/11 · "até sexta-feira" [Aceitar]` e `Projeto: Faxina [Aceitar]`. Aceitar grava no item com evento de origem `ia` e conta como prazo à mão para as fontes (`extra.prazo_manual`, v0.2).
- **Ação:** selo pequeno (`responder`, `assinar`...).
- Botão **Ignorar sugestão**: estado `ignorada`, `sinal_ia` volta a 0.

### 7.5 Estados da sugestão e casos

- Aceitou prazo e projeto como sugeridos (ou não havia o que aceitar) e triou o item: `aceita`.
- Até 7 dias depois da sugestão, se o usuário definir outro prazo, outro projeto, mudar a urgência (descartar conta como `descarte`) → `corrigida`, e uma linha em `caso` por campo diferente, com `sugerido` e `escolhido` em texto.
- Itens descartados com urgência sugerida ≥ 0,6 geram caso `descarte`.

### 7.6 Comparar modelos

`tars --avaliar <modelo> [--limite 50]`: roda os casos mais recentes contra o modelo, com o `contexto` guardado, e imprime no terminal uma tabela por campo (igual / diferente) e o custo total. Prazo e projeto contam como iguais se idênticos; urgência se a diferença ≤ 0,25. Finalidade `avaliacao`. Respeita os tetos. Não altera nada no banco além de `chamada_ia`.

---

## 8. Prompts agendados (pacote `internal/prompts`)

### 8.1 Tela (aba Prompts em `/ia`)

- Lista: nome, recorrência em português (`Toda segunda às 08:00`), contexto, próxima execução, última execução (status), ativo.
- Formulário: nome, texto (até 4 000 caracteres), recorrência por montador (9.2), contexto (8.2), modelo opcional, ativo. Mostra as 3 próximas execuções antes de salvar.
- Botões: **Rodar agora** (cria execução com `agendada_para`=agora), **Histórico** (execuções com link para a nota).

### 8.2 Contextos

| `contexto` | O que vai junto do texto do prompt |
|---|---|
| `nenhum` | nada |
| `fila` | os 30 itens abertos de maior score: tipo, referência, título, prazo, score, estado |
| `novos_24h` | itens criados nas últimas 24 h: tipo, título, solicitante, resumo (até 300) |
| `projeto:<id>` | o projeto, todas as tarefas abertas e as concluídas nos últimos 14 dias |
| `foco_7d` | escolhas dos últimos 7 dias: data, item, resultado, categoria e texto da justificativa |
| `biblioteca:<tag>` | (só quando a v0.5 existir) trechos da biblioteca com a tag, buscados pelo texto do prompt |

Mesmo mascaramento de 4.4. Limite total de 20 000 caracteres; cortar a lista do fim.

### 8.3 Resultado

O texto da resposta vira item `tipo='nota'`, `fonte='ia'`, `chave_fonte='prompt:<execucao_id>'`, `titulo` = `<nome> · dd/mm`, `resumo` = resposta (até 20 000), estado `novo`. Na tela do item, o resumo de notas da IA aparece em `<pre>` (nunca como HTML).

### 8.4 Agendamento

- O agendador da v0.1 verifica a cada minuto os prompts ativos com `proxima <= agora`.
- Dentro do horário de silêncio: não roda; roda uma vez quando o silêncio acabar.
- PC desligado na hora: na inicialização, execução perdida há menos de 24 h roda uma vez; mais antiga vira `execucao.status='pulada'`. Nunca acumula várias.
- Depois de cada execução (ou pulo), calcular a próxima com `cron.Proxima`.

---

## 9. Recorrência (pacote `internal/cron`)

### 9.1 Formato guardado

- Cron de 5 campos (`minuto hora dia-do-mês mês dia-da-semana`), com `*`, listas `1,3,5`, intervalos `1-5` e passos `*/15`. Dia da semana 0–6, domingo = 0. Quando dia-do-mês e dia-da-semana estão restritos, vale qualquer um dos dois (regra clássica do cron).
- Uma vez: `@uma 2026-11-20T08:00` (horário local).
- Sempre no fuso `America/Sao_Paulo`.
- `cron.Proxima(expr string, depois time.Time) (time.Time, error)` e `cron.Descrever(expr string) string` (português), funções puras.

### 9.2 Montador na tela

| Opção | Gera |
|---|---|
| Uma vez, em data e hora | `@uma <data>T<hh:mm>` |
| Todo dia às hh:mm | `mm hh * * *` |
| Dias úteis às hh:mm | `mm hh * * 1-5` |
| Toda semana em [dias] às hh:mm | `mm hh * * <lista>` |
| Todo mês no dia N às hh:mm | `mm hh N * *` |
| Avançado | o texto digitado, validado |

`Descrever` devolve, para os casos acima: `Uma vez em 20/11/2026 às 08:00`, `Todo dia às 08:00`, `Dias úteis às 08:00`, `Toda segunda e quinta às 08:00`, `Todo mês no dia 5 às 08:00`; para o avançado, a própria expressão.

---

## 10. Invariantes novas (`internal/invariantes_test.go`)

- O texto `openrouter.ai` só aparece em `internal/ia`.
- Em `internal/ia`, as strings `"tools"`, `"tool_choice"`, `"functions"`, `"plugins"` não aparecem em código de produção.
- Teste de unidade: o corpo montado para triagem, prompt e teste não tem essas chaves e sempre tem `provider.zdr=true` e `provider.data_collection="deny"`.
- O `Transport` recusa `https://example.com`.

---

## 11. Testes obrigatórios

1. Cliente com `Transport` falso: sucesso grava `chamada_ia` com tokens e custo; 429 duas vezes e depois 200 → 3 tentativas e uma linha ok; 400 → uma tentativa e `erro`; teto atingido → nenhuma requisição e linha `teto`.
2. Mascaramento: CPF, CNPJ, e-mail e telefone trocados; `99.001.234-5` mantido.
3. Triagem: resposta válida cria `sugestao`; `projeto_id` de projeto pausado vira `null`; data `2020-01-01` vira `null`; JSON inválido marca `json_invalido`; urgência 0,8 com peso 15 soma 12 pontos e o `txt` mostra o motivo; ignorar zera.
4. Casos: aceitar prazo → `aceita`; trocar o prazo em 3 dias → `corrigida` e um `caso` de prazo; trocar em 8 dias → nenhum caso.
5. Cron: `0 8 * * 1` depois de quinta 12/11/2026 10:00 → segunda 16/11 08:00; `*/15 * * * *` depois de 10:07 → 10:15; `0 8 31 * *` depois de 01/11 → 31/12 08:00; `@uma` no passado → erro `data já passou`; `0 8 * * 1-5` às sextas 09:00 → segunda; descrições de 9.2.
6. Agendamento: execução perdida há 2 h roda uma vez na inicialização; perdida há 30 h vira `pulada`; dentro do silêncio não roda.
7. Prompt com contexto `fila` monta o texto com os 30 primeiros itens; o resultado vira nota em Novos.

---

## 12. Ordem de trabalho

| # | Etapa | Pronta quando |
|---|---|---|
| 1 | Conferir os campos de provedor no OpenRouter (4.2) | confirmado ou pergunta feita ao dono |
| 2 | Migração 0020, configuração, chave no cofre, cliente, teto, registro (3, 4, 5) | testes 11.1, 11.2 e invariantes 10 passam; "Testar" funciona com a chave real |
| 3 | Tela de uso (6) | custo do teste aparece em Uso |
| 4 | Triagem, sugestões, score com `sinal_ia` (7.1–7.4) | testes 11.3 passam; itens novos ganham selos de sugestão |
| 5 | Estados da sugestão, casos, acerto, `--avaliar` (7.5, 7.6) | testes 11.4 passam; `--avaliar` imprime a tabela |
| 6 | Cron (9) | testes 11.5 passam |
| 7 | Prompts agendados (8) | testes 11.6 e 11.7 passam; um prompt semanal criado na tela roda na hora marcada |
| 8 | `docs/instalar.md` (criar a chave, escolher modelo, tetos), README, release | o usuário liga a IA seguindo só o documento |

## 13. Critério de aceite da v0.3

1. Toda chamada passa por provedor com retenção zero, e o gasto do dia e do mês aparece na tela.
2. Itens novos chegam com resumo e urgência; prazo e projeto só mudam quando você aceita.
3. Um prompt semanal roda sozinho e o resultado aparece como nota em Novos.
4. Com o teto atingido, nada é enviado e a tela avisa.
