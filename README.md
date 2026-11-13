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

Release final: v0.1 (ver Releases no GitHub).

## Estado da v0.2 (em trabalho)

Extensão do navegador, leitura do eProtocolo e do Workflow, tela Faxina e
indicador de frescor por fonte.Pré-requisito: etapa 0 da spec (amostra real
do detalhe do chamado, `docs/spec-v0.2.md` §3) ainda pendente do dono.
Testes: `go vet` limpo, `go test ./...` verde, builds Linux + Windows do
mesmo código. Instalar a extensão: [docs/instalar.md](docs/instalar.md) §8.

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
