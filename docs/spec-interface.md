# TARS — especificação da interface "Folhinha"

Etapa só de interface: troca o visual de todas as telas pelo desenho aprovado em 2026-11-13. **Não muda nenhuma regra de produto**, nenhuma tabela e nenhuma rota de escrita. Onde esta spec não responder, pare e pergunte.

- Desenho de referência: [`docs/prototipo-interface.html`](prototipo-interface.html). Abra no navegador, navegue pelas telas e use como gabarito visual e de movimento. O JavaScript do protótipo é só para simular o servidor; **não copie o JS**. Copie o CSS (seção 3).
- Sistema visual: `DESIGN.md` na raiz (tokens e componentes).
- Produto: `PRODUCT.md` na raiz.
- Regras fixas: `AGENTS.md`. Todas continuam valendo.

## 1. O que muda e o que não muda

Muda: `web/static/tars.css` (reescrito), `web/static/tars.js` (acrescenta), `web/embed.go` (fontes), `web/templates/*.html` (marcação), `internal/web/*.go` (dados de tela e fragmentos HTMX), testes de `internal/web`.

Não muda: banco, migrações, `internal/itens`, `internal/foco` (exceto o que a seção 6.1 pede: nada), regras de score, rotas existentes (só as respostas HTML), `internal/invariantes_test.go`.

Restrições que pegam este trabalho em cheio:

1. **CSP continua igual**: `default-src 'self'; style-src 'self'; script-src 'self'`. Logo: nenhum atributo `style="..."`, nenhum `<style>`, nenhum `<script>` inline, nenhum `onclick=`. O protótipo usa `style=` em alguns lugares; no produto vira classe. O `onclick="copiarNumeros(...)"` da Faxina vira `data-copiar="nums-{{.ID}}"` com um ouvinte em `tars.js`.
2. **Sem CDN**: as fontes vão embutidas no binário (seção 2).
3. **`tars.js` até 80 linhas** (antes 50). O limite subiu só para o espelho da folha na tela Abrir (seção 6.2) e a troca do `onclick`.
4. Conteúdo de e-mail continua escapado e em `<pre class="corpo">`.

## 2. Fontes

Atkinson Hyperlegible Next (interface) e Atkinson Hyperlegible Mono (números de protocolo, refs de chamado). Licença SIL OFL 1.1.

1. Baixe do repositório oficial `github.com/google/fonts`, pastas `ofl/atkinsonhyperlegiblenext` e `ofl/atkinsonhyperlegiblemono`, os arquivos variáveis:
   - `AtkinsonHyperlegibleNext[wght].ttf` → salvar como `web/static/atkinson-next.ttf`
   - `AtkinsonHyperlegibleMono[wght].ttf` → salvar como `web/static/atkinson-mono.ttf`
   - o `OFL.txt` de cada pasta → `web/static/OFL-atkinson-next.txt` e `web/static/OFL-atkinson-mono.txt`
   Nomes planos, sem subpasta: `servirEstatico` recusa `/` no nome.
2. `web/embed.go`: acrescentar os quatro arquivos à diretiva `//go:embed` de `Static`.
3. `servirEstatico` (`internal/web/web.go`): `.ttf` → `Content-Type: font/ttf`; `.txt` → `text/plain; charset=utf-8`.
4. No topo de `tars.css`:
   ```css
   @font-face{font-family:"Atkinson Hyperlegible Next";src:url("/static/atkinson-next.ttf") format("truetype");font-weight:200 800;font-display:swap}
   @font-face{font-family:"Atkinson Hyperlegible Mono";src:url("/static/atkinson-mono.ttf") format("truetype");font-weight:200 800;font-display:swap}
   ```
Se os arquivos não puderem ser baixados, pare e avise. Não troque por outra fonte.

## 3. CSS

Reescreva `web/static/tars.css` copiando do `<style>` do protótipo, nesta ordem, os blocos marcados com `/* ===== ... ===== */`: Tokens, Base, Barra superior, Página, Botões, A folha, Pilha, Fila, Triagem, Item, Fechamento, Abrir, View transitions, Responsivo, Movimento reduzido. **Não copie**: `.tema`, `.prot`, `.tela`/`.tela.ativa` (o produto não troca de tela por JS).

Depois aplique estas diferenças em relação ao protótipo:

| No protótipo | No produto |
|---|---|
| `style="view-transition-name:it-N"` gerado por JS | Remova. Use `.slot,.fila-item{view-transition-name:match-element}` (Chrome/Edge 137+; nos outros, sem voo) |
| `.destacando` com `@keyframes destacar` disparado por JS | Transição entre documentos, seção 7.2 |
| `.slot .acoes` só no hover | Igual (mantém `@media (hover:none)`) |
| `.item.saindo` | `.item.htmx-swapping` (classe que o HTMX põe durante `swap:200ms`) |
| `.abas .n.tique` via JS | `.abas .n` com `animation:tique` sempre que o fragmento é trocado (o elemento é novo, então anima) |
| `style="font-size:var(--fs-4)"` nos `h1` de Abrir e Fechamento | classe `.h-tela` com `font-size:var(--fs-4)` |
| `style="width:100%"` no input Pronto quando | classe `.largo{width:100%}` |
| `style="display:flex;gap:.5rem;flex-wrap:wrap"` nas ações do item | classe `.acoes-item` com essas regras |
| `style="max-width:36rem;margin:3rem auto"` | não existe no produto |

Acrescente ao fim:
```css
@view-transition{navigation:auto}
.frescor .aviso{color:#f0c27a}.frescor .aviso i{background:#f0c27a}
.frescor .erro{color:#ff8a80}.frescor .erro i{background:#ff8a80}
.frescor .sem{color:var(--barra-2);font-style:italic}
details.nao-feito > summary{list-style:none}
details.nao-feito > summary::-webkit-details-marker{display:none}
details.nao-feito::details-content{block-size:0;overflow:hidden;transition:block-size var(--t-medio) var(--sair),content-visibility var(--t-medio) allow-discrete}
details.nao-feito[open]::details-content{block-size:auto}
:root{interpolate-size:allow-keywords}
```
E troque o seletor `.frescor .velha` do protótipo por `.frescor .aviso` (o bloco acima já cobre).

## 4. Moldura comum: barra superior

Hoje cada template repete `<head>`, `<header class="topo">` e a navegação. Crie `web/templates/_moldura.html` com dois blocos:

```html
{{define "inicio"}}<!DOCTYPE html>
<html lang="pt-BR">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Titulo}} · TARS</title>
<link rel="preload" href="/static/atkinson-next.ttf" as="font" type="font/ttf" crossorigin>
<link rel="stylesheet" href="/static/tars.css">
<script src="/static/htmx.min.js"></script>
<script src="/static/tars.js" defer></script>
</head>
<body hx-headers='{"X-CSRF-Token":"{{.CSRF}}"}'>
<header class="topo"><div class="topo-in">
<span class="marca">TARS</span>
<nav class="nav" aria-label="Principal">
<a href="/" {{if eq .Nav "hoje"}}aria-current="page"{{end}}>Hoje</a>
<a href="/triagem" {{if eq .Nav "triagem"}}aria-current="page"{{end}}>Triagem{{if .NovosNav}}<span class="n">{{.NovosNav}}</span>{{end}}</a>
<a href="/faxina" {{if eq .Nav "faxina"}}aria-current="page"{{end}}>Faxina</a>
<a href="/projetos" {{if eq .Nav "projetos"}}aria-current="page"{{end}}>Projetos</a>
<a href="/config" {{if eq .Nav "config"}}aria-current="page"{{end}}>Configuração</a>
</nav>
<a class="frescor" href="/frescor" title="{{.FrescorDetalhe}}">
{{range .Frescor}}<span class="{{.Estado}}"><i></i>{{.Rotulo}} <span class="det">{{if .Idade}}<span class="ha">há </span>{{.Idade}}{{end}}{{.Sufixo}}</span></span>{{end}}
</a>
</div></header>
<main>{{end}}

{{define "fim"}}</main>
</body>
</html>{{end}}
```

Cada página passa a começar com `{{template "inicio" .}}` e terminar com `{{template "fim" .}}`. `layout.html` (o redirecionamento) fica como está.

Em `render` (`internal/web/web.go`), acrescente ao mapa:
- `"Nav"`: derivado do nome da página: `hoje.html`, `abrir.html`, `fechamento.html` → `hoje`; `triagem.html`, `item.html` → `triagem`; `faxina.html` → `faxina`; `projetos.html`, `projeto.html` → `projetos`; `config.html` → `config`.
- `"NovosNav"`: `novos` de `itens.Novo(s.db).ContarAbas()`; 0 não mostra.
- `"Frescor"`: `s.selosFrescor()`.

`.frescor` vira link para `/frescor` (rota que já existe). Mantenha `title` com o detalhe.

### 4.1 Frescor estruturado

Em `internal/web/web.go`:

```go
type SeloFrescor struct {
    Rotulo string // "e-mail", "eProtocolo", "Workflow"
    Idade  string // "4 min", "3 h"; vazio quando sem captura
    Sufixo string // " (parcial)", " (divergente)", " (!)" ou "sem captura"
    Estado string // "ok" | "aviso" | "erro" | "sem"
}
func (s *Servidor) selosFrescor() []SeloFrescor
```

Mesma lógica de `frescor()`: verde → `ok`, âmbar → `aviso`, vermelho e vermelho! → `erro`, sem captura → `sem` com `Sufixo: "sem captura"`. Os sufixos `(parcial)`, `(divergente)` e `(!)` vão em `Sufixo`. Reescreva `frescor()` em cima de `selosFrescor()` para os testes atuais seguirem valendo (o texto pode perder o `[cor]` se nenhum teste depender dele; se depender, mantenha).

## 5. A folha (componente)

Arquivo novo `web/templates/_folha.html`, `{{define "folha"}}`. É a mesma folha do protótipo, recebendo um `.Folha` e um `.Modo` (`"hoje"`, `"abrir"`, `"fech"`).

```html
<article class="folha{{if .Folha.Vermelha}} vermelha{{end}}" id="folha" aria-label="Folha do dia {{.Folha.Numero}}">
<div class="picote">{{.Folha.MesAno}}</div>
<header class="cab"><span class="num">{{.Folha.Numero}}</span><span class="semana">{{.Folha.Semana}}</span>{{if .Folha.Nota}}<span class="nota-dia">{{.Folha.Nota}}</span>{{end}}</header>
<ol class="linhas">
 ... uma <li class="slot"> por escolha, depois <li class="slot vazia"> até completar 6 ...
</ol>
<footer class="pe"> ... conforme o modo ... </footer>
</article>
```

Dados, em `internal/web/folha.go` (novo):

```go
type Folha struct {
    Numero   string // "13" (sem zero à esquerda)
    Semana   string // "sexta-feira"
    MesAno   string // "Novembro de 2026" (vai na faixa preta do picote)
    Nota     string // ver abaixo; vazio quando não há
    Vermelha bool   // sábado, domingo ou feriado cadastrado
}
func montarFolha(db *sql.DB, data string) Folha       // data "2006-01-02"

type LinhaFolha struct {
    EscolhaID    int64
    ItemID       int64
    Titulo       string
    Tipo         string
    Referencia   string
    Prazo        string // já formatado "dd/mm" ou "vence hoje" ou "venceu dd/mm"
    PrazoClasse  string // "hoje" | "vencido" | "perto" (até 2 dias úteis) | ""
    ProntoQuando string
    Feito        bool   // Resultado == "feito"
    Resultado    string
}
func linhasFolha(db *sql.DB, escolhas []foco.Escolha) []LinhaFolha
func vazias(n int) []struct{}                           // 6 - len(linhas), para o range
```

- Dia da semana minúsculo ("sexta-feira"), mês com maiúscula em `MesAno`; nomes por tabela fixa no código (não depende de locale do sistema).
- `Nota`: o primeiro feriado cadastrado nos 7 dias corridos depois de `data`, no formato `Domingo, 15: Proclamação da República` (dia da semana com maiúscula). Sem feriado nesse intervalo, `Nota` vazio. Use uma consulta `SELECT data, nome FROM feriado WHERE data > ? AND data <= ? ORDER BY data LIMIT 1`. O número do dia vai num `<b>` dentro da nota: monte `Nota` como dois campos (`NotaAntes`, `NotaDia`, `NotaDepois`) para o template escapar cada parte; **nunca** `template.HTML`.
- `PrazoClasse` usa `dados.SomarDiasUteis` e `dados.CarregarFeriados`. Prazo vazio → classe vazia.
- `linhasFolha` busca cada item com `itens.Novo(db).Obter(e.ItemID)` (no máximo 6 consultas).

Linha preenchida, modo `hoje`:
```html
<li class="slot{{if .Feito}} feito{{end}}" id="escolha-{{.EscolhaID}}">
<button class="marcar" type="button" aria-pressed="{{.Feito}}" {{if .Feito}}disabled{{end}}
  aria-label="{{if .Feito}}Feito{{else}}Marcar como feito{{end}}: {{.Titulo}}"
  hx-post="/escolha/{{.EscolhaID}}/feito" hx-target="#folha" hx-swap="outerHTML transition:true">
  <svg class="ic"><use href="/static/icones.svg#check"/></svg></button>
<span class="t"><a href="/item/{{.ItemID}}"><span class="txt">{{.Titulo}}</span></a></span>
<div class="meta"><span class="tipo">{{.Tipo}}</span>{{if .Referencia}}<span class="ref">{{.Referencia}}</span>{{end}}{{if .Prazo}}<span class="prazo {{.PrazoClasse}}">{{.Prazo}}</span>{{end}}</div>
{{if and .ProntoQuando (not .Feito)}}<div class="meta">Pronto quando: {{.ProntoQuando}}</div>{{end}}
{{if not .Feito}}<div class="acoes"><a class="btn peq leve" href="/?trocar={{.EscolhaID}}#fila" aria-label="Trocar por urgente: {{.Titulo}}"><svg class="ic"><use href="/static/icones.svg#troca"/></svg><span class="rot">Trocar por urgente</span></a></div>{{end}}
</li>
```
Linha vazia: `<li class="slot vazia"><span class="marcar" aria-hidden="true"></span><span class="t">Linha livre — puxe da fila</span></li>` (no modo `abrir`, só `Linha livre`).

Rodapé por modo:
- `hoje`, dia aberto: `<span class="conta"><b>{{feitos}}</b> de {{total}} feitos</span><a class="btn" href="/fechamento">Fechar o dia</a>`
- `abrir`: `<span class="conta"><b data-conta>0</b> de 6 linhas</span><button class="btn tinta" type="submit" form="f-abrir">Abrir o dia</button>`
- `fech`: `<span class="conta"><b>{{feitos}}</b> de {{total}} feitos</span>`

### 5.1 Ícones

Arquivo novo `web/static/icones.svg` com os `<symbol>` do protótipo (`check`, `volta`, `fora`, `mais`, `troca`; ids sem o prefixo `i-`), acrescentado ao `//go:embed` e servido com `image/svg+xml`. Referência: `<svg class="ic"><use href="/static/icones.svg#check"/></svg>`. Nada de emoji ou caractere Unicode como ícone.

## 6. Telas

### 6.1 Hoje (`hoje.html`, handler `hoje`)

Estrutura (igual ao protótipo):
```html
{{template "inicio" .}}
<h1 class="sr">Hoje</h1>
<div class="dia">
 <div class="bloco"><div class="pilha">{{template "folha" .}}</div></div>
 <div class="fila-wrap{{if .Troca}} trocando{{end}}" id="fila">
  {{if .Troca}}<div class="aviso-troca" role="status"><span>Escolha na fila o item que entra no lugar de <b>{{.TrocaTitulo}}</b>.</span><a class="btn peq leve" href="/">Cancelar</a></div>{{end}}
  <div class="cabeca"><div><h2>Fila</h2><p>Ordem por score. O ponto mostra o peso; o porquê vem embaixo.</p></div><a class="btn peq leve" href="/triagem?aba=fila">Triagem completa</a></div>
  <nav class="abas" aria-label="Abas da triagem"><a href="/triagem?aba=novos">Novos<span class="n">{{.Novos}}</span></a><a href="/triagem?aba=fila" aria-current="page">Fila<span class="n">{{.Fila}}</span></a><a href="/triagem?aba=aguardando">Aguardando<span class="n">{{.Aguardando}}</span></a><a href="/triagem?aba=encalhados">Encalhados<span class="n">{{.Encalhados}}</span></a></nav>
  <ul class="lista" id="fila-hoje"> ... linhas da fila ... </ul>
 </div>
</div>
{{if .AvisoAbrir}}...{{end}}{{if .AvisoFechar}}...{{end}}
{{template "fim" .}}
```

Dados novos no handler:
- `Folha`: `montarFolha(s.db, hoje)`; `Modo`: `"hoje"`; `Linhas`: `linhasFolha(...)`; `Vazias`.
- `Fila`: `itens.Novo(s.db).ListarAba("fila")`, sem os itens que já estão nas escolhas do dia, no máximo 8. Para cada um: `Magnitude` (ver 6.6), `PorqueTexto` (6.6), `PrazoTexto`/`PrazoClasse` como na folha.
- `Livre`: `len(escolhas) < 6`.
- `Troca` (int64) e `TrocaTitulo`: lidos de `?trocar=` só se o id for uma escolha do dia ainda sem resultado; senão ignorar.
- Os avisos `AvisoAbrir`/`AvisoFechar` viram uma linha `.cartao` acima da `.dia`, com texto completo: "Já passou da hora de abrir o dia." / "Já passou da hora de fechar o dia." e o botão correspondente.

Linha da fila na Hoje:
```html
<li class="item"><div class="in"><div class="linha fila-item">
<span class="mag m{{.Magnitude}}" title="score {{score .Score}}"></span>
<span class="t"><a href="/item/{{.ID}}">{{.Titulo}}</a></span>
<div class="sob"><span class="tipo">{{.Tipo}}</span>{{if .Referencia}}<span class="ref">{{.Referencia}}</span>{{end}}{{if .Solicitante}}<span>{{.Solicitante}}</span>{{end}}{{if .PrazoTexto}}<span class="prazo {{.PrazoClasse}}">{{.PrazoTexto}}</span>{{end}}</div>
<div class="porque">{{.PorqueTexto}}</div>
<div class="lado"><span class="score">{{score .Score}}</span>
{{if $.Troca}}
 <form hx-post="/escolha/{{$.Troca}}/trocar" hx-target="body" hx-push-url="/"><input type="hidden" name="item_id" value="{{.ID}}"><button class="btn peq tinta" type="submit">Trocar por este</button></form>
{{else}}
 <form hx-post="/dia/adicionar" hx-target="#folha" hx-swap="outerHTML transition:true"><input type="hidden" name="item_id" value="{{.ID}}"><button class="btn peq" type="submit" {{if not $.Livre}}disabled title="A folha está cheia"{{end}}><svg class="ic"><use href="/static/icones.svg#mais"/></svg>Pôr no dia</button></form>
{{end}}
</div></div></div></li>
```
Fila vazia: `<li class="vazio"><strong>Fila vazia</strong>Tudo o que chegou já está na folha ou resolvido.</li>`.

Respostas HTMX (substituem `fragmentoEscolhas`, que deixa de existir):
- `POST /escolha/{id}/feito` e `POST /dia/adicionar`: respondem o fragmento `{{template "folha" .}}` em modo `hoje` **mais**, em `/dia/adicionar`, a lista da fila atualizada com `hx-swap-oob="outerHTML"` em `<ul class="lista" id="fila-hoje">` (o item sai da fila e o botão "Pôr no dia" desabilita quando a folha enche).
- `POST /escolha/{id}/trocar`: depois de trocar, responde a página Hoje inteira (sem `?trocar`). O formulário usa `hx-target="body"` e `hx-push-url="/"`.
- Monte os dados da Hoje numa função `s.dadosHoje(hoje string, troca int64) (map[string]any, error)` usada pelo handler e pelos fragmentos.

Erros de `rep.Adicionar` (folha cheia, item já no dia) continuam `400` com a mensagem; acrescente em `tars.js` um ouvinte `htmx:responseError` que mostra a mensagem num `<p class="limite" role="alert" id="erro-acao">` no topo de `main` (criado pelo template `inicio`, vazio por padrão).

### 6.2 Abrir o dia (`abrir.html`, handler `abrirTela`)

```html
{{template "inicio" .}}
<div class="dia">
 <div class="bloco"><div class="pilha">{{template "folha" .}}</div></div>
 <form id="f-abrir" action="/dia/abrir" method="post">
  <input type="hidden" name="csrf" value="{{.CSRF}}">
  <div class="cabeca"><div><h1 class="h-tela">Abrir o dia</h1><p>Marque até seis. Eles entram na folha na ordem em que você marcar.</p></div></div>
  <ul class="lista sug">{{range .Sugestao}}{{/* em ordem de score decrescente */}}
   <li class="item"><label class="linha">
    <input type="checkbox" name="id" value="{{.ID}}" data-titulo="{{.Titulo}}" data-tipo="{{.Tipo}}">
    <span class="mag m{{.Magnitude}}"></span><span class="t">{{.Titulo}}</span>
    <div class="sob">...</div><div class="porque">{{.PorqueTexto}}</div>
    <div class="lado"><span class="score">{{score .Score}}</span></div>
   </label></li>{{end}}</ul>
  <p class="limite" id="limite" aria-live="polite"></p>
  <h2>Buscar outro</h2>
  ... busca atual, sem mudança de comportamento, com as classes novas ...
 </form>
</div>
{{template "fim" .}}
```
Folha em modo `abrir`, sem linhas preenchidas (6 vazias).

`tars.js` (espelho da folha, ~25 linhas): ao mudar um checkbox dentro de `#f-abrir`:
1. Conta os marcados na ordem em que foram marcados (guarde a ordem num array).
2. Preenche as primeiras N `.slot.vazia` da `#folha` com `<span class="t"><span class="txt">título</span></span><div class="meta"><span class="tipo">tipo</span></div>` (via `textContent`, nunca `innerHTML` com o título), tira a classe `vazia` e põe `chegou`; devolve as demais ao estado vazio.
3. Atualiza `[data-conta]`.
4. Com 6 marcados, desabilita os não marcados e escreve em `#limite`: "A folha tem seis linhas. Desmarque um para trocar." Com menos, reabilita e limpa.
5. Se `document.startViewTransition` existir e o usuário não pediu menos movimento, faça 2 a 3 dentro dele.
O servidor continua recusando mais de 6 (regra atual).

### 6.3 Triagem (`triagem.html`, handler `triagem`)

- Cabeçalho `.cabeca` com `h1` "Triagem" e o parágrafo "Itens novos esperam você dizer que viu. Triar não muda nada na fonte."
- Abas: `<div class="abas" id="abas" role="tablist">` com links (não botões) `<a role="tab" aria-selected="true|false" href="/triagem?aba=...&dono=...">Novos<span class="n">3</span></a>`. Ajuste o CSS de `.abas button` para `.abas a` (mesmas regras, `text-decoration:none`).
- Filtro de dono: `.seg` com três links; o atual tem `aria-current="true"`. Troque no CSS `[aria-pressed="true"]` por `[aria-current="true"]`.
- Resumo à direita: "N itens · ordem por score".
- Lista `.lista` com as linhas no formato da 6.1 (sem selo "novo": a aba já diz), mais: `{{if .DoSetor}}<span class="selo">setor</span>{{end}}`, e na aba Saíram `<span class="selo aviso">saiu da lista em {{.SaiuEm}}</span>`. Na aba Aguardando, `.sob` mostra `AguardandoQuem` e `AguardandoAte` no lugar de solicitante e prazo.
- Botão Triar: `hx-post="/item/{{.ID}}/estado" hx-vals='{"estado":"triado"}' hx-target="closest li" hx-swap="outerHTML swap:200ms"`. A resposta de `/item/{id}/estado` quando a requisição tem `HX-Request` passa a ser: corpo vazio (a linha sai) **mais** `<div class="abas" id="abas" hx-swap-oob="outerHTML">` com as contagens novas. Mesmo esquema para o botão Concluir na aba Saíram.
- "Concluir todos" (aba Saíram) fica acima da lista, `.btn` normal.
- Vazio por aba (texto exato): Novos "Nada novo" / "Tudo o que chegou já foi triado. O próximo e-mail ou captura aparece aqui."; Fila "Fila vazia" / "Nada triado esperando."; Aguardando "Ninguém devendo resposta" / "Itens que você marcar como aguardando aparecem aqui."; Encalhados "Nada encalhado" / "Nenhum item parado além do limite."; Saíram "Nada saiu das fontes" / "Quando um protocolo ou chamado sumir da lista do sistema, ele aparece aqui."
- Gaveta `.gaveta` com dois `.cartao`: Colar nota (`textarea`, botão `tinta` "Guardar nota") e Novo item (`select` + `input`, botão `tinta` "Criar item"). Comportamento atual mantido.

### 6.4 Item (`item.html`, handler `itemDetalhe`)

Siga o protótipo: link `.voltar` para `/triagem`, `.item-cab` com `h1`, linha de tipo/ref/estado/prazo e as ações (`Abrir no sistema` com ícone `fora` quando houver `AbrirSistema`, com `target="_blank" rel="noopener"`). **"Pôr no dia" na tela do item**: formulário `POST /dia/adicionar` com `hx-swap="none"` e, no sucesso, o botão vira "Na folha" desabilitado (resposta HTMX com `HX-Trigger`? Não: responda um fragmento do próprio botão com `hx-target="this" hx-swap="outerHTML"`; acrescente em `diaAdicionar` um parâmetro `origem=item` que, quando presente, responde `<button class="btn" disabled>Na folha</button>`). Mostre o botão só se o item não for uma escolha do dia; se for, mostre `<span class="selo">na folha</span>`.

Grade `.item-grade`: coluna principal com Resumo e E-mails da conversa (`.email`, `pre.corpo`); coluna lateral com:
- **Por que está aqui**: `<dl class="fatores">`, uma `.fator` para cada um de prazo, solicitante, parado, tipo que tenha `Txt`: `<dt>Prazo</dt><dd><meter min="0" max="{{$.MaxPts}}" value="{{.Pts}}"></meter></dd><dd class="pts">+{{pts .Pts}}</dd><small>{{.Txt}}</small>`. `MaxPts` = maior `Pts` entre os quatro, mínimo 1. Total: `.total` com "Score" e o número.
- **Pronto quando**: formulário atual, input com `.largo`, botão "Salvar"; resposta mostra `<span class="confirma mostra">Salvo.</span>` ao lado.
- **Na fonte**: `table.fonte`.
- **Histórico**: `<ol class="hist">` com `<time>` e o texto.

### 6.5 Fechamento (`fechamento.html`, handlers `fechamentoTela`, `fechamentoResolver`, `diaFechar`)

`.dia` com a folha em modo `fech` à esquerda e, à direita, `.cabeca` ("Fechar o dia", "Diga o que ficou e por quê. Só você vê a justificativa; a chefe vê só a categoria.") e um `.cartao` "Como foi" com o resumo e o botão.

Cada linha pendente da folha em modo `fech`:
```html
<li class="slot" id="fech-{{.EscolhaID}}">
<span class="marcar" aria-hidden="true"></span><span class="t"><span class="txt">{{.Titulo}}</span></span><div class="meta">...</div>
<div class="decide">
 <button class="btn peq" hx-post="/fechamento/{{.EscolhaID}}" hx-vals='{"resultado":"feito"}' hx-target="#folha" hx-swap="outerHTML">Feito</button>
</div>
<details class="nao-feito"><summary class="btn peq">Não feito</summary>
 <form class="campos" hx-post="/fechamento/{{.EscolhaID}}" hx-target="#folha" hx-swap="outerHTML">
  <input type="hidden" name="resultado" value="nao_feito">
  <label class="campo">Categoria<select name="categoria_id">...</select></label>
  <label class="campo">Por quê (opcional, só você vê)<input name="justificativa" maxlength="500" placeholder="Ex.: aguardando retorno da rede"></label>
  <div><button class="btn peq tinta" type="submit">Registrar</button></div>
 </form>
</details>
</li>
```
O `summary` e o botão Feito ficam na mesma linha (`.decide` com `display:flex`; coloque o `details` dentro de `.decide` se for mais simples, desde que o formulário abra abaixo dos dois botões). Linha resolvida como feita: `.slot.feito` com o risco. Linha não feita: `.slot.resolvido-nao` com `<span class="resumo-dia">Não feito · {{categoria}}</span>`.

`fechamentoResolver` passa a responder a folha em modo `fech` **mais** o `.cartao` "Como foi" com `hx-swap-oob` (`id="fech-resumo"`), com o texto "N feitos. Falta 1 para decidir na folha ao lado." / "Faltam N ..." / "N feitos, M justificados. Pode fechar." (singular quando for 1: "1 feito", "1 justificado"; vale também para o rodapé da folha) e o botão `Fechar e destacar a folha` desabilitado enquanto faltar alguma.

Botão final: `<form action="/dia/fechar" method="post">` (navegação normal, não HTMX), botão `.btn.tinta` "Fechar e destacar a folha". A animação é a da seção 7.2.

### 6.6 Funções de template e campos calculados

Registre em `template.New(...).Funcs` (em `Novo`, antes do `ParseFS`):
- `score(f float64) string` → uma casa, vírgula decimal: `9,1`.
- `pts(f float64) string` → igual a `score`.

Calcule no Go (não no template):
- `Magnitude int`: score ≥ 8 → 4; ≥ 5 → 3; ≥ 3 → 2; senão 1. Função `magnitude(score float64) int` em `internal/web/folha.go`, usada para fila, triagem e sugestão.
- `PorqueTexto string`: os fatores com `Txt` não vazio, na ordem prazo, solicitante, parado, tipo, no formato `<Txt> +<pts>` separados por ` · `. Ex.: `vence hoje +4 · chefia +3 · 2 dias parado +1,1`.

Use uma struct de visão `linhaFilaVisao` que embute `itens.LinhaFila` e acrescenta `Magnitude`, `PorqueTexto`, `PrazoTexto`, `PrazoClasse`.

### 6.7 Faxina, Projetos, Projeto, Configuração

Só trocar as classes pelos componentes novos, sem mudar comportamento:
- Título: `.cabeca` com `h1` e um parágrafo curto (Faxina: "Lotes para resolver de uma vez no sistema de origem."; Projetos: "Projetos e as próximas tarefas de cada um."; Configuração: sem parágrafo).
- Faxina: cada lote é um `.cartao`; números em `pre.corpo` com a classe `ref`; botões `.btn`; "Descartar todos" é `.btn` normal (o vermelho fica só para prazo e erro). `onclick` vira `data-copiar` (seção 1).
- Projetos: lista `.lista`/`.linha`. A bolinha de cor usa hoje `style=`, que a CSP bloqueia: troque por `<span class="cor cor-{{.Cor}}"></span>` e crie no CSS uma classe para cada valor possível de `Cores` (olhe a lista em `internal/projetos` e copie os valores hex que ela usa). Se `Cor` puder ser um valor livre, pare e pergunte.
- Configuração: cada seção é um `.cartao` com `h2`; campos com `label.campo`; botões de salvar `.btn.tinta`.

### 6.8 Detalhes fixados na revisão do protótipo

- Celular: o botão Tema do protótipo não existe no produto; a barra fica em duas linhas (marca + frescor, depois navegação) e a navegação rola na horizontal com esmaecimento à direita (`mask-image`, já no CSS).
- Toque (`@media (hover:none)`): as linhas não mostram "Trocar por urgente". O rodapé da folha ganha um botão rotulado `Trocar` (`.troca-toque`, link para `/?escolher=1`). Com `?escolher=1`, a folha recebe a classe `escolhendo`, o rodapé mostra "Qual linha sai?" e o link "Cancelar" (para `/`), e cada linha aberta mostra o link rotulado "Trocar este" (mesmo `href` de "Trocar por urgente"). No mouse, o comportamento por linha continua (aparece no hover e no foco). CSS: copiar `.troca-toque` e o `@media (hover:none)` do protótipo.
- Frescor no celular: mantém a idade ("4 min"); só a palavra "há" some (`<span class="ha">há </span>` + `.frescor .ha{display:none}` no `@media (max-width:44rem)`). O template da moldura passa a ser `{{.Rotulo}} <span class="det"><span class="ha">há </span>{{.Idade}}{{.Sufixo}}</span>`: separe em `SeloFrescor` os campos `Idade` ("4 min") e `Sufixo` (" (parcial)" etc.) no lugar de `Texto`; "sem captura" vai em `Sufixo` com `Idade` vazia.
- Fila da Hoje: depois das 8 linhas, se houver mais itens na aba Fila, uma linha `<li class="mais"><a href="/triagem?aba=fila">Mais N na fila</a><span class="mudo">mostrando os 8 de maior score</span></li>`, com N = contagem da aba Fila menos as linhas mostradas e menos as que já estão na folha.
- `select` com a seta desenhada pelo CSS (`appearance:none`); `textarea` cresce com o conteúdo (`field-sizing:content`) até 16rem.

## 7. Movimento

Durações e curvas são os tokens `--t-rapido` (120 ms), `--t-medio` (200 ms), `--t-lento` (360 ms), `--t-destacar` (640 ms), `--sair`, `--mover`. Nada anima em loop, nada anima ao carregar a página (exceto o fade de 200 ms da troca de folha). Com `prefers-reduced-motion: reduce` tudo vira instantâneo (o bloco CSS já faz isso).

| Momento | O que acontece | Como |
|---|---|---|
| Feito | a bolinha enche, o check se desenha, o título ganha um risco à tinta da esquerda para a direita (todas as linhas do título) | CSS `.feito .marcar svg`, `.feito .txt` |
| Pôr no dia / Trocar | o item sai da fila e voa até a linha livre da folha | `hx-swap="... transition:true"` + `view-transition-name:match-element` |
| Triar / Concluir | a linha encolhe e some; a contagem da aba entra de cima | `swap:200ms` + `.item.htmx-swapping`; `.abas .n` com `tique` |
| Abrir o dia | cada item marcado entra na linha livre da folha | `tars.js` + `.slot.chegou` |
| Não feito | o formulário abre abaixo da linha | `details::details-content` |
| Fechar o dia | a folha se destaca no picote e cai; a próxima tela aparece por baixo | 7.2 |
| Botão em espera | o texto some e aparece um giro | `.btn.htmx-request` (troque `.carregando` por `.htmx-request` no CSS) |

### 7.1 Botão em espera
No CSS, `.btn.carregando` vira `.btn.htmx-request, form.htmx-request .btn[type=submit]`.

### 7.2 Destacar a folha (transição entre documentos)
- `@view-transition{navigation:auto}` já está no CSS (seção 3).
- Em `fechamento.html`, a folha recebe a classe `folha-sai`; em `hoje.html` e `abrir.html`, a folha recebe `folha-entra`.
- CSS:
```css
.folha-sai{view-transition-name:folha-sai}
.folha-entra{view-transition-name:folha-entra}
::view-transition-old(folha-sai){transform-origin:12% 0;animation:destacar var(--t-destacar) var(--mover) both}
::view-transition-new(folha-entra){animation:none}
::view-transition-old(root),::view-transition-new(root){animation:none}
```
- O `@keyframes destacar` é o do protótipo.
- A folha que aparece depois é a que `/` já mostra hoje. **Não mude a regra de qual dia aparece.** No protótipo aparece o dia 16 só para ilustrar.
- Em navegador sem suporte, a troca é instantânea. Nada de JS para isso.

## 8. Acessibilidade

- Todo controle alcançável por teclado; foco visível com `--foco` (já no CSS).
- `.marcar` é `<button>` com `aria-label` e `aria-pressed`; nas linhas vazias é `<span aria-hidden="true">`.
- Abas com `role="tab"` e `aria-selected`; navegação com `aria-current="page"`.
- Mensagens que aparecem depois de ação (`#limite`, `#erro-acao`, `.confirma`) com `aria-live="polite"` ou `role="alert"` no erro.
- Contraste: os tokens já passam 4,5:1; não crie cor nova de texto.

## 9. Testes

Acrescente em `internal/web` (dados inventados, como sempre):

1. `TestSemEstiloInline`: lê todos os `web/templates/*.html` e falha se algum contém `style=` ou `onclick=` ou `<script>` com conteúdo.
2. `TestMolduraNav`: renderiza `/`, `/triagem`, `/item/{id}`, `/faxina`, `/projetos`, `/config`, `/fechamento` e confere que exatamente um link da navegação tem `aria-current="page"` e que é o certo.
3. `TestSelosFrescor`: sem captura → `sem`; captura recente → `ok`; acima de `frescor.verde_h` → `aviso`; acima de `frescor.ambar_h` ou divergente → `erro`.
4. `TestMontarFolha`: `2026-11-13` → `Numero "13"`, `Semana "sexta-feira"`, `MesAno "Novembro de 2026"`, nota com o feriado de 15/11 cadastrado na migração; `2026-11-15` → `Vermelha true`; `2026-11-16` → nota com 20/11.
5. `TestMagnitudeEPorque`: limites 2,9/3/4,9/5/7,9/8 e o texto do porquê com vírgula decimal.
6. `TestFragmentoFolha`: `POST /escolha/{id}/feito` com `HX-Request` devolve um `<article class="folha` com a linha `feito`; `POST /dia/adicionar` devolve a folha e um elemento com `hx-swap-oob`.
7. `TestTriarDevolveAbas`: `POST /item/{id}/estado` com `HX-Request` devolve `id="abas"` com `hx-swap-oob` e a contagem nova.
8. `TestEstaticoFontes`: `GET /static/atkinson-next.ttf` → 200 e `font/ttf`; `GET /static/icones.svg` → `image/svg+xml`.

Testes existentes que comparam HTML antigo (por exemplo, procurando `id="escolhas"` ou o texto do frescor com `[verde]`) devem ser atualizados para a marcação nova, sem perder o que verificavam. `internal/invariantes_test.go` não muda.

## 10. Ordem de trabalho

1. Fontes, ícones, `embed.go`, `servirEstatico`, teste 8.
2. `tars.css` novo (seção 3).
3. Moldura (`_moldura.html`), `Nav`, `NovosNav`, frescor estruturado; trocar o cabeçalho de todos os templates; testes 2 e 3.
4. Folha (`_folha.html`, `folha.go`), funções de template; testes 4 e 5.
5. Hoje e fragmentos HTMX; teste 6.
6. Abrir o dia e `tars.js`.
7. Triagem e resposta com abas; teste 7.
8. Item.
9. Fechamento e a transição de destacar.
10. Faxina, Projetos, Configuração; teste 1.
11. Conferência visual: rodar o TARS com dados inventados, abrir cada tela ao lado da mesma tela do protótipo, em 1440 px e 390 px, claro e escuro. Anotar em `DUVIDAS.md` qualquer diferença que não deu para resolver.

Cada etapa só está pronta com os quatro comandos do `AGENTS.md` passando.

## 11. Pronta quando

- Todas as telas usam a moldura, a folha e os componentes, sem `style=` nem script inline.
- As seis animações da tabela da seção 7 funcionam no Chrome ou Edge do PC do trabalho e somem com "reduzir movimento" ligado no sistema.
- Fontes servidas do próprio binário (nenhuma requisição para fora no DevTools → Rede).
- `go vet`, `go test`, os dois builds e `trail check` passando.
