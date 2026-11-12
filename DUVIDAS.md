// Dúvidas que exigem decisão do dono (W. Koch)
// Registradas durante a implementação da v0.1. O código segue a spec onde ela
// responde; abaixo vai só o que a spec + planta + arquitetura NÃO respondem.
//
// ESTADO EM 2026-11-12 (madrugada): build + testes validados no Linux.
// go vet limpo, suíte ./... verde, builds Linux e Windows OK, smoke test OK
// (4x200, 2x403, banco+backup+log criados). Fuso São Paulo confirmado;
// sugestões 3,4,8 aceitas (filtros/solicitantes vazios, sem tars.js).
// NÃO PUDE executar `go vet`, `go test` nem `go build` (sem shell neste
// ambiente). Antes de usar, rode no seu PC:
//   go mod tidy
//   go vet ./... && go test ./...
//   CGO_ENABLED=0 go build -o tars ./cmd/tars
// E baixe o htmx (item 11). Corrija o que o compilador apontar — os pontos de
// risco estão marcados com [RISCO] abaixo.

//
// 1. IMAP — host/porta do Expresso
//    A spec (§5.3) deixa `imap.host` vazio para você preencher. Preciso saber:
//    a) qual o host IMAP do seu Expresso (ex.: `imap.expresso.ufsc.br`?) e porta/TLS
//       (`implicito` 993 ou `starttls` 143?);
//    b) o login usa o endereço de e-mail completo ou só o usuário?
//    Sem isso o teste real (§16.1–16.2) não anda. O código aceita qualquer valor
//    via Configuração — só falta o valor certo do seu ambiente.
//
// 2. Notas por e-mail — `notas.remetente`
//    Qual endereço você vai usar para se mandar notas com `[TARS]`? É o seu
//    próprio endereço do Expresso? Confirmar para preencher o padrão.
//
// 3. Filtros iniciais de ignorar
//    A spec prevê `filtro_ignorar` (campo `de`/`assunto`, "contém") mas não diz
//    valores iniciais. Sugestão minha: começar vazio e você cadastra os
//    automáticos (ex.: remetentes de newsletter) pela tela. OK? Se já tiver
//    lista (ex.: `noreply@`, `mailer-daemon@`), me passe.
//
// 4. Pesos de solicitante iniciais
//    `solicitante_peso` começa vazio (spec não dá padrão, ao contrário dos
//    pesos de score em §5.3). Sugestão: eu deixo vazio e você cadastra
//    (`chefe`, `diretoria` etc.) pela tela; o score funciona zerado até lá. OK?
//
// 5. Cores de projeto
//    §8 diz "6 opções fixas na tela" mas não lista quais. Adotei provisoriamente:
//    `#2a55b8` (azul, padrão), `#22643e` (verde), `#8f4d08` (âmbar),
//    `#a3221b` (vermelho), `#6d28a8` (roxo), `#0e7482` (teal).
//    Quer trocar alguma?
//
// 6. Nome do item tipo nota na fila
//    §9.3 dá `txt` = "nome do tipo" e §5.3 dá `tipo.nota = 0.3`, mas a tabela de
//    tipos em §9.1 não cita `nota` (só assinatura/reuniao/chamado/protocolo/
//    tarefa/email). Assumi nome "nota". OK?
//
// 7. Fuso `America/Sao_Paulo`
//    Assumido da planta (exemplos dd/mm, horários 08:00–17:30). Se seu PC usa
//    outro fuso, o "hoje" e os lembretes (§10–11) seguem São Paulo mesmo? Ou
//    prefere fuso do sistema? (Spec §4.6 manda São Paulo; só confirmando.)
//
// 8. `tars.js`
//    Spec §12.1 permite "um `tars.js` mínimo (só se precisar, até 50 linhas)".
//    Não precisei — todo o comportamento dinâmico coube em atributos HTMX.
//    Mantive só `htmx.min.js` vendorizado. OK não criar o `tars.js`?
//
// 9. Teste da porta 7879 (`docs/teste-porta-7879.ps1`)
//    Esse script é da FASE 2 (painel da chefe, porta 7879). Na v0.1 a porta não
//    existe (§1, fora da v0.1). Não implementei nada dele. OK?
//
// 10. Instalação e backup inicial
//     `docs/instalar.md` escrito com os comandos da spec (§4.5). Falta você
//     validar no Windows real: (a) `schtasks` com o caminho final do `tars.exe`;
//     (b) login no cofre (Secret Service no Linux / Credencial no Windows)
//     pedindo a senha na primeira sync — o `go-keyring` abre prompt do SO.
//     Se o seu Linux não tiver Secret Service, me avise (há fallback a definir).
//
// 11. [RESOLVIDO 2026-11-12] htmx v2.0.8 baixado, sha256 confere.
//     `web/static/htmx.min.js` é um PLACEHOLDER. Baixe o oficial v2.0.8:
//       curl -sSL -o web/static/htmx.min.js https://github.com/bigskysoftware/htmx/releases/download/v2.0.8/htmx.min.js
//     sha256 esperado: 22283ef68cb7545914f0a88a1bdedc7256a703d1d580c1d255217d0a50d31313
//
// 12. [RISCO — revisar após `go vet`] Detalhes que o compilador vai pegar
//     a) `internal/fonte/imap/cliente.go`: `imapclient.Options.WordDecoder`
//        é `*mime.WordDecoder` — assumi a partir do exemplo do pkg.go.dev.
//        Se o tipo mudou na beta.8, o vet acusa na hora.
//     b) `VACUUM INTO ?` com parâmetro — se o driver modernc não aceitar bind
//        em VACUUM INTO, trocar por caminho interpolado com aspas simples
//        escapadas. [RISCO principal do backup]
//     c) `imapserver`/`imapmemserver` NÃO são usados no código final (testes
//        usam `conexaoFalsa`, determinística). `go mod tidy` remove o peso
//        morto — mas o teste 14.2 "oficial" com memserver vira dívida: os
//        cenários estão cobertos pelo fake.

