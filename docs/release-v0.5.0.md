## O que mudou

- Corrigidos os 11 achados da revisão técnica: reabertura de conversas IMAP e protocolos, conclusão do foco, descarte de tarefas, abertura atômica do dia, registro local da lixeira, agenda dos prompts, custos do benchmark, inspeção completa dos planos e token CSRF ao escolher seis itens.
- Biblioteca: Markdown, texto, HTML, DOCX, CSV e PDF; versões com arquivos anteriores, tags, cores, arquivamento e busca FTS5. O backup inclui os arquivos da biblioteca.
- Perguntas à biblioteca com fontes numeradas, resposta salvável como nota e contexto da biblioteca nos prompts agendados.
- IA: três mensagens recentes com data atual, resumo e prazo com citação literal. Prazos e projetos dependem do aceite do dono. Avaliação de correções por CLI e benchmark por tarefa, com calibração e relatório Markdown.
- Ajustados os testes para Windows: permissão de execução Unix só onde se aplica, amostras esperadas com LF e fechamento do banco antes de limpar arquivos temporários.
- Corrigido o travamento da lista de prompts com contexto de projeto e o estouro horizontal de documentos/tabela de prompts no celular.

## Baixar e atualizar

- Windows amd64: **tars-windows.exe**.
- Linux amd64: **tars-linux**.
- **SHA256SUMS** e arquivos `.sha256`: conferência dos downloads, também exigida pelo atualizador.

Pare o TARS, faça uma cópia da pasta de dados e substitua o executável. As migrações novas `0025`–`0027` e `0040`–`0041` são aplicadas na abertura. Não há banco ou dados de usuário nos arquivos da release.

PDF exige o `pdftotext` do Poppler. Informe o caminho em **Configuração → Biblioteca**, ou cole o texto do PDF. A conversão usa argumentos fixos, sem shell e com timeout de 60 segundos. PDFs digitalizados sem texto entram com aviso; não há OCR.

A restauração completa da biblioteca precisa do banco e da pasta de arquivos do mesmo backup. Instruções em `docs/instalar.md`.

## Validação e limites

Vet, suíte Go e invariantes, race, builds Linux/Windows sem CGO, testes JavaScript e verificação de vulnerabilidades foram executados. A interface foi conferida no Chromium headless nos temas claro/escuro e em desktop/celular. Cobertura Go medida na implementação: 75,9%.

Ainda dependem de aceite no ambiente do dono: Windows/cofre/Poppler reais, amostra saneada do Workflow, painel de outro PC, documentos reais e uso operacional da IA/prompts. Os testes usam dados inventados e transportes falsos; não comprovam a qualidade dos modelos reais.

Detalhes em `docs/implementacao-revisao-2026-11-14.md`. A publicação desta versão final foi solicitada pelo dono; os aceites acima continuam registrados.
