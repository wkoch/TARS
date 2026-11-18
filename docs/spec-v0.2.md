# TARS v0.2 — extensão, eProtocolo, Workflow e Faxina

Ordem de serviço para quem escreve o código. Siga sem tomar decisões de produto; quando algo não estiver aqui, **pare e pergunte**. Vale tudo do `AGENTS.md` e as convenções da v0.1 (`docs/spec-v0.1.md`). Roteiro geral: `docs/roteiro.md`. Pré-requisito: v0.1.1 pronta (`usuario.nome`, feriados, `itens.RecalcularTx`, `itens.NovoID`).

---

## 1. O que a v0.2 entrega

1. Uma extensão para Chrome e Edge que **só lê** páginas que o usuário já abriu no eProtocolo e no Workflow do Expresso e manda o HTML das tabelas para o TARS.
2. No TARS, leitura dessas tabelas e transformação em itens da fila:
   - protocolos com pendência sua;
   - documentos aguardando a sua assinatura;
   - protocolos do setor sem dono e ainda não analisados;
   - chamados seus e chamados da fila do setor, com prazo calculado pela prioridade.
3. Itens que saíram da lista no sistema de origem ganham a marca **"saiu da lista"** e esperam você concluir. Nada é concluído sozinho.
4. A tela **Faxina**, com os lotes de fechamento (arquivar, encaminhar, revisar).
5. O indicador de frescor por fonte e um aviso quando a leitura não bate com a página.

**Fora da v0.2:** busca ativa no eProtocolo (só leitura passiva), IA, painel da chefe.

---

## 2. Dependência nova

Uma só, e só nesta versão: `github.com/PuerkitoBio/goquery` (traz `andybalholm/cascadia` e `golang.org/x/net/html`). Atualizar a seção 2 da `spec-v0.1.md` e a regra 7 do `AGENTS.md` para citá-la.

A extensão é JavaScript puro, sem npm, sem build, sem biblioteca. O binário do TARS inclui os arquivos do leitor e, ao iniciar, instala ou atualiza a pasta `Extensão` ao lado do executável. O dono carrega essa pasta no navegador e recarrega o leitor após atualizar o TARS.

---

## 3. Etapa 0 — amostra real do detalhe do chamado

Antes de escrever o leitor do detalhe do chamado (8.5):

1. O usuário abre um chamado pela coluna **Processo** no Workflow, clica com o botão direito dentro do quadro que expandiu, escolhe **Inspecionar**, sobe até o `<html>` do quadro e copia o elemento.
2. Salvar em `testdata/local/workflow_detalhe_real.html` (pasta ignorada pelo git; acrescentar `testdata/local/` ao `.gitignore`).
3. Criar `testdata/workflow/detalhe_984.html` com **a mesma marcação** e todos os valores trocados por inventados (nomes, e-mail, telefone, número, área, descrição). Remover todos os `<script>`. Apagar `testdata/workflow/detalhe_984_aproximado.html`.
4. Conferir com `grep` que nenhum nome, e-mail ou telefone real ficou no arquivo novo antes do commit.

Até a etapa 0 terminar, as outras etapas podem usar a amostra aproximada.

---

## 4. Banco — `0010_captura.sql`

```sql
INSERT INTO fonte(id) VALUES ('eprotocolo'), ('workflow');

ALTER TABLE item ADD COLUMN referencia TEXT NOT NULL DEFAULT '';   -- número do protocolo, do chamado ou do documento
ALTER TABLE item ADD COLUMN do_setor INTEGER NOT NULL DEFAULT 0;   -- 1 = está na fila do setor, sem dono
ALTER TABLE item ADD COLUMN extra TEXT NOT NULL DEFAULT '{}';      -- JSON com os campos da fonte (8.x)
ALTER TABLE item ADD COLUMN saiu_da_fonte TEXT;                    -- RFC 3339; NULL = está na lista da fonte

CREATE TABLE captura (
  id INTEGER PRIMARY KEY,
  fonte TEXT NOT NULL REFERENCES fonte(id),
  lista TEXT NOT NULL,          -- ver 6.2
  escopo TEXT NOT NULL,         -- chave estável do escopo, ex.: 'local=APPA/COSIST;sit=T;tipo=D;ano='
  pagina INTEGER NOT NULL DEFAULT 1,
  paginas INTEGER NOT NULL DEFAULT 1,
  total INTEGER,                -- "Total de N registros" quando a página informa
  linhas INTEGER NOT NULL,      -- linhas lidas
  completa INTEGER NOT NULL,    -- 1 = a lista inteira veio nesta captura
  divergente INTEGER NOT NULL DEFAULT 0,  -- 1 = linhas lidas ≠ total informado
  erro TEXT,                    -- leitura falhou; nada foi aplicado
  recebida_em TEXT NOT NULL
);
CREATE INDEX captura_lista ON captura(fonte, lista, escopo, recebida_em);

CREATE TABLE captura_html (     -- HTML já limpo (sem script), guardado por 7 dias para reprocessar
  captura_id INTEGER NOT NULL REFERENCES captura(id) ON DELETE CASCADE,
  parte TEXT NOT NULL,          -- id da tabela ou 'detalhe'
  html TEXT NOT NULL,
  PRIMARY KEY (captura_id, parte)
);

CREATE TABLE registro (         -- última versão conhecida de cada linha de cada lista
  id INTEGER PRIMARY KEY,
  fonte TEXT NOT NULL,
  lista TEXT NOT NULL,
  escopo TEXT NOT NULL,
  chave TEXT NOT NULL,          -- número do protocolo, iid do chamado, id do trâmite
  dados TEXT NOT NULL,          -- JSON da linha lida (8.x)
  visto_primeiro TEXT NOT NULL,
  visto_ultimo TEXT NOT NULL,
  ausente_desde TEXT,           -- preenchido quando some de uma captura completa
  UNIQUE (fonte, lista, escopo, chave)
);
CREATE INDEX registro_presentes ON registro(fonte, lista, escopo, ausente_desde);

CREATE TABLE faxina_lote (
  id TEXT PRIMARY KEY,          -- ex.: 'arquivar:APPA/COSIST'
  tarefa_item_id INTEGER REFERENCES item(id) ON DELETE SET NULL,
  criado_em TEXT NOT NULL
);
```

Configuração nova (só se não existir):

| Chave | Padrão | Uso |
|---|---|---|
| `frescor.verde_h` | `4` | idade máxima da captura para o indicador verde |
| `frescor.ambar_h` | `24` | até aqui âmbar; depois vermelho |
| `workflow.detalhe_ativo` | `true` | a extensão busca sozinha o detalhe dos chamados (6.5) |
| `faxina.chamado_dias` | `30` | chamados seus abertos há mais disso entram na Faxina |
| `faxina.email_dias` | `30` | e-mails em Novos há mais disso entram na Faxina |
| `sla.urgencia` | `2` | dias úteis por prioridade do chamado |
| `sla.alta` | `5` | |
| `sla.media` | `15` | |
| `sla.baixa` | `30` | |
| `sla.emergencia` | `0` | 0 = vence no próprio dia da abertura |

O token da extensão vai para o cofre: serviço `TARS`, usuário `extensao`. Nunca para o banco.

---

## 5. Rota de captura

### 5.1 `POST /captura`

- Fora da proteção CSRF da v0.1, mas com estas travas, nesta ordem:
  1. `Host` continua tendo de ser `127.0.0.1:<porta>` ou `localhost:<porta>`.
  2. `Origin` ausente ou começando com `chrome-extension://` ou `extension://` (Edge). Qualquer outro: 403.
  3. Cabeçalho `X-TARS-Token` igual ao token do cofre (comparação com `subtle.ConstantTimeCompare`). Errado ou ausente: 401.
  4. Corpo até 5 MB (`http.MaxBytesReader`), `Content-Type: application/json`.
- O token fica em memória depois de lido do cofre na inicialização e é trocado quando o usuário gera outro.

Corpo:

```json
{
  "fonte": "eprotocolo",
  "url": "https://www.eprotocolo.pr.gov.br/spiweb/telaInicial.do?action=iniciarProcesso",
  "capturado_em": "2026-11-12T13:05:00Z",
  "partes": { "tabela_protocolos_local": "<div>...barra de paginação + tabela...</div>" },
  "formulario": { "codLocal": "APPA/COSIST", "indProcessoLocal": "T", "tipoProcessoLocal": "D", "anoFiltro": "" }
}
```

Resposta 200: `{"capturas":[{"lista":"protocolos_local","linhas":6,"novos":2,"atualizados":3,"sairam":1,"completa":true,"divergente":false}]}`.
Resposta 422 quando a leitura falha: `{"erro":"tabela_protocolos_local: coluna Atribuído Para não encontrada"}`, e a captura fica gravada com `erro`.

### 5.2 Listas aceitas

| `fonte` | parte | `lista` |
|---|---|---|
| `eprotocolo` | `tabela_minhas_pendencias_protocolos` | `minhas_pendencias` |
| `eprotocolo` | `tabela_pendencias_documentos_nao_protocolados` | `assinaturas` |
| `eprotocolo` | `tabela_protocolos_local` | `protocolos_local` |
| `workflow` | `table_elements_inbox` | `chamados` |
| `workflow` | `detalhe` | `chamado_detalhe` |

Qualquer outra fonte ou parte: 422 `parte desconhecida: X`. Nada é gravado.

### 5.3 Limpeza do HTML

Antes de ler e de guardar: remover `<script>`, `<style>`, `<iframe>`, `<noscript>`, comentários e todo atributo que comece com `on`. Teste: um `<script>` com o texto `CPF_FALSO` na amostra não aparece em `captura_html`.

### 5.4 `GET /captura/pendentes`

Mesmas travas de 5.1. Devolve até 10 `iid` de chamados abertos sem detalhe ou com detalhe de mais de 24 h, do mais antigo para o mais novo: `{"iids":[9000002,9000001]}`. Se `workflow.detalhe_ativo=false`: `{"iids":[]}`.

### 5.5 Ordem de processamento de uma captura

Numa única transação por parte:
1. limpar o HTML (5.3);
2. ler (seção 8). Erro → gravar `captura` com `erro`, responder 422, parar;
3. gravar `captura` e `captura_html`;
4. atualizar `registro` (seção 9);
5. criar ou atualizar itens (seção 10);
6. atualizar `fonte.ultima_sync` da fonte;
7. recalcular o score dos itens tocados.

---

## 6. A extensão (`extensao/`)

### 6.1 Arquivos

```
extensao/
  manifest.json
  conteudo.js     roda nas páginas; só lê
  servico.js      service worker; fala com o TARS e busca o detalhe do chamado
  opcoes.html     endereço do TARS (fixo, só exibido) e o token
  opcoes.js
  icone-128.png   ícone simples (letra T)
```

### 6.2 `manifest.json`

```json
{
  "manifest_version": 3,
  "name": "TARS leitor",
  "version": "0.2.0",
  "description": "Lê as listas do eProtocolo e do Workflow que você abre e manda para o TARS no seu PC.",
  "permissions": ["storage", "alarms"],
  "host_permissions": [
    "https://www.eprotocolo.pr.gov.br/spiweb/*",
    "https://expresso.pr.gov.br/*",
    "http://127.0.0.1:7878/*"
  ],
  "background": { "service_worker": "servico.js" },
  "content_scripts": [{
    "matches": ["https://www.eprotocolo.pr.gov.br/spiweb/*", "https://expresso.pr.gov.br/*"],
    "js": ["conteudo.js"],
    "all_frames": true,
    "run_at": "document_idle"
  }],
  "options_page": "opcoes.html",
  "icons": { "128": "icone-128.png" }
}
```

Nenhuma outra permissão. Proibidas: `cookies`, `scripting`, `tabs`, `webRequest`, `debugger`, `<all_urls>`.

### 6.3 `conteudo.js`

- Observa o documento com `MutationObserver` e, 1,5 s depois da última mudança, procura as partes de 5.2 pelo `id`.
- Para cada tabela encontrada: clona o elemento-pai que contém a tabela e as duas barras `#barra_paginacao` vizinhas (no eProtocolo, o `div.table-responsive-md` ou `div.table-responsive` em volta), remove do clone `script`, `style`, `iframe`, e manda `outerHTML`.
- Formulário: lê só estes campos, quando existirem: `#codLocal` (valor selecionado), o rádio marcado de `indProcessoLocal`, `tipoProcessoLocal` e `indProcesso`, e `#anoFiltro`.
- Detalhe do chamado: se `location.href` casa com `menuaction=workflow.run_activity.go` e `activity_id=984`, manda o `document.body` clonado e limpo como parte `detalhe`, com `url` = `location.href`.
- Não manda de novo se o HTML da parte é igual ao último enviado (guardar um hash simples em memória).
- Envia por `chrome.runtime.sendMessage({tipo:"captura", corpo})`. Não chama `fetch`.
- **Proibido** em `conteudo.js`: clicar, disparar eventos, preencher campos, enviar formulários, ler `document.cookie`, ler `<script>`.

### 6.4 `servico.js`

- `enviarAoTars(corpo)`: `fetch("http://127.0.0.1:7878/captura", {method:"POST", headers:{"Content-Type":"application/json","X-TARS-Token":token}, body})`. Token de `chrome.storage.local`.
- Guarda em `chrome.storage.local` o último resultado por lista, para a página de opções mostrar.
- Se o TARS não responde: guarda o corpo numa fila de até 20 itens e tenta de novo no próximo alarme.

### 6.5 Detalhe ativo do chamado

- `chrome.alarms` a cada 10 min: `GET /captura/pendentes`; para cada `iid`, `buscarDetalheChamado(iid)`, uma a cada 3 s.
- `buscarDetalheChamado` monta a URL `https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=<iid>&activity_id=984`, confere com a constante `URL_DETALHE = /^https:\/\/expresso\.pr\.gov\.br\/index\.php\?menuaction=workflow\.run_activity\.go&iid=\d+&activity_id=984$/`, faz `fetch(url, {method:"GET", credentials:"include"})` e manda o texto ao TARS como parte `detalhe` (o TARS limpa, 5.3).
- `activity_id=984` é a visualização aberta pela coluna Processo. **Nunca** usar `974` nem outra atividade.
- Se a resposta não tiver o texto `Dados da Ocorrência` (sessão expirada), para até o próximo alarme e grava `sessão do Expresso expirada` no status.

### 6.6 `opcoes.html`

Mostra: endereço `http://127.0.0.1:7878` (fixo), campo do token com "Salvar", botão "Testar" (`GET /captura/pendentes` com o token: `ok` ou o erro), e a tabela do último resultado por lista (lista, quando, linhas, erro).

---

## 7. Configuração → Extensão

- **Token:** "Gerar token" cria 32 bytes aleatórios em hex, grava no cofre e mostra uma vez para copiar (com botão copiar). Depois aparece só `guardado no cofre` e "Gerar outro" (que invalida o anterior).
- **Seu nome nos sistemas:** a chave `usuario.nome` da v0.1.1, repetida aqui, com o texto `Exatamente como aparece em "Atribuído Para" no eProtocolo e "Atribuído a" no Workflow`.
- **Instalar a extensão:** passos em texto (o mesmo de `docs/instalar.md`, seção nova).
- Chaves de frescor, SLA e Faxina da seção 4.
- Tabela "Últimas capturas": fonte, lista, escopo, quando, linhas, completa, divergente, erro (últimas 20).

---

## 8. Leitores (pacotes `internal/fonte/eprotocolo` e `internal/fonte/workflow`)

Funções puras que recebem o HTML limpo e devolvem structs. Sem banco. Testadas só com `testdata/`.

### 8.1 Regras comuns

- Texto: `strings.TrimSpace`, `&nbsp;` vira vazio, espaços repetidos viram um.
- Datas `dd/mm/aaaa hh:mm` ou `dd/mm/aaaa hh:mm:ss` no fuso `America/Sao_Paulo`, gravadas em RFC 3339 UTC. Data sem hora (`dd/mm/aaaa`) vira `YYYY-MM-DD`.
- Número do protocolo: `NumeroFmt` como aparece (`99.001.234-5`) e `Numero` só com dígitos (`990012345`).
- Colunas pelo **id da div** (`<chave>_<campo>`), nunca pela posição, exceto no Workflow, que não tem ids (8.4).
- Paginação: o texto `Página X de Y : (Total de N registros)` da primeira `#barra_paginacao` da parte. Sem barra: `pagina=1, paginas=1, total=nil`.
- `completa = (paginas == 1)`. `divergente = total != nil && linhas != total`.
- Nome do usuário comparado sem acento, sem diferença de maiúsculas e sem espaços nas pontas (`normalizarNome`).

### 8.2 eProtocolo — `minhas_pendencias`

Uma linha por `<tr>` com `div[id$="_protocoloFormatadoComPrioridadeRestricao"]`. `Cod` = o prefixo numérico do id.

| Campo | De onde |
|---|---|
| `CodPendencia` | prefixo do id |
| `NumeroFmt`, `Numero` | `_protocoloFormatadoComPrioridadeRestricao` |
| `Interessado` | `_nomeInteressadoNaoAutoridadeOuAutoridade` |
| `Assunto` | `_assuntoPalavraChave` |
| `Local` | `_localPara` |
| `Envio` | `_dataEntregaFormatada` |
| `DiasNoLocal` | `_diasParados` (inteiro) |
| `Prazo` | a 7ª célula (`_instanciaAtual` com `width="8%"`); vazio = sem prazo |
| `Finalidade`, `FinalidadeObs` | `div.exibirComplementoPendencia`: texto e atributo `title` |
| `Detalhamento` | `div[data-numero-protocolo]` |
| `Situacao` | imagem em `_situacaoFormatado`: `icon_protocolo_nao_analisado` → `nao_visto`; `icon_pendencia_assinatura` → `assinatura_pendente`; `icon_confirmar` → `sem_pendencia_assinatura`; outro → `outro` |
| `SituacaoTexto` | `aria-label` da mesma imagem, com `<br>` virando `; ` |

Resultado esperado com `testdata/eprotocolo/inicial_pendencias.html`: 4 linhas; `70000003` com `Situacao=nao_visto`, `FinalidadeObs="PARA CIÊNCIA"`, `Local="APPA/COSIST"`; `70000004` com `Prazo="2026-11-20"`; `70000002` com `Situacao=assinatura_pendente`; `completa=true`, `total=4`.

### 8.3 eProtocolo — `assinaturas` e `protocolos_local`

**assinaturas** (`tabela_pendencias_documentos_nao_protocolados`), uma linha por `div[id$="_identificacaoDocumento"]`:

| Campo | De onde |
|---|---|
| `Identificacao` | `_identificacaoDocumento` |
| `Documento` | `_descricaoDocumento` |
| `Detalhamento` | `_detalhamentoDocumento` |
| `Solicitante` | `div[title="Funcionário que criou a Pendência"]` |
| `Arquivo` | `_complementoPendencia` |
| `Criada` | `_dataCriacaoFormatado` |
| `Prazo` | `_dataPrazoFormatada` |
| `Tramite` | o número dentro de `recusarTramitePendencia('…')` |

Esperado com a mesma amostra: 2 linhas; `3000102` com `Prazo="2026-11-18"`, `Tramite="81000102"`.

**protocolos_local** (`tabela_protocolos_local`), uma linha por `<tr>` com `div[id$="_nomeInteressadoNaoAutoridadeOuAutoridade"]`; `Numero` = prefixo do id.

| Campo | De onde |
|---|---|
| `Numero`, `NumeroFmt` | prefixo do id; o texto do primeiro `a[id^="mais_anexos_"]` |
| `Interessado` | `_nomeInteressadoNaoAutoridadeOuAutoridade` |
| `Assunto` | `_nomeAssunto` |
| `Envio` | `_dataHoraEnvio` |
| `Detalhamento` | `div[data-numero-protocolo]` |
| `AtribuidoPara` | `_atribuidoPara` |
| `PrazoPendencia` | `_prazoPendencia` |
| `AlteradoPor`, `Motivo` | `_alteradoPor`, `_motivo` (só na situação Arquivo Corrente) |
| `Situacao` | imagem de situação (`img[title^="Protocolo "]`): `icon_pendencia_analisar` → `pendencia`; `icon_confirmar` → `analisado_sem_pendencia`; `icon_protocolo_nao_analisado` → `nao_analisado`; outro → `outro` |
| `PendenciaCom` | do `title`, o texto depois de `Pendência: Analisar com ` até o fim da linha |
| `Passagens` | do `title`, o número em `já passou N vez(es)`; ausente = 0 |
| `AssinadoPor` | do `title`, o texto depois de `Assinado por: ` |
| `PodeCapturar` | existe `a[href^="javascript:capturarProtocolo"]` na linha |

Escopo, do `formulario` enviado pela extensão: `local`, `sit` (`indProcessoLocal`), `tipo`, `ano`. Chave do escopo: `local=<v>;sit=<v>;tipo=<v>;ano=<v>`. **Atenção:** nesta aba, o botão "Normal/Pendente" envia `T`. `sit=T` significa Normal/Pendente, `S` Sobrestado, `O` Arquivo Corrente.

Esperado:
- `local_normal_cosist.html`: 6 linhas, `completa=true`; `990100001` `pendencia` com `PendenciaCom="Usuário Teste"`; `990100002` `Passagens=1`; `990100003` `analisado_sem_pendencia`, `AssinadoPor="Usuário Teste"`, `PodeCapturar=true`; `990100005` `nao_analisado`.
- `local_normal_gtec_p2de3.html`: 2 linhas, `pagina=2`, `paginas=3`, `total=250`, `completa=false`, `divergente=false` (só compara total quando `paginas==1`).
- `local_arquivo_cosist.html`: 3 linhas; `990200001` `Motivo="Aguardando arquivamento."`.

### 8.4 Workflow — `chamados`

Tabela `#table_elements_inbox`. Uma linha por `<tr>` cujo segundo `<td>` tem `onclick` com `toggleHiddenView('inbox', <iid>, ...)`. Ignorar as linhas `tr.table_elements_tr_line`. As colunas são por posição, porque a página não tem ids: 0 Data, 1 Processo, 2 Identificador, 3 P, 4 Atividade, 5 Atribuído a.

| Campo | De onde |
|---|---|
| `IID` | 2º argumento de `toggleHiddenView` |
| `Data` | coluna 0 |
| `Processo` | coluna 1 |
| `Numero`, `Categoria` | coluna 2, dividida no primeiro ` - ` |
| `PrioridadeIcone` | nome do arquivo `prN` da imagem na coluna 3 |
| `Atividade` | coluna 4 |
| `AtribuidoA` | coluna 5; `*` vira vazio e `FilaDoSetor=true` |

A caixa do Workflow não mostrou paginação com 26 chamados. `completa=true` sempre; o TARS mostra a contagem lida ao lado do indicador para o usuário comparar com a tela.

Esperado com `testdata/workflow/inbox.html`: 4 chamados; `9000004` e `9000003` com `FilaDoSetor=true`; `9000001` com `Categoria="Rede e Internet"`, `Data` em dezembro de 2024.

### 8.5 Workflow — `chamado_detalhe`

Ler por rótulo: achar o elemento cujo texto, sem espaços, é exatamente o rótulo; o valor é o texto do próximo elemento irmão com texto não vazio.

Rótulos: `Data`, `Organização de Origem`, `Área`, `Autor`, `Solicitante`, `E-mail`, `Telefone`, `Protocolo` (número do chamado), `Atribuído para`, `Categoria`, `Serviço`, `Descrição da Solicitação`.

Marcações: no bloco depois do rótulo `Indique o Sistema`, cada `img` com `icon_checked.png` (não `icon_checked_none.png`) marca o nome que vem logo depois → `Sistemas []string`. No bloco depois de `Prioridade`, a marcada vira `Prioridade`: começa com `Urgência` → `urgencia`, `Alta` → `alta`, `Média` → `media`, `Baixa` → `baixa`, `Emergência` → `emergencia`. Nenhuma marcada → vazio.

O `IID` vem da `url` da captura (`iid=<n>`).

Esperado com a amostra (aproximada até a etapa 0; depois, a real anonimizada): `Protocolo="P-90002-15"`, `Area="GXYZ - Gerência Fictícia"`, `Sistemas=["APPAWeb"]`, `Prioridade="alta"`.

---

## 9. Registros e ausência

Para cada captura **sem erro**:
1. Cada linha lida vira `registro` (`chave` = `Numero`, `IID` ou `Tramite`) com `dados` = JSON da struct; atualiza `visto_ultimo` e limpa `ausente_desde`.
2. Se `completa=true` e `divergente=false`: todo `registro` da mesma `fonte, lista, escopo` que não veio ganha `ausente_desde` = agora (se ainda não tinha).
3. Se `completa=false` ou `divergente=true`: nenhuma ausência é marcada.

`chamado_detalhe` não usa ausência; ele só atualiza o item (10.5).

---

## 10. Itens (pacote `internal/conciliador`)

`eu` = `usuario.nome`. Se estiver vazio, as capturas são gravadas e lidas, mas nenhum item de protocolo ou chamado é criado, e o indicador mostra `configure seu nome`.

Toda criação usa `estado='novo'`, `entrou_em` = data de entrada na fonte, `ultimo_movimento` = mesma data. Toda atualização de campo grava evento (`titulo`, `prazo`, e o novo tipo `campo_fonte` com `{"campo":..,"de":..,"para":..}` para os demais).

### 10.1 `minhas_pendencias` → protocolo

- Chave `proto:<Numero>`, `fonte='eprotocolo'`, `tipo='protocolo'`.
- `titulo` = `<NumeroFmt> · <Detalhamento>`; `solicitante` = `Interessado`; `resumo` = `<Assunto> · <Finalidade>` mais ` (<FinalidadeObs>)` se houver; `referencia` = `NumeroFmt`; `prazo` = `Prazo`, só quando o usuário não definiu prazo à mão (10.6); `do_setor=0`.
- `extra` = `{"cod_pendencia","local","finalidade","situacao","dias_no_local"}`.
- Se `Envio` mudou desde a última captura (o protocolo voltou ao local), atualizar `entrou_em`, `ultimo_movimento` e, se o item estava `concluido` ou `descartado`, levar para `triado` com evento.

### 10.2 `assinaturas` → assinatura

- Chave `assin:<Tramite>`, `tipo='assinatura'`.
- `titulo` = `<Documento> · <Detalhamento>` (cortar em 140); `solicitante` = `Solicitante`; `resumo` = `Arquivo: <Arquivo>`; `referencia` = `Documento`; `prazo` = `Prazo`.

### 10.3 `protocolos_local`

| Linha | O que acontece |
|---|---|
| `AtribuidoPara` = eu | upsert do item `proto:<Numero>` (mesmo de 10.1); preenche `extra.local` com o local do escopo |
| `Situacao=nao_analisado` e `AtribuidoPara` vazio | upsert do item `proto:<Numero>` com `do_setor=1` |
| `analisado_sem_pendencia` e sem dono | só `registro` (vai para a Faxina, seção 11) |
| pendência com outra pessoa | só `registro` |
| `sit=O` (Arquivo Corrente) | só `registro` (Faxina) |

Se um item `do_setor=1` aparece depois com dono = eu: `do_setor=0`. Com dono = outra pessoa: marca `saiu_da_fonte`.

### 10.4 `chamados` → chamado

| Linha | O que acontece |
|---|---|
| `AtribuidoA` = eu | upsert `wf:<IID>`, `do_setor=0` |
| `FilaDoSetor=true` | upsert `wf:<IID>`, `do_setor=1` |
| outra pessoa | só `registro`; se havia item, marca `saiu_da_fonte` |

`tipo='chamado'`, `titulo` = `<Numero> · <Categoria>` até chegar o detalhe; `referencia` = `Numero`; `entrou_em` = `Data`. `extra` = `{"iid","processo","categoria","atividade","prioridade_icone"}`.

### 10.5 `chamado_detalhe`

Atualiza o item `wf:<IID>` (se não existe, só grava a captura):
- `titulo` = `<Numero> · <Descrição>` (cortar em 140); `solicitante` = `<Solicitante> (<Área>)`; `resumo` = `Descrição` inteira (até 2 000).
- `extra` ganha `area`, `email`, `telefone`, `sistemas`, `prioridade`, `servico`, `detalhe_em`.
- **Prazo do chamado:** se o usuário não definiu prazo à mão, `prazo = dados.SomarDiasUteis(data da abertura, sla.<prioridade>, feriados)` e `extra.prazo_origem = "sla:<prioridade>"`. Sem prioridade marcada: não mexe no prazo.

### 10.6 Prazo à mão

Quando o usuário muda o prazo pela tela, gravar `extra.prazo_manual = true`. A partir daí as fontes não mexem mais no prazo desse item. Limpar o prazo pela tela também conta como manual.

### 10.7 Saiu da lista

Para captura completa e não divergente de `minhas_pendencias`, `assinaturas` e `chamados`: item aberto da mesma fonte e lista cuja chave não veio → `saiu_da_fonte` = agora e evento `saiu_da_fonte`. Um protocolo só sai se também não estiver presente com dono = eu na última captura completa de `protocolos_local` daquele local.

Se a chave volta: `saiu_da_fonte = NULL` e evento `voltou_a_fonte`.

**Nunca** mudar o estado por causa disso. Na tela:
- a linha mostra o selo `saiu da lista em dd/mm` e o botão **Concluir**;
- o Hoje ganha o contador `saíram da lista` com link para `/triagem?aba=sairam`;
- a aba nova `sairam` da triagem lista os itens abertos com `saiu_da_fonte` preenchido, com ação em lote "Concluir".

---

## 11. Faxina (pacote `internal/faxina`, rota `GET /faxina`)

Menu ganha **Faxina** entre Triagem e Projetos. A tela mostra cartões de lote, cada um com: título, contagem, idade do mais antigo, lista recolhível (número, assunto, enviado) e o botão **Copiar números** (um por linha, para colar no "Arquivar em Lote" ou "Encaminhar" do eProtocolo).

| Lote | `id` | Origem |
|---|---|---|
| Arquivar | `arquivar:<local>` | `registro` presentes de `protocolos_local` com `sit=O` e `Motivo` começando com `Aguardando arquivamento`, por local |
| Encaminhar ou arquivar | `encaminhar:<local>` | `registro` presentes de `protocolos_local` com `sit=T`, `analisado_sem_pendencia` e sem dono, por local |
| Chamados antigos | `chamados_antigos` | itens `wf:` abertos, `do_setor=0`, `entrou_em` há mais de `faxina.chamado_dias` |
| E-mails antigos | `emails_antigos` | itens `tipo='email'` em `novo` há mais de `faxina.email_dias`; este lote tem o botão **Descartar todos** (age só no TARS) |

"Presentes" = da última captura completa daquele escopo e sem `ausente_desde`. Cartão sem itens não aparece.

**Pôr no foco:** cria (ou reaproveita, via `faxina_lote`) uma tarefa no projeto **Faxina** (criado na primeira vez, cor âmbar), com título `Arquivar 37 protocolos (APPA/COSIST)` e `pronto_quando` `a lista no eProtocolo chegar a zero`. A cada captura, o título acompanha a contagem. Quando a contagem chega a 0, a tarefa vai para `concluido` com origem `faxina`. O TARS nunca arquiva nem encaminha nada.

O botão Copiar usa `navigator.clipboard.writeText` num `web/static/tars.js` (até 50 linhas; o primeiro JavaScript próprio do projeto). Se falhar, seleciona o texto do bloco.

---

## 12. Tela

- **Indicador de frescor:** três selos, `e-mail`, `eProtocolo`, `Workflow`, com a idade da captura mais recente e as cores de `frescor.*`. O `title` lista cada lista com hora, linhas e `completa`/`parcial`/`divergente`. Captura com erro ou divergente nas últimas 24 h deixa o selo vermelho com `!`.
- **Triagem:** a linha mostra `referencia` como selo antes do título e o selo `setor` quando `do_setor=1`. Filtro novo no topo: `Todos · Meus · Do setor`.
- **Item:** tabela "Na fonte" com os campos de `extra` (rótulos em português), selo `saiu da lista` quando houver, e o link **Abrir no sistema** em nova aba:
  - protocolo: `https://www.eprotocolo.pr.gov.br/spiweb/consultarProtocoloDigital.do?action=pesquisar&numeroProtocolo=<Numero>`
  - chamado: a URL de detalhe de 6.5.
- **Hoje:** contadores ganham `saíram da lista`.

---

## 13. Testes obrigatórios

1. **Leitores:** os resultados esperados de 8.2 a 8.5, campo a campo, com as amostras de `testdata/`. Mais: tabela sem a coluna esperada → erro com o nome da coluna; HTML vazio → erro.
2. **Limpeza:** 5.3.
3. **Rota:** sem token 401; token errado 401; `Origin: https://evil.com` 403; `Origin: chrome-extension://abc` com token certo 200; corpo de 6 MB 413; parte desconhecida 422.
4. **Conciliador:** com banco em memória e as amostras:
   - `usuario.nome="Usuário Teste"`: `inicial_pendencias` cria 4 protocolos e 2 assinaturas; `local_normal_cosist` cria `990100001` (meu) e `990100005` (setor) e não cria `990100002`, `990100003`, `990100004`, `990100006`;
   - capturar de novo `inicial_pendencias` sem a linha `70000001` marca `proto:990012345` como saiu; capturar com ela de volta limpa;
   - captura parcial (`local_normal_gtec_p2de3`) não marca ausência;
   - `inbox` cria 4 chamados, 2 do setor; o detalhe calcula o prazo de `P-90002-15` como 5 dias úteis depois de terça, 06/10/2026, sem contar o próprio dia, pulando o fim de semana e o feriado de 12/10 → `2026-10-14`. `SomarDiasUteis` não conta o dia de início; com `n=0` devolve o próprio dia;
   - prazo definido à mão não é sobrescrito pelo detalhe.
5. **Faxina:** com `local_arquivo_cosist`, o lote `arquivar:APPA/COSIST` tem 2 itens (o terceiro tem outro motivo); pôr no foco cria a tarefa; nova captura sem os dois conclui a tarefa.
6. **Invariantes da extensão** (`internal/invariantes_test.go` ganha):
   - `manifest.json`: `permissions` é exatamente `["storage","alarms"]`; `host_permissions` exatamente as três de 6.2;
   - `conteudo.js` e `servico.js` não contêm `.click(`, `dispatchEvent(`, `.submit(`, `requestSubmit(`, `document.cookie`, `chrome.cookies`, `eval(`, `new Function`;
   - `conteudo.js` não contém `fetch(`; `servico.js` contém `fetch(` exatamente duas vezes, dentro de `enviarAoTars` e `buscarDetalheChamado`;
   - `servico.js` contém literalmente a constante `URL_DETALHE` de 6.5 e o texto `activity_id=974` não aparece em nenhum arquivo `.js` nem `.go` (fora o próprio teste). As amostras em `testdata/` podem conter, porque copiam a página.

---

## 14. Ordem de trabalho

| # | Etapa | Pronta quando |
|---|---|---|
| 0 | Amostra real do detalhe (seção 3) | `detalhe_984.html` anonimizado no lugar do aproximado |
| 1 | Migração 0010, configuração nova, dependência goquery | `go test ./...` passa; tela de configuração mostra as chaves novas |
| 2 | Leitores do eProtocolo e do Workflow (8) | testes 13.1 e 13.2 passam |
| 3 | Rota `/captura`, token no cofre, Configuração → Extensão (5, 7) | testes 13.3 passam; um `curl` com o token e uma amostra grava a captura |
| 4 | Registros, conciliador, saiu da lista (9, 10) | testes 13.4 passam |
| 5 | Extensão (6) | carregada sem compactação no Chrome e no Edge; teste 13.6 passa; no PC do trabalho, abrir as abas do eProtocolo e do Workflow faz os itens aparecerem em Novos |
| 6 | Tela: frescor, selos, filtro, item, aba sairam (12) | o indicador fica verde depois de abrir as páginas; o link "Abrir no sistema" abre o protocolo |
| 7 | Faxina (11) | teste 13.5 passa; o lote de arquivar da COSIST mostra a mesma contagem que o eProtocolo |
| 8 | `docs/instalar.md` (instalar a extensão, gerar e colar o token), README, release | o usuário instala a extensão seguindo só o documento |

## 15. Critério de aceite da v0.2

1. Depois de abrir a tela inicial do eProtocolo e a caixa do Workflow, as suas pendências, assinaturas e chamados aparecem no TARS em até 1 minuto.
2. A contagem do TARS bate com a da tela em cada lista (ou o TARS avisa a divergência).
3. Um chamado aberto ganha o prazo pela prioridade sem você abrir o detalhe à mão.
4. Nenhuma ação acontece nos sistemas: nada recebido, capturado, encaminhado, assinado ou executado.
5. A Faxina mostra os lotes de arquivar e encaminhar de cada local, com os números prontos para copiar.
