// tema.js: aplica o tema escolhido antes de pintar a página e recolhe a barra lateral lembrada.
(function () {
  try {
    var t = localStorage.getItem("tars.tema");
    if (t === "light" || t === "dark") document.documentElement.setAttribute("data-theme", t);
    if (localStorage.getItem("tars.lateral") === "recolhida") document.documentElement.classList.add("lateral-recolhida");
  } catch (_) { /* Sem armazenamento, segue o sistema. */ }
})();
