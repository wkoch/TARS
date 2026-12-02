# Prioridade direta (02/12/2026)

E-mails dos últimos 5 dias que são **diretos** passam à frente de tudo o que
vem do score: na Entrada (abas Novos e Fila) e na sugestão do Abrir o dia, do
dia mais novo para o mais antigo (hoje, ontem...). No mesmo dia vale o score.

Um e-mail é direto quando não é meu e:

1. o dono está no cabeçalho **Para** (Cc não conta); ou
2. o nome do dono (inteiro ou primeiro nome, palavra inteira, sem acento nem
   caixa) aparece no assunto ou no corpo; ou
3. responde (`In-Reply-To`) a um e-mail da pasta de enviados `imap.enviados`.

O item guarda `direto_dia` (dia local do e-mail direto mais recente da
conversa). A janela é aplicada na consulta (`prioridade.direta_dias`, padrão
5), então não precisa recalcular a cada dia.

Configuração (Configuração, Caixa de e-mail): pasta de enviados e endereços
do dono. Também valem `imap.usuario` (se for endereço), `notas.remetente` e
`usuario.nome`. A pasta de enviados é lida como as demais (somente leitura),
mas seus e-mails ficam `ignorado = 1`, sem item, e ela não entra em
`imap.pastas` (que alimenta a lixeira). Salvar a configuração e sincronizar
enviados novos recalculam `direto_dia`.

Fora do escopo: `preteridos` (hábitos) e a métrica "prioridade certa"
continuam comparando só o score.

Código: `internal/itens/direto.go`, `fila.go` (`ordemDireta`, `ListarDiretos`),
`internal/foco/foco.go` (`Sugestao`), `internal/fonte/imap/sync.go`,
migração `0055_prioridade_direta.sql`.
