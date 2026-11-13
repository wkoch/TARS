// tars.js: utilidades próprias da interface (seção 11). Até 50 linhas.
function copiarNumeros(id) {
  var el = document.getElementById(id);
  if (!el) return;
  var texto = el.innerText || el.textContent || "";
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(texto).catch(function () { selecionarTexto(el); });
    return;
  }
  selecionarTexto(el);
}
function selecionarTexto(el) {
  var r = document.createRange();
  r.selectNodeContents(el);
  var s = window.getSelection();
  s.removeAllRanges();
  s.addRange(r);
}
function copiarToken() {
  var el = document.getElementById("token-novo");
  if (!el) return;
  var texto = el.innerText || el.textContent || "";
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(texto).catch(function () { selecionarTexto(el); });
  } else {
    selecionarTexto(el);
  }
}
