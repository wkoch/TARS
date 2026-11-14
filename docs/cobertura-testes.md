# Cobertura de testes — 14/11/2026

Medição local com testes reais de código, dados inventados, cofre simulado e
transportes falsos. Nenhuma chamada paga ao OpenRouter foi necessária.

## Medição após implementar a revisão técnica

A implementação da revisão acrescentou biblioteca, conversores, avaliação por CLI,
extração/aceite de datas e regressões de domínio. A medição local ficou em cerca de
**75,9%**, com os novos pacotes incluídos. Biblioteca: **62,3%**; conversores:
**78,3%**; IA: **70,6%**; web: **76,1%**. Esses números são do Go por pacote;
fluxos entre pacotes e a validação no Chromium são evidências separadas.

O benchmark local de busca em 500 documentos sintéticos mediu 0,905 ms por consulta.
Detalhes e limites em [implementacao-revisao-2026-11-14.md](implementacao-revisao-2026-11-14.md).

Os números da seção abaixo preservam a rodada anterior à implementação.

## Resultado anterior

**Go: 79,4% das instruções cobertas**, contra 78,3% no começo desta rodada.
A medição usa o mesmo comando e o mesmo critério nas duas execuções.

| Área priorizada | Antes | Depois |
|---|---:|---:|
| Pacote de inicialização (`cmd/tars`) | 38,9% | 81,7% |
| Função que executa ações aprovadas | 49,4% | 81,5% |
| Pacote da IA | 80,5% | 81,2% |
| Pacote web | 78,3% | 79,5% |

A extensão tem uma medição separada: o worker `extensao/servico.js` passou de
**57,53% para 90,86% das linhas**, com **80,00% dos ramos** e **83,33% das funções**.
A suíte JavaScript passou de 4 para **10 testes**. Esses valores não incluem
`conteudo.js`, `opcoes.js`, HTMX, CSS ou templates.

## O que foi exercitado nesta rodada

- Prioridade dos prompts sobre triagem, sem interromper a chamada em andamento;
  texto, decisões e agente compartilham uma só vaga de rede.
- Cancelamento de pedidos na espera, inclusive durante a concessão da vaga,
  sem disparar requisição ou registrar custo.
- Inicialização real do servidor em loopback, tela de login por HTTP,
  preservação do banco e liberação da porta ao encerrar. A abertura do navegador
  e o cofre são simulados; painel, IA e sincronização externa ficam desligados.
- Edição de projeto, prazo e condição de pronto, mudança para aguardando,
  validação de conclusão de projeto e registro de eventos somente após aprovação.
- Falha ao registrar evento ou resultado depois de uma escrita: a ação não é
  repetida por nova aprovação. Descarte com falha reverte toda a transação.
- Fila da extensão sem token, erro HTTP, retorno de captura antiga, leitura do
  detalhe apenas por GET, sessão expirada, identificador adulterado e eventos
  de instalação/recebimento de captura.

Foram acrescentados **11 testes Go** e **6 JavaScript** nesta rodada.

## Por pacote Go

| Pacote | Instruções cobertas |
|---|---:|
| `cmd/tars` | 81,7% |
| `internal/acesso` | 83,1% |
| `internal/agendador` | 81,0% |
| `internal/atualizacao` | 67,7% |
| `internal/captura` | 90,3% |
| `internal/conciliador` | 78,4% |
| `internal/cron` | 95,9% |
| `internal/dados` | 78,4% |
| `internal/faxina` | 80,1% |
| `internal/foco` | 72,2% |
| `internal/fonte/eprotocolo` | 78,6% |
| `internal/fonte/imap` | 72,3% |
| `internal/fonte/workflow` | 85,4% |
| `internal/ia` | 81,2% |
| `internal/itens` | 76,1% |
| `internal/painel` | 93,4% |
| `internal/projetos` | 76,4% |
| `internal/prompts` | 72,8% |
| `internal/segredo` | 68,3% |
| `internal/web` | 79,5% |

## Como reproduzir

```sh
go test ./... -count=1 -coverprofile=cobertura-go.out
go tool cover -func=cobertura-go.out
go tool cover -html=cobertura-go.out -o cobertura-go.html
node --experimental-test-coverage --test extensao/servico_test.cjs
```

Não definir `TARS_OPENROUTER_TEST_KEY` para essa medição: os testes que exigem
chave real são opcionais e não foram executados. A suíte IMAP usa servidor em
memória, sem acessar a conta do usuário.

O relatório HTML local permite escolher cada arquivo e inspecionar os trechos
cobertos ou ainda sem execução. `cobertura-go.out` e `cobertura-go.html` são
artefatos locais ignorados pelo Git. O CI também passa a registrar a cobertura
Go no resumo do job e a cobertura JavaScript nos logs.

## Limites e prioridades seguintes

Cobertura mede instruções executadas, não prova que todas as regras ou condições
foram testadas. O Go padrão instrumenta cada pacote nos seus próprios testes;
um caminho executado como dependência de outro pacote pode não aparecer nessa
porcentagem. Instruções Go e linhas JavaScript são métricas diferentes.

Os menores percentuais ainda estão em atualização (67,7%), cofre (68,3%), foco
(72,2%), IMAP (72,3%) e prompts (72,8%). Priorizar cenários de falha e integração
nessas áreas, sem criar testes que apenas repitam a implementação.

Ainda faltam validação no Windows real, uso do cofre do sistema, navegador,
detalhe real do Workflow, painel em outra máquina e aceite dos prompts no trabalho.
Testes falsos não comprovam qualidade de respostas reais da IA. Esta rodada não
alterou modelos, parâmetros ou limiares medidos anteriormente pelo William.
