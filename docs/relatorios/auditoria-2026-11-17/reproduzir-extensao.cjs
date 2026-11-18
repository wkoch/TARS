// Critério ainda não atendido (F05). Usa somente mocks e dados inventados.
// Executar da raiz: node --test docs/relatorios/auditoria-2026-11-17/reproduzir-extensao.cjs
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const crypto = require('node:crypto');

test('F05: uma captura recusada com 422 não deve bloquear as seguintes', async () => {
  const estado = { fila: [], filaN: 0, token: 'token-inventado' };
  const enviadas = [];
  const evento = { addListener() {} };
  const ambiente = {
    crypto, AbortController, setTimeout, clearTimeout,
    fetch: async (_url, opcoes) => {
      const corpo = JSON.parse(opcoes.body);
      enviadas.push(corpo.marca);
      return {
        ok: corpo.marca === 'valida',
        status: corpo.marca === 'valida' ? 200 : 422,
        json: async () => ({ capturas: [] })
      };
    },
    chrome: {
      storage: { local: {
        async get(chaves) {
          return Object.fromEntries(chaves.map(chave => [chave, structuredClone(estado[chave])]));
        },
        async set(valores) { Object.assign(estado, structuredClone(valores)); }
      } },
      runtime: { onMessage: evento, onInstalled: evento, onStartup: evento },
      alarms: { onAlarm: evento, create() {} }
    }
  };
  vm.createContext(ambiente);
  const arquivo = path.resolve(__dirname, '../../../extensao/servico.js');
  vm.runInContext(fs.readFileSync(arquivo, 'utf8'), ambiente, { filename: arquivo });
  await vm.runInContext(`enviarAoTars({marca:'invalida',fonte:'workflow',partes:{detalhe:'inválido'},formulario:{}})`, ambiente);
  await vm.runInContext(`enviarAoTars({marca:'valida',fonte:'workflow',partes:{detalhe:'válido'},formulario:{}})`, ambiente);
  assert.ok(enviadas.includes('valida'), `a captura válida não foi tentada; envios=${JSON.stringify(enviadas)}, fila=${estado.filaN}`);
});
