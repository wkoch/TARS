# Biblioteca por projeto, interface e coleta — 14/11/2026

Decisões de produto: [spec-biblioteca-projetos.md](spec-biblioteca-projetos.md). Instalação e uso: [instalar.md](instalar.md).

## Resultado

Biblioteca principal e projetos têm arquivos e recuperação de trechos separados. O gestor mostra pastas na lateral, arquivos no centro e leitura/edição/criação em dialog nativo. Projeto oferece Biblioteca e Editar no cabeçalho. Tarefa mantém pronto quando, estado e histórico na área principal. Triagem expandida declara uma coluna, inclusive com sugestão de IA; indicadores e custo ficam no topo.

A pasta externa é conferida antes de usar o RAG, no máximo uma vez por hora. Atualizar RAG força a conferência; não há varredura periódica nem varredura ao abrir a biblioteca. Indexar não chama a IA. Escritas são ações do dono; edição, substituição, renomeação e exclusão exigem confirmação vinculada à ação, caminho e identidade atual. Histórico permanece após apagar a origem. A cópia portátil de um backup pausa o acesso às pastas externas.

A extensão 0.2.1 limita a espera por mutações e inclui filtros na identidade da coleta. Lê tooltips antes e depois da inicialização do Bootstrap e copia somente tabela e paginação. Seu diagnóstico local contém estrutura e estado do envio, sem células, URL, filtros ou credenciais. Permissões e destinos de rede não foram ampliados.

## Validação

Passaram `go vet ./...`, `go test ./...`, build Linux com `CGO_ENABLED=0` e build Windows amd64 com `CGO_ENABLED=0`, além de análise de sintaxe JavaScript e 12 testes Node de coleta/fila/diagnóstico. CI inclui os dois arquivos de testes da extensão.

Regressões cobrem isolamento de busca e payload da IA; conferência na demanda, hora e atualização manual; origem indisponível; links simbólicos; aprovação, snapshot antigo e CSRF; escrita multipart, histórico e exclusão; renomeação e exclusão de pasta vazia; backup pausado e instalação original preservada. Invariantes mantêm as regras de rede/IMAP e ampliam a proibição de dados da biblioteca no painel público. A expectativa de versão do manifesto mudou para 0.2.1, mantendo todas as travas de permissões.

Chromium com banco e arquivos fictícios validou desktop 1440/1280 e celular 390: ausência de overflow; custo visível ao rolar; foco, Escape e retorno após recriar o DOM; criar/editar documentos; erros conservando formulário; editar projeto; editar arquivo externo com confirmação; criar/renomear/apagar pasta externa; Atualizar RAG sem IA. Nenhuma instalação ou pasta real do usuário foi alterada.

Reprodução sintética do coletor: com mutações a cada 25 ms, o código antigo enviou zero capturas; o corrigido enviou uma e reconheceu uma troca de local com a mesma tabela. O material real fornecido serviu apenas para conferir a estrutura e não foi salvo em fixtures ou commits. Aceite no navegador autenticado do trabalho continua dependente de recarregar a extensão e a página; não é declarado como realizado.

Revisão Impeccable: vinte capturas válidas, composição correspondente aos contratos; uma correção material de retorno do foco após salvar foi solicitada. O verdict pass marcou essa correção resolvida e `ship`, restrito ao ajuste avaliado. O detector rodou uma vez; hierarquia da página de opções foi corrigida. Avisos sobre tokens anteriores e renderização isolada dos templates Go não motivaram reparo de drift.

Os binários, ZIP da extensão e backup demonstrativo são artefatos locais ignorados em `dist/`, acompanhados de SHA256SUMS. Esta alteração não publica release nem reinicia a instalação em uso.

## Compatibilidade de caminhos no Windows

Antes da publicação do marco design-original, o CI Windows encontrou três diferenças entre o caminho curto 8.3 do diretório temporário e sua forma completa. A origem e os dados internos agora usam a mesma normalização, preservando o bloqueio de indexar os próprios dados. Pausar uma pasta ausente resolve seu ancestral disponível; ativar continua exigindo uma pasta real. A asserção de renomeação compara com a raiz canônica usada na operação. A regressão inclui uma origem ausente acessada pelo alias do ancestral, sem dispensar os testes no Windows.
