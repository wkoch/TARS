// Dúvidas que exigem decisão do dono (W. Koch)
// Registradas durante a implementação da v0.1. O código segue a spec onde ela
// responde; abaixo vai só o que a spec + planta + arquitetura NÃO respondem.
//
// As dúvidas 1 a 11 estão resolvidas (ver git log e docs/spec-v0.1.md);
// os detalhes que o compilador pegaria (antigo item 12) foram validados com
// `go vet`, `go test ./...` e os dois builds no Linux em 2026-11-12.
//
// 1. [RESOLVIDO] IMAP: servidor fixo `expresso.pr.gov.br:993` (TLS implícito).
// 2. [RESOLVIDO] Qualquer remetente com [TARS] vira nota (decisão do dono).
// 3. [RESOLVIDO] Filtros de ignorar começam vazios.
// 4. [RESOLVIDO] `solicitante_peso` começa vazio.
// 5. [RESOLVIDO] Paleta aceita: `#2a55b8`, `#22643e`, `#8f4d08`, `#a3221b`, `#6d28a8`, `#0e7482`.
// 6. [RESOLVIDO] Nome de exibição do tipo nota = "nota".
// 7. [RESOLVIDO] Fuso `America/Sao_Paulo` fixo.
// 8. [RESOLVIDO] Sem `tars.js` na v0.1 (só `htmx.min.js` vendorizado).
// 9. [RESOLVIDO] Teste da porta 7879 ficou para a v0.4 (plano A × plano B).
// 10. [RESOLVIDO] Instalação e backup validados no Windows real.
// 11. [RESOLVIDO] htmx v2.0.8 baixado e vendorizado (sha256 confere).
