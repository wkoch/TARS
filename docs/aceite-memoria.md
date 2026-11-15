# Aceite da memória e do aprendizado (etapa 8)

A etapa 8 da [spec de memória](spec-memoria-aprendizado.md) é uma semana de uso real. Este guia diz o que fazer antes, durante e depois, e o que ajustar quando um número sair do esperado.

## Antes: medir o Jev com a chave real (5 minutos, centavos)

**Feito em 15/11/2026**: os números e o que foi ajustado estão na etapa 8 da spec. Repita quando trocar a redação de uma pergunta ao Jev ou um modelo. Com uma chave descartável de limite baixo:

```
TARS_OPENROUTER_TEST_KEY=sk-or-... go test ./internal/ia -run 'RealRoteador|RealBibliotecaTrechos|RealTriagemCompleta' -v
```

- **`TestRealRoteador`** falha só se o roteador **desviar errado**: responder com uma lista o que pedia raciocínio, ou guardar como nota um lembrete. Consultas que ele deixa passar só custam o modelo forte e aparecem no log.
- **`TestRealBibliotecaTrechos`** confere se o trecho que responde vem primeiro e se o alheio sai.
- **Se o roteador falhar**, suba os limiares em `internal/ia/roteador.go` (`rotaMin`, `diretaMin`, `consultaMin`) e rode de novo.
- **Se a Biblioteca falhar**, suba `notaTrechoMin` em `internal/ia/biblioteca.go`.

Depois, rode o benchmark do modelo de memória em IA → Memória → Diário. Ele custa até US$ 0,30 e escolhe o modelo mais barato que acerta 80%.

## Durante a semana

- **Use o TARS como sempre.** Não mude os tetos no meio da semana: a medida perde o sentido.
- **Decida as propostas de hábito quando aparecerem.** "Agora não" também é resposta, mas não conta no aceite.
- **Corrija a triagem quando ela errar.** Cada correção vira um `caso`, e é disso que os limiares aprendem.
- **Quando uma resposta direta do assistente não for a que você queria, pergunte de novo logo em seguida.** O Diário conta isso como "refeita".

## Depois: o que olhar no Diário (IA → Memória → Diário)

| Número | Esperado | Se sair disso |
|---|---|---|
| Memória por chamada | até 700 tokens (`memoria.orcamento_tokens`) | Acima: algum teto parcial vazou, é defeito. Muito abaixo de 200 com respostas piores: suba o orçamento. |
| Custo da memória | até US$ 0,15 por dia (`memoria.teto_dia_usd`) | Se bater no teto todo dia, veja em IA → Uso qual chamada pesa. Antes de subir o teto, troque o modelo de memória pelo benchmark. |
| Hábitos aceitos | a maioria das propostas | Muitas recusas: o limiar de cada sinal já sobe sozinho. Se continuar baixo, anote quais sinais erram (destino, prioridade ou projeto). |
| Planos aprovados | a maioria | Muitas recusas: veja se o bloco de memória está trazendo lembranças velhas; esqueça-as na aba Lembranças. |
| Triagem certa | igual ou melhor que antes do perfil | Pior: o perfil está enviesando. Veja as lembranças quentes globais; uma delas pode estar errada. |
| Prioridade certa | subir semana a semana | Parado: os hábitos de prioridade ainda não juntaram evidência (precisam de 9 de 9 ou 12 de 13). |
| Respostas diretas certas | quase todas | Muitas refeitas: suba os limiares do roteador (ver acima). |

**Também na semana:**
- **Lembranças.** Releia as quentes. Esqueça as erradas e corrija as imprecisas: isso ensina mais que qualquer ajuste.
- **Fichas de projeto.** Abra as dos projetos ativos. Se uma versão nova piorou, use "Voltar a esta".
- **Limiares do Jev.** O Diário lista o que mudou. Os ajustes são de no máximo 0,1 por semana. Ainda não há tela para voltar um valor: se um deles parecer errado, anote. As chaves são `ia.projeto_cabe_min` e `ia.descartavel_min`, na tabela `config`.

## Para fechar

Anote os números da primeira semana na seção 13 da spec, na etapa 8, junto com o que foi ajustado. Com isso, o plano de memória está aceito.
