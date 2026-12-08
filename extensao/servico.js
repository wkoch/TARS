// servico.js — service worker do TARS leitor: recebe as capturas e manda ao TARS.
const URL_DETALHE = /^https:\/\/expresso\.pr\.gov\.br\/index\.php\?menuaction=workflow\.run_activity\.go&iid=\d+&activity_id=984$/;
const BASE_TARS = "http://127.0.0.1:7878";
const FILA_MAX = 20;
const REJEICOES = {
  400: "O formato da captura é inválido.",
  413: "A captura ultrapassa o tamanho permitido.",
  422: "O TARS não conseguiu ler esta captura."
};

// Atalho para o GET de pendentes; as chamadas diretas ficam em
// enviarAoTars e buscarDetalheChamado.
const obter = globalThis.fetch.bind(globalThis);

async function lerPareamento() {
  const cfg = await chrome.storage.local.get(["token", "servidor", "pareamento"]);
  return { token: cfg.token || "", servidor: cfg.servidor || BASE_TARS, id: cfg.pareamento || "" };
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
async function guardarNaFila(corpo, pareamento) {
  const fila = await lerFila();
  if (fila.length >= FILA_MAX) throw new Error("fila cheia");
  fila.push({ id: crypto.randomUUID(), pareamento: pareamento ?? (await lerPareamento()).id, corpo: corpo, em: new Date().toISOString() });
  await chrome.storage.local.set({ fila: fila, filaN: fila.length });
  return fila[fila.length - 1].id;
}
function enfileirar(corpo, pareamento) {
  return serializarFila(function () { return guardarNaFila(corpo, pareamento); });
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

async function transmitirAoTars(corpo, pareamento) {
  const { token, servidor, id } = await lerPareamento();
  if ((pareamento || "") !== id) return { ok: false, permanente: true, erro: "Captura de outro pareamento; recarregue a página de origem." };
  if (!token) {
    await chrome.storage.local.set({ detalheStatus: "configure o token na página de opções" });
    await diagnosticoEnvio(corpo, "configure o token", 0);
    return { ok: false, erro: "sem token" };
  }
  const controle = new AbortController();
  const limite = setTimeout(function () { controle.abort(); }, 30000);
  try {
    const resp = await fetch(servidor + "/captura", {
      redirect: "error",
      method: "POST",
      headers: { "Content-Type": "application/json", "X-TARS-Token": token },
      body: JSON.stringify(corpo), signal: controle.signal
    });
    if (!resp.ok) {
      const motivo = REJEICOES[resp.status];
      const acesso = resp.status === 401 || resp.status === 403;
      const erro = motivo || (acesso ? "Confira o token e a autorização do TARS." : "TARS respondeu " + resp.status);
      await diagnosticoEnvio(corpo, motivo ? "TARS recusou o conteúdo" : erro, resp.status);
      const retryAfter = resp.headers && resp.headers.get("Retry-After");
      return { ok: false, permanente: Boolean(motivo), erro: erro, http: resp.status, retryAfter: retryAfter };
    }
    const dados = await resp.json();
    const aviso = (dados.capturas || []).find(cap => cap.ignorada && cap.aviso);
    if (aviso) {
      await diagnosticoEnvio(corpo, "TARS recusou a data da captura", resp.status);
      return { ok: false, permanente: true, erro: aviso.aviso, http: resp.status };
    }
    await guardarUltimos(dados.capturas);
    await diagnosticoEnvio(corpo, "TARS recebeu", resp.status);
    return { ok: true, dados: dados };
  } catch (erroRede) {
    await diagnosticoEnvio(corpo, "TARS indisponível; captura permanece na fila", 0);
    return { ok: false, erro: "TARS não respondeu; captura guardada na fila" };
  } finally { clearTimeout(limite); }
}
// Persiste antes de enviar; uma interrupção deixa a captura disponível para nova tentativa.
async function enviarAoTars(corpo, pareamento) {
  pareamento ??= (await lerPareamento()).id;
  let id;
  try {
    id = await enfileirar(corpo, pareamento);
  } catch (_) {
    // Uma fila no limite pode voltar a aceitar capturas depois de um envio.
    await descarregarFila();
    try {
      id = await enfileirar(corpo, pareamento);
    } catch (_) {
      const erro = "Não foi possível guardar a captura. Confira a fila nas opções do TARS leitor.";
      await diagnosticoEnvio(corpo, erro, 0).catch(function () {});
      return { ok: false, guardada: false, erro: erro };
    }
  }
  return acompanharCaptura(id);
}

async function acompanharCaptura(id, forcar = false) {
  const resultado = await descarregarFila(forcar);
  const cfg = await chrome.storage.local.get(["quarentena"]);
  const separada = (cfg.quarentena || []).find(item => item.id === id);
  return separada ? { ok: false, erro: separada.motivo } : resultado;
}

async function buscarDetalheChamado(iid, pareamento) {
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
  }, pareamento);
}

function proximaRetentativa(item, anterior, resultado) {
  const tentativas = anterior && anterior.id === item.id ? anterior.tentativas + 1 : 1;
  const agora = Date.now();
  let espera = Math.min(600000, 15000 * 2 ** Math.min(tentativas - 1, 6));
  const http = resultado.http;
  if (http === 401 || http === 403 || resultado.erro === "sem token") espera = 600000;
  if (http === 429 && resultado.retryAfter) {
    const valor = resultado.retryAfter;
    const ate = /^\d+$/.test(valor) ? agora + Number(valor) * 1000 : Date.parse(valor);
    if (Number.isFinite(ate)) espera = Math.max(espera, ate - agora);
  }
  return { id: item.id, tentativas: tentativas, em: agora, ate: agora + espera, erro: resultado.erro };
}

async function drenarFila(forcar) {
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
    const cfg = await chrome.storage.local.get(["filaRetentativa"]);
    const anterior = cfg.filaRetentativa;
    const agora = Date.now();
    if (!forcar && anterior && anterior.id === item.id && anterior.em <= agora && anterior.ate > agora) {
      return { ok: false, erro: anterior.erro };
    }
    resultado = await transmitirAoTars(item.corpo, item.pareamento);
    if (!resultado.ok && !resultado.permanente) {
      await chrome.storage.local.set({ filaRetentativa: proximaRetentativa(item, anterior, resultado) });
      return resultado;
    }
    await serializarFila(async function () {
      const fila = (await lerFila()).filter(function (v) { return v.id !== item.id; });
      const mudancas = { fila: fila, filaN: fila.length, filaRetentativa: null };
      if (resultado.permanente) {
        const cfg = await chrome.storage.local.get(["quarentena"]);
        mudancas.quarentena = (cfg.quarentena || []).concat({ ...item, motivo: resultado.erro, http: resultado.http });
      }
      await chrome.storage.local.set(mudancas);
    });
  }
}
// A rede tem sua própria fila: esperar resposta não impede persistir uma nova captura.
let filaEnvios = Promise.resolve();
function descarregarFila(forcar = false) {
  const resultado = filaEnvios.then(function () { return drenarFila(forcar); });
  filaEnvios = resultado.catch(function () {});
  return resultado;
}

async function resolverQuarentena(acao, id) {
  const alterou = await serializarFila(async function () {
    const cfg = await chrome.storage.local.get(["fila", "quarentena"]);
    const quarentena = cfg.quarentena || [];
    const item = quarentena.find(v => v.id === id);
    if (!item) return false;
    const fila = cfg.fila || [];
    if (acao === "reenviar") {
      if (fila.length >= FILA_MAX) return false;
      fila.push({ id: item.id, corpo: item.corpo, em: item.em });
    }
    await chrome.storage.local.set({ fila: fila, filaN: fila.length, quarentena: quarentena.filter(v => v.id !== id) });
    return true;
  });
  if (!alterou) return { ok: false, erro: "A captura mudou ou a fila está cheia. Confira o estado e tente de novo." };
  if (acao === "reenviar") return acompanharCaptura(id, true);
  return { ok: true };
}

async function rotinaDetalhe() {
  await descarregarFila();
  const { token, servidor, id } = await lerPareamento();
  if (!token) {
    return;
  }
  let iids = [];
  try {
    const resp = await obter(servidor + "/captura/pendentes", {
      redirect: "error",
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
    if ((await lerPareamento()).id !== id) return;
    const resultado = await buscarDetalheChamado(iids[i], id);
    if (resultado && resultado.sessaoExpirada) {
      return;
    }
  }
}

chrome.runtime.onMessage.addListener(function (msg, remetente, responder) {
  if (msg && remetente.url && remetente.url === chrome.runtime.getURL("opcoes.html")) {
    if (msg.tipo === "reenviarFila") {
      descarregarFila(true).then(responder, falhaStorage(responder));
      return true;
    }
    if (msg.tipo === "quarentena" && ["reenviar", "excluir"].includes(msg.acao)) {
      resolverQuarentena(msg.acao, msg.id).then(responder, falhaStorage(responder));
      return true;
    }
  }
  if (msg && msg.tipo === "diagnostico") {
    guardarDiagnostico(msg, remetente).then(responder);
    return true;
  }
  if (msg && msg.tipo === "captura" && msg.corpo) {
    enviarAoTars(msg.corpo).then(responder, falhaStorage(responder));
    return true;
  }
  return false;
});

function falhaStorage(responder) {
  return function () { responder({ ok: false, erro: "Não foi possível atualizar a fila da extensão." }); };
}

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
