# TARS

Assistente pessoal de trabalho: junta e-mails, chamados, protocolos e tarefas numa fila única, prioriza por regras configuráveis e organiza o dia em 6 compromissos. Ele só lê e sugere; quem age é sempre o usuário.

Binário Go único, SQLite e interface HTMX, rodando no próprio PC (Windows e Linux).

## Documentos

- [AGENTS.md](AGENTS.md): regras que o código nunca pode quebrar.
- [docs/roteiro.md](docs/roteiro.md): o que falta até a versão completa, em que ordem.
- [docs/spec-v0.1.md](docs/spec-v0.1.md) a [docs/spec-v0.5.md](docs/spec-v0.5.md): especificação de cada versão.
- [docs/arquitetura.html](docs/arquitetura.html): contêineres, componentes e decisões.
- [docs/planta-fase1.html](docs/planta-fase1.html): problema, modelo e telas.
- [docs/teste-porta-7879.ps1](docs/teste-porta-7879.ps1): teste da porta do painel na rede interna.

## Estado

v0.1 fechada e validada (etapas 1–9 da spec). Testes: `go vet` limpo,
suíte `go test ./...` verde, builds Linux + Windows do mesmo código,
release testada no Windows real contra o Expresso (leitura sem marcar
lido, 30 dias em Novos/conversas, nota `[TARS]` do celular em ≤5 min).

Release final: v0.2 (ver Releases no GitHub), com a interface "Folhinha".

## Estado da v0.2 (código pronto, faltam 3 ações suas)

O código está pronto (`go vet` limpo, `go test ./...` verde, builds Linux +
Windows, cobertura 80%). A v0.2 só fecha com estas 3 ações, que só você pode
fazer no PC do trabalho. Faça nesta ordem:

### 1. Amostra real do detalhe do chamado (etapa 0, ~10 min)

Sem isso o leitor do detalhe (`Protocolo`, `Área`, `Sistemas`, `Prioridade`)
continua validado contra marcação reconstruída, não a real.

1. No Workflow do Expresso, abra a caixa de chamados e clique num chamado
   pela coluna **Processo** (abre o quadro de detalhe, `activity_id=984`).
2. Clique com o botão direito **dentro do quadro que expandiu** →
   **Inspecionar**. No DevTools, suba até o `<html>` do quadro, clique com o
   botão direito nele → **Copy → Copy element**.
3. Cole o conteúdo em `testdata/local/workflow_detalhe_real.html`
   (pasta ignorada pelo git; pode conter dados reais, nunca é commitada).
4. Me chame: eu gero `testdata/workflow/detalhe_984.html` com a **mesma
   marcação** e todos os valores trocados por inventados (nomes, e-mail,
   telefone, número, área, descrição), sem nenhum `<script>`, apago o
   `detalhe_984_aproximado.html`, e confiro com `grep` que nenhum dado real
   ficou antes do commit.

### 2. Validar no PC do trabalho (~15 min + 1 min de espera)

1. Compile e rode o TARS no PC do trabalho. Em **Configuração → Extensão**,
   preencha **Seu nome nos sistemas** exatamente como aparece em
   "Atribuído Para" (eProtocolo) e "Atribuído a" (Workflow). Clique em
   **Gerar token** e copie o token (aparece uma única vez).
2. No Chrome ou Edge, abra `chrome://extensions` (ou `edge://extensions`),
   ative o **modo do desenvolvedor** e clique em **Carregar sem
   compactação**, escolhendo a pasta `extensao/` deste repositório.
3. Clique no ícone da extensão (ou abra a página de opções), cole o token,
   clique em **Salvar** e depois em **Testar** (deve responder `ok`).
4. Abra a tela inicial do eProtocolo e a caixa do Workflow. Em até 1 minuto:
   - suas pendências, assinaturas e chamados aparecem em **Novos**;
   - o indicador de frescor no topo fica verde (passe o mouse: mostra cada
     lista com hora, linhas e completa/parcial/divergente);
   - a contagem do TARS bate com a da tela em cada lista (ou o TARS avisa
     a divergência);
   - um chamado aberto ganha o prazo pela prioridade sem você abrir o
     detalhe à mão;
   - a **Faxina** mostra os lotes de arquivar e encaminhar de cada local,
     com os números prontos para copiar;
   - **nada muda nos sistemas**: nada recebido, capturado, encaminhado,
     assinado ou executado (confira no eProtocolo/Workflow).

### 3. Release v0.2

Depois do item 2 validado: eu atualizo este README, gero `tars` e `tars.exe`
(`CGO_ENABLED=0`, sem `tars.db` junto) e publico a release v0.2 no GitHub.

Instalar a extensão em detalhe: [docs/instalar.md](docs/instalar.md) §8.

## Testar a release no Windows

1. Baixe o `tars-windows.exe` na release v0.1 (ver Releases no GitHub),
   renomeie para `tars.exe` se quiser e coloque em `C:\TARS\`.
2. Rode `tars.exe --abrir` — abre `http://127.0.0.1:7878`. Na primeira
   execução ele cria a pasta `%APPDATA%\TARS` com `tars.db`, `backups/` e
   `tars.log`.
3. Em **Configuração → E-mail**, preencha **Usuário** (login do Expresso) e
   **Senha** (vai para o Gerenciador de Credenciais do Windows, serviço
   `TARS` — nunca para o banco). Servidor já vem fixo:
   `expresso.pr.gov.br:993`, TLS implícito.
4. Clique **Testar conexão**: deve responder `INBOX: N mensagens`.
   Depois clique **Sincronizar agora** (ou aguarde o ciclo de 5 min).
5. Valide os critérios do teste (§16 da spec):
   - nenhum e-mail aparece como lido no Expresso por causa do TARS;
   - e-mails dos últimos 30 dias aparecem em Novos ou anexados a conversas;
   - nota com `[TARS]` no assunto enviada do celular aparece em Novos em
     até 5 minutos.

Detalhes de instalação, dados, backup e início com o login:
[docs/instalar.md](docs/instalar.md).
