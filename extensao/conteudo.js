// conteudo.js — TARS leitor.
// Só lê: observa a página, copia o HTML das listas e manda ao service worker.
// Não clica, não preenche campo, não envia formulário, não lê cookie, não usa rede.
(function () {
  "use strict";

  var PARTES = [
    "tabela_minhas_pendencias_protocolos",
    "tabela_pendencias_documentos_nao_protocolados",
    "tabela_protocolos_local",
    "table_elements_inbox"
  ];

  var ULTIMOS = {};
  var temporizador = null;

  function hashSimples(texto) {
    var h = 5381;
    for (var i = 0; i < texto.length; i++) {
      h = ((h << 5) + h + texto.charCodeAt(i)) | 0;
    }
    return String(h);
  }

  function limparClone(raiz) {
    var lixo = raiz.querySelectorAll("script, style, iframe, noscript");
    for (var i = 0; i < lixo.length; i++) {
      if (lixo[i].parentNode) {
        lixo[i].parentNode.removeChild(lixo[i]);
      }
    }
    var todos = raiz.querySelectorAll("*");
    for (var j = 0; j < todos.length; j++) {
      var attrs = todos[j].attributes;
      for (var k = attrs.length - 1; k >= 0; k--) {
        if (attrs[k].name.slice(0, 2) === "on") {
          todos[j].removeAttribute(attrs[k].name);
        }
      }
    }
    var passeio = document.createTreeWalker(raiz, NodeFilter.SHOW_COMMENT, null, false);
    var comentarios = [];
    while (passeio.nextNode()) {
      comentarios.push(passeio.currentNode);
    }
    for (var m = 0; m < comentarios.length; m++) {
      if (comentarios[m].parentNode) {
        comentarios[m].parentNode.removeChild(comentarios[m]);
      }
    }
  }

  function recipienteDaTabela(tabela) {
    var caixa = tabela.closest("div.table-responsive-md") ||
      tabela.closest("div.table-responsive") ||
      tabela.parentElement ||
      tabela;
    var pai = caixa.parentElement;
    if (pai && pai.querySelectorAll("#barra_paginacao").length > 0) {
      return pai;
    }
    return caixa;
  }

  function lerFormulario() {
    var form = {};
    var codLocal = document.querySelector("#codLocal");
    if (codLocal && codLocal.value !== undefined) {
      form.codLocal = codLocal.value;
    }
    var radios = ["indProcessoLocal", "tipoProcessoLocal", "indProcesso"];
    for (var i = 0; i < radios.length; i++) {
      var marcado = document.querySelector('input[name="' + radios[i] + '"]:checked');
      if (marcado) {
        form[radios[i]] = marcado.value;
      }
    }
    var ano = document.querySelector("#anoFiltro");
    if (ano && ano.value !== undefined) {
      form.anoFiltro = ano.value;
    }
    return form;
  }

  function ehDetalheChamado(href) {
    return href.indexOf("menuaction=workflow.run_activity.go") !== -1 &&
      href.indexOf("activity_id=984") !== -1;
  }

  function coletar() {
    var href = String(location.href);
    var partes = {};
    for (var i = 0; i < PARTES.length; i++) {
      var tabela = document.getElementById(PARTES[i]);
      if (!tabela) {
        continue;
      }
      var rec = recipienteDaTabela(tabela);
      var clone = rec.cloneNode(true);
      limparClone(clone);
      var html = clone.outerHTML;
      var h = hashSimples(PARTES[i] + "|" + html);
      if (ULTIMOS[PARTES[i]] === h) {
        continue;
      }
      ULTIMOS[PARTES[i]] = h;
      partes[PARTES[i]] = html;
    }
    if (ehDetalheChamado(href) && document.body) {
      var corpoDetalhe = document.body.cloneNode(true);
      limparClone(corpoDetalhe);
      var htmlDetalhe = corpoDetalhe.outerHTML;
      var hd = hashSimples("detalhe|" + htmlDetalhe);
      if (ULTIMOS.detalhe !== hd) {
        ULTIMOS.detalhe = hd;
        partes.detalhe = htmlDetalhe;
      }
    }
    if (Object.keys(partes).length === 0) {
      return;
    }
    var fonte = href.indexOf("eprotocolo") !== -1 ? "eprotocolo" : "workflow";
    chrome.runtime.sendMessage({
      tipo: "captura",
      corpo: {
        fonte: fonte,
        url: href,
        capturado_em: new Date().toISOString(),
        partes: partes,
        formulario: lerFormulario()
      }
    });
  }

  function agendar() {
    if (temporizador !== null) {
      clearTimeout(temporizador);
    }
    temporizador = setTimeout(function () {
      temporizador = null;
      try {
        coletar();
      } catch (ignorado) {
        temporizador = null;
      }
    }, 1500);
  }

  var observador = new MutationObserver(function () {
    agendar();
  });
  if (document.documentElement) {
    observador.observe(document.documentElement, { childList: true, subtree: true });
  }
  agendar();
})();
