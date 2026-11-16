# Reexecutar o reteste

Somente demonstração descartável em `127.0.0.1:7892`. Nenhum script deve apontar para os dados habituais do dono. A IA deve permanecer desligada e o cofre isolado. O servidor desta execução já foi encerrado ao concluir o trabalho.

- `verificar.cjs`: 58 cenários funcionais. Exige a demonstração preparada, sem dia aberto e com hábitos/lembranças/fichas fictícios. Executar uma vez por banco novo: os testes alteram seus estados.
- `confirmar.cjs`: nove confirmações isoladas, incluindo a corrida R01 e seus controles. Pode ser repetido na demonstração, pois cria o próprio item de teste. No código `5df906f`, reproduz R01; depois da correção, os nove casos passam.
- O script original `../../scripts/reproduzir.cjs` mantém nove testes e foi adaptado ao novo `input type=time`.

Preparação a partir da raiz do repositório:

```bash
python docs/relatorios/ui-2026-11-16/reteste/scripts/preparar.py --dados /tmp/tars-ui-reteste-20261116/dados
CGO_ENABLED=0 go build -o /tmp/tars-ui-reteste-20261116/tars ./cmd/tars
DBUS_SESSION_BUS_ADDRESS=unix:path=/tmp/tars-ui-reteste-20261116/cofre-inexistente /tmp/tars-ui-reteste-20261116/tars -dados /tmp/tars-ui-reteste-20261116/dados -porta 7892
```

A preparação recusa uma pasta com dados existentes. Se a pasta da execução documentada ainda existir, escolha outra pasta temporária e ajuste os caminhos nos dois scripts: os arquivos de autenticação e backup têm caminhos temporários explícitos. Nunca apague um diretório sem conferir que pertence a uma demonstração descartável.

Em outro terminal, usando Playwright e Chromium já disponíveis como ferramentas de teste:

```bash
TARS_AUDIT_SYNTHETIC=1 \
TARS_AUDIT_BASE=http://127.0.0.1:7892 \
PLAYWRIGHT_MODULE=/caminho/do/playwright \
CHROMIUM_EXECUTABLE=/caminho/do/chrome-headless-shell \
node docs/relatorios/ui-2026-11-16/reteste/scripts/verificar.cjs
```

Para a confirmação isolada, substituir `verificar.cjs` por `confirmar.cjs`. O login usa exclusivamente a senha fictícia `SenhaFicticia2026!`. Nenhum segredo real deve ser fornecido.

Os resultados JSON preservam o status bruto da execução. `funcional.json` contém duas falhas de asserção posteriormente corrigidas (formatação de vírgula e espera da navegação por toque); elas passaram em `confirmacoes.json`. Consulte `resumo.json` e `RETESTE.md` para a triagem. Os scripts entregues já têm essas duas asserções ajustadas; o JSON continua documentando a execução original, sem reescrever a história do teste.

A matriz de navegação está documentada por inteiro em `../navegacao.json`, com 351 verificações. Os testes de regressão não adicionam bibliotecas ao aplicativo nem modificam suas regras de rede.

Para preservar as evidências históricas e escolher outra pasta temporária, use `TARS_AUDIT_OUTPUT_DIR` e `TARS_AUDIT_DATA_DIR` nos dois scripts. A correção R01 foi validada com saída em `../correcao-R01` e arquivos temporários em `/tmp/tars-ui-correcao-r01-20261116`. Os estados iniciais devem continuar sendo os gerados por `preparar.py`.
