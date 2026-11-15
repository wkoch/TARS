// opcoes.js — página de opções do TARS leitor: token, teste e último resultado.
(function () {
  "use strict";

  var BASE = "http://127.0.0.1:7878";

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

  async function carregar() {
    const cfg = await chrome.storage.local.get(["token", "ultimos", "detalheStatus", "filaN"]);
    if (cfg.token) {
      document.getElementById("token").value = cfg.token;
    }
    mostrarUltimos(cfg.ultimos || {});
    const partes = [];
    if (cfg.detalheStatus) {
      partes.push(String(cfg.detalheStatus));
    }
    if (cfg.filaN) {
      partes.push("fila: " + cfg.filaN);
    }
    document.getElementById("statusDetalhe").textContent = partes.join(" · ");
  }

  document.getElementById("salvar").addEventListener("click", async function () {
    const token = document.getElementById("token").value.trim();
    await chrome.storage.local.set({ token: token });
    document.getElementById("estado").textContent = "Token guardado neste navegador.";
  });

  document.getElementById("testar").addEventListener("click", async function () {
    const token = document.getElementById("token").value.trim();
    const estado = document.getElementById("estado");
    estado.textContent = "Testando…";
    try {
      const resp = await fetch(BASE + "/captura/pendentes", {
        method: "GET",
        headers: { "X-TARS-Token": token }
      });
      if (resp.ok) {
        estado.textContent = "ok: o TARS respondeu com esse token.";
      } else {
        estado.textContent = "erro " + resp.status + ": confira o token.";
      }
    } catch (e) {
      estado.textContent = "erro: o TARS não respondeu em " + BASE + ".";
    }
  });

  async function diagnostico() {
    const cfg = await chrome.storage.local.get(["diagnosticos", "envios", "filaN"]);
    const seguro = {versao: chrome.runtime.getManifest().version, paginas:cfg.diagnosticos || [], envios:cfg.envios || {}, fila:cfg.filaN || 0};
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
  carregar();
})();
