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
