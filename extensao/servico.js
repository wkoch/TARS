// servico.js — service worker do TARS leitor: recebe as capturas e manda ao TARS.
const URL_DETALHE = /^https:\/\/expresso\.pr\.gov\.br\/index\.php\?menuaction=workflow\.run_activity\.go&iid=\d+&activity_id=984$/;
const BASE_TARS = "http://127.0.0.1:7878";
const FILA_MAX = 20;

// Atalho para o GET de pendentes; as chamadas diretas ficam em
// enviarAoTars e buscarDetalheChamado.
const obter = globalThis.fetch.bind(globalThis);

async function lerToken() {
  const cfg = await chrome.storage.local.get(["token"]);
  return cfg.token || "";
}

async function lerFila() {
  const cfg = await chrome.storage.local.get(["fila"]);
  return cfg.fila || [];
}

async function enfileirar(corpo) {
  const fila = await lerFila();
  fila.push({ corpo: corpo, em: new Date().toISOString() });
  while (fila.length > FILA_MAX) {
    fila.shift();
  }
  await chrome.storage.local.set({ fila: fila, filaN: fila.length });
}

async function guardarUltimos(capturas) {
  const cfg = await chrome.storage.local.get(["ultimos"]);
  const ultimos = cfg.ultimos || {};
  const agora = new Date().toISOString();
  for (const cap of capturas || []) {
    ultimos[cap.lista] = { quando: agora, linhas: cap.linhas, erro: null };
  }
  await chrome.storage.local.set({ ultimos: ultimos });
}

async function enviarAoTars(corpo) {
  const token = await lerToken();
  if (!token) {
    await chrome.storage.local.set({ detalheStatus: "configure o token na página de opções" });
    await enfileirar(corpo);
    return { ok: false, erro: "sem token" };
  }
  let resp;
  try {
    resp = await fetch("http://127.0.0.1:7878/captura", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-TARS-Token": token },
      body: JSON.stringify(corpo)
    });
  } catch (erroRede) {
    await enfileirar(corpo);
    return { ok: false, erro: "TARS não respondeu; captura guardada na fila" };
  }
  if (!resp.ok) {
    await enfileirar(corpo);
    return { ok: false, erro: "TARS respondeu " + resp.status };
  }
  const dados = await resp.json();
  await guardarUltimos(dados.capturas);
  return { ok: true, dados: dados };
}

async function buscarDetalheChamado(iid) {
  const url = "https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=" +
    encodeURIComponent(String(iid)) + "&activity_id=984";
  if (!URL_DETALHE.test(url)) {
    return { ok: false, erro: "URL fora do padrão esperado" };
  }
  let texto;
  try {
    const resp = await fetch(url, { method: "GET", credentials: "include" });
    texto = await resp.text();
  } catch (erroRede) {
    return { ok: false, erro: "falha de rede no Expresso" };
  }
  if (texto.indexOf("Dados da Ocorrência") === -1) {
    await chrome.storage.local.set({ detalheStatus: "sessão do Expresso expirada" });
    return { ok: false, sessaoExpirada: true };
  }
  return enviarAoTars({
    fonte: "workflow",
    url: url,
    capturado_em: new Date().toISOString(),
    partes: { detalhe: texto },
    formulario: {}
  });
}

async function descarregarFila() {
  const fila = await lerFila();
  if (fila.length === 0) {
    return;
  }
  await chrome.storage.local.set({ fila: [], filaN: 0 });
  for (const item of fila) {
    await enviarAoTars(item.corpo);
  }
}

async function rotinaDetalhe() {
  await descarregarFila();
  const token = await lerToken();
  if (!token) {
    return;
  }
  let iids = [];
  try {
    const resp = await obter(BASE_TARS + "/captura/pendentes", {
      method: "GET",
      headers: { "X-TARS-Token": token }
    });
    if (!resp.ok) {
      return;
    }
    const dados = await resp.json();
    iids = (dados.iids || []).slice(0, 10);
  } catch (erroRede) {
    return;
  }
  for (let i = 0; i < iids.length; i++) {
    if (i > 0) {
      await new Promise(function (acorda) {
        setTimeout(acorda, 3000);
      });
    }
    const resultado = await buscarDetalheChamado(iids[i]);
    if (resultado && resultado.sessaoExpirada) {
      return;
    }
  }
}

chrome.runtime.onMessage.addListener(function (msg, remetente, responder) {
  if (msg && msg.tipo === "captura" && msg.corpo) {
    enviarAoTars(msg.corpo).then(function (r) {
      responder(r);
    });
    return true;
  }
  return false;
});

chrome.alarms.onAlarm.addListener(function (alarme) {
  if (alarme && alarme.name === "tars-detalhe") {
    rotinaDetalhe();
  }
});

function armarAlarme() {
  chrome.alarms.create("tars-detalhe", { periodInMinutes: 10 });
}

chrome.runtime.onInstalled.addListener(armarAlarme);
chrome.runtime.onStartup.addListener(armarAlarme);
