# TARS — regras para quem escreve o código

TARS é um assistente pessoal de trabalho: um binário Go único, SQLite e interface HTMX, rodando no PC do usuário. Ele **lê e sugere**. Quem age é sempre o usuário.

## Antes de começar

- O roteiro está em `docs/roteiro.md`: ele diz qual versão vem agora (v0.1.1, depois v0.2 a v0.5). Cada versão tem a sua `docs/spec-v0.N.md`. Siga a ordem de trabalho da spec, uma etapa por vez.
- A v0.1 já está pronta; a `docs/spec-v0.1.md` continua valendo como base das convenções.
- Contexto: `docs/planta-fase1.html` (produto) e `docs/arquitetura.html` (peças).
- Quando a especificação não responder uma dúvida, **pare e pergunte**. Não invente regra de produto, campo, tela ou dependência.

## Regras que nunca podem ser quebradas

1. **O TARS nunca contata ninguém.** Proibido qualquer código que envie e-mail, mensagem ou notificação para fora do PC. Nada de `net/smtp`. A única saída para a rede é o atualizador (`internal/atualizacao`): um GET público às releases do projeto no GitHub, sem dados do usuário, e só instala se o SHA-256 conferir; e o cliente da IA (`internal/ia`, v0.3): só `openrouter.ai`, só provedores de retenção zero, texto mascarado. A IA não executa nada: ela propõe e o TARS só executa o que o dono aprovar (`docs/spec-v0.3-agente.md`). Por decisão do dono em 15/11/2026, ela pode propor também abrir o dia, pôr item no dia, trocar linha, marcar linha feita e delegar; fechar o dia, motivos e justificativas, configuração, senhas, chaves, contatar alguém, ações de e-mail e apagar continuam fora do alcance dela (`docs/spec-delegacao-assistente.md`).
2. **IMAP só leitura na sincronização.** Caixas abertas com `Select(..., ReadOnly: true)` (EXAMINE) e corpo sempre com `BODY.PEEK`. Por decisão explícita do dono em 14/11/2026, ações aprovadas por clique podem usar uma conexão própria para: `Move` à lixeira, ao arquivo (`INBOX/Arquivo Geral`) ou ao spam (`INBOX/Spam`), só em `internal/fonte/imap/lixeira.go`; e `Store` exclusivamente para acrescentar `\Seen` antes de arquivar, só em `internal/fonte/imap/arquivo.go`, em `MarcarLidos`, com `StoreFlagsAdd` e `Silent: true`. Nenhuma outra flag pode ser alterada. Por decisão do dono em 15/11/2026, essas ações podem ser desfeitas pelo aviso por até 2 minutos: `DesfazerMovimento`, no mesmo arquivo, move a mensagem de volta só para a pasta de onde ela saiu, usando o UID que o servidor informou no MOVE (COPYUID); sem esse número não há desfazer, e o `\Seen` acrescentado continua. Continuam proibidos `Copy`, `Expunge`, `Append`, `Create`, `Delete`, `Rename`, `Subscribe`. A IA nunca executa essas ações. Os testes de invariantes devem limitar exatamente essas exceções e continuar protegendo a sincronização. Ver `docs/spec-triagem-revisao.md`.

3. **Só escuta em `127.0.0.1`**, com uma exceção: o painel da chefe (`internal/painel`) escuta no endereço e porta configurados (padrão `0.0.0.0:7879`), aberto na rede sem senha por decisão do dono. Ele só tem rotas GET, usa uma conexão ao banco aberta com `mode=ro` e nunca lê e-mail, solicitante, resumo, extra nem o texto das justificativas. `TestPainelSoLeitura` confere.
4. **Senhas e chaves só no cofre do sistema** (`go-keyring`). Nunca no banco, em arquivo de configuração, em log ou na tela. Exceção: o hash PBKDF2 com sal da senha do dono (`acesso.*`) fica no banco; isso não é a senha e nunca aparece na tela.
5. **Conteúdo de e-mail é texto não confiável.** Sempre escapado pelo `html/template`; nunca `template.HTML` com ele; corpo exibido em `<pre>`.
6. **Eventos só de acréscimo.** A tabela `evento` nunca recebe UPDATE nem DELETE.
7. **Nenhuma dependência nova** além das listadas na seção 2 da especificação (na v0.2, inclui `goquery` + `cascadia` + `x/net/html` para os leitores).
8. **Funciona em Windows e Linux** com o mesmo código: `CGO_ENABLED=0`, caminhos com `filepath`, sem comandos externos exceto abrir o navegador e o `pdftotext` da biblioteca. O `pdftotext` só roda em `internal/conversor`, com argumentos fixos, sem shell e timeout de 60 s.
9. **Nenhum release quebra versões anteriores em uso.** Uma versão nova não pode quebrar o que o usuário já usa: banco, configuração, extensão, dados exportados ou comportamento esperado. Exceção só com aprovação expressa do dono. Nesse caso a mudança incompatível sobe a versão maior do SemVer (`vMAIOR.MENOR.PATCH`, por exemplo v0.7.1 → v1.0.0), e as notas da release dizem o que deixou de funcionar e como migrar.

O teste `internal/invariantes_test.go` verifica as regras 1 a 3. Ele não pode ser desligado nem afrouxado.

## Comandos

```
go vet ./...
go test ./...
CGO_ENABLED=0 go build -o tars ./cmd/tars
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o tars.exe ./cmd/tars
```

Uma etapa só está pronta com os quatro passando.

## Estilo

- Nomes de domínio em português sem acento (`item`, `projeto`, `escolha`). Termos de Go no padrão da linguagem.
- Texto da interface em português, curto, com botões que dizem a ação.
- Sem ORM, sem framework web, sem build de frontend, sem CDN.
- Dados reais do usuário (nomes, e-mails, números de protocolo) nunca entram em `testdata/` nem em commits. Use dados inventados.

<!-- trail:start -->
## Trail — repo context graph

This repo is indexed in `.trail/cache/`: small linked markdown nodes that explain each
system and carry exact file:line spans, kept in sync with the code through git.

For ANY task here — understanding how something works, finding where code lives,
or scoping a change — get context from the graph before grepping or opening
source files. Re-ask freely (it's cheap) and reuse literal identifiers you
already have (symbol, error string, file name) as the query. New to this repo?
Run `trail map` first — a token-budgeted orientation (dir clusters, hubs,
hotspots), no LLM, no key.

- Run `trail ask "<your question>" --source` → ranked nodes with the relevant
  code spans inlined (each hit's ≤8-line crux by default; `--full` for whole
  definitions when the crux isn't enough). Match the tool to the task shape:
  for understanding or editing, the top node IS the answer — cite its
  `covers:` file:line spans and edit straight from `--source`. For
  exhaustive tasks ("every occurrence / every caller of this pattern"), ranked
  results are top-N, not complete — run `trail grep "<literal>"` instead
  (exhaustive over indexed files, grouped by enclosing symbol), falling back
  to raw `grep -rn` only for unindexed files.
- `trail skeleton <file>` → every definition's signature + span, ~10× cheaper
  than reading the file; use it to skim an API surface.
- `trail callers <symbol>` gives precomputed, exact edges — who calls this.
  Add `--direction out` for what it calls, or `--depth N` to walk
  transitively for the full blast radius. For structural questions, skip
  ranking and use this directly.
- Or browse: `.trail/cache/INDEX.md` lists every node; follow the links.
- Monorepos and folders of multiple repos rank fairly across sub-projects —
  hits carry `[scope/]` labels naming which one they're from. Narrow with
  `trail ask "<task>" --in <scope>/` once you know where you're working.

If a returned span is truncated ("+N more lines"), open the file at that exact
range before finalizing. Only open source files when a node genuinely lacks a
needed detail, and then at the exact file:line the node points to — never
re-read whole files.

After big code changes, refresh the graph with `trail build` (deterministic,
no API key, $0).
<!-- trail:end -->
