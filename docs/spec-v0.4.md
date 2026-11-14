# TARS v0.4 — painel da chefe

Ordem de serviço para quem escreve o código. Siga sem tomar decisões de produto; quando algo não estiver aqui, **pare e pergunte**. Vale tudo do `AGENTS.md` e as convenções da v0.1. Roteiro: `docs/roteiro.md`. Pré-requisito: v0.1.1. Funciona sem a v0.2 (os números de protocolos e chamados ficam zerados até ela existir).

**Antes de começar:** o dono precisa ter rodado `docs/teste-porta-7879.ps1` e testado de outro PC. Pergunte o resultado. Com a porta aberta, faça o plano A (porta 7879). Com a porta fechada, faça só o plano B (seção 9) e pule as seções 5 e 6.

---

## Decisão vigente — 13/11/2026

O dono decidiu que o painel fica **aberto na rede sem senha**, com somente rotas
GET e conexão SQLite `mode=ro`/`query_only`. A senha é exclusivamente do dono,
na interface local da porta 7878. Essa decisão substitui as seções históricas
abaixo relativas a usuário da chefe, login, sessões e visões SQL.

A implementação usa consultas diretas limitadas aos campos permitidos, conforme
AGENTS.md e `TestPainelSoLeitura`. Não criar `painel_usuario`, rotas POST nem
login no painel. A configuração e o firewall estão em `docs/instalar.md`.

O número `0030` já foi usado por `0030_foco_rolante.sql`. Não criar outra migração
com esse número; mudanças futuras desta faixa começam em `0031`.

Aceite vigente: a chefe acessa de outro PC sem senha e vê somente os dados
permitidos; o painel não muda o banco; desligá-lo fecha a porta. A validação no
ambiente real continua necessária.

O texto a seguir é o planejamento original, preservado como histórico. As
exigências substituídas acima não são trabalho pendente.

## 1. O que a v0.4 entrega

Um painel **só de leitura** para a chefe, em outra porta, com login próprio, que mostra andamento e atrasos sem mostrar o conteúdo do seu trabalho.

| Assunto | Ela vê | Ela nunca vê |
|---|---|---|
| Projetos e tarefas | tudo: projetos, tarefas, próxima tarefa, estado, prazos, pronto quando, progresso | — |
| Protocolos e chamados | totais, atrasados, parados há mais de 90 dias; número e título de cada um (pode desligar) | interessado, solicitante, detalhamento, despachos, histórico, e-mail e telefone do solicitante |
| Assinaturas | totais e atrasadas | documento, arquivo, quem pediu |
| E-mails e notas | só números: abertos, atrasados, concluídos por semana | remetente, assunto, corpo |
| Foco do dia | taxa dos 6 por dia, semana e mês; justificativas por categoria | o texto das justificativas |
| Biblioteca, IA, configuração | nada | tudo |

---

## 2. Regra 3 do AGENTS.md muda

Trocar a regra 3 por:

> **Só escuta em `127.0.0.1`**, com uma exceção: o painel da chefe (`internal/painel`) escuta no endereço e porta configurados, só quando `painel.ativo=true`, com um roteador próprio que só tem rotas de leitura e uma conexão ao banco aberta em modo somente leitura.

E acrescentar à regra 4: *o painel guarda o hash da senha da chefe (PBKDF2) no banco; isso não é a senha.*

---

## 3. Banco — `0030_painel.sql`

### 3.1 Usuários

```sql
CREATE TABLE usuario_painel (
  id INTEGER PRIMARY KEY,
  login TEXT NOT NULL UNIQUE,
  nome TEXT NOT NULL,
  hash TEXT NOT NULL,          -- hex
  sal TEXT NOT NULL,           -- hex, 16 bytes
  iteracoes INTEGER NOT NULL,  -- 600000
  ativo INTEGER NOT NULL DEFAULT 1,
  criado_em TEXT NOT NULL
);
```

Hash: `crypto/pbkdf2` com SHA-256, 600 000 iterações, 32 bytes. Comparação com `subtle.ConstantTimeCompare`.

### 3.2 Visões

O painel só lê estas visões. Cada uma expõe **exatamente** as colunas listadas (o teste 10.2 confere).

| Visão | Colunas |
|---|---|
| `painel_usuario` | `id, login, nome, hash, sal, iteracoes, ativo` |
| `painel_projeto` | `id, nome, cor, estado, prazo, tarefas_total, tarefas_concluidas, tarefas_atrasadas, proxima_tarefa` |
| `painel_tarefa` | `id, projeto_id, titulo, estado, prazo, pronto_quando, ordem, atrasada, concluida_em` |
| `painel_item` | `id, tipo, estado, prazo, atrasado, dias_parado, encalhado, do_setor, referencia, titulo, entrou_em` |
| `painel_contagem` | `tipo, abertos, atrasados, novos, aguardando, encalhados, do_setor` |
| `painel_concluidos_dia` | `data, tipo, quantidade` |
| `painel_foco_dia` | `data, escolhidos, feitos, nao_feitos, trocados, fechado` |
| `painel_justificativa_dia` | `data, categoria, quantidade` |
| `painel_frescor` | `fonte, ultima_sync, ultimo_erro_em` |

Regras das visões:
- `painel_item` só traz linhas de `tipo IN ('protocolo','chamado')` e só itens abertos (`novo, triado, no_foco, aguardando`). `titulo` vem **sem** a referência (o texto depois de ` · `) e `NULL` quando a configuração `painel.mostrar_titulos` for `false` (a visão lê a chave em `config`).
- `atrasado` = prazo anterior a hoje e item aberto. `hoje` dentro da visão = `date('now','-3 hours')` (fuso de São Paulo, sem horário de verão).
- `dias_parado` = dias desde `ultimo_movimento`.
- `painel_tarefa.concluida_em` = data do evento `estado` com `para='concluido'` mais recente da tarefa.
- `painel_concluidos_dia` vem da tabela `evento` (`tipo='estado'`, `para='concluido'`), por data local e tipo do item, todos os tipos.
- `painel_foco_dia` vem de `escolha` e `dia`; `painel_justificativa_dia` de `escolha` + `categoria_justificativa`, só o nome da categoria.
- `painel_contagem` agrupa todos os tipos, só números.
- Nenhuma visão usa as tabelas `email`, `item_email`, `sugestao`, `caso`, `chamada_ia`, `prompt`, `execucao`, tabelas da biblioteca, nem as colunas `item.resumo`, `item.solicitante`, `item.extra`, `escolha.justificativa`.

Configuração nova:

| Chave | Padrão | Uso |
|---|---|---|
| `painel.ativo` | `false` | |
| `painel.endereco` | `0.0.0.0` | interface de rede |
| `painel.porta` | `7879` | |
| `painel.mostrar_titulos` | `true` | título de protocolos e chamados |
| `painel.sessao_horas` | `10` | |
| `painel.exportar_para` | `` | plano B (9); vazio = desligado |
| `painel.exportar_min` | `30` | |

---

## 4. Configuração → Painel (no TARS, porta 7878)

- Ligar/desligar, endereço, porta, mostrar títulos, duração da sessão. Mudar endereço ou porta reinicia só o painel.
- **Usuário da chefe:** criar (login, nome, senha e confirmação, mínimo 10 caracteres), trocar a senha, desativar. Só um usuário ativo por vez nesta versão.
- **Endereço para passar à chefe:** `http://<nome do PC>:<porta>` (de `os.Hostname()`), com botão copiar.
- **Prévia:** link para `/painel-previa`, que mostra no próprio TARS exatamente as telas da chefe, sem login, usando o mesmo código e a mesma conexão somente leitura.
- Comando do firewall do Windows, para copiar: `New-NetFirewallRule -DisplayName "TARS painel" -Direction Inbound -Protocol TCP -LocalPort 7879 -Action Allow -Profile Domain,Private -RemoteAddress LocalSubnet`.

---

## 5. Servidor do painel (pacote `internal/painel`)

- `painel.Iniciar(cfg, caminhoBanco, log)` abre uma conexão **nova** com `file:<caminho>?mode=ro&_pragma=query_only(1)` e um `http.ServeMux` próprio. Nenhuma referência ao `*sql.DB` de escrita entra neste pacote.
- Escuta em `painel.endereco:painel.porta` só com `painel.ativo=true`. Porta ocupada: loga o erro, mostra em Configuração, o resto do TARS continua.
- Rotas (todas GET, menos o login e o logout):

| Rota | Tela |
|---|---|
| `GET /entrar`, `POST /entrar` | login |
| `POST /sair` | encerra a sessão |
| `GET /` | visão geral (6.1) |
| `GET /projetos`, `GET /projetos/{id}` | 6.2 |
| `GET /pendencias` | 6.3 |
| `GET /foco?periodo=dia\|semana\|mes&data=YYYY-MM-DD` | 6.4 |
| `GET /static/*` | o mesmo CSS e o htmx do TARS |

- **Sessões em memória** (o painel não grava nada no banco): token de 32 bytes aleatórios no cookie `tars_painel`, `HttpOnly`, `SameSite=Strict`, `Path=/`, validade `painel.sessao_horas`. Reiniciar o TARS desloga a chefe.
- **Login:** formulário com token CSRF de cookie duplo. 5 erros seguidos para um login bloqueiam esse login por 15 min; 20 erros por IP em 1 h bloqueiam o IP por 1 h. Mensagem única para qualquer erro: `login ou senha inválidos`.
- Cabeçalhos de segurança iguais aos do TARS, mais `Cache-Control: no-store`.
- Sem sessão válida: redireciona para `/entrar`.
- HTTP simples na rede interna. **Não** implementar TLS nesta versão; registrar no `docs/instalar.md` que a senha trafega sem criptografia na rede interna.

---

## 6. Telas do painel

Mesmo visual do TARS, com o cabeçalho `TARS · painel de <usuario.nome>` e, à direita, o frescor das fontes (`dados de e-mail de 12/11 13:05`). Sem botões de ação, exceto Sair.

### 6.1 Visão geral

- Cartões: **Atrasados** por tipo (protocolos, chamados, assinaturas, e-mails, tarefas), **Abertos** por tipo, **Foco da semana** (taxa dos 6: feitos ÷ escolhidos, de segunda até hoje), **Concluídos na semana** por tipo.
- Lista dos projetos ativos com barra de progresso e a próxima tarefa.

### 6.2 Projetos

Lista com nome, cor, estado, prazo, progresso, tarefas atrasadas, próxima tarefa. Detalhe: todas as tarefas com estado, prazo, pronto quando, data de conclusão.

### 6.3 Pendências

Tabela de protocolos e chamados abertos: tipo, referência, título (ou `—` se desligado), prazo, atrasado, dias parado, selo `setor`. Ordenada por atrasado e depois dias parado. Filtros por tipo e `só atrasados`.

### 6.4 Foco

Seletor `Dia · Semana · Mês` e navegação anterior/próximo.
- Dia: escolhidos, feitos, não feitos, trocados, dia fechado ou não, justificativas por categoria.
- Semana e mês: barras por dia (SVG gerado no servidor, sem biblioteca: altura proporcional a escolhidos, parte preenchida = feitos), taxa do período, justificativas por categoria, concluídos por tipo.
- Dias sem dia aberto aparecem vazios, sem cor de erro.

---

## 7. Invariantes novas (`internal/invariantes_test.go`)

- `net.Listen`/`ListenAndServe` com endereço diferente de `127.0.0.1` só pode aparecer em `internal/painel`.
- Em `internal/painel`, toda string SQL só cita identificadores que começam com `painel_` depois de `FROM` e `JOIN` (verificar com uma expressão regular nas strings do pacote).
- `internal/painel` não importa `tars/internal/dados` nem qualquer pacote que exponha o banco de escrita (lista explícita no teste).
- `internal/painel` não registra rota `POST` além de `/entrar` e `/sair`.

---

## 8. Ligação com o resto

- `cmd/tars/main.go` inicia o painel depois do servidor local, se `painel.ativo=true`, e o para no desligamento.
- A rota `/painel-previa` (porta 7878) monta as telas pelo mesmo pacote `internal/painel`, com a conexão somente leitura.

---

## 9. Plano B — exportar para pasta compartilhada

Só se a porta não abrir (ou se `painel.exportar_para` estiver preenchido mesmo com o plano A):
- A cada `painel.exportar_min`, gerar arquivos HTML estáticos com as telas de 6.1 a 6.4 (semana e mês correntes e anterior) em `painel.exportar_para`: `index.html`, `projetos.html`, `projeto-<id>.html`, `pendencias.html`, `foco-semana.html`, `foco-mes.html`, mais `tars.css`.
- Escrever num diretório temporário ao lado e renomear no fim, para nunca deixar a pasta pela metade.
- O acesso fica por conta das permissões da pasta compartilhada; Configuração explica isso.
- Mesmas visões e mesma conexão somente leitura.

---

## 10. Testes obrigatórios

1. PBKDF2: senha certa entra, errada não; hash diferente para o mesmo texto com sal diferente.
2. Visões: com um banco de exemplo (e-mail com assunto `SEGREDO`, item com `solicitante` `Fulano`, justificativa com texto `TEXTO_PRIVADO`), nenhuma visão devolve esses textos em nenhuma coluna; `PRAGMA table_info` de cada visão bate exatamente com 3.2.
3. `painel.mostrar_titulos=false` faz `titulo` vir `NULL`.
4. Conexão somente leitura: um `INSERT` pela conexão do painel falha.
5. HTTP: sem sessão → redireciona; login certo → cookie; 5 erros → bloqueio; `POST /projetos` → 405; sessão expirada → redireciona.
6. Foco: semana com 3 dias abertos (6, 6, 4 escolhidos; 5, 3, 4 feitos) → taxa 75%.
7. Plano B: exportação gera os arquivos e nenhum contém `SEGREDO`, `Fulano` ou `TEXTO_PRIVADO`.

---

## 11. Ordem de trabalho

| # | Etapa | Pronta quando |
|---|---|---|
| 1 | Resultado do teste da porta | plano A ou B decidido com o dono |
| 2 | Migração 0030, visões, configuração, usuário da chefe (3, 4) | testes 10.1–10.4 passam |
| 3 | Pacote painel, servidor, sessões, login (5) | teste 10.5 passa; invariantes 7 passam |
| 4 | Telas (6) e prévia | teste 10.6 passa; prévia igual ao painel |
| 5 | Plano B (9), se for o caso | teste 10.7 passa |
| 6 | AGENTS.md (2), `docs/instalar.md` (firewall, usuário, endereço), README, release | a chefe abre o painel de outro PC com o login dela |

## 12. Critério de aceite da v0.4

1. A chefe entra de outro PC com o próprio login e vê projetos, tarefas, atrasos e o foco.
2. Nenhum texto de e-mail, nota, justificativa, solicitante ou biblioteca aparece no painel.
3. Nada que ela faça no painel muda o banco.
4. Desligar o painel na configuração fecha a porta.
