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
  var ultimoDiagnostico = "";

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
          var tramite = attrs[k].value.match(/recusarTramitePendencia\('([0-9]+)'\)/);
          if (tramite) todos[j].setAttribute("data-tramite", tramite[1]);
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

  function clonarTabela(tabela) {
    // Somente a lista e sua paginação; nunca o formulário ou o cabeçalho da conta.
    var caixa = tabela.closest("div.table-responsive-md") ||
      tabela.closest("div.table-responsive") || tabela.parentElement || tabela;
    var raiz = document.createElement("div");
    var barras = caixa.querySelectorAll("#barra_paginacao");
    if (!barras.length && caixa.parentElement) {
      barras = caixa.parentElement.querySelectorAll("#barra_paginacao");
    }
    if (barras.length) raiz.appendChild(barras[0].cloneNode(true));
    raiz.appendChild(tabela.cloneNode(true));
    limparClone(raiz);
    return raiz;
  }

  function diagnosticar(tabelas, estado) {
    var estrutura = {
      fonte: location.hostname === "www.eprotocolo.pr.gov.br" ? "eprotocolo" : "workflow",
      pronta: document.readyState,
      quadro: window === window.top ? "principal" : "interno",
      tabelas: tabelas,
      estado: estado
    };
    var chave = JSON.stringify(estrutura);
    if (chave === ultimoDiagnostico) return;
    ultimoDiagnostico = chave;
    chrome.runtime.sendMessage({tipo: "diagnostico", estrutura: estrutura}).catch(function () {});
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
    var tabelas = [];
    var formulario = lerFormulario();
    var escopo = JSON.stringify(formulario);
    for (var i = 0; i < PARTES.length; i++) {
      var tabela = document.getElementById(PARTES[i]);
      if (!tabela) {
        delete ULTIMOS[PARTES[i]];
        continue;
      }
      tabelas.push({id: PARTES[i], linhas: tabela.rows.length, colunas: tabela.rows[0] ? tabela.rows[0].cells.length : 0});
      var clone = clonarTabela(tabela);
      var html = clone.outerHTML;
      var h = hashSimples(PARTES[i] + "|" + escopo + "|" + html);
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
    diagnosticar(tabelas, Object.keys(partes).length ? "captura preparada" : tabelas.length ? "sem mudanças" : "nenhuma lista encontrada");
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
        formulario: formulario
      }
    }).then(function (resposta) {
      if (resposta && resposta.guardada === false) {
        for (var parte in partes) delete ULTIMOS[parte];
      }
    }).catch(function () {
      ULTIMOS = {};
      diagnosticar(tabelas, "extensão indisponível; recarregue a página");
    });
  }

  function agendar() {
    if (temporizador !== null) {
      return; // Limite de espera: mutações contínuas não adiam a coleta.
    }
    temporizador = setTimeout(function () {
      temporizador = null;
      try {
        coletar();
      } catch (ignorado) {
        diagnosticar([], "falha ao ler a estrutura da página");
      }
    }, 1500);
  }

  var observador = new MutationObserver(function () {
    agendar();
  });
  if (document.documentElement) {
    observador.observe(document.documentElement, { childList: true, subtree: true });
  }
  document.addEventListener("change", agendar, true);
  agendar();
})();
