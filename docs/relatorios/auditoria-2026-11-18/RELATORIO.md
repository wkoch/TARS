# Auditoria de qualidade e segurança do TARS

18 de novembro de 2026 · Base `main` em `0f7d4ca` (tag `v0.6.7`), incluindo as alterações locais presentes ao iniciar a revisão.

**Os 18 achados desta rodada têm correções e testes na árvore local.** A continuação tratou os quatro problemas de publicação de binário, isolamento de pastas, exportação e prévias abandonadas. A interrupção de processos e a substituição de um executável em uso foram ensaiadas em Linux. A suíte integral com TCP e a execução nativa em Windows continuam como critérios de aceite de uma versão. A revisão usa dados fictícios.

| Severidade | Corrigidos | Abertos | Total |
| --- | ---: | ---: | ---: |
| Alta | 9 | 0 | 9 |
| Média | 8 | 0 | 8 |
| Baixa | 1 | 0 | 1 |

O backlog identifica a causa, o ponto do código, o impacto, a ação e o teste de aceite de cada ID. O registro de validação contém as execuções, as exclusões locais e os resultados de compatibilidade. [BACKLOG.csv](BACKLOG.csv) · [VALIDACAO.md](VALIDACAO.md)

## Limites e critérios da revisão

Foram consideradas as duas entradas Go (`tars` e `tars-demo`), os pacotes internos, migrações, templates HTMX, JavaScript próprio, extensão, verificações da CI e formatos persistidos. O roteiro e as decisões posteriores do dono orientaram a comparação entre comportamento pretendido e implementação. A inspeção manual concentrou-se nas fronteiras de confiança, nas confirmações do usuário, no dinheiro gasto com IA e nas operações reversíveis somente enquanto o processo está vivo. A execução de testes abrangeu também os pacotes fora desses caminhos.

A severidade considera o efeito para uma instalação pessoal. Perder o acesso ao histórico, expor navegação privada ou perder uma cópia de recuperação justificam gravidade alta mesmo quando o disparo depende de falha local. O backlog distingue observação em execução, evidência de código e cenário ainda dependente de ensaio. As classificações ISO e OWASP identificam o que foi examinado. Uma certificação ou um nível ASVS exigiriam uma avaliação própria.

O backlog de 17/11 já registrava 19 correções locais. A suíte desta rodada incluiu as regressões disponíveis de sessão, IMAP, captura, foco, projetos, exclusão de documentos, planos e memória, além da fila da extensão. Os 18 IDs abaixo contabilizam os problemas desta rodada. O resultado antigo do scanner permanece evidência histórica. [Auditoria de 17/11](../auditoria-2026-11-17/RELATORIO.md)

## Achados corrigidos

| ID | O que podia acontecer | O que o teste agora exige |
| --- | --- | --- |
| A18-01 | Um método de leitura em uma rota pública podia cair na página de erro privada e carregar a lateral de projetos. O tratamento de HEAD também pedia CSRF para ler conteúdo público. | Hoje atende à raiz exata. O erro público usa a resposta mínima do roteador. HEAD pode ler recursos públicos e continua sujeito ao login nos privados. |
| A18-02 | Uma falha ao consultar as credenciais parecia primeiro acesso. O código de cadastro podia substituir uma senha existente se a escrita voltasse a funcionar depois. | A indisponibilidade produz HTTP 503, sem formulário de criação ou sessão. Uma segunda tentativa de primeiro cadastro preserva a senha e a sessão que já existem. |
| A18-03 | A troca de senha avaliava a senha atual mesmo durante o bloqueio de tentativas. | Login e troca respeitam o bloqueio. O teste avança o relógio e comprova que a troca volta a funcionar. |
| A18-04 | Texto livre devolvido pelo provedor podia aparecer no erro guardado em SQLite e na interface. Uma leitura interrompida depois de um JSON completo podia virar sucesso. | O histórico guarda um diagnóstico local com o status HTTP. A incompatibilidade de raciocínio continua tratada, e uma leitura incompleta gera falha. |
| A18-05 | A cópia da saída de PDF podia usar o método de leitura do buffer embutido e ignorar o limite de 50 MiB. | O caminho de cópia usado por um leitor comum aceita exatamente o limite e recusa o byte seguinte, com o conteúdo anterior intacto. |
| A18-06 | Em uma pasta sintética chamada `Trabalho #1`, o SQLite abriu outro arquivo enquanto o `tars.db` solicitado permaneceu vazio. A montagem de URI do painel tinha o mesmo defeito. | Escritor, painel e backup usam o caminho literal. O painel continua somente leitura. Se houver um banco TARS no caminho legado, a abertura informa o conflito antes de modificar o arquivo solicitado. |
| A18-07 | A restauração ignorava o indicador de checkpoint WAL ocupado. Trocar o arquivo principal nessas condições punha alterações confirmadas em risco. | Uma transação de leitura ativa e uma escrita posterior impedem a substituição. A alteração continua legível e a tela recebe a causa do cancelamento. |
| A18-08 | A retenção podia apagar um `.db` manual ou uma pasta inteira cujo nome começasse como os backups automáticos. | A poda reconhece os formatos de data atuais e históricos. Uma cópia com nome escolhido pelo dono e um documento dentro de uma pasta semelhante sobrevivem à retenção mínima. |
| A18-09 | Instalações simultâneas usavam o mesmo temporário. Repetir a instalação podia substituir a reserva pela versão recém-baixada. Uma segunda tag antes de reiniciar também podia apontar para o arquivo errado. | Duas solicitações para a mesma release produzem um download e preservam a reserva original. Uma segunda release usa o destino original. Metadados ausentes deixam de mostrar as notas da tag anterior. |
| A18-10 | Reagendar e registrar a execução do prompt eram operações independentes. Uma falha podia perder uma ocorrência ou permitir repetir uma chamada paga. | O vencimento e o registro da ocorrência são confirmados juntos. Com erro de persistência, o horário permanece e o provedor recebe zero chamadas. Na recuperação, dois ciclos concorrentes geram uma única execução. |
| A18-11 | Uma nota podia aparecer na triagem mesmo quando a execução do prompt continuava pendente. A interface recebia sucesso. | Nota, evento de criação, score e vínculo com a execução são confirmados juntos. Uma falha no último passo deixa a execução em erro e reverte a nota e o evento. |
| A18-12 | Desistir da prévia pela interface deixava o backup descompactado no disco. Uma aba antiga também podia cancelar a restauração agendada depois. | O botão descarta somente a prévia indicada. O ZIP original permanece. Uma confirmação feita em outra aba protege os arquivos e um cancelamento obsoleto retorna conflito. |
| A18-13 | Na paleta de busca, Enter podia ativar uma opção diferente daquela que recebeu Tab. O campo de busca não identificava a seleção atual para a tecnologia assistiva. | As setas atualizam a opção ativa do combobox. Enter respeita o foco e uma busca sem resultados remove a referência. Há uma regressão Node sobre os ouvintes do JavaScript embarcado. |
| A18-14 | Quatro funções Go estavam inalcançáveis mesmo incluindo testes. O JavaScript e o CSS ainda tratavam a antiga confirmação de pedido dentro da paleta. | A análise de alcance nos dois sistemas e a busca nos templates confirmaram as remoções. A suíte continua exercitando o envio de pedidos pelo assistente atual. |

### Compatibilidade com dados existentes

A correção A18-06 exige atenção se uma instalação antiga já usou uma pasta com caracteres reservados em URI. Nessa situação, o arquivo contendo as informações pode estar em outro local. A abertura verifica a presença de um banco TARS na interpretação antiga e informa o caminho quando encontra conflito. A recuperação consiste em preservar o diretório e os arquivos SQLite associados, exportar uma cópia verificada da instalação anterior e restaurá-la em uma pasta nova. A escolha entre dois históricos locais distintos precisa ser feita pelo dono.

O ensaio de atualização partiu de um ZIP criado pelo próprio código da tag `v0.6.7`. Após a restauração, a reexportação preservou as contagens e os hashes dos documentos. O teste passou pelo primeiro cadastro de senha e por onze destinos da interface, incluindo o fechamento encaminhado por Hoje quando há dia pendente.

## Correções da continuação

| ID | Mudança no produto | Evidência |
| --- | --- | --- |
| **A18-15 · Alta** | O atualizador guarda a versão anterior por hard link ou por uma cópia completa. Só então pede ao sistema que substitua o arquivo no caminho do atalho. Uma reserva anterior conflitante interrompe a operação. | No Linux, um processo terminou após preparar o temporário e outro após preparar a reserva. O nome original continuou acessível e a repetição instalou a versão nova. Foi possível abrir a versão nova com a anterior em execução. Uma falha de escrita deixou o executável anterior intacto. |
| **A18-18 · Alta** | O servidor reserva a pasta antes de abrir o banco, ler o diário ou iniciar os serviços. Uma segunda trava protege os comandos de avaliação durante a restauração e os mantém disponíveis depois da abertura. | Dois processos reais disputaram a mesma pasta. O segundo recusou antes de ler um diário de teste. Outra pasta abriu normalmente. Após o término forçado do primeiro processo, a mesma instalação reabriu. A variante HTTP com duas portas está na suíte. |
| **A18-16 · Média** | A exportação grava em um local privado no mesmo volume. Fecha e sincroniza o ZIP, depois publica sem sobrescrita. O TARS identifica o escritor ativo antes de recolher uma gravação interrompida. | Um ZIP pela metade ficou fora da listagem, o temporário foi recusado no download e o arquivo final abriu no leitor ZIP. Na disputa de nome prevaleceu a cópia já existente. Uma interrupção em outro processo deixou um rascunho que a limpeza recolheu. |
| **A18-17 · Média** | A prévia não confirmada acompanha a sessão que fez o upload. A abertura e o ciclo diário recolhem as de sessões revogadas ou vencidas. A confirmação protege os dados até a restauração ou o cancelamento. | Outra aba pôde retomar a prévia válida após a limpeza de abertura. A sessão encerrada perdeu apenas sua prévia não confirmada. O teste também cobriu cópias legadas, extração em curso, diretório alheio, diário de recuperação e ZIP original. |

A escolha de compatibilidade para A18-17 preserva a possibilidade de reabrir a prévia em uma sessão válida após reiniciar o TARS. Para prévias sem vínculo criadas por versões anteriores, a referência é a data local de conclusão do preparo e o prazo de 30 dias já adotado para a sessão. Fechar a aba pode conservar a cópia até a limpeza que segue o fim dessa sessão. O botão **Descartar prévia** libera espaço imediatamente.

O módulo `golang.org/x/sys`, já presente em `go.sum` na versão v0.49.0, passou a ser usado diretamente nas operações de arquivo. A coordenação por pasta exige que os processos participantes usem a versão que conhece a trava. O aceite em Windows inclui substituir um executável em uso no volume de instalação e publicar um ZIP sem sobrescrita. [Renomeação no Go para Windows](https://go.dev/src/internal/syscall/windows/at_windows.go) · [Publicação de arquivo no Windows](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-movefileexw) · [Trava de arquivo no Windows](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-lockfileex)

## Qualidade do produto segundo a ISO/IEC 25010:2023

A edição de 2023 organiza a qualidade do produto em nove características. A matriz aplica essas características ao funcionamento observado e identifica as evidências ainda necessárias. [ISO/IEC 25010:2023](https://www.iso.org/standard/78176.html)

| Característica | Evidência no TARS | Alcance ou lacuna |
| --- | --- | --- |
| Adequação funcional | Reserva de prompts, nota e histórico atômicos, seleção do banco correto, fluxo de exportação e restauração. | Demonstração da versão anterior e testes de domínio com SQLite. Aceite com eProtocolo e Workflow reais continua operacional. |
| Eficiência de desempenho | Limites do conversor e de uploads, busca FTS em 500 documentos, contenção em chamadas pagas. | A busca retornou 30 resultados em 0,80 a 0,89 ms/op nas três medições. Carga prolongada, vários clientes e restauração de 64 GiB permanecem sem medição. |
| Compatibilidade | Pacote de demonstração legado, nomes históricos de snapshot, codificação correta do caminho e contrato GET do painel. | O arquivo portável foi restaurado e reexportado. Uma colisão com banco legado exige recuperação explícita. |
| Capacidade de interação | Ações de descarte e confirmação, tratamento do primeiro acesso e navegação por teclado na paleta. | HTML renderizado, estados HTTP e ouvintes JS foram testados. Leitor de tela, toque e contraste visual precisam de ambiente interativo. |
| Confiabilidade | Rollback em falhas de SQL, checkpoint ocupado, retenção e atualização concorrente. | Queda e coordenação entre processos foram exercitadas em Linux em A18-15 e A18-18. O aceite nativo em Windows está pendente. |
| Segurança da informação | Sessão revogável, cofre do sistema, origens permitidas, cabeçalhos, painel de leitura e diagnóstico de IA. | Invariantes e testes de autorização executados. Scanner atualizado, cofre nativo Windows e comportamento do provedor externo ainda exigem verificação. |
| Manutenibilidade | Análise de alcance nos dois sistemas, eliminação de ramos obsoletos, regressões na CI e nomes de domínio existentes. | O escopo do analisador inclui os comandos do módulo e os testes. Bibliotecas externas e ativos distribuídos de terceiros não foram reescritos. |
| Flexibilidade | Builds sem CGO, pastas com caracteres especiais e preservação de instalações anteriores. | Executável Linux identificado e executável PE gerado. Instalação, reinício e ACL em Windows precisam de execução nativa. |
| Proteção contra danos (*safety*) | Ações da IA passam pela aprovação definida no produto, confirmações de restauração têm identidade e a poda preserva cópias manuais. | A análise cobriu danos operacionais previsíveis ao trabalho do usuário. Segurança física ou de um processo portuário exigiria outro escopo. |

## Segurança, IA e acessibilidade

O OWASP Top 10 organiza os riscos. O ASVS 5.0.0 orienta os controles de autenticação, sessão, autorização, entrada, arquivos, dados, lógica de negócio e tratamento de erro. O mapeamento é por família de controle. [OWASP Top 10:2025](https://top10.owasp.org/2025/) · [OWASP ASVS 5.0.0](https://asvs.owasp.org/)

| OWASP 2025 | Controle e evidência |
| --- | --- |
| A01 · Controle de acesso | Erros públicos, sessão nas rotas privadas e recusas do painel. A18-01 e testes de login e de painel. |
| A02 · Configuração | Loopback da interface pessoal, exceção documentada do painel e modo de leitura no arquivo correto. A18-06. |
| A03 · Cadeia de suprimentos | Hash antes de instalar, estado do atualizador, módulos verificados e compilação sem CGO para Linux e Windows. A18-09 e A18-15. Consulta atual da base de vulnerabilidades pendente. |
| A04 · Criptografia | Testes de senha PBKDF2 com sal, validade e revogação de sessão, segredos no cofre e exclusão de material de acesso no ZIP. O painel aberto na LAN é decisão do dono. |
| A05 · Injeção | Templates com escape, corpo de e-mail como texto, consultas parametrizadas nos fluxos inspecionados, argumentos fixos do conversor e esquema conferido na importação. A18-05 trata o limite de recurso do conversor. |
| A06 · Projeto inseguro | Confirmação vinculada à prévia, limite do PDF, reserva antes de chamar a IA e retenção de cópias manuais. A18-05, 08, 10, 12, 17 e 18. |
| A07 · Autenticação | Primeiro cadastro, bloqueio da troca, ausência de sessão, logout e revogação persistente. A18-01 a 03 e testes anteriores de sessão. |
| A08 · Integridade | Identidade do banco, hashes dos arquivos, checkpoint, retenção, publicação de binários e ZIP. A18-06 a 11 e A18-15/16/18. |
| A09 · Registros | Mensagens locais para erros remotos, histórico de execução coerente e eventos transacionais. A18-04 e A18-11. |
| A10 · Condições excepcionais | Falhas simuladas na gravação e leitura, restauração recusada com banco ocupado e degradação no primeiro acesso. A18-02, 04, 05, 07 e 10 a 12. |

No assistente, os testes verificaram a máscara na última fronteira de saída, a seleção de provedor com retenção zero no pedido, a lista de ferramentas, o escopo dos documentos e a execução única dos planos aprovados. A18-04 trata exposição de informação e tratamento da resposta. A18-10 trata consumo repetido. Os testes usam transportes falsos e não atestam a política efetiva de um provedor nem a resistência semântica a toda instrução presente em documentos. [OWASP Top 10 para LLMs e aplicações de IA generativa, edição 2025](https://genai.owasp.org/llm-top-10/)

Na interface, A18-13 foi avaliado contra operação por teclado e comunicação de nome, função e valor (2.1.1 e 4.1.2). A18-12 verifica prevenção de erro em alterações de dados (3.3.4). O teste de teclado usa o script real com elementos simulados. A fala produzida por NVDA ou Orca e o foco visível em Chromium continuam pendentes. [WCAG 2.2](https://www.w3.org/TR/WCAG22/) · [Padrão de combobox do W3C](https://www.w3.org/WAI/ARIA/apg/patterns/combobox/)

As regras locais de produto foram preservadas, inclusive as exceções de IMAP por clique, a ausência de envio de mensagens, os eventos de acréscimo e o painel sem senha com dados restritos. A validação inclui os testes de invariantes existentes e testes funcionais da conexão de leitura. [Regras do TARS](../../../AGENTS.md) · [Validação e limitações](VALIDACAO.md)
