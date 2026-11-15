# Biblioteca por projeto e gestor de arquivos

Decisões confirmadas pelo dono em 14/11/2026. Complementa a v0.5.

- Biblioteca principal e biblioteca de cada projeto têm documentos, pastas e índice separados. Busca, perguntas e prompts com contexto de projeto usam somente os trechos desse projeto. Prompts globais de biblioteca não recebem documentos de projetos. Notas de perguntas e prompts de projeto preservam o vínculo ao projeto.
- Cada projeto pode conectar uma pasta absoluta neste PC. O TARS guarda cópias versionadas dos formatos da v0.5; não segue links simbólicos nem lê fora da raiz. Dados internos do TARS não podem ser usados como origem.
- Não há varredura periódica nem varredura ao abrir a tela. Antes de usar o RAG em perguntas ou prompts do projeto, conferir alterações se a última tentativa tem uma hora ou mais. O botão **Atualizar RAG** força a conferência, inclusive dentro dessa hora. A indexação não chama a IA. Falha não apaga o índice anterior e não permite enviar silenciosamente contexto desatualizado à IA; o usuário pode corrigir e forçar nova tentativa.
- Arquivo removido sai de novas buscas, mantendo suas cópias e versões. Pasta indisponível preserva o índice e apresenta erro. Retorno a conteúdo já importado reaponta para a versão existente. Arquivar uma cópia não desarquiva automaticamente nas varreduras.
- Acesso à origem é autorizado. Criação é uma ação explícita do usuário. Edição, substituição, renomeação e exclusão exigem confirmação expressa para a operação concreta, com caminho e identidade conferidos novamente antes da escrita. IA e indexador nunca escrevem na origem.
- Texto UTF-8 de Markdown, TXT, HTML e CSV pode ser editado diretamente. PDF, DOCX e texto de outra codificação podem ser substituídos por um arquivo do mesmo formato. Nunca gravar o Markdown convertido por cima de um arquivo binário. Preservar a versão original antes de substituir ou apagar.
- Apagar arquivo na origem mantém histórico local. Apagar cópia arquivada no TARS segue a v0.5 e não significa apagar a origem. Pastas externas só são apagadas vazias, com confirmação; renomear exige confirmação e atualiza caminhos das cópias vinculadas.
- Exportação conserva documentos/versionamento, mas desativa o acesso às pastas externas na cópia portátil. Reconectar/ativar no novo PC antes de voltar a conferir a origem. Não copiar outros arquivos da pasta externa no backup.
- UI aprovada: pastas na lateral, arquivos no centro; criar, visualizar, editar e confirmar operações em painéis sobrepostos nativos. Teclado/Escape, foco devolvido, erro sem perder formulário, temas claro/escuro e celular. Ícones Phosphor Duotone locais.
- Moldura: fontes por ícone e estado em cor com texto no hover/foco; Sair por ícone com nome acessível; custo de IA no topo preso, sem aparecer no painel público ou no modo trabalho.
- Triagem: leitura sempre em uma coluna; a sugestão de IA não pode criar coluna implícita. Conteúdo longo não alarga a página.

Validação: isolamento de índice e payload de IA, limite de uma hora e atualização manual, erros de origem, links simbólicos, aprovação e alteração concorrente, versões após escrita/exclusão, backup/restauração, navegador com dados fictícios e quatro comandos do AGENTS.md.
