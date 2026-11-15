# TARS — roteiro até a versão completa

A v0.1 está pronta e validada no Windows (e-mail, notas `[TARS]`, projetos e tarefas, fila com score, foco do dia, backup). Este documento diz o que falta, em que ordem e o que pode correr em paralelo. Cada versão tem a sua especificação, escrita para ser seguida sem decisões de produto.

## Versão completa = estas cinco entregas

| Versão | Entrega | Spec | Depende de |
|---|---|---|---|
| **v0.1.1** | Arrumação da v0.1 (seção abaixo) | este arquivo | — |
| **v0.2** | Extensão do navegador: protocolos e assinaturas do eProtocolo, chamados do Workflow, Faxina | [spec-v0.2.md](spec-v0.2.md) | v0.1.1 |
| **v0.3** | IA pelo OpenRouter (triagem com prazo e urgência) e prompts agendados | [spec-v0.3.md](spec-v0.3.md) | v0.1.1 |
| **v0.4** | Painel da chefe na rede interna, sem senha e só leitura (decisão do dono) | [spec-v0.4.md](spec-v0.4.md) | v0.1.1; usa dados da v0.2 se já existirem |
| **v0.5** | Biblioteca: arquivos em Markdown, tags, cores, versões, busca e perguntas à IA | [spec-v0.5.md](spec-v0.5.md) | v0.3 só para a parte de perguntas (5.6) |

**Interface "Folhinha"** ([spec-interface.md](spec-interface.md), gabarito em [prototipo-interface.html](prototipo-interface.html)): troca o visual de todas as telas sem mudar regra de produto. Não usa migração nem pacote novo; mexe em `web/` e `internal/web/`. Pode entrar a qualquer momento depois da v0.2, num branch próprio; se correr junto com v0.3–v0.5, a versão que entrar depois usa a moldura e os componentes novos nas suas telas.

**Interface v2 "Bloco"** ([spec-interface-v2.md](spec-interface-v2.md), gabarito em [prototipo-v2.html](prototipo-v2.html)): barra lateral, uma atividade por tela, painel do item, diálogos e paleta Ctrl K. Substitui a navegação da Folhinha mantendo a folha. Só `web/` e `internal/web/`, sem migração; branch próprio, depois do merge deste branch na `main`.

**Delegar e o assistente** ([spec-delegacao-assistente.md](spec-delegacao-assistente.md), 15/11/2026): delegar em dois toques (tecla D) com a tela Delegados por pessoa e há quanto tempo; o assistente num painel flutuante (tecla A ou paleta) que conversa, recebe arquivos e propõe planos que o dono aprova. Migrações `0045` e `0046`.

**Memória e aprendizado** ([spec-memoria-aprendizado.md](spec-memoria-aprendizado.md), 15/11/2026): hábitos por estatística (propõe uma vez, depois vale), memória de conversa curta com resumo rolante, lembranças com calor (quente, morna, arquivada), fichas de projeto e de pessoa, mapa de projetos e um ciclo automático com teto de US$ 0,15 por dia. Migrações `0047`–`0049`.

Fora da versão completa, para depois: agenda do Expresso (convites de reunião), WhatsApp.

## Caminho mais rápido

```
v0.1.1 ─┬─ v0.2 (extensão) ──────────┐
        ├─ v0.3 (IA) ─── v0.5 (bib.) ├─ versão completa
        └─ v0.4 (painel) ────────────┘
```

- **Com uma IA programando:** v0.1.1 → v0.2 → v0.3 → v0.4 → v0.5. É a ordem de valor: os protocolos e chamados são o que mais pega você de surpresa.
- **Com várias sessões ao mesmo tempo:** depois da v0.1.1, v0.2, v0.3 e v0.4 podem andar em paralelo, cada uma no seu branch. A v0.5 entra quando a v0.3 terminar. Para não colidirem:
  - cada versão usa só a sua faixa de migrações (tabela abaixo);
  - cada versão cria os seus próprios pacotes, templates e rotas, e só **acrescenta** linhas nos arquivos comuns (`internal/web/rotas.go`, `web/templates/layout.html`, `web/templates/config.html`, `cmd/tars/main.go`);
  - o merge na `main` é um de cada vez, com `go test ./...` passando depois de cada um.

| Versão | Migrações | Pacotes novos |
|---|---|---|
| v0.1.1 | `0003`–`0009` | — |
| v0.2 | `0010`–`0019` | `internal/captura`, `internal/fonte/eprotocolo`, `internal/fonte/workflow`, `internal/conciliador`, `internal/faxina`, `extensao/` |
| v0.3 | `0020`–`0029` | `internal/ia`, `internal/prompts`, `internal/cron` |
| v0.4 | `0031`–`0039` (`0030` já usada pelo foco rolante) | `internal/painel`, `internal/acesso` |
| v0.5 | `0040`–`0049` | `internal/biblioteca`, `internal/conversor` |

## Estado após a estabilização de 14/11/2026

- v0.1.1: itens implementados; `uuid` permanece apenas como dependência indireta do SQLite.
- v0.2: código implementado, com controle persistente da ordem das capturas (`0011`). Faltam a amostra real saneada do detalhe do Workflow e a validação no trabalho.
- v0.3: cliente, Jev, planos, lixeira, prompts, data com citação e aceite, contexto de três mensagens, avaliação de correções por CLI e benchmark por tarefa implementados. Resta o aceite operacional com a chave e os dados do dono.
- Painel: implementado sem senha, conforme decisão de 13/11, com conexão somente leitura. Falta comprovar o acesso de outro PC no ambiente previsto.
- Interface Folhinha: validada nesta rodada em Chromium headless, temas claro/escuro, 1440 e 390 px, foco inicial por teclado e zoom de 200%. O aceite completo por teclado e em Windows continua pendente.
- v0.5: biblioteca, conversores, versões, tags, busca FTS5, perguntas com fontes e backup implementados. Uso de pdftotext autorizado pelo dono em 14/11. Faltam os aceites com documentos reais e PDF no Windows.

A implementação da revisão está em [implementacao-revisao-2026-11-14.md](implementacao-revisao-2026-11-14.md).

A análise original e o andamento estão em [analise-2026-11-14.md](analise-2026-11-14.md). Não reutilizar o número de uma migração já aplicada.

## O que só você pode fazer (sem isso a versão não fecha)

| Quando | O quê | Para quê |
|---|---|---|
| Antes da v0.2, etapa 0 | Abrir um chamado pela coluna **Processo** no Workflow, clicar com o botão direito dentro do quadro que expandiu, **Inspecionar**, e copiar o `<html>` do quadro | A amostra do detalhe do chamado (`testdata/workflow/detalhe_984_aproximado.html`) foi reconstruída; a v0.2 precisa da marcação real. A IA troca os valores por inventados antes de salvar |
| Antes da v0.3 | Criar uma chave no OpenRouter e definir o teto de gasto mensal na conta | A IA do TARS usa só essa chave |
| Antes da v0.4 | Rodar `docs/teste-porta-7879.ps1` e testar de outro PC | Decide entre o painel pela porta 7879 e o plano B (HTML numa pasta compartilhada) |
| Antes do aceite da v0.5 | Instalar e testar o `pdftotext` autorizado no PC do trabalho | Confirmar a conversão de PDF nesse ambiente |

## v0.1.1 — arrumação (fazer primeiro, é pequena)

Achados ao revisar o código da v0.1. Cada item é independente.

1. **Score calculado num lugar só.** `internal/fonte/imap/sync.go` tem cópias próprias de `paraCfg` e `recalcular` que repetem `internal/itens`. Apagar as cópias e chamar `itens` (exportar `itens.RecalcularTx(tx, itemID)`). Se um peso novo entrar e só um lado for atualizado, o score do e-mail e o do resto divergem. Teste: mudar `tipo.email` na configuração muda o score de um e-mail novo sincronizado.
2. **Dependência fora da lista.** `github.com/google/uuid` entrou sem estar na seção 2 da spec. Trocar por `crypto/rand` + `hex` (16 bytes) num helper `itens.NovoID()`, e tirar do `go.mod`. A regra 7 do AGENTS.md vale para todas as versões.
3. **DUVIDAS.md desatualizado.** O cabeçalho diz que não foi possível rodar `go test`, e os itens 11 e 12 falam de placeholder e de riscos que já foram resolvidos. Reescrever só com o que está resolvido e como, ou apagar o arquivo e mover o que importa para a spec.
4. **Spec v0.1 com o que mudou.** Atualizar `docs/spec-v0.1.md` nos pontos onde o código diverge por decisão sua: servidor IMAP fixo (`expresso.pr.gov.br:993`, TLS implícito) e nota `[TARS]` de qualquer remetente. A spec é a fonte da verdade para as próximas IAs.
5. **Nome do usuário na configuração.** Nova chave `usuario.nome` (padrão vazio), editável em Configuração → Geral. A v0.2 usa para saber quais protocolos e chamados são seus. Migração `0003_usuario_nome.sql`.
6. **Feriados.** Tabela `feriado(data TEXT PRIMARY KEY, nome TEXT NOT NULL)` e uma seção em Configuração para incluir e remover (feriados estaduais e municipais o usuário acrescenta). A migração já cadastra exatamente estas datas, sem calcular nada:
   - 2026: `2026-01-01` Confraternização, `2026-02-16` e `2026-02-17` Carnaval, `2026-04-03` Sexta-feira Santa, `2026-04-21` Tiradentes, `2026-05-01` Trabalho, `2026-06-04` Corpus Christi, `2026-09-07` Independência, `2026-10-12` Aparecida, `2026-11-02` Finados, `2026-11-15` República, `2026-11-20` Consciência Negra, `2026-12-25` Natal.
   - 2027: `2027-01-01`, `2027-02-08` e `2027-02-09` Carnaval, `2027-03-26` Sexta-feira Santa, `2027-04-21`, `2027-05-01`, `2027-05-27` Corpus Christi, `2027-09-07`, `2027-10-12`, `2027-11-02`, `2027-11-15`, `2027-11-20`, `2027-12-25`, com os mesmos nomes. Função pura `dados.SomarDiasUteis(inicio string, n int, feriados map[string]bool) string`. A v0.2 usa para o prazo dos chamados. Migração `0004_feriados.sql`.
7. **Configuração em abas.** A tela vai crescer em todas as versões. Dividir em seções com âncora: Geral, E-mail, Score, Foco, Silêncio, Feriados. Cada versão nova acrescenta a sua aba.

Pronta quando: os 7 itens feitos, `go vet`, `go test` e os dois builds passando, e `trail check` sem conflito.

## Regras que valem para todas as versões

- As 8 regras do `AGENTS.md`. A v0.4 muda a regra 3 (passa a existir uma segunda porta), e a v0.5 muda a regra 8 (pode chamar `pdftotext`); cada spec diz exatamente como, e o `AGENTS.md` é atualizado na própria versão.
- `internal/invariantes_test.go` só ganha verificações; nunca perde.
- Dados reais nunca entram no repositório. As amostras em `testdata/` são sintéticas. Capturas reais para conferir um parser ficam em `testdata/local/`, que o git ignora; testes que dependem delas usam `t.Skip` quando a pasta não existe.
- Cada versão termina com: atualização do `README.md` (estado), notas de instalação em `docs/instalar.md`, e uma release no GitHub com `tars.exe` e `tars` (Linux).

## Critério da versão completa

1. Abrir o dia mostra, numa fila só, e-mails, notas, protocolos, assinaturas, chamados e tarefas, cada um com o motivo da posição.
2. A fila bate com as telas do Expresso e do eProtocolo na última captura (o TARS avisa quando não bate ou quando a captura está velha).
3. A IA sugere prazo e urgência nos itens novos, você aceita ou corrige, e o gasto do mês aparece na tela.
4. Pelo menos um prompt agendado roda sozinho toda semana e o resultado aparece como nota.
5. A chefe abre o painel de outro PC, sem senha, na rede configurada e vê projetos, tarefas, atrasos e números, sem acesso a e-mails nem à biblioteca.
6. Um documento carregado na biblioteca é achado pela busca e citado numa resposta da IA.
7. Uma semana de uso sem nenhuma ação feita pelo TARS em nome do usuário: nenhum e-mail marcado como lido, nenhum protocolo recebido ou encaminhado, nenhum chamado executado.
