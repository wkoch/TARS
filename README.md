# TARS

Assistente pessoal de trabalho: junta e-mails, chamados, protocolos e tarefas numa fila única, prioriza por regras configuráveis e organiza o dia em 6 compromissos. Ele só lê e sugere; quem age é sempre o usuário.

Binário Go único, SQLite e interface HTMX, rodando no próprio PC (Windows e Linux).

## Documentos

- [AGENTS.md](AGENTS.md): regras que o código nunca pode quebrar.
- [docs/roteiro.md](docs/roteiro.md): o que falta até a versão completa, em que ordem.
- [docs/spec-v0.1.md](docs/spec-v0.1.md) a [docs/spec-v0.5.md](docs/spec-v0.5.md): especificação de cada versão.
- [docs/spec-biblioteca-projetos.md](docs/spec-biblioteca-projetos.md): bibliotecas isoladas, pasta externa e permissões por operação.
- [docs/arquitetura.html](docs/arquitetura.html): contêineres, componentes e decisões.
- [docs/planta-fase1.html](docs/planta-fase1.html): problema, modelo e telas.
- [docs/teste-porta-7879.ps1](docs/teste-porta-7879.ps1): teste da porta do painel na rede interna.

## Estado

A biblioteca agora organiza pastas e arquivos em painéis, com índice exclusivo de cada projeto. Uma pasta externa é conferida sob demanda antes do RAG, no máximo uma vez por hora, ou por **Atualizar RAG**. Escritas na origem exigem ação do dono e edição/exclusão/renomeação exigem confirmação concreta. Projeto oferece Biblioteca e edição no cabeçalho; tarefa mostra acompanhamento no corpo principal. O custo da IA fica no topo preso.

Extensão **0.2.1** corrige o agendamento sob mutações contínuas do eProtocolo, inclui filtros na identidade da coleta e oferece diagnóstico estrutural sem conteúdo das células ou credenciais. Recarregue a extensão e as páginas já abertas; instruções em [docs/instalar.md](docs/instalar.md).

Implementação da revisão técnica de 14/11: os 11 defeitos foram corrigidos,
com regressões permanentes. A biblioteca v0.5 inclui conversores, versões,
tags, busca FTS5, perguntas com fontes, contexto de prompts e backup dos arquivos.
A IA ganhou prazo com citação e aceite, três mensagens de contexto, avaliação
por CLI e benchmark de datas/planos/correções com calibração do Jev.
Detalhes, evidências e aceites que dependem do ambiente estão em
[docs/implementacao-revisao-2026-11-14.md](docs/implementacao-revisao-2026-11-14.md).


Estabilização após a análise de 14/11/2026: corrigidos cursores IMAP,
aprovação concorrente e expiração de planos, confirmação exata da lixeira,
ordem das capturas, persistência da fila da extensão e tratamento de falhas no
gasto da IA. O mascaramento passou a ser obrigatório. A migração `0011` guarda a
versão aplicada das capturas; a atualização é automática na abertura do banco.

Validação automática: [workflow de Linux e Windows](.github/workflows/verificar.yml).
Node é usado somente para testar a extensão, sem npm ou build de frontend.
Cobertura Go medida após a implementação desta revisão: **75,9%** (novos fluxos incluídos); o worker da extensão tem **90,86% das linhas**
cobertas. Veja [docs/cobertura-testes.md](docs/cobertura-testes.md) para a
medição por pacote, os cenários e os limites. Prompts agora têm prioridade
na fila da IA e pedidos cancelados na espera não disparam requisições.
O relatório [docs/analise-2026-11-14.md](docs/analise-2026-11-14.md) preserva os
achados originais e registra o andamento das correções.


v0.1 fechada e validada (etapas 1–9 da spec). Testes: `go vet` limpo,
suíte `go test ./...` verde, builds Linux + Windows do mesmo código,
release testada no Windows real contra o Expresso (leitura sem marcar
lido, 30 dias em Novos/conversas, nota `[TARS]` do celular em ≤5 min).

Release atual: [v0.6.8](https://github.com/wkoch/TARS/releases/tag/v0.6.8): lixeira proposta com análise do Expresso, atualização da Biblioteca e do backup, limites de upload e correções de acesso e painéis. Veja [as notas da versão](docs/release-v0.6.8.md).

## Validação pendente da v0.2

Extensão, leitores, conciliação e Faxina estão implementados. A validação
completa depende das duas ações abaixo no PC do trabalho. Os testes com dados
inventados não substituem essa validação.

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

1. Compile e rode o TARS no PC do trabalho. Em **Configuração → Geral**,
   preencha **Seu nome** exatamente como aparece em
   "Atribuído Para" (eProtocolo) e "Atribuído a" (Workflow). Em **Configuração → Fontes e extensão**, clique em
   **Gerar novo token** e copie o token (aparece uma única vez).
2. No Chrome ou Edge, abra `chrome://extensions` (ou `edge://extensions`),
   ative o **modo do desenvolvedor** e clique em **Carregar sem
   compactação**, escolhendo a pasta **Extensão** ao lado do executável. O caminho
   completo aparece em **Configuração → Fontes e extensão**. Nas atualizações,
   reinicie o TARS e clique em **Recarregar** na extensão.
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

### Publicação

A release v0.5.0 inclui as correções de estabilidade e a biblioteca. Os aceites
que dependem do PC do trabalho continuam registrados nas notas da release e no
relatório de implementação. Publicar uma release não encerra esses aceites.

Instalar a extensão em detalhe: [docs/instalar.md](docs/instalar.md) §8.

## Acesso, painel da chefe, modo trabalho e atualização

- **Senha.** Na primeira abertura o TARS pede para criar uma senha; daí em
  diante todas as telas exigem login (cookie assinado, 30 dias). Trocar em
  **Configuração → Acesso e painel**. O banco guarda só o hash (PBKDF2).
- **Painel de desempenho.** Página só de leitura, **aberta na rede sem senha**,
  em `http://<nome do PC>:7879` (liga e desliga em Configuração → Acesso e
  painel). Mostra números de projetos, tarefas, atrasos e foco do dia; nunca
  e-mails, solicitantes nem o texto das justificativas.
- **Foco rolante.** A folha aceita até 6 linhas *em aberto* por vez; ao concluir uma, abre vaga para puxar outra da fila. Só se fecha o dia com todas as linhas feitas ou justificadas, e a folha de hoje sempre começa vazia. Fechar deixa a folha só para leitura ("Dia fechado"). Se um dia ficou sem fechar (fim de semana, férias), a folha antiga vem primeiro: a mais velha é fechada antes de abrir a de hoje.
- **Modo trabalho** (`/trabalho`, botão na folha do dia): só as linhas que você
  escolheu para hoje, sem menu, fila nem frescor.
- **Triagem** agora mostra os 25 mais importantes por vez, com filtro por tipo,
  busca e "Mostrar mais".
- **Itens e projetos.** Em qualquer e-mail, chamado ou protocolo (na Triagem e na tela do item) o botão **Projeto** liga o item a um projeto com um clique, ou cria um projeto novo a partir dele. Na Triagem dá para marcar vários e ligar em lote, e filtrar por projeto. A página do projeto lista os itens ligados.
- **IA.** Configuração → IA: chave do OpenRouter no cofre, lista de modelos aprovados, tetos de gasto e teste de conexão. Todo pedido sai mascarado e só por provedores de retenção zero. O custo do dia e do mês fica no topo fixo, e falha de modelo aparece numa faixa até 3 acertos seguidos.
- **Triagem pela IA.** Com a IA ligada e o Jev como modelo da triagem, cada item novo (e-mail, nota, protocolo, assinatura, chamado) recebe, em segundo plano, urgência, próxima providência, projeto sugerido, "parece descartável" e "tem prazo". A urgência entra no score (peso `sinal_ia`); o projeto só vale com o seu aceite (botão Aceitar na linha). Confiança baixa vira "sem opinião". O que você aceita ou corrige fica registrado para medir o acerto. 
- **Pedir ao TARS (plano de ações).** Em IA → Pedir ao TARS você descreve o que quer (ou usa o atalho "Propor projetos" para os itens soltos) e o modelo forte olha seus dados e monta um plano: criar projeto, criar tarefas, ligar itens, mudar prazo ou estado. **Nada muda até você marcar o que aprova**; o texto de cada ação é escrito pelo TARS a partir do que será feito, e cada ação aprovada deixa um evento "ia" no histórico. A IA nunca abre nem fecha o dia, não marca linha feita, não mexe em configuração nem escreve no Expresso. Cada plano custa alguns centavos (o custo aparece nele).
- **Prompts agendados.** Em IA → Prompts agendados: textos seus que rodam numa recorrência (uma vez, todo dia, dias úteis, dias da semana, todo mês, ou cron), com um contexto dos seus dados (a fila, os itens novos, um projeto ou o foco da semana). A resposta vira uma **nota nova** na Triagem. Não rodam no horário de silêncio (rodam quando acabar); execução perdida há mais de 24 h é pulada; nunca acumulam. "Rodar agora" testa na hora.
- **Lixeira proposta.** Em **Triagem → Lixeira proposta**, clique em **Sincronizar e analisar** para conferir os e-mails do Expresso e avaliar até 30 conversas por vez. A tela informa o progresso e quantas ainda aguardam análise. Para mover uma recomendação, marque-a e confirme.
- **Organização do Expresso (desligada por padrão).** Na Triagem, o primeiro item abre com resumo e mensagens. Os botões **Arquivar**, **Apagar** e **Spam** agem após seu clique e abrem o próximo item. Arquivar marca como lido e move para `INBOX/Arquivo Geral`; Apagar move para a Lixeira recuperável; Spam move para `INBOX/Spam`. São conexões próprias, com `MOVE` obrigatório e no máximo 50 mensagens por operação, todas registradas no histórico. A sincronização continua só leitura. Libere em **Configuração → E-mail**; a seleção em lote para a Lixeira mantém uma confirmação curta.
- **Atualização.** A cada 6 horas o TARS consulta a última release no GitHub;
  se houver versão mais nova, baixa, confere o SHA-256 e troca o executável
  (ou só avisa, à sua escolha). Reinicie para usar a nova versão. Ao publicar
  uma release, compile com `-ldflags "-X tars/internal/atualizacao.Versao=vX.Y.Z"`
  e publique os arquivos `tars-linux` e `tars-windows.exe`.

## Testar a release no Windows

1. Baixe o `tars-windows.exe` na release mais recente (ver Releases no GitHub),
   renomeie para `tars.exe` se quiser e coloque em `C:\TARS\`.
2. Rode `tars.exe --abrir` — abre `http://127.0.0.1:7878`. Na primeira
   execução ele cria a pasta `%APPDATA%\TARS` com `tars.db`, `backups/` e
   `tars.log`. A pasta de instalação recebe também `C:\TARS\Extensão`, pronta para carregar no navegador.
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

**Transferência e backup manual:** [como exportar, restaurar e explorar com dados fictícios](docs/backup.md).

Detalhes de instalação, dados, backup e início com o login:
[docs/instalar.md](docs/instalar.md).
