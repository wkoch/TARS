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

// Serializa leitura/alteração/gravação, inclusive entre mensagens de frames e alarmes.
let filaOperacoes = Promise.resolve();
function serializarFila(operacao) {
  const resultado = filaOperacoes.then(operacao);
  filaOperacoes = resultado.catch(function () {});
  return resultado;
}
async function guardarNaFila(corpo) {
  const fila = await lerFila();
  fila.push({ id: crypto.randomUUID(), corpo: corpo, em: new Date().toISOString() });
  while (fila.length > FILA_MAX) fila.shift();
  await chrome.storage.local.set({ fila: fila, filaN: fila.length });
}
function enfileirar(corpo) {
  return serializarFila(function () { return guardarNaFila(corpo); });
}

async function guardarUltimos(capturas) {
  const cfg = await chrome.storage.local.get(["ultimos"]);
  const ultimos = cfg.ultimos || {};
  const agora = new Date().toISOString();
  for (const cap of capturas || []) {
    if (cap.ignorada) continue;
    ultimos[cap.lista] = { quando: agora, linhas: cap.linhas, erro: null };
  }
  await chrome.storage.local.set({ ultimos: ultimos });
}

// Diagnóstico estrutural: lista fechada de campos, sem HTML, URL, filtros ou token.
function guardarDiagnostico(msg, remetente) {
  const d = msg.estrutura || {};
  const ids = ["tabela_minhas_pendencias_protocolos", "tabela_pendencias_documentos_nao_protocolados", "tabela_protocolos_local", "table_elements_inbox"];
  const estados = ["captura preparada", "sem mudanças", "nenhuma lista encontrada", "extensão indisponível; recarregue a página", "falha ao ler a estrutura da página"];
  const numero = v => Number.isSafeInteger(v) && v >= 0 ? Math.min(v, 1000000) : 0;
  return serializarFila(async function () {
    const cfg = await chrome.storage.local.get(["diagnosticos"]);
    const chave = numero(remetente.tab && remetente.tab.id) + ":" + numero(remetente.frameId);
    const lista = (cfg.diagnosticos || []).filter(v => v.quadroId !== chave);
    lista.push({quadroId: chave, quando: new Date().toISOString(),
      fonte: d.fonte === "eprotocolo" ? "eprotocolo" : "workflow",
      pronta: ["loading", "interactive", "complete"].includes(d.pronta) ? d.pronta : "desconhecida",
      quadro: d.quadro === "principal" ? "principal" : "interno",
      estado: estados.includes(d.estado) ? d.estado : "desconhecido",
      tabelas: (Array.isArray(d.tabelas) ? d.tabelas : []).filter(v => ids.includes(v.id)).slice(0,4).map(v => ({id:v.id,linhas:numero(v.linhas),colunas:numero(v.colunas)}))});
    await chrome.storage.local.set({diagnosticos:lista.slice(-20)});
    return {ok:true};
  });
}
async function diagnosticoEnvio(corpo, estado, http) {
  const fonte = corpo.fonte === "eprotocolo" ? "eprotocolo" : "workflow";
  await serializarFila(async function () {
    const cfg = await chrome.storage.local.get(["envios"]);
    const envios = cfg.envios || {};
    envios[fonte] = {quando:new Date().toISOString(),estado:estado,http:http || 0};
    await chrome.storage.local.set({envios:envios});
  });
}

async function transmitirAoTars(corpo) {
  const token = await lerToken();
  if (!token) {
    await chrome.storage.local.set({ detalheStatus: "configure o token na página de opções" });
    await diagnosticoEnvio(corpo, "configure o token", 0);
    return { ok: false, erro: "sem token" };
  }
  const controle = new AbortController();
  const limite = setTimeout(function () { controle.abort(); }, 30000);
  try {
    const resp = await fetch("http://127.0.0.1:7878/captura", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-TARS-Token": token },
      body: JSON.stringify(corpo), signal: controle.signal
    });
    if (!resp.ok) {
      await diagnosticoEnvio(corpo, "TARS recusou; captura permanece na fila", resp.status);
      return { ok: false, erro: "TARS respondeu " + resp.status };
    }
    const dados = await resp.json();
    await guardarUltimos(dados.capturas);
    await diagnosticoEnvio(corpo, "TARS recebeu", resp.status);
    return { ok: true, dados: dados };
  } catch (erroRede) {
    await diagnosticoEnvio(corpo, "TARS indisponível; captura permanece na fila", 0);
    return { ok: false, erro: "TARS não respondeu; captura guardada na fila" };
  } finally { clearTimeout(limite); }
}
// Persiste antes de enviar; uma interrupção deixa a captura disponível para nova tentativa.
async function enviarAoTars(corpo) {
  await enfileirar(corpo);
  return descarregarFila();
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

async function drenarFila() {
  let resultado = { ok: true };
  while (true) {
    const item = await serializarFila(async function () {
      const fila = await lerFila();
      if (fila.length === 0) return null;
      // Migra também as capturas guardadas por versões anteriores da extensão.
      if (!fila[0].id) {
        fila[0].id = crypto.randomUUID();
        await chrome.storage.local.set({ fila: fila, filaN: fila.length });
      }
      return fila[0];
    });
    if (!item) return resultado;
    resultado = await transmitirAoTars(item.corpo);
    if (!resultado.ok) return resultado;
    await serializarFila(async function () {
      const fila = (await lerFila()).filter(function (v) { return v.id !== item.id; });
      await chrome.storage.local.set({ fila: fila, filaN: fila.length });
    });
  }
}
// A rede tem sua própria fila: esperar resposta não impede persistir uma nova captura.
let filaEnvios = Promise.resolve();
function descarregarFila() {
  const resultado = filaEnvios.then(drenarFila);
  filaEnvios = resultado.catch(function () {});
  return resultado;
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
  if (msg && msg.tipo === "diagnostico") {
    guardarDiagnostico(msg, remetente).then(responder);
    return true;
  }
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
