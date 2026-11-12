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
// 1. [RESOLVIDO 2026-11-12] IMAP — Expresso hardcoded no código.
//    `internal/fonte/imap/cliente.go`: `HostExpresso=expresso.pr.gov.br`,
//    `PortaExpresso=993`, TLS implícito (validado contra o real via
//    correio-mcp, 2026-09-12: `account check` connected=true, TLS 1.3,
//    19 pastas, leitura com flags preservadas — ver `docs/acceptance.md`
//    daquele repo; os `README.md`/`imap.md` estão desatualizados).
//    A tela Config só pede usuário + senha (cofre `TARS`/`imap:<usuario>`).
//    Divergência intencional da spec §5.3 (host vazio) e §12.2 (campos
//    host/porta/tls no form): migração `0002_expresso_fixo.sql` fixa bancos
//    antigos; `discar()` ignora `cfg["imap.host/porta/tls"]`.
//    Dono roda o teste real (§16.1–16.2) no PC de trabalho.
//
// 2. [RESOLVIDO 2026-11-12] Qualquer remetente com [TARS] vira nota.
//    Divergência intencional da spec §7.4 (que exigia remetente == notas.remetente),
//    por decisão do dono. `ehNota()` só checa o marcador. A chave
//    `notas.remetente` foi mantida por compatibilidade, só informativa na tela.
//
// 3. Filtros iniciais de ignorar
//    A spec prevê `filtro_ignorar` (campo `de`/`assunto`, "contém") mas não diz
//    valores iniciais. Sugestão minha: começar vazio e você cadastra os
//    automáticos (ex.: remetentes de newsletter) pela tela. OK? Se já tiver
//    lista (ex.: `noreply@`, `mailer-daemon@`), me passe.
//
// 4. [RESOLVIDO 2026-11-12] `solicitante_peso` começa vazio, configura via tela.
//
// 5. [RESOLVIDO 2026-11-12] Paleta aceita: `#2a55b8` (azul, padrão),
//    `#22643e` (verde), `#8f4d08` (âmbar), `#a3221b` (vermelho),
//    `#6d28a8` (roxo), `#0e7482` (teal). Troca por projeto já funciona na
//    tela (select fechado; fora da lista o backend rejeita).
//
// 6. [RESOLVIDO 2026-11-12] Nome de exibição do tipo nota = "nota".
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

