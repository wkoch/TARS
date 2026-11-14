// tars.js: utilidades próprias da interface.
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
document.addEventListener("change", function (ev) {
  if (ev.target.matches && ev.target.matches("#f-abrir input[type=checkbox]")) espelhar();
});
function espelhar() {
  var f = document.getElementById("f-abrir"), folha = document.getElementById("folha");
  if (!f || !folha) return;
  var chk = Array.prototype.slice.call(f.querySelectorAll('input[type=checkbox][name=id]:checked')), vagas = folha.querySelectorAll(".slot.vazia,.slot.chegou");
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
// Mantém a aba atual à vista quando a navegação precisa rolar no celular.
document.addEventListener("DOMContentLoaded",function(){
 document.querySelectorAll("nav.abas,nav.nav").forEach(function(nav){
  var atual=nav.querySelector("[aria-current]");
  if(atual && nav.scrollWidth>nav.clientWidth){nav.scrollLeft+=atual.getBoundingClientRect().left-nav.getBoundingClientRect().left-(nav.clientWidth-atual.clientWidth)/2;}
 });
});

// Lixeira: prepara identidades fixas, pede um único aceite e volta à mesma lista.
function botoesLixeira() {
  document.querySelectorAll('[data-mover-lixeira]').forEach(function(b) { b.disabled = false; });
}
function recadoLixeira(texto, erro) {
  var alvo = document.getElementById('erro-acao');
  if (!alvo) return;
  alvo.className = erro ? 'status erro' : 'status';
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
function garantirRevisaoTriagem(focar) {
  var lista = document.getElementById('lista-tri');
  if (!lista) return;
  var aberta = lista.querySelector('.tri-revisao[open]');
  if (!aberta) { aberta = lista.querySelector('.tri-revisao'); if (aberta) aberta.open = true; }
  if (aberta) {
    carregarRevisaoTriagem(aberta, false);
    if (focar) aberta.querySelector('summary').focus({ preventScroll: true });
  }
}
document.addEventListener('DOMContentLoaded', function() {
  var telaPequena = window.matchMedia('(max-width: 44rem)');
  function ajustarFerramentas() { document.querySelectorAll('.tri-ferramentas').forEach(function(el) { el.open = !telaPequena.matches; }); }
  ajustarFerramentas();
  telaPequena.addEventListener('change', ajustarFerramentas);
  garantirRevisaoTriagem(false);
});
document.addEventListener('change', function(ev) {
  if (!ev.target.matches('#lista-tri input[name=id]')) return;
  var lote = document.getElementById('triagem-lote');
  if (!lote) return;
  var quantidade = document.querySelectorAll('#lista-tri input[name=id]:checked').length;
  lote.querySelector('summary').textContent = 'Ações dos marcados' + (quantidade ? ' · ' + quantidade : '');
  if (quantidade) lote.open = true;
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
  if (!resposta.ok) throw new Error('A ação terminou, mas não foi possível atualizar a lista. Atualize a página.');
  var documento = new DOMParser().parseFromString(await resposta.text(), 'text/html');
  for (var id of ['lista-tri', 'abas', 'triagem-totais']) {
    var antigo = document.getElementById(id), novo = documento.getElementById(id);
    if (antigo && novo) { antigo.replaceWith(novo); if (window.htmx) htmx.process(novo); }
  }
  var nav = document.querySelector('.nav a[href="/triagem"]'), novaNav = documento.querySelector('.nav a[href="/triagem"]');
  if (nav && novaNav) nav.replaceWith(novaNav);
  var lote = document.getElementById('triagem-lote');
  if (lote) lote.hidden = !documento.querySelector('.tri-item');
  var itens = Array.from(document.querySelectorAll('#lista-tri .tri-item'));
  itens.forEach(function(item) { var el = item.querySelector('input[name=id]'); if (el) el.checked = marcados.includes(el.value); });
  var proximo = manterID ? itens.find(function(el) { return el.dataset.itemId === manterID; }) : null;
  proximo = proximo || itens[indice] || itens[0];
  document.querySelectorAll('.tri-revisao[open]').forEach(function(el) { el.open = false; });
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
  var linha = form.closest('.tri-item'), details = form.closest('.tri-revisao');
  var indice = Array.from(document.querySelectorAll('#lista-tri .tri-item')).indexOf(linha);
  var controles = Array.from(document.querySelectorAll('.tri-acoes button,[data-mover-lixeira]')).map(function(el) { return { el: el, disabled: el.disabled }; });
  var dados = new URLSearchParams(new FormData(form));
  var botao = ev.submitter, rotulo = botao && botao.querySelector('[data-rotulo]');
  var original = rotulo ? rotulo.textContent : '';
  controles.forEach(function(c) { c.el.disabled = true; });
  form.setAttribute('aria-busy', 'true');
  if (rotulo) rotulo.textContent = 'Aguarde…';
  recadoLixeira('', false);
  var recadoLocal=details.querySelector('[data-revisao-status]');if(recadoLocal){recadoLocal.textContent='';recadoLocal.className='status';}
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
    recadoLixeira(texto, false);
  } catch (erro) {
    var mensagem = erro.message;
    if (erro instanceof TypeError || erro instanceof SyntaxError) mensagem = concluida ? 'A ação terminou. Atualize a lista para conferir o resultado.' : 'Não foi possível confirmar o resultado. Confira o Expresso antes de repetir.';
    var local=details.isConnected&&details.querySelector('[data-revisao-status]');
    if(local){local.className='status erro';local.setAttribute('role','alert');local.textContent=mensagem;}else{recadoLixeira(mensagem,true);}
  } finally {
    acaoTriagemPendente = false;
    form.removeAttribute('aria-busy');
    controles.forEach(function(c) { c.el.disabled = c.disabled; });
    if (rotulo) rotulo.textContent = original;
  }
});
