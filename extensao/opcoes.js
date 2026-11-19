// opcoes.js — página de opções do TARS leitor: token, teste e último resultado.
(function () {
  "use strict";

  var BASE = "http://127.0.0.1:7878";

  // Mostra o resultado de salvar/testar; o tom ("ok", "erro" ou "") só muda a cor.
  function tom(tipo, texto) {
    var el = document.getElementById("estado");
    el.dataset.tom = tipo;
    el.textContent = texto;
  }

  function mostrarUltimos(ultimos) {
    var corpo = document.getElementById("ultimos");
    while (corpo.firstChild) {
      corpo.removeChild(corpo.firstChild);
    }
    var listas = Object.keys(ultimos).sort();
    if (listas.length === 0) {
      var vazio = document.createElement("tr");
      var cel = document.createElement("td");
      cel.setAttribute("colspan", "4");
      cel.textContent = "Nenhuma captura enviada ainda.";
      vazio.appendChild(cel);
      corpo.appendChild(vazio);
      return;
    }
    listas.forEach(function (lista) {
      var info = ultimos[lista] || {};
      var linha = document.createElement("tr");
      var valores = [
        lista,
        info.quando || "—",
        info.linhas === undefined ? "—" : String(info.linhas),
        info.erro || "—"
      ];
      valores.forEach(function (v) {
        var td = document.createElement("td");
        td.textContent = v;
        linha.appendChild(td);
      });
      corpo.appendChild(linha);
    });
  }

  async function carregar(inicial = false) {
    const cfg = await chrome.storage.local.get(["token", "ultimos", "detalheStatus", "filaN", "filaRetentativa", "quarentena"]);
    if (inicial && cfg.token) {
      document.getElementById("token").value = cfg.token;
    }
    mostrarUltimos(cfg.ultimos || {});
    const partes = [];
    if (cfg.detalheStatus) {
      partes.push(String(cfg.detalheStatus));
    }
    if (cfg.filaN) {
      partes.push("fila: " + cfg.filaN);
      if (cfg.filaRetentativa) partes.push(cfg.filaRetentativa.erro);
    }
    document.getElementById("statusDetalhe").textContent = partes.join(" · ");
    document.getElementById("reenviarFila").hidden = !cfg.filaN;
    mostrarQuarentena(cfg.quarentena || []);
  }

  function mostrarQuarentena(capturas) {
    const lista = document.getElementById("quarentena");
    lista.replaceChildren();
    document.getElementById("capturasRecusadas").hidden = capturas.length === 0;
    for (const captura of capturas) {
      const linha = document.createElement("li");
      const descricao = document.createElement("p");
      const fonte = captura.corpo.fonte === "eprotocolo" ? "eProtocolo" : "Workflow";
      const quando = new Date(captura.em).toLocaleString("pt-BR");
      descricao.textContent = fonte + " · " + quando + " · " + captura.motivo;
      linha.append(descricao);
      for (const [acao, rotulo] of [["reenviar", "Tentar reenviar"], ["excluir", "Excluir captura"]]) {
        const botao = document.createElement("button");
        botao.type = "button";
        botao.textContent = rotulo;
        botao.setAttribute("aria-label", rotulo + " de " + fonte + " de " + quando);
        botao.addEventListener("click", function () {
          atualizarFila(botao, { tipo: "quarentena", acao: acao, id: captura.id });
        });
        linha.append(botao, " ");
      }
      lista.append(linha);
    }
  }

  async function atualizarFila(botao, pedido) {
    const estado = document.getElementById("estadoFila");
    botao.disabled = true;
    try {
      const resposta = await chrome.runtime.sendMessage(pedido);
      estado.textContent = resposta.ok ? "Fila atualizada." : resposta.erro;
      await carregar();
    } catch (_) {
      estado.textContent = "Não foi possível atualizar a fila. Tente novamente.";
    } finally {
      botao.disabled = false;
    }
  }
  document.getElementById("reenviarFila").addEventListener("click", function (ev) {
    atualizarFila(ev.currentTarget, { tipo: "reenviarFila" });
  });

  document.getElementById("salvar").addEventListener("click", async function () {
    const token = document.getElementById("token").value.trim();
    await chrome.storage.local.set({ token: token });
    tom("ok", "Token guardado neste navegador.");
  });

  document.getElementById("testar").addEventListener("click", async function () {
    const token = document.getElementById("token").value.trim();
    tom("", "Testando…");
    try {
      const resp = await fetch(BASE + "/captura/pendentes", {
        method: "GET",
        headers: { "X-TARS-Token": token }
      });
      if (resp.ok) {
        tom("ok", "ok: o TARS respondeu com esse token.");
      } else {
        tom("erro", "erro " + resp.status + ": confira o token.");
      }
    } catch (e) {
      tom("erro", "erro: o TARS não respondeu em " + BASE + ".");
    }
  });

  async function diagnostico() {
    const cfg = await chrome.storage.local.get(["diagnosticos", "envios", "filaN", "quarentena"]);
    const seguro = {versao: chrome.runtime.getManifest().version, paginas:cfg.diagnosticos || [], envios:cfg.envios || {}, fila:cfg.filaN || 0, quarentena:(cfg.quarentena || []).length};
    document.getElementById("diagnostico").textContent = JSON.stringify(seguro, null, 2);
  }
  document.getElementById("diagnosticar").addEventListener("click", diagnostico);
  document.getElementById("copiarDiagnostico").addEventListener("click", async function () {
    await diagnostico();
    try {
      await navigator.clipboard.writeText(document.getElementById("diagnostico").textContent);
      document.getElementById("estadoDiagnostico").textContent = "Diagnóstico copiado.";
    } catch (e) {
      document.getElementById("estadoDiagnostico").textContent = "Selecione o diagnóstico acima e copie com Ctrl+C.";
    }
  });
  diagnostico();
  carregar(true);
})();
