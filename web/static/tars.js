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
