// tars.js: utilidades próprias da interface.
// Elimina também snapshots privados deixados por versões anteriores.
try { localStorage.removeItem("htmx-history-cache"); } catch (ignorado) {}
document.addEventListener("click", function (ev) {
  var b = ev.target.closest("[data-copiar]");
  if (!b) return;
  var el = document.getElementById(b.getAttribute("data-copiar"));
  if (!el) return;
  var t = el.innerText || el.textContent || "";
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(t).catch(function () { sel(el); });
  } else { sel(el); }
});
function sel(el) {
  var r = document.createRange();
  r.selectNodeContents(el);
  var s = window.getSelection();
  s.removeAllRanges();
  s.addRange(r);
}
document.addEventListener("htmx:responseError", function (ev) {
  var msg = ev.detail.xhr.responseText || "Não foi possível completar a ação.";
  var origem = ev.detail.elt, alvo = null;
  if (origem && origem.closest) {
    var f = origem.closest("form") || origem.parentElement;
    if (f && f.querySelector) alvo = f.querySelector(".status");
  }
  if (alvo) {
    alvo.textContent = msg;
    alvo.className = "status erro";
    return;
  }
  var a = document.getElementById("erro-acao");
  if (a) a.textContent = msg;
});
document.addEventListener("htmx:afterRequest", function (ev) {
  if (ev.detail.xhr && ev.detail.xhr.status === 401) window.location = "/entrar";
});
// Abrir o dia: a folha segue a ordem em que os itens foram marcados, na
// prévia e no envio (o navegador mandaria na ordem da lista).
var ordemAbrir = [];
function marcadosAbrir(f) {
  ordemAbrir = ordemAbrir.filter(function (c) { return c.isConnected && c.checked && f.contains(c); });
  f.querySelectorAll('input[type=checkbox][name=id]:checked').forEach(function (c) { if (ordemAbrir.indexOf(c) < 0) ordemAbrir.push(c); });
  return ordemAbrir.slice();
}
document.addEventListener("change", function (ev) {
  if (!ev.target.matches || !ev.target.matches("#f-abrir input[type=checkbox]")) return;
  var i = ordemAbrir.indexOf(ev.target);
  if (i >= 0) ordemAbrir.splice(i, 1);
  if (ev.target.checked) ordemAbrir.push(ev.target);
  espelhar();
});
// getAttribute: os campos name="id" escondem a propriedade form.id.
document.addEventListener("formdata", function (ev) {
  if (!ev.target || !ev.target.getAttribute || ev.target.getAttribute("id") !== "f-abrir") return;
  var ids = marcadosAbrir(ev.target).map(function (c) { return c.value; }).filter(function (v, i, a) { return a.indexOf(v) === i; });
  ev.formData.delete("id");
  ids.forEach(function (v) { ev.formData.append("id", v); });
});
function espelhar() {
  var f = document.getElementById("f-abrir"), folha = document.getElementById("folha");
  if (!f || !folha) return;
  var chk = marcadosAbrir(f), vagas = folha.querySelectorAll(".slot.vazia,.slot.chegou");
  var conta = folha.querySelector("[data-conta]");
  if (conta) conta.textContent = chk.length;
  var pinta = function () {
    for (var i = 0; i < vagas.length; i++) { mostra(vagas[i], chk[i]); }
    var livres = f.querySelectorAll('input[type=checkbox][name=id]:not(:checked)'), lim = document.getElementById("limite"), cheia = chk.length >= 6;
    for (var j = 0; j < livres.length; j++) livres[j].disabled = cheia;
    if (lim) lim.textContent = cheia ? "A folha tem seis linhas. Desmarque um para trocar." : "";
  };
  if (document.startViewTransition && !matchMedia("(prefers-reduced-motion: reduce)").matches) document.startViewTransition(pinta);
  else pinta();
}
function mostra(slot, item) {
  slot.innerHTML = "";
  slot.classList.remove("vazia", "chegou");
  var m = document.createElement("span");
  m.className = "marcar";
  m.setAttribute("aria-hidden", "true");
  slot.appendChild(m);
  var t = document.createElement("span");
  t.className = "t";
  var x = document.createElement("span");
  x.className = "txt";
  x.textContent = item ? item.getAttribute("data-titulo") || "" : "Linha livre";
  t.appendChild(x);
  slot.appendChild(t);
  if (!item) { slot.classList.add("vazia"); return; }
  slot.classList.add("chegou");
  var meta = document.createElement("div");
  meta.className = "meta";
  var tipo = document.createElement("span");
  tipo.className = "tipo";
  tipo.textContent = item.getAttribute("data-tipo") || "";
  meta.appendChild(tipo);
  slot.appendChild(meta);
}

document.addEventListener("click", function (ev) {
  document.querySelectorAll("details.menu-proj[open]").forEach(function (d) {
    if (!d.contains(ev.target)) d.removeAttribute("open");
  });
});
document.addEventListener("keydown", function (ev) {
  if (ev.key !== "Escape") return;
  document.querySelectorAll("details.menu-proj[open]").forEach(function (d) { d.removeAttribute("open"); });
});

document.addEventListener("change", function (ev) {
  var t = ev.target;
  if (!t.matches || !t.matches("input[data-marcar-todos]")) return;
  if (t.closest("[data-lixeira]")) return;
  var tabela = t.closest("table");
  if (!tabela) return;
  tabela.querySelectorAll("tbody input[type=checkbox]").forEach(function (c) { c.checked = t.checked; });
});

// Switch de linha: a alteração explícita envia o formulário uma única vez.
document.addEventListener("change", function(ev){
  if (!ev.target.matches("[data-enviar-alternancia]")) return;
  var form=ev.target.form;
  if(form && !form.dataset.enviando){form.dataset.enviando="true";form.requestSubmit();ev.target.disabled=true;}
});
document.addEventListener("submit",function(ev){
 var form=ev.target.closest("form[data-ocupado]");
 if(!form) return;
 if(form.dataset.enviando){ev.preventDefault();return;}
 // Downloads não navegam: o navegador indica o andamento e permite exportar outra vez.
 if(form.action.endsWith("/exportar")) return;
 form.dataset.enviando="true";
 var aviso=document.createElement("span");aviso.className="status-processamento";aviso.role="status";aviso.textContent=form.dataset.ocupado;form.appendChild(aviso);
 form.querySelectorAll("button[type=submit]").forEach(function(b){b.disabled=true;});
});
// Mantém a aba atual à vista quando a barra de navegação precisa rolar.
document.addEventListener("DOMContentLoaded",function(){
 document.querySelectorAll("nav.abas,nav.nav").forEach(function(nav){
  var atual=nav.querySelector("[aria-current]");
  if(atual && nav.scrollWidth>nav.clientWidth){nav.scrollLeft+=atual.getBoundingClientRect().left-nav.getBoundingClientRect().left-(nav.clientWidth-atual.clientWidth)/2;}
 });
});

// Lixeira: prepara identidades fixas, pede um único aceite e volta à mesma lista.
function atualizarSelecaoLixeira(form, marcarTodas) {
  if (form.dataset.lixeiraOcupada) return;
  var todas = form.querySelector('[data-marcar-todos]');
  var conversas = Array.from(form.querySelectorAll('input[name="id"]'));
  if (marcarTodas) conversas.forEach(function(c) { c.checked = todas.checked; });
  var marcadas = conversas.filter(function(c) { return c.checked; }).length;
  todas.checked = marcadas === conversas.length;
  todas.indeterminate = marcadas > 0 && marcadas < conversas.length;
  form.querySelector('[data-lixeira-selecao]').textContent = marcadas === 0 ? 'Nenhuma conversa selecionada' :
    marcadas + (marcadas === 1 ? ' conversa selecionada' : ' conversas selecionadas');
  form.querySelector('[data-mover-lixeira]').disabled = marcadas === 0;
}
function botoesLixeira() {
  document.querySelectorAll('[data-mover-lixeira]').forEach(function(botao) {
    if (botao.form.matches('[data-lixeira]')) atualizarSelecaoLixeira(botao.form, false);
    else if (!botao.form.dataset.lixeiraOcupada) botao.disabled = false;
  });
}
document.addEventListener('change', function(ev) {
  var form = ev.target.closest('[data-lixeira]');
  if (!form || !ev.target.matches('input[name="id"], [data-marcar-todos]')) return;
  atualizarSelecaoLixeira(form, ev.target.matches('[data-marcar-todos]'));
});
window.addEventListener('pageshow', botoesLixeira);
function recadoLixeira(texto, erro) {
  var alvo = document.querySelector('[data-lixeira-recado]') || document.getElementById('erro-acao');
  if (!alvo) return;
  alvo.classList.add('status');
  alvo.classList.toggle('erro', erro);
  alvo.setAttribute('role', erro ? 'alert' : 'status');
  alvo.textContent = texto;
}
document.addEventListener('DOMContentLoaded', function() {
  botoesLixeira();
  try {
    var salvo = JSON.parse(sessionStorage.getItem('tars-lixeira-recado') || 'null');
    if (salvo && salvo.url === location.href) {
      sessionStorage.removeItem('tars-lixeira-recado');
      recadoLixeira(salvo.texto, salvo.erro);
    }
  } catch (_) { /* O movimento não depende do armazenamento do navegador. */ }
});
document.addEventListener('htmx:afterSwap', botoesLixeira);
document.addEventListener('submit', async function(ev) {
  var form = ev.target;
  var botao = ev.submitter;
  if (!form.matches('[data-lixeira]') && !(botao && botao.matches('[data-mover-lixeira]'))) return;
  ev.preventDefault();
  if (form.dataset.lixeiraOcupada) return;
  var dados = new URLSearchParams(new FormData(form));
  if (!dados.getAll('id').length) {
    recadoLixeira('Marque pelo menos um e-mail para mover.', true);
    return;
  }
  var controles = Array.from(form.elements).map(function(el) { return { el: el, disabled: el.disabled }; });
  var rotulo = botao ? botao.textContent : '';
  form.dataset.lixeiraOcupada = 'true';
  form.setAttribute('aria-busy', 'true');
  controles.forEach(function(c) { c.el.disabled = true; });
  if (botao) botao.textContent = 'Conferindo…';
  recadoLixeira('', false);
  var executando = false;
  var recarregando = false;
  async function pedir(url, corpo) {
    var headers = JSON.parse(document.body.getAttribute('hx-headers') || '{}');
    headers.Accept = 'application/json';
    headers['Content-Type'] = 'application/x-www-form-urlencoded';
    var resposta = await fetch(url, { method: 'POST', headers: headers, body: corpo });
    if (resposta.status === 401) { location.assign('/entrar'); throw new Error('Entre novamente no TARS.'); }
    var json = await resposta.json();
    if (!resposta.ok) throw new Error(json.erro || 'Não foi possível completar a ação.');
    return json;
  }
  try {
    var previa = await pedir('/triagem/lixeira/confirmar', dados);
    var quantidade = previa.mensagens + (previa.mensagens === 1 ? ' mensagem' : ' mensagens');
    if (!window.confirm('Mover ' + quantidade + ' para a lixeira do Expresso?\nVocê poderá recuperá-las lá.')) return;
    var lote = new URLSearchParams();
    previa.ids.forEach(function(id) { lote.append('id', id); });
    lote.set('confirmo', previa.itens);
    lote.set('lote', previa.lote);
    executando = true;
    if (botao) botao.textContent = 'Movendo…';
    recadoLixeira('Movendo para a lixeira…', false);
    var resultado = await pedir('/triagem/lixeira/mover', lote);
    var texto = resultado.movidos ? resultado.movidos + (resultado.movidos === 1 ? ' mensagem movida' : ' mensagens movidas') + ' para a lixeira do Expresso.' : 'Nenhuma mensagem foi movida.';
    if (resultado.ignorados) texto += ' Ignoradas: ' + resultado.ignorados + '.';
    var falhas = resultado.falhas || [];
    if (falhas.length) texto += ' ' + falhas.join(' ');
    try { sessionStorage.setItem('tars-lixeira-recado', JSON.stringify({ url: location.href, texto: texto, erro: falhas.length > 0 })); } catch (_) { /* Atualiza a lista mesmo sem armazenamento. */ }
    recadoLixeira(texto, falhas.length > 0);
    recarregando = true;
    location.reload();
  } catch (erro) {
    var mensagem = erro.message;
    if (erro instanceof TypeError || erro instanceof SyntaxError) {
      mensagem = executando ? 'Não foi possível confirmar o resultado. Confira o Expresso e atualize esta lista antes de tentar novamente.' : 'Não foi possível conferir os e-mails. Tente novamente.';
    }
    recadoLixeira(mensagem, true);
  } finally {
    if (!recarregando) {
      delete form.dataset.lixeiraOcupada;
      form.removeAttribute('aria-busy');
      controles.forEach(function(c) { c.el.disabled = c.disabled; });
      if (botao) botao.textContent = rotulo;
    }
  }
});

// Revisão da Triagem: ler não escreve no Expresso; só os formulários de ação.
async function carregarRevisaoTriagem(details, forcar) {
  var leitura = document.getElementById('leitura');
  if (leitura) return carregarLeitura(details, forcar);
  var alvo = details.querySelector('[data-revisao-src]');
  if (!alvo || alvo.dataset.carregando || (!forcar && alvo.dataset.carregada)) return;
  alvo.dataset.carregando = 'true';
  alvo.setAttribute('aria-busy', 'true');
  alvo.textContent = 'Abrindo o resumo…';
  try {
    var url = new URL(alvo.dataset.revisaoSrc, location.origin);
    url.searchParams.set('volta', location.pathname + location.search);
    var resposta = await fetch(url);
    if (resposta.redirected && new URL(resposta.url).pathname === '/entrar') { location.assign('/entrar'); return; }
    if (!resposta.ok) throw new Error('Não foi possível abrir o item.');
    alvo.innerHTML = await resposta.text();
    alvo.dataset.carregada = 'true';
    if (window.htmx) htmx.process(alvo);
  } catch (_) {
    delete alvo.dataset.carregada;
    alvo.textContent = 'Não foi possível abrir o item. ';
    var tentar = document.createElement('button');
    tentar.type = 'button'; tentar.className = 'btn peq'; tentar.textContent = 'Tentar novamente';
    tentar.addEventListener('click', function() { carregarRevisaoTriagem(details, true); });
    alvo.appendChild(tentar);
  } finally {
    delete alvo.dataset.carregando;
    alvo.removeAttribute('aria-busy');
  }
}
// Entrada v2: a revisão abre no painel de leitura ao lado da lista.
async function carregarLeitura(details, forcar, focar) {
  var leitura = document.getElementById('leitura'), li = details.closest('.tri-item'), fonte = details.querySelector('[data-revisao-src]');
  if (!li || !fonte) return;
  document.querySelectorAll('#lista-tri .tri-item[data-lendo]').forEach(function (o) { if (o !== li) o.removeAttribute('data-lendo'); });
  li.setAttribute('data-lendo', '');
  if (!forcar && leitura.dataset.itemId === li.dataset.itemId && leitura.querySelector('.tri-leitura')) return;
  leitura.dataset.itemId = li.dataset.itemId;
  leitura.setAttribute('aria-busy', 'true');
  try {
    var url = new URL(fonte.dataset.revisaoSrc, location.origin);
    url.searchParams.set('volta', location.pathname + location.search);
    var resposta = await fetch(url);
    if (resposta.redirected && new URL(resposta.url).pathname === '/entrar') { location.assign('/entrar'); return; }
    if (!resposta.ok) throw new Error('Não foi possível abrir o item.');
    if (leitura.dataset.itemId !== li.dataset.itemId) return;
    leitura.innerHTML = await resposta.text();
    leitura.scrollTop = 0;
    if (window.htmx) htmx.process(leitura);
    botoesLixeira();
    anunciarLeitura(li, leitura, focar);
  } catch (e) {
    leitura.textContent = e.message + ' ';
    var tentar = document.createElement('button');
    tentar.type = 'button'; tentar.className = 'btn peq'; tentar.textContent = 'Tentar novamente';
    tentar.addEventListener('click', function () { carregarLeitura(details, true); });
    leitura.appendChild(tentar);
  } finally { leitura.removeAttribute('aria-busy'); }
}
// O leitor de tela ouve só "Item 3 de 22: título", não o item inteiro; pelo
// teclado (J/K ou depois de uma ação) o foco vai para o título da leitura.
function anunciarLeitura(li, leitura, focar) {
  var itens = Array.from(document.querySelectorAll('#lista-tri .tri-item')), tit = leitura.querySelector('.leitura-titulo-v2 h2');
  var st = document.getElementById('leitura-status');
  if (st && tit) st.textContent = 'Item ' + (itens.indexOf(li) + 1) + ' de ' + itens.length + ': ' + tit.textContent.trim();
  if (focar && tit) tit.focus({ preventScroll: true });
}
function itemLendo() { return document.querySelector('#lista-tri .tri-item[data-lendo]') || document.querySelector('#lista-tri .tri-item'); }
document.addEventListener('click', function (ev) {
  var resumo = ev.target.closest('#lista-tri .tri-revisao > summary');
  if (resumo && document.getElementById('leitura')) {
    ev.preventDefault();
    carregarLeitura(resumo.parentElement, false);
    return;
  }
});
document.addEventListener('keydown', function (ev) {
  if (!document.getElementById('leitura') || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  if ((ev.target.closest && ev.target.closest('input,textarea,select')) || document.querySelector('dialog[open]:not(#assistente)')) return;
  var k = ev.key.toLowerCase(), itens = Array.from(document.querySelectorAll('#lista-tri .tri-item')), atual = itemLendo(), i = itens.indexOf(atual);
  if (k === 'j' || k === 'k') {
    ev.preventDefault();
    var prox = itens[Math.min(Math.max(i + (k === 'j' ? 1 : -1), 0), itens.length - 1)];
    if (prox) { carregarLeitura(prox.querySelector('.tri-revisao'), false, true); prox.scrollIntoView({ block: 'nearest' }); }
  }
  if (k === 'x' && atual) { ev.preventDefault(); var c = atual.querySelector('input[name=id]'); if (c) { c.checked = !c.checked; c.dispatchEvent(new Event('change', { bubbles: true })); } }
});
document.addEventListener('htmx:afterRequest', function (ev) {
  var elt = ev.detail.elt;
  if (!ev.detail.successful || !elt || !elt.matches || !elt.matches('[data-triagem-acao]')) return;
  var li = itemLendo(), itens = Array.from(document.querySelectorAll('#lista-tri .tri-item'));
  atualizarTriagem(Math.max(itens.indexOf(li), 0), null).catch(function (e) { recadoLixeira(e.message, true); });
});
function garantirRevisaoTriagem(focar) {
  var lista = document.getElementById('lista-tri');
  if (!lista) return;
  // Na Entrada com leitura ao lado, o item lido é o marcado; um swap qualquer
  // (as abas atualizadas depois de uma ação) não pode voltar ao primeiro.
  if (document.getElementById('leitura') && lista.querySelector('.tri-item[data-lendo]')) return;
  var aberta = lista.querySelector('.tri-revisao[open]');
  if (!aberta) { aberta = lista.querySelector('.tri-revisao'); if (aberta) aberta.open = true; }
  if (aberta) {
    carregarRevisaoTriagem(aberta, false);
    if (focar) aberta.querySelector('summary').focus({ preventScroll: true });
  }
}
document.addEventListener('DOMContentLoaded', function() {
  garantirRevisaoTriagem(false);
});
document.addEventListener('htmx:afterSwap', function() { garantirRevisaoTriagem(false); });
document.addEventListener('toggle', function(ev) {
  var details = ev.target;
  if (!details.matches || !details.matches('.tri-revisao') || !details.open) return;
  document.querySelectorAll('.tri-revisao[open]').forEach(function(outro) { if (outro !== details) outro.open = false; });
  carregarRevisaoTriagem(details, false);
}, true);

async function atualizarTriagem(indice, manterID) {
  var marcados = Array.from(document.querySelectorAll('#lista-tri input[name=id]:checked')).map(function(el) { return el.value; });
  var resposta = await fetch(location.href);
  if (resposta.redirected && new URL(resposta.url).pathname === '/entrar') { location.assign('/entrar'); return; }
  if (!resposta.ok) throw new Error('A ação terminou, mas não foi possível atualizar a lista. Recarregue a página.');
  var documento = new DOMParser().parseFromString(await resposta.text(), 'text/html');
  for (var id of ['lista-tri', 'abas', 'triagem-totais', 'tri-resumo']) {
    var antigo = document.getElementById(id), novo = documento.getElementById(id);
    if (antigo && novo) { antigo.replaceWith(novo); if (window.htmx) htmx.process(novo); }
  }
  var nav = document.querySelector('.lateral a[href="/triagem"]'), novaNav = documento.querySelector('.lateral a[href="/triagem"]');
  if (nav && novaNav) nav.replaceWith(novaNav);
  var lote = document.getElementById('triagem-lote');
  if (lote) lote.hidden = !documento.querySelector('.tri-item');
  var itens = Array.from(document.querySelectorAll('#lista-tri .tri-item'));
  itens.forEach(function(item) { var el = item.querySelector('input[name=id]'); if (el) el.checked = marcados.includes(el.value); });
  var proximo = manterID ? itens.find(function(el) { return el.dataset.itemId === manterID; }) : null;
  proximo = proximo || itens[indice] || itens[0];
  document.querySelectorAll('.tri-revisao[open]').forEach(function(el) { el.open = false; });
  var leitura = document.getElementById('leitura');
  if (leitura) {
    if (proximo) { delete leitura.dataset.itemId; await carregarLeitura(proximo.querySelector('.tri-revisao'), true, true); proximo.scrollIntoView({ block: 'nearest' }); }
    else { var vazia = documento.getElementById('leitura'); if (vazia) leitura.innerHTML = vazia.innerHTML; }
    return;
  }
  if (proximo) {
    var details = proximo.querySelector('.tri-revisao'); details.open = true;
    await carregarRevisaoTriagem(details, false);
    var resumo = details.querySelector('summary'); resumo.focus({ preventScroll: true });
    resumo.scrollIntoView({ block: 'nearest', behavior: 'instant' });
  }
}
var acaoTriagemPendente = false;
document.addEventListener('submit', async function(ev) {
  var form = ev.target;
  if (!form.matches('[data-email-organizar]')) return;
  ev.preventDefault();
  if (acaoTriagemPendente) return;
  acaoTriagemPendente = true;
  var linha = form.closest('.tri-item') || document.querySelector('#lista-tri .tri-item[data-item-id="' + form.dataset.itemId + '"]');
  var details = form.closest('.tri-revisao') || (linha && linha.querySelector('.tri-revisao'));
  var caixa = form.closest('.tri-leitura') || details;
  var indice = Array.from(document.querySelectorAll('#lista-tri .tri-item')).indexOf(linha);
  var controles = Array.from(document.querySelectorAll('.tri-acoes button,[data-mover-lixeira]')).map(function(el) { return { el: el, disabled: el.disabled }; });
  var dados = new URLSearchParams(new FormData(form));
  var botao = ev.submitter, rotulo = botao && botao.querySelector('[data-rotulo]');
  var original = rotulo ? rotulo.textContent : '';
  controles.forEach(function(c) { c.el.disabled = true; });
  form.setAttribute('aria-busy', 'true');
  if (rotulo) rotulo.textContent = 'Aguarde…';
  recadoLixeira('', false);
  var recadoLocal=caixa.querySelector('[data-revisao-status]');if(recadoLocal){recadoLocal.textContent='';recadoLocal.className='status';}
  var concluida = false;
  try {
    var headers = JSON.parse(document.body.getAttribute('hx-headers') || '{}');
    headers.Accept = 'application/json'; headers['Content-Type'] = 'application/x-www-form-urlencoded';
    var resposta = await fetch(form.action, { method: 'POST', headers: headers, body: dados });
    if (resposta.status === 401) { location.assign('/entrar'); return; }
    var res = await resposta.json();
    if (!resposta.ok) {
      if (resposta.status >= 409) await carregarRevisaoTriagem(details, true);
      throw new Error(res.erro || 'Não foi possível concluir a ação.');
    }
    concluida = true;
    var texto = res.acao === 'arquivar' ? 'E-mail arquivado e marcado como lido.' : res.acao === 'spam' ? 'E-mail movido para spam.' : 'E-mail movido para a Lixeira.';
    if (!res.itens) texto = res.movidos ? 'Mensagens movidas. A conversa ainda tem mensagens na Triagem.' : 'Nenhuma mensagem foi movida.';
    await atualizarTriagem(indice, res.itens ? null : form.dataset.itemId);
    if (res.desfazer) avisar(texto, { url: res.desfazer, item: form.dataset.itemId, voltou: 'E-mail de volta à caixa de entrada.' });
    else recadoLixeira(texto, false);
  } catch (erro) {
    var mensagem = erro.message;
    if (erro instanceof TypeError || erro instanceof SyntaxError) mensagem = concluida ? 'A ação terminou. Recarregue a página para conferir o resultado.' : 'Não foi possível confirmar o resultado. Confira o Expresso antes de repetir.';
    var local=caixa.isConnected&&caixa.querySelector('[data-revisao-status]');
    if(local){local.className='status erro';local.setAttribute('role','alert');local.textContent=mensagem;}else{recadoLixeira(mensagem,true);}
  } finally {
    acaoTriagemPendente = false;
    form.removeAttribute('aria-busy');
    controles.forEach(function(c) { c.el.disabled = c.disabled; });
    if (rotulo) rotulo.textContent = original;
  }
});

// Painéis da biblioteca: dialog nativo protege o foco e devolve-o ao fechar.
var bibliotecaAbridor = null;
var bibliotecaAbridorHref = '';
function devolverFocoBiblioteca() {
  var alvo = bibliotecaAbridor && bibliotecaAbridor.isConnected ? bibliotecaAbridor : null;
  if (!alvo && bibliotecaAbridorHref) alvo = Array.from(document.querySelectorAll('a[data-overlay-url]')).find(function(a) { return a.href === bibliotecaAbridorHref && !a.closest('dialog'); });
  if (!alvo) { alvo = document.querySelector('main h1'); if (alvo) alvo.tabIndex = -1; }
  if (alvo) alvo.focus({preventScroll:true});
}
// Mesma regra do painel do item: só a última abertura pode preencher o painel.
var bibliotecaVez = 0, bibliotecaPedido = null;
function cancelarBiblioteca() {
  bibliotecaVez++;
  if (bibliotecaPedido) { bibliotecaPedido.abort(); bibliotecaPedido = null; }
}
function fecharBibliotecaOverlay() {
  var dialog = document.getElementById('biblioteca-overlay');
  if (dialog && dialog.open) dialog.close();
}
async function abrirBibliotecaOverlay(url, abridor) {
  var dialog = document.getElementById('biblioteca-overlay');
  if (!dialog) { location.assign(url); return; }
  var corpo = document.getElementById('biblioteca-overlay-corpo');
  if (abridor && !dialog.open) {
    bibliotecaAbridor = abridor;
    bibliotecaAbridorHref = abridor.href || '';
  }
  cancelarBiblioteca();
  var vez = bibliotecaVez, pedido = window.AbortController ? new AbortController() : null;
  bibliotecaPedido = pedido;
  if (!dialog.open) dialog.showModal();
  corpo.textContent = 'Abrindo…'; corpo.setAttribute('aria-busy', 'true');
  try {
    var alvo = new URL(url, location.origin); alvo.searchParams.set('overlay', '1');
    var res = await fetch(alvo, pedido ? { signal: pedido.signal } : undefined);
    if (vez !== bibliotecaVez) return;
    if (res.redirected && new URL(res.url).pathname === '/entrar') { location.assign('/entrar'); return; }
    if (!res.ok) throw new Error('Não foi possível abrir. Feche e tente novamente.');
    var html = await res.text();
    if (vez !== bibliotecaVez) return;
    corpo.innerHTML = html;
    if (window.htmx) htmx.process(corpo);
    var foco = corpo.querySelector('[autofocus],h1');
    if (foco) { if (foco.tagName === 'H1') foco.tabIndex = -1; foco.focus({preventScroll:true}); }
    dialog.scrollTop = 0;
  } catch (erro) { if (vez === bibliotecaVez) corpo.textContent = erro.message; }
  finally { if (vez === bibliotecaVez) { corpo.removeAttribute('aria-busy'); bibliotecaPedido = null; } }
}
document.addEventListener('click', function(ev) {
  if (ev.target.closest('[data-overlay-fechar]')) { fecharBibliotecaOverlay(); return; }
  var link = ev.target.closest('a[data-overlay-url]');
  if (!link || ev.ctrlKey || ev.metaKey || ev.shiftKey || ev.altKey) return;
  if (!document.getElementById('biblioteca-overlay')) return;
  ev.preventDefault(); abrirBibliotecaOverlay(link.href, link);
});
document.addEventListener('DOMContentLoaded', function() {
  var dialog = document.getElementById('biblioteca-overlay'); if (!dialog) return;
  dialog.addEventListener('close', function() { cancelarBiblioteca(); devolverFocoBiblioteca(); });
  dialog.addEventListener('click', function(ev) { if (ev.target === dialog) { var r=dialog.getBoundingClientRect(); if (ev.clientX<r.left || ev.clientX>r.right) dialog.close(); } });
});
document.addEventListener('submit', async function(ev) {
  var form = ev.target, dialog = form.closest('#biblioteca-overlay');
  if (!dialog) return;
  ev.preventDefault(); if (form.dataset.salvando) return;
  form.dataset.salvando = 'true'; form.setAttribute('aria-busy','true');
  var corpo = document.getElementById('biblioteca-overlay-corpo');
  var status = corpo.querySelector('[data-bib-recado]');
  if (!status) { status=document.createElement('p');status.dataset.bibRecado='true';corpo.prepend(status); }
  status.className='status';status.setAttribute('role','status');status.textContent='Salvando…';
  var dados = new FormData(form), controles=Array.from(form.querySelectorAll('button[type=submit]'));
  controles.forEach(function(b){b.disabled=true});
  try {
    var headers=JSON.parse(document.body.getAttribute('hx-headers') || '{}');
    if(form.matches('[data-projeto-editar]')){headers['Content-Type']='application/x-www-form-urlencoded';dados=new URLSearchParams(dados);}
    var resposta=await fetch(form.action,{method:'POST',headers:headers,body:dados});
    if (resposta.redirected && new URL(resposta.url).pathname==='/entrar'){location.assign('/entrar');return;}
    var html=await resposta.text(), doc=new DOMParser().parseFromString(html,'text/html');
    if (!resposta.ok) { var erro=doc.querySelector('main');throw new Error(erro?erro.textContent.trim():html.slice(0,400)); }
    if(form.matches('[data-projeto-editar]')){var projeto=doc.querySelector('.projeto-conteudo'),atual=document.querySelector('.projeto-conteudo');if(projeto&&atual){atual.replaceWith(projeto);document.title=doc.title;dialog.close();return;}}
    var painel=doc.querySelector('#documento-painel,.bib-painel');
    if (painel) { corpo.replaceChildren(painel);if(window.htmx)htmx.process(corpo);dialog.scrollTop=0; }
    else { if(new URL(resposta.url).pathname==='/biblioteca')history.replaceState(null,'',resposta.url);dialog.close(); }
    var pagina=await fetch(location.href);
    if(pagina.ok){var atual=new DOMParser().parseFromString(await pagina.text(),'text/html');var novo=atual.querySelector('.bib-gestor'),antigo=document.querySelector('.bib-gestor');if(novo&&antigo)antigo.replaceWith(novo);var custo=atual.querySelector('.custo-topo'),custoAntigo=document.querySelector('.custo-topo');if(custo&&custoAntigo)custoAntigo.replaceWith(custo);}
    if(!dialog.open)devolverFocoBiblioteca();
  } catch(erro) {status.className='status erro';status.setAttribute('role','alert');status.textContent='Não foi possível salvar. '+erro.message;}
  finally {delete form.dataset.salvando;form.removeAttribute('aria-busy');controles.forEach(function(b){b.disabled=false});}
});

document.addEventListener('submit',async function(ev){
 var form=ev.target;if(!form.matches('[data-rag-atualizar]'))return;ev.preventDefault();if(form.dataset.atualizando)return;form.dataset.atualizando='true';var b=form.querySelector('button');b.disabled=true;var status=document.createElement('p');status.className='status';status.setAttribute('role','status');status.textContent='Conferindo arquivos e atualizando o RAG…';form.after(status);
 try{var headers=JSON.parse(document.body.getAttribute('hx-headers')||'{}');var res=await fetch(form.action,{method:'POST',headers:headers,body:new FormData(form)});if(res.redirected&&new URL(res.url).pathname==='/entrar'){location.assign('/entrar');return;}var doc=new DOMParser().parseFromString(await res.text(),'text/html');if(!res.ok)throw new Error((doc.querySelector('main')||doc.body).textContent.trim());var novo=doc.querySelector('.bib-gestor'),antigo=document.querySelector('.bib-gestor');if(novo&&antigo)antigo.replaceWith(novo);recadoLixeira('RAG atualizado. Nenhuma chamada à IA foi feita.',false);}catch(e){status.className='status erro';status.setAttribute('role','alert');status.textContent=e.message;}finally{delete form.dataset.atualizando;b.disabled=false;}
});

// ===== Interface v2: camadas, painel do item, paleta e atalhos =====
function guardar(chave, valor) { try { if (valor) localStorage.setItem(chave, valor); else localStorage.removeItem(chave); } catch (_) { /* opcional */ } }
var app = document.getElementById("app");
if (app && document.documentElement.classList.contains("lateral-recolhida")) app.classList.add("recolhida");
// avisar mostra o aviso; com `desfazer` ({url, item, voltou}) ganha o botão
// Desfazer (e Ctrl+Z) por 8 s. O servidor só aceita dentro da janela de 2 min.
function avisar(texto, desfazer) {
  var a = document.getElementById("aviso");
  if (!a || !texto) return;
  a.textContent = "";
  var s = document.createElement("span"); s.textContent = texto; a.appendChild(s);
  avisar.desfazer = desfazer || null;
  a.classList.toggle("com-acao", !!desfazer);
  if (desfazer) {
    var b = document.createElement("button");
    b.type = "button"; b.className = "btn peq"; b.textContent = "Desfazer";
    b.setAttribute("aria-keyshortcuts", "Control+Z");
    b.addEventListener("click", function () { executarDesfazer(desfazer); });
    a.appendChild(b);
  }
  a.classList.add("visivel");
  clearTimeout(avisar.t);
  avisar.t = setTimeout(function () { a.classList.remove("visivel"); avisar.desfazer = null; }, desfazer ? 8000 : 3200);
}
async function executarDesfazer(d) {
  if (!d || executarDesfazer.ocupado) return;
  executarDesfazer.ocupado = true; avisar.desfazer = null;
  var headers = JSON.parse(document.body.getAttribute("hx-headers") || "{}");
  try {
    var r = await fetch(d.url, { method: "POST", headers: headers });
    if (r.status === 401) { location.assign("/entrar"); return; }
    if (!r.ok) { avisar((await r.text()).trim() || "Não foi possível desfazer."); return; }
    avisar(d.voltou || "Desfeito.");
    if (document.getElementById("lista-tri")) await atualizarTriagem(0, d.item || null);
    else location.reload();
  } catch (_) {
    avisar("Não foi possível confirmar o desfazer. Recarregue a página.");
  } finally { executarDesfazer.ocupado = false; }
}
document.addEventListener("keydown", function (ev) {
  if (!avisar.desfazer || ev.key.toLowerCase() !== "z" || !(ev.ctrlKey || ev.metaKey) || ev.shiftKey || ev.altKey) return;
  if (ev.target.closest && ev.target.closest("input,textarea,select,[contenteditable]")) return;
  ev.preventDefault(); executarDesfazer(avisar.desfazer);
});
document.body.addEventListener("aviso", function (ev) { avisar(ev.detail && ev.detail.value); });
function abrirCamada(id) {
  var d = document.getElementById(id);
  if (!d || !d.showModal) return false;
  if (!d.open) d.showModal();
  if (id === "dlg-paleta") { var q = document.getElementById("paleta-q"); if (q) { q.focus(); q.select(); } filtrarPaleta(); }
  if (id === "dlg-novo") { var c = d.querySelector("form:not([hidden]) input[name=titulo]"); if (c) c.focus(); }
  return true;
}
document.addEventListener("click", function (ev) {
  var t = ev.target.closest("[data-abre],[data-fecha],[data-tema],[data-recolher]");
  if (t) {
    var pop = t.closest("[popover]");
    if (pop && pop.hidePopover) pop.hidePopover();
    if (t.dataset.abre) { var aberto = document.querySelector("dialog[open]:not(#assistente)"); if (aberto && aberto.id !== t.dataset.abre) aberto.close(); if (abrirCamada(t.dataset.abre)) ev.preventDefault(); }
    if (t.hasAttribute("data-fecha")) { var d = t.closest("dialog"); if (d) d.close(); }
    if (t.hasAttribute("data-tema")) { var v = t.dataset.tema === "escuro" ? "dark" : t.dataset.tema === "claro" ? "light" : ""; if (v) document.documentElement.setAttribute("data-theme", v); else document.documentElement.removeAttribute("data-theme"); guardar("tars.tema", v); }
    if (t.hasAttribute("data-recolher") && app) { var r = app.classList.toggle("recolhida"); document.documentElement.classList.toggle("lateral-recolhida", r); guardar("tars.lateral", r ? "recolhida" : ""); }
    return;
  }
});
// Clique no véu fecha a camada.
document.addEventListener("click", function (ev) {
  var d = ev.target;
  if (!(d instanceof HTMLDialogElement) || !d.matches(".painel-lado,.janela,.paleta")) return;
  var r = d.getBoundingClientRect();
  if (ev.clientX < r.left || ev.clientX > r.right || ev.clientY < r.top || ev.clientY > r.bottom) d.close();
});
// Popover abre logo abaixo de quem o chamou e não sai da tela.
var invocador = null;
document.addEventListener("click", function (ev) { var b = ev.target.closest("[popovertarget]"); if (b) invocador = b; }, true);
document.addEventListener("toggle", function (ev) {
  var p = ev.target;
  if (!p.matches || !p.matches("[popover]") || ev.newState !== "open" || !invocador) return;
  var r = invocador.getBoundingClientRect(), w = p.offsetWidth, h = p.offsetHeight;
  var x = Math.min(Math.max(8, r.left), innerWidth - w - 8), y = r.bottom + 6;
  var abaixo = innerHeight - r.bottom - 14, acima = r.top - 14;
  p.style.removeProperty("max-height");
  // Nunca por cima do botão que abriu: abaixo se couber, acima se couber,
  // senão do lado com mais espaço e com rolagem própria.
  if (h > abaixo) {
    if (h <= acima) y = r.top - h - 6;
    else if (acima > abaixo) { y = 8; p.style.setProperty("max-height", acima + "px"); }
    else p.style.setProperty("max-height", abaixo + "px");
  }
  p.style.setProperty("inset", "auto");
  p.style.setProperty("left", x + "px"); p.style.setProperty("top", y + "px");
  // Nasce do botão: de cima quando abre abaixo dele, de baixo quando abre acima.
  var acimaDoBotao = y < r.top;
  p.style.setProperty("--pop-origem", Math.round(r.left + r.width / 2 - x) + "px " + (acimaDoBotao ? "bottom" : "top"));
  p.style.setProperty("--pop-dy", acimaDoBotao ? "4px" : "-4px");
}, true);
// Painel do item: abre por cima de qualquer tela; sem JS o link abre a página inteira.
// Cada abertura ganha um número; fechar ou abrir outra invalida a anterior,
// e a resposta só entra se ainda for a da última abertura.
var painelMudou = false, painelURL = "", painelVez = 0, painelPedido = null;
function cancelarPainel() {
  painelVez++;
  if (painelPedido) { painelPedido.abort(); painelPedido = null; }
}
async function abrirPainel(url) {
  painelURL = url;
  var d = document.getElementById("painel"), corpo = document.getElementById("painel-corpo");
  if (!d) { location.assign(url); return; }
  cancelarPainel();
  var vez = painelVez, pedido = window.AbortController ? new AbortController() : null;
  painelPedido = pedido;
  var alvo = new URL(url, location.origin); alvo.searchParams.set("painel", "1");
  corpo.replaceChildren(document.getElementById("painel-abrindo").content.cloneNode(true));
  var estado = corpo.querySelector('[role="status"]');
  corpo.setAttribute("aria-busy", "true");
  if (!d.open) d.showModal();
  else corpo.querySelector("[data-fecha]").focus({ preventScroll: true });
  try {
    var res = await fetch(alvo, pedido ? { signal: pedido.signal } : undefined);
    if (vez !== painelVez) return;
    if (res.redirected && new URL(res.url).pathname === "/entrar") { location.assign("/entrar"); return; }
    if (!res.ok) throw new Error("Não foi possível abrir o item.");
    var html = await res.text();
    if (vez !== painelVez) return;
    corpo.innerHTML = html;
    if (window.htmx) htmx.process(corpo);
    var h = corpo.querySelector("h2"); if (h) { h.tabIndex = -1; h.focus({ preventScroll: true }); }
  } catch (e) { if (vez === painelVez) estado.textContent = "Não foi possível abrir o item. Feche o painel e tente de novo."; }
  finally { if (vez === painelVez) { corpo.removeAttribute("aria-busy"); painelPedido = null; } }
}
document.addEventListener("click", function (ev) {
  var a = ev.target.closest("a[data-painel]");
  if (!a || ev.ctrlKey || ev.metaKey || ev.shiftKey || ev.altKey || ev.button) return;
  ev.preventDefault();
  var aberto = document.querySelector("dialog[open]:not(#painel):not(#assistente)"); if (aberto) aberto.close();
  abrirPainel(a.href);
});
document.addEventListener("htmx:afterRequest", function (ev) {
  if (!ev.detail.successful) return;
  if (ev.detail.elt && ev.detail.elt.closest && ev.detail.elt.closest("#painel")) {
    painelMudou = true;
    var pop = ev.detail.elt.closest("[popover]"); if (pop && pop.hidePopover) pop.hidePopover();
    if (ev.detail.elt.closest("[data-recarrega]") && painelURL) abrirPainel(painelURL);
  } else if (ev.detail.elt && ev.detail.elt.closest && ev.detail.elt.closest(".item-pagina [data-recarrega]")) {
    var pop2 = ev.detail.elt.closest("[popover]"); if (pop2 && pop2.hidePopover) pop2.hidePopover();
    recarregarItemPagina();
  }
  var fonte = ev.detail.elt && ev.detail.elt.closest && ev.detail.elt.closest("[data-aviso]");
  if (fonte) {
    var url = ev.detail.xhr && ev.detail.xhr.getResponseHeader("X-Desfazer"), m = url && url.match(/^\/item\/(\d+)\/desfazer\?evento=\d+$/);
    avisar(fonte.dataset.aviso, m ? { url: url, item: m[1] } : null);
  }
});
// Página inteira do item: depois de salvar, troca o corpo pelo estado gravado
// (chips, score), sem recarregar e sem perder o aviso.
var itemPaginaVez = 0;
async function recarregarItemPagina() {
  if (!document.querySelector(".item-pagina")) return;
  var vez = ++itemPaginaVez, url = location.pathname + location.search;
  try {
    var res = await fetch(url);
    if (vez !== itemPaginaVez || location.pathname + location.search !== url) return;
    if (res.redirected && new URL(res.url).pathname === "/entrar") { location.assign("/entrar"); return; }
    if (!res.ok) { location.reload(); return; }
    var html = await res.text();
    if (vez !== itemPaginaVez || location.pathname + location.search !== url) return;
    var doc = new DOMParser().parseFromString(html, "text/html"), novo = doc.querySelector(".item-pagina");
    if (!novo) { location.reload(); return; }
    // Uma resposta anterior pode ter trocado o nó enquanto esta carregava.
    // Só a atualização mais recente pode substituir o elemento ainda na tela.
    var atual = document.querySelector(".item-pagina");
    if (!atual) return;
    atual.replaceWith(novo);
    if (window.htmx) htmx.process(novo);
  } catch (e) { if (vez === itemPaginaVez && location.pathname + location.search === url) location.reload(); }
}
async function atualizarAoFecharPainel() {
  cancelarPainel();
  if (!painelMudou) return;
  var folha = app && app.querySelector("#folha");
  if (!window.htmx || !folha || !folha.querySelector("[name=justificativa]")) { location.reload(); return; }
  var vez = painelVez, url = location.href;
  try {
    var res = await fetch(url);
    if (!res.ok) throw new Error("Falha ao atualizar a folha.");
    var html = await res.text();
    if (vez !== painelVez || location.href !== url || app.querySelector("#folha") !== folha) return;
    if (res.redirected) { location.assign(res.url); return; }
    var novo = new DOMParser().parseFromString(html, "text/html").getElementById("app");
    if (!novo) throw new Error("Folha não encontrada.");
    // O HTMX mantém os campos de justificativa das escolhas que continuam em aberto.
    htmx.swap(app, novo.innerHTML, { swapStyle: "innerHTML" });
    painelMudou = false;
  } catch (e) {
    if (vez === painelVez && location.href === url) avisar("Não foi possível atualizar a folha.");
  }
}
document.addEventListener("DOMContentLoaded", function () {
  var d = document.getElementById("painel");
  if (d) d.addEventListener("close", atualizarAoFecharPainel);
});
// Paleta: filtra as ações fixas, navega por setas, Tab prepara o pedido à IA.
function opcoesPaleta() { return Array.prototype.slice.call(document.querySelectorAll("#paleta-r .op")).filter(function (o) { return !o.hidden; }); }
function marcarPaleta(i) {
  var campo = document.getElementById("paleta-q");
  var ativa = opcoesPaleta()[i];
  document.querySelectorAll("#paleta-r .op").forEach(function (opcao, indice) {
    opcao.id = "paleta-op-" + indice;
    opcao.setAttribute("aria-selected", opcao === ativa ? "true" : "false");
  });
  if (ativa) {
    campo.setAttribute("aria-activedescendant", ativa.id);
    ativa.scrollIntoView({ block: "nearest" });
  } else if (campo) {
    campo.removeAttribute("aria-activedescendant");
  }
}
function filtrarPaleta() {
  var q = (document.getElementById("paleta-q") || {}).value || "";
  q = q.trim().toLowerCase();
  document.querySelectorAll("#paleta-r > .op").forEach(function (o) { o.hidden = q !== "" && o.textContent.toLowerCase().indexOf(q) < 0; });
  document.querySelectorAll("#paleta-r > .tit").forEach(function (t) {
    var n = t.nextElementSibling, algum = false;
    while (n && n.classList.contains("op")) { if (!n.hidden) algum = true; n = n.nextElementSibling; }
    t.hidden = !algum;
  });
  marcarPaleta(0);
}
document.addEventListener("input", function (ev) { if (ev.target.id === "paleta-q") filtrarPaleta(); });
document.addEventListener("htmx:afterSwap", function (ev) { if (ev.target.id === "paleta-dinamica") marcarPaleta(0); });
document.addEventListener("keydown", function (ev) {
  var pal = document.getElementById("dlg-paleta");
  if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === "k") { ev.preventDefault(); var a = document.querySelector("dialog[open]:not(#assistente)"); if (a && a !== pal) a.close(); abrirCamada("dlg-paleta"); return; }
  if (pal && pal.open && ev.target.id === "paleta-q") {
    var v = opcoesPaleta(), i = v.findIndex(function (o) { return o.getAttribute("aria-selected") === "true"; });
    if (ev.key === "ArrowDown" || ev.key === "ArrowUp") { ev.preventDefault(); marcarPaleta(((i < 0 ? 0 : i) + (ev.key === "ArrowDown" ? 1 : -1) + v.length) % Math.max(v.length, 1)); return; }
    if (ev.key === "Enter" && v[i]) { ev.preventDefault(); v[i].click(); if (v[i].tagName !== "A") pal.close(); return; }
    var q = document.getElementById("paleta-q");
    if (ev.key === "Tab" && !ev.shiftKey && q && q.value.trim() && ev.target === q) {
      ev.preventDefault(); pal.close(); abrirAssistente(q.value.trim()); return;
    }
  }
  if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
  if (ev.target.closest && ev.target.closest("input,textarea,select,[contenteditable]")) return;
  if (document.querySelector("dialog[open]:not(#assistente)")) return;
  if (ev.key === "?") { ev.preventDefault(); abrirCamada("dlg-atalhos"); return; }
  if (ev.key === "[" && app) { var r = app.classList.toggle("recolhida"); document.documentElement.classList.toggle("lateral-recolhida", r); guardar("tars.lateral", r ? "recolhida" : ""); return; }
  if (!/^[a-z]$/i.test(ev.key)) return;
  var alvo = document.querySelector('[data-tecla="' + ev.key.toLowerCase() + '"]');
  if (alvo && alvo.offsetParent !== null && !alvo.disabled) { ev.preventDefault(); alvo.click(); }
});

// Folha do Hoje pelo teclado: J/K andam entre as linhas, X marca a linha como
// feita e "." (ou a tecla de menu / Shift+F10) abre as ações dela. O botão ⋯
// fica fora do Tab: tudo o que ele oferece também está no link e na folha.
document.addEventListener("keydown", function (ev) {
  if (document.getElementById("leitura") || !document.getElementById("folha")) return;
  if (ev.ctrlKey || ev.metaKey || ev.altKey || document.querySelector("dialog[open]:not(#assistente)")) return;
  if (ev.target.closest && ev.target.closest("input,textarea,select,[contenteditable]")) return;
  var links = Array.from(document.querySelectorAll("#folha [data-linha-folha]"));
  if (!links.length) return;
  var k = ev.key, li = ev.target.closest && ev.target.closest("#folha .slot"), i = li ? links.indexOf(li.querySelector("[data-linha-folha]")) : -1;
  if (k === "j" || k === "k") {
    ev.preventDefault();
    var n = i < 0 ? 0 : Math.min(Math.max(i + (k === "j" ? 1 : -1), 0), links.length - 1);
    links[n].focus(); return;
  }
  if (!li) return;
  if (k === "x") { var m = li.querySelector(".marcar"); if (!m) return; ev.preventDefault(); if (m.disabled) { avisar(li.classList.contains("feito") ? "O dia já foi fechado; a linha fica feita." : "Esta linha já foi decidida."); return; } linhaEmFoco = li.id; m.click(); return; }
  if (k === "." || k === "ContextMenu" || (k === "F10" && ev.shiftKey)) {
    var b = li.querySelector(".mais-acoes[popovertarget]"), p = b && document.getElementById(b.getAttribute("popovertarget"));
    if (p && p.showPopover) {
      ev.preventDefault(); invocador = b; p.showPopover();
      var primeiro = p.querySelector("a,button"); if (primeiro) primeiro.focus();
      var volta = li.querySelector("[data-linha-folha]");
      p.addEventListener("toggle", function fechou(e) {
        if (e.newState !== "closed") return;
        p.removeEventListener("toggle", fechou);
        if (volta && (document.activeElement === document.body || p.contains(document.activeElement))) volta.focus();
      });
    }
  }
});
// Depois de marcar pelo teclado, a folha volta inteira do servidor: o foco
// fica na mesma linha.
var linhaEmFoco = null;
document.addEventListener("htmx:afterSettle", function (ev) {
  if (!linhaEmFoco || !ev.detail.elt || ev.detail.elt.id !== "folha") return;
  var l = document.querySelector("#" + linhaEmFoco + " [data-linha-folha]");
  linhaEmFoco = null;
  if (l) l.focus();
});
// Esc volta à folha normal depois de sair do campo de justificativa.
document.addEventListener("keydown", function (ev) {
  if (ev.key !== "Escape" || ev.defaultPrevented) return;
  var f = document.querySelector("#folha.fechando");
  if (!f || ev.ctrlKey || ev.metaKey || ev.altKey || document.querySelector("dialog[open]:not(#assistente)")) return;
  if (ev.target.closest && ev.target.closest("input,textarea,select")) { ev.target.blur(); return; }
  var v = f.querySelector("[data-voltar-fech]");
  if (v) { ev.preventDefault(); v.click(); }
});
document.addEventListener("htmx:afterSettle", function (ev) {
  var f = ev.detail.elt;
  if (!f || f.id !== "folha" || !f.classList.contains("fechando")) return;
  var alvo = f.querySelector(".nao-feito .chip") || f.querySelector("#destacar");
  if (alvo) alvo.focus({ preventScroll: true });
});
// Enquanto a folha fecha, a coluna ao lado fica esmaecida e fora do Tab e do leitor de tela.
document.addEventListener("htmx:afterSettle", function (ev) {
  if (!ev.detail.elt || ev.detail.elt.id !== "folha") return;
  var lado = document.querySelector(".hoje-v2 .lado-hoje");
  if (lado) lado.inert = ev.detail.elt.classList.contains("fechando");
});
// ===== Delegar (spec-delegacao-assistente.md 2.3): um popover só, de qualquer lugar =====
var delegarOrigem = null;
function prepararDelegar(b) {
  var f = document.getElementById("f-delegar");
  if (!f || !b) return;
  delegarOrigem = b;
  f.action = "/item/" + b.dataset.delegar + "/delegar";
  f.reset();
  var t = document.getElementById("delegar-tit");
  if (t) t.textContent = "Delegar: " + (b.dataset.titulo || "");
  var st = f.querySelector(".status"); if (st) st.remove();
  // Quem já recebeu itens parecidos aparece primeiro (memória, etapa 5).
  var sug = document.getElementById("delegar-sugestoes");
  if (sug) {
    sug.innerHTML = "";
    var item = b.dataset.delegar;
    fetch("/item/" + item + "/delegar/sugestoes", { headers: { "HX-Request": "true" } })
      .then(function (r) { return r.ok ? r.text() : ""; })
      .then(function (h) { if (f.action.indexOf("/item/" + item + "/") >= 0) sug.innerHTML = h; })
      .catch(function () {});
  }
}
document.addEventListener("click", function (ev) {
  var c = ev.target.closest && ev.target.closest("[data-sugere-quem]");
  if (!c) return;
  var q = document.querySelector("#f-delegar input[name=quem]");
  if (q) { q.value = c.dataset.sugereQuem; q.focus(); }
});
document.addEventListener("click", function (ev) {
  var b = ev.target.closest && ev.target.closest("[data-delegar]");
  if (b) prepararDelegar(b);
}, true);
document.addEventListener("toggle", function (ev) {
  if (ev.target.id !== "pop-delegar" || ev.newState !== "open") return;
  var q = ev.target.querySelector("input[name=quem]"); if (q) q.focus();
}, true);
document.addEventListener("input", function (ev) {
  if (ev.target.name === "cobrar_data") { var o = document.querySelector('#f-delegar input[name=cobrar_em][value=outra]'); if (o) o.checked = true; }
});
document.addEventListener("submit", async function (ev) {
  var f = ev.target;
  if (f.id !== "f-delegar") return;
  ev.preventDefault();
  var headers = JSON.parse(document.body.getAttribute("hx-headers") || "{}");
  headers["HX-Request"] = "true";
  headers["Content-Type"] = "application/x-www-form-urlencoded";
  var dados = new URLSearchParams(new FormData(f));
  var quem = dados.get("quem"), botao = f.querySelector("button[type=submit]");
  botao.disabled = true;
  try {
    var r = await fetch(f.action, { method: "POST", headers: headers, body: dados });
    if (r.status === 401) { location.assign("/entrar"); return; }
    if (!r.ok) {
      var st = f.querySelector(".status") || document.createElement("p");
      st.className = "status erro"; st.setAttribute("role", "alert"); st.textContent = (await r.text()).trim() || "Não foi possível delegar.";
      f.querySelector(".form-linha").before(st); return;
    }
    var pop = document.getElementById("pop-delegar"); if (pop && pop.hidePopover) pop.hidePopover();
    var url = r.headers.get("X-Desfazer"), id = (f.action.match(/item\/(\d+)\//) || [])[1];
    var cobrar = dados.get("cobrar_em") === "outra" ? dados.get("cobrar_data") : dados.get("cobrar_em");
    var dd = cobrar ? cobrar.split("-").reverse().slice(0, 2).join("/") : "";
    await atualizarDepoisDeDelegar();
    avisar("Delegado a " + quem + (dd ? " · cobrar em " + dd : ""), url ? { url: url, item: id } : null);
  } catch (_) {
    avisar("Não foi possível confirmar. Recarregue a página.");
  } finally { botao.disabled = false; }
});
async function atualizarDepoisDeDelegar() {
  var o = delegarOrigem;
  var painel = document.getElementById("painel");
  if (painel && painel.open && painelURL) { painelMudou = true; abrirPainel(painelURL); return; }
  if (document.getElementById("lista-tri")) {
    var itens = Array.from(document.querySelectorAll("#lista-tri .tri-item"));
    await atualizarTriagem(Math.max(itens.indexOf(itemLendo()), 0), null); return;
  }
  var tr = o && o.closest && o.closest("#fila-corpo tr");
  if (tr) { tr.remove(); return; }
  var folha = document.getElementById("folha");
  if (folha && !document.querySelector(".folha-grande")) {
    var h = JSON.parse(document.body.getAttribute("hx-headers") || "{}"); h["HX-Request"] = "true";
    var r = await fetch("/", { headers: h });
    if (r.ok) { var t = document.createElement("template"); t.innerHTML = (await r.text()).trim(); var nova = t.content.querySelector("#folha"); if (nova) { folha.replaceWith(nova); if (window.htmx) htmx.process(nova); sincronizarContadores(); } }
    return;
  }
  location.reload();
}
// Tecla D: na linha da folha focada e no painel do item.
document.addEventListener("keydown", function (ev) {
  if (ev.key.toLowerCase() !== "d" || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  if (ev.target.closest && ev.target.closest("input,textarea,select,[contenteditable]")) return;
  var painel = document.getElementById("painel"), pop = document.getElementById("pop-delegar");
  if (!pop || !pop.showPopover) return;
  var b = null, perto = null;
  if (painel && painel.open) { b = painel.querySelector("[data-delegar]"); perto = b; }
  else if (!document.querySelector("dialog[open]:not(#assistente)")) {
    var li = ev.target.closest && ev.target.closest("#folha .slot");
    if (li) { b = li.querySelector("[data-delegar]"); perto = li.querySelector("[data-linha-folha]"); }
  }
  if (!b) return;
  ev.preventDefault(); ev.stopImmediatePropagation();
  prepararDelegar(b); invocador = perto || b; pop.showPopover();
}, true);

// ===== Assistente (spec-delegacao-assistente.md 3): painel flutuante, não modal =====
function assistente() { return document.getElementById("assistente"); }
function rolarAssistente() { var m = document.getElementById("assist-msgs"); if (m) m.scrollTop = m.scrollHeight; }
async function carregarAssistente() {
  var r = await fetch("/assistente");
  if (r.redirected && new URL(r.url).pathname === "/entrar") return;
  if (!r.ok) return;
  trocarMsgsAssistente(await r.text());
}
function trocarMsgsAssistente(html) {
  var velho = document.getElementById("assist-msgs");
  var t = document.createElement("template"); t.innerHTML = html.trim();
  var novo = t.content.querySelector("#assist-msgs");
  if (velho && novo) { velho.replaceWith(novo); if (window.htmx) htmx.process(novo); rolarAssistente(); }
}
function abrirAssistente(rascunho, semFoco) {
  var d = assistente(); if (!d) return;
  if (!d.open) { d.show(); carregarAssistente(); }
  guardar("tars.assistente", "aberto");
  var tx = document.getElementById("assist-texto");
  if (tx) { if (rascunho) tx.value = rascunho; if (!semFoco) tx.focus(); }
}
function fecharAssistente() { var d = assistente(); if (d && d.open) d.close(); guardar("tars.assistente", ""); }
document.addEventListener("click", function (ev) {
  var b = ev.target.closest && ev.target.closest("[data-assistente]");
  if (b) {
    var pal = document.getElementById("dlg-paleta"), q = document.getElementById("paleta-q");
    var texto = pal && pal.open && q ? q.value.trim() : "";
    if (pal && pal.open) pal.close();
    abrirAssistente(texto); return;
  }
  if (ev.target.closest && ev.target.closest("[data-fecha-assistente]")) fecharAssistente();
});
document.addEventListener("keydown", function (ev) {
  var d = assistente(); if (!d) return;
  if (ev.key === "Escape" && d.open && d.contains(document.activeElement)) { ev.preventDefault(); fecharAssistente(); return; }
  if (ev.target.id === "assist-texto" && ev.key === "Enter" && !ev.shiftKey && !ev.isComposing) {
    ev.preventDefault(); var f = document.getElementById("f-assist"); if (f) f.requestSubmit(); return;
  }
  if (ev.key.toLowerCase() !== "a" || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  if (ev.target.closest && ev.target.closest("input,textarea,select,[contenteditable]")) return;
  if (document.querySelector("dialog[open]:not(#assistente)")) return;
  ev.preventDefault(); abrirAssistente("");
});
// O pedido leva a tela atual e o item aberto, para "delegue isto" funcionar.
document.addEventListener("htmx:configRequest", function (ev) {
  if (!ev.detail.elt || ev.detail.elt.id !== "f-assist") return;
  ev.detail.parameters.rota = location.pathname + location.search;
  var item = "", painel = document.getElementById("painel");
  if (painel && painel.open && painelURL) item = (painelURL.match(/\/item\/(\d+)/) || [])[1] || "";
  if (!item) { var l = document.getElementById("leitura"); if (l && l.dataset.itemId) item = l.dataset.itemId; }
  if (!item) { var m = location.pathname.match(/^\/item\/(\d+)/); if (m) item = m[1]; }
  ev.detail.parameters.item = item;
});
document.addEventListener("htmx:afterRequest", function (ev) {
  var elt = ev.detail.elt; if (!elt) return;
  if (elt.id === "f-assist" && ev.detail.successful) {
    elt.querySelector("textarea").value = ""; elt.querySelector("[name=confirmar]").value = "";
    var c = elt.querySelector(".assist-confirmar"); if (c) c.remove();
  }
  // Plano aprovado no painel: a tela de baixo mudou; recarrega (o painel reabre sozinho).
  var path = ev.detail.pathInfo && ev.detail.pathInfo.requestPath || "";
  if (ev.detail.successful && /\/ia\/plano\/\d+\/aprovar$/.test(path) && elt.closest && elt.closest("#assistente")) location.reload();
});
document.addEventListener("htmx:afterSettle", function (ev) { if (ev.detail.elt && ev.detail.elt.id === "assist-msgs") rolarAssistente(); });
// Documentos grandes: o servidor pede confirmação com o custo estimado.
document.addEventListener("htmx:responseError", function (ev) {
  var f = ev.detail.elt; if (!f || f.id !== "f-assist") return;
  var x = ev.detail.xhr;
  if (x.status === 413) {
    avisar(x.responseText.trim() || "Divida a mensagem ou envie-a como arquivo.");
    return;
  }
  if (x.status === 409 && x.getResponseHeader("X-Confirmar")) {
    var c = f.querySelector(".assist-confirmar") || document.createElement("div");
    c.className = "assist-confirmar"; c.innerHTML = "";
    var p = document.createElement("p"); p.textContent = x.getResponseHeader("X-Confirmar");
    var b = document.createElement("button"); b.type = "button"; b.className = "btn tinta peq"; b.textContent = "Enviar mesmo assim";
    b.addEventListener("click", function () { f.querySelector("[name=confirmar]").value = "1"; f.requestSubmit(); });
    c.append(p, b); f.prepend(c); return;
  }
  avisar("O TARS não respondeu. Tente de novo.");
});
async function entregarArquivo(arq) {
  var d = assistente(); if (!d || !arq) return;
  var h = JSON.parse(document.body.getAttribute("hx-headers") || "{}");
  var fd = new FormData(); fd.append("arquivo", arq);
  var st = document.getElementById("assist-pensando");
  if (st) { st.textContent = "Guardando " + arq.name + " na Biblioteca…"; st.classList.add("ativo"); }
  try {
    var r = await fetch("/assistente/arquivo", { method: "POST", headers: h, body: fd });
    if (!r.ok) { avisar((await r.text()).trim() || "Não foi possível guardar o arquivo."); return; }
    trocarMsgsAssistente(await r.text());
  } catch (_) { avisar("Não foi possível guardar o arquivo na Biblioteca."); }
  finally { if (st) { st.classList.remove("ativo"); st.textContent = "O TARS está pensando…"; } }
}
var escolherArquivo = document.getElementById("assist-escolher-arquivo");
var arquivoAssistente = document.getElementById("assist-arquivo");
if (escolherArquivo && arquivoAssistente) {
  escolherArquivo.addEventListener("click", function () { arquivoAssistente.click(); });
  arquivoAssistente.addEventListener("cancel", function () { escolherArquivo.focus(); });
  arquivoAssistente.addEventListener("change", function () {
    escolherArquivo.focus();
    Array.from(arquivoAssistente.files || []).forEach(entregarArquivo);
    arquivoAssistente.value = "";
  });
}

// O limite do servidor conta pontos de código, inclusive emoji de um caractere.
document.addEventListener("input", function (ev) {
  var campo = ev.target;
  var limite = Number(campo.dataset && campo.dataset.limiteCaracteres);
  if (!limite) return;
  campo.setCustomValidity(Array.from(campo.value.trim()).length > limite ? "Use até " + limite + " caracteres." : "");
});
document.addEventListener("dragover", function (ev) { var d = assistente(); if (d && d.open && d.contains(ev.target)) { ev.preventDefault(); d.classList.add("soltando"); } });
document.addEventListener("dragleave", function (ev) { var d = assistente(); if (d && ev.target === d) d.classList.remove("soltando"); });
document.addEventListener("drop", function (ev) {
  var d = assistente(); if (!d || !d.open || !d.contains(ev.target)) return;
  ev.preventDefault(); d.classList.remove("soltando");
  Array.from(ev.dataTransfer.files || []).forEach(entregarArquivo);
});
document.addEventListener("DOMContentLoaded", function () {
  try { if (localStorage.getItem("tars.assistente") === "aberto") abrirAssistente("", true); } catch (_) { /* opcional */ }
});
// Sino: depois de dispensar, o número nos botões acompanha a lista nova.
document.addEventListener("htmx:afterSwap", function (ev) {
  var l = document.getElementById("sino-lista");
  if (!l || !ev.target || (ev.target.id !== "sino-lista" && !ev.target.contains(l))) return;
  var n = parseInt(l.dataset.n || "0", 10), nivel = l.dataset.nivel || "";
  document.querySelectorAll("[data-sino-n]").forEach(function (b) {
    b.textContent = n ? String(n) : ""; b.hidden = !n; b.className = "sino-n" + (nivel ? " " + nivel : "");
  });
  document.querySelectorAll("[data-sino-botao]").forEach(function (b) { b.setAttribute("aria-label", n ? "Avisos: " + n : "Avisos"); });
});
// Overlays por cima de diálogo modal (15/11/2026): com o painel do item aberto
// (showModal), tudo fora dele fica inerte e os cliques num popover da moldura
// atravessavam para o painel. Antes de abrir, o popover vai para dentro do
// diálogo modal aberto; sem diálogo, volta para a página.
document.addEventListener("click", function (ev) {
  var b = ev.target.closest && ev.target.closest("[popovertarget]"); if (!b) return;
  var p = document.getElementById(b.getAttribute("popovertarget")); if (!p) return;
  var modais = Array.prototype.filter.call(document.querySelectorAll("dialog[open]"), function (d) { return d.matches(":modal"); });
  var dono = modais.length ? modais[modais.length - 1] : document.body;
  if (dono !== document.body) { if (!dono.contains(p)) dono.appendChild(p); }
  else if (p.parentElement !== document.body && p.closest("dialog") && !p.closest("dialog").open) document.body.appendChild(p);
}, true);
// Todo overlay fecha com um clique fora dele: o assistente e o menu de projeto
// (os popovers e os diálogos modais já fecham sozinhos).
document.addEventListener("pointerdown", function (ev) {
  var t = ev.target; if (!t.closest) return;
  document.querySelectorAll("details.menu-proj[open]").forEach(function (d) { if (!d.contains(t)) d.removeAttribute("open"); });
  var a = assistente();
  if (!a || !a.open || a.contains(t)) return;
  // Não fecha ao abrir o próprio assistente, nem quando o clique é num popover
  // ou diálogo aberto a partir dele.
  if (t.closest("[data-assistente],[popover],dialog[open]:not(#assistente)")) return;
  fecharAssistente();
});
// A folha só se destaca quando o dia fecha de fato (15/11/2026): o nome da
// transição entra no envio de /dia/fechar, não ao abrir o fechamento, para
// que Voltar não anime o destaque.
document.addEventListener("submit", function (ev) {
  var f = ev.target; if (!f.getAttribute) return;
  if (/\/dia\/fechar$/.test(f.getAttribute("action") || "")) { var fo = document.getElementById("folha"); if (fo) fo.classList.add("folha-sai"); }
}, true);
// "Pôr no dia" pela coluna de Hoje (15/11/2026): a folha é trocada sem
// transição de visualização (piscava vazia) e a linha nova ganha a animação
// de chegada.
document.addEventListener("htmx:afterSwap", function (ev) {
  var elt = ev.detail.requestConfig && ev.detail.requestConfig.elt;
  if (!elt || !elt.closest || !elt.closest("form[data-chega]")) return;
  var id = elt.closest("form").querySelector("[name=item_id]"); if (!id) return;
  var a = document.querySelector('#folha a[href="/item/' + id.value + '"]'), slot = a && a.closest(".slot");
  if (slot) slot.classList.add("chegou");
});
// ===== Mapa de projetos como grafo (15/11/2026) =====
// Força simples (repulsão, molas nas ligações, gravidade ao centro), sem
// biblioteca. O raio cresce um degrau por posição do grau (NoGrafo.Nivel).
(function () {
  var svg = document.getElementById("grafo");
  if (!svg || !svg.dataset.grafo) return;
  var dados; try { dados = JSON.parse(svg.dataset.grafo); } catch (e) { return; }
  var nos = dados.nos || [], arestas = dados.arestas || [];
  if (!nos.length) { svg.closest(".grafo-caixa").hidden = true; return; }
  var NS = "http://www.w3.org/2000/svg", mundo = document.getElementById("grafo-mundo");
  var gA = document.getElementById("grafo-arestas"), gN = document.getElementById("grafo-nos"), dica = document.getElementById("grafo-dica");
  var calmo = window.matchMedia && matchMedia("(prefers-reduced-motion: reduce)").matches;
  var por = {}, viz = {};
  function raio(n) { return 7 + Math.min(n.nivel, 9) * 4; }
  function corOk(c) { return /^#[0-9a-f]{6}$/i.test(c || "") ? c : null; }
  nos.forEach(function (n, i) {
    var ang = (i / nos.length) * Math.PI * 2, r = 60 + 14 * Math.sqrt(nos.length);
    n.x = Math.cos(ang) * r; n.y = Math.sin(ang) * r; n.vx = 0; n.vy = 0; n.r = raio(n);
    por[n.id] = n; viz[n.id] = {};
  });
  arestas = arestas.filter(function (a) { return por[a.a] && por[a.b]; });
  arestas.forEach(function (a) { viz[a.a][a.b] = true; viz[a.b][a.a] = true; });
  // Desenho
  arestas.forEach(function (a) {
    var l = document.createElementNS(NS, "line"); l.setAttribute("class", "g-aresta");
    l.setAttribute("stroke-width", String(Math.min(1 + a.peso / 3, 4))); a.el = l; gA.appendChild(l);
  });
  nos.forEach(function (n) {
    var g = document.createElementNS(NS, "g"); g.setAttribute("class", "g-no" + (n.concluido ? " concluido" : ""));
    g.setAttribute("tabindex", "0"); g.setAttribute("role", "link");
    g.setAttribute("aria-label", n.nome + ", " + n.grau + (n.grau === 1 ? " relação" : " relações") + (n.concluido ? ", concluído" : ""));
    var c = document.createElementNS(NS, "circle"); c.setAttribute("r", String(n.r));
    var cor = corOk(n.cor); if (cor && !n.concluido) c.style.setProperty("fill", cor);
    var t = document.createElementNS(NS, "text"); t.setAttribute("class", "g-rot"); t.setAttribute("y", String(n.r + 14)); t.textContent = n.nome;
    g.appendChild(c); g.appendChild(t); n.el = g; gN.appendChild(g);
  });
  function desenhar() {
    arestas.forEach(function (a) { var p = por[a.a], q = por[a.b];
      a.el.setAttribute("x1", p.x); a.el.setAttribute("y1", p.y); a.el.setAttribute("x2", q.x); a.el.setAttribute("y2", q.y); });
    nos.forEach(function (n) { n.el.setAttribute("transform", "translate(" + n.x + "," + n.y + ")"); });
  }
  // Simulação
  var calor = 1, preso = null;
  function passo() {
    var i, j, n, m, dx, dy, d2, d, f;
    for (i = 0; i < nos.length; i++) { n = nos[i];
      for (j = i + 1; j < nos.length; j++) { m = nos[j];
        dx = n.x - m.x; dy = n.y - m.y; d2 = dx * dx + dy * dy + 0.01; d = Math.sqrt(d2);
        f = 2600 / d2; n.vx += dx / d * f; n.vy += dy / d * f; m.vx -= dx / d * f; m.vy -= dy / d * f;
        var min = n.r + m.r + 12; if (d < min) { f = (min - d) * 0.5; n.vx += dx / d * f; n.vy += dy / d * f; m.vx -= dx / d * f; m.vy -= dy / d * f; }
      }
      n.vx -= n.x * 0.012; n.vy -= n.y * 0.012;
    }
    arestas.forEach(function (a) { var p = por[a.a], q = por[a.b];
      dx = q.x - p.x; dy = q.y - p.y; d = Math.sqrt(dx * dx + dy * dy) || 1; f = (d - 110) * 0.03;
      p.vx += dx / d * f; p.vy += dy / d * f; q.vx -= dx / d * f; q.vy -= dy / d * f; });
    nos.forEach(function (n) { if (n === preso) { n.vx = n.vy = 0; return; }
      n.vx *= 0.6; n.vy *= 0.6; n.x += n.vx * calor; n.y += n.vy * calor; });
    calor = Math.max(calor * 0.985, 0.02);
  }
  var rodando = false;
  function animar() { if (rodando) return; rodando = true; (function laco() {
    passo(); desenhar(); if (calor > 0.03 || preso) requestAnimationFrame(laco); else rodando = false; })(); }
  // Vista: centraliza e enquadra
  var vista = { x: 0, y: 0, k: 1 };
  function aplicarVista() { mundo.setAttribute("transform", "translate(" + vista.x + "," + vista.y + ") scale(" + vista.k + ")"); }
  function enquadrar() {
    var w = svg.clientWidth || 800, h = svg.clientHeight || 520, x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
    nos.forEach(function (n) { x0 = Math.min(x0, n.x - n.r); y0 = Math.min(y0, n.y - n.r); x1 = Math.max(x1, n.x + n.r); y1 = Math.max(y1, n.y + n.r + 18); });
    var k = Math.min(1.6, Math.min(w / (x1 - x0 + 160), h / (y1 - y0 + 100)));
    vista.k = k; vista.x = w / 2 - k * (x0 + x1) / 2; vista.y = h / 2 - k * (y0 + y1) / 2; aplicarVista();
  }
  if (calmo) { for (var t = 0; t < 400; t++) passo(); calor = 0.02; desenhar(); enquadrar(); }
  else { for (var t2 = 0; t2 < 120; t2++) passo(); desenhar(); enquadrar(); animar(); }
  function pontoNoMundo(ev) { var r = svg.getBoundingClientRect(); return { x: (ev.clientX - r.left - vista.x) / vista.k, y: (ev.clientY - r.top - vista.y) / vista.k }; }
  // Destaque e dica
  function destacar(n) {
    svg.classList.toggle("focando", !!n);
    nos.forEach(function (m) { m.el.classList.toggle("vizinho", !!n && (m === n || !!viz[n.id][m.id])); });
    arestas.forEach(function (a) { a.el.classList.toggle("vizinha", !!(n && (a.a === n.id || a.b === n.id))); });
  }
  function mostrarDica(n) {
    if (!n) { dica.hidden = true; return; }
    dica.textContent = "";
    var b = document.createElement("b"); b.textContent = n.nome; dica.appendChild(b);
    var s = document.createElement("span"); var dia = (n.concluido_em || "").split("-"), em = dia.length === 3 ? " em " + dia[2] + "/" + dia[1] + "/" + dia[0] : "";
    s.textContent = n.grau + (n.grau === 1 ? " relação" : " relações") + (n.concluido ? " · concluído" + em : (n.estado === "pausado" ? " · pausado" : "")); dica.appendChild(s);
    if (n.frase) { var f = document.createElement("small"); f.textContent = n.frase; dica.appendChild(f); }
    dica.hidden = false;
    var caixa = svg.getBoundingClientRect(), pai = svg.parentElement.getBoundingClientRect();
    var x = caixa.left - pai.left + vista.x + n.x * vista.k, y = caixa.top - pai.top + vista.y + (n.y - n.r) * vista.k;
    dica.style.left = Math.max(8, Math.min(x - dica.offsetWidth / 2, pai.width - dica.offsetWidth - 8)) + "px";
    dica.style.top = Math.max(4, y - dica.offsetHeight - 10) + "px";
  }
  function noDe(el) { var g = el.closest && el.closest(".g-no"); if (!g) return null; for (var i = 0; i < nos.length; i++) if (nos[i].el === g) return nos[i]; return null; }
  svg.addEventListener("pointerover", function (ev) { var n = noDe(ev.target); if (n && !arrasto) { destacar(n); mostrarDica(n); } });
  svg.addEventListener("pointerout", function (ev) { var n = noDe(ev.target); if (n && !arrasto && !(ev.relatedTarget && n.el.contains(ev.relatedTarget))) { destacar(null); mostrarDica(null); } });
  svg.addEventListener("focusin", function (ev) { var n = noDe(ev.target); if (n) { destacar(n); mostrarDica(n); } });
  svg.addEventListener("focusout", function () { destacar(null); mostrarDica(null); });
  svg.addEventListener("keydown", function (ev) { var n = noDe(ev.target); if (n && ev.key === "Enter") location.assign("/projetos/" + n.id); });
  // Arrastar nó, arrastar fundo, roda para aproximar
  var arrasto = null;
  svg.addEventListener("pointerdown", function (ev) {
    if (ev.button) return;
    var n = noDe(ev.target), p = pontoNoMundo(ev);
    arrasto = { n: n, x0: ev.clientX, y0: ev.clientY, vx: vista.x, vy: vista.y, dx: n ? p.x - n.x : 0, dy: n ? p.y - n.y : 0, moveu: false };
    if (n) { preso = n; calor = Math.max(calor, 0.5); animar(); }
    svg.setPointerCapture(ev.pointerId); svg.classList.add("arrastando");
  });
  svg.addEventListener("pointermove", function (ev) {
    if (!arrasto) return;
    if (Math.abs(ev.clientX - arrasto.x0) + Math.abs(ev.clientY - arrasto.y0) > 4) arrasto.moveu = true;
    if (arrasto.n) { var p = pontoNoMundo(ev); arrasto.n.x = p.x - arrasto.dx; arrasto.n.y = p.y - arrasto.dy; mostrarDica(arrasto.n); }
    else { vista.x = arrasto.vx + ev.clientX - arrasto.x0; vista.y = arrasto.vy + ev.clientY - arrasto.y0; aplicarVista(); }
  });
  function soltar(ev) {
    if (!arrasto) return;
    var a = arrasto; arrasto = null; preso = null; svg.classList.remove("arrastando");
    if (a.n && !a.moveu && ev.type === "pointerup") location.assign("/projetos/" + a.n.id);
  }
  svg.addEventListener("pointerup", soltar); svg.addEventListener("pointercancel", soltar);
  svg.addEventListener("wheel", function (ev) {
    ev.preventDefault();
    var r = svg.getBoundingClientRect(), mx = ev.clientX - r.left, my = ev.clientY - r.top;
    var k = Math.max(0.3, Math.min(3, vista.k * (ev.deltaY < 0 ? 1.12 : 1 / 1.12)));
    vista.x = mx - (mx - vista.x) * k / vista.k; vista.y = my - (my - vista.y) * k / vista.k; vista.k = k; aplicarVista(); mostrarDica(null);
  }, { passive: false });
})();

// Sem resposta do servidor (TARS fechado, PC dormindo): a ação não pode sumir em silêncio.
["htmx:sendError", "htmx:timeout"].forEach(function (nome) {
  document.addEventListener(nome, function () {
    avisar("O TARS não respondeu. Confira se ele está aberto e tente de novo.");
  });
});
// Formulário comum (sem htmx) enviado duas vezes por clique duplo: o segundo envio é ignorado.
document.addEventListener("submit", function (ev) {
  var f = ev.target;
  if (ev.defaultPrevented || !f || f.tagName !== "FORM") return;
  if ((f.getAttribute("method") || "get").toLowerCase() !== "post" || f.matches("[hx-post],[hx-get],[hx-put],[hx-delete],[data-ocupado]")) return;
  if (f.dataset.enviado) { ev.preventDefault(); return; }
  f.dataset.enviado = "1";
  f.setAttribute("aria-busy", "true");
  // Respostas que baixam um arquivo não saem da página: libera para um novo envio de propósito.
  setTimeout(function () { delete f.dataset.enviado; f.removeAttribute("aria-busy"); }, 4000);
});
window.addEventListener("pageshow", function () {
  document.querySelectorAll("form[data-enviado]").forEach(function (f) { delete f.dataset.enviado; f.removeAttribute("aria-busy"); });
});

// A folha traz a própria contagem; o subtítulo do Hoje e a lateral seguem a folha depois de cada troca.
function sincronizarContadores() {
  var f = document.getElementById("folha");
  if (!f || !f.hasAttribute("data-total")) return;
  var feitos = parseInt(f.dataset.feitos, 10) || 0, total = parseInt(f.dataset.total, 10) || 0, fechado = f.hasAttribute("data-fechado");
  var n = document.getElementById("cont-hoje");
  if (n) {
    n.textContent = fechado ? "fechado" : (total ? feitos + "/" + total : "");
    n.hidden = !fechado && !total;
  }
  var sub = document.getElementById("hoje-sub");
  if (sub) sub.textContent = fechado ? "Dia fechado" + (f.dataset.fechado ? " às " + f.dataset.fechado : "") : feitos + " de " + total + (total === 1 ? " feito" : " feitos");
}
document.addEventListener("htmx:afterSettle", function (ev) {
  if (ev.detail.elt && (ev.detail.elt.id === "folha" || (ev.detail.elt.querySelector && ev.detail.elt.querySelector("#folha")))) sincronizarContadores();
});

// Editor de prompt: só os campos que a recorrência escolhida usa ficam à vista.
// Os outros saem do envio (disabled), para não sugerirem outra agenda.
function mostrarCamposAgenda() {
  var sel = document.getElementById("p-quando");
  if (!sel) return;
  var form = sel.form || document;
  form.querySelectorAll("[data-agenda]").forEach(function (el) {
    var usa = el.getAttribute("data-agenda").split(" ").indexOf(sel.value) >= 0;
    el.hidden = !usa;
    el.querySelectorAll("input,select").forEach(function (c) { c.disabled = !usa; });
  });
}
document.addEventListener("change", function (ev) { if (ev.target.id === "p-quando") mostrarCamposAgenda(); });
document.addEventListener("DOMContentLoaded", mostrarCamposAgenda);

// Seleção em massa das listas. Cada tela tem uma barra .lote-v2[data-lote] com id;
// os itens marcáveis são input[name=id][form=<id da barra>]. A barra só aparece com
// algo marcado, mostra a contagem e desabilita as ações que pedem marcados.
// data-marcar-todos=<id da barra> no cabeçalho marca ou desmarca a lista inteira.
function atualizarLotes() {
  document.querySelectorAll('[data-lote][id]').forEach(function (barra) {
    var marcaveis = Array.from(document.querySelectorAll('input[name="id"][form="' + barra.getAttribute("id") + '"]'));
    var n = marcaveis.filter(function (c) { return c.checked; }).length;
    barra.classList.toggle('ativo', n > 0);
    barra.setAttribute('data-n', n);
    var conta = barra.querySelector('.conta-sel');
    if (conta) conta.textContent = n === 1 ? '1 marcado' : n + ' marcados';
    barra.querySelectorAll('[data-com-marcados]').forEach(function (b) { b.disabled = n === 0; });
    marcaveis.forEach(function (c) {
      var linha = c.closest('tr, li');
      if (linha) linha.classList.toggle('marcado', c.checked);
    });
    document.querySelectorAll('input[data-marcar-todos="' + barra.getAttribute("id") + '"]').forEach(function (todas) {
      todas.checked = n > 0 && n === marcaveis.length;
      todas.indeterminate = n > 0 && n < marcaveis.length;
    });
  });
}
document.addEventListener('change', function (ev) {
  var alvo = ev.target;
  if (!alvo || !alvo.matches) return;
  if (alvo.matches('input[data-marcar-todos]')) {
    document.querySelectorAll('input[name="id"][form="' + alvo.getAttribute('data-marcar-todos') + '"]').forEach(function (c) { c.checked = alvo.checked; });
    atualizarLotes();
  } else if (alvo.matches('input[name="id"][form]')) {
    atualizarLotes();
  }
});
document.addEventListener('htmx:afterSettle', atualizarLotes);
document.addEventListener('DOMContentLoaded', atualizarLotes);
