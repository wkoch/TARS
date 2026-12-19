const { test } = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { readFileSync } = require('node:fs');
const { join } = require('node:path');
const vm = require('node:vm');

const arquivo = join(__dirname, 'opcoes.js');

function elemento() {
  return {
    children: [], dataset: {}, value: '',
    get firstChild() { return this.children[0]; },
    appendChild(child) { this.children.push(child); },
    append(...filhos) { this.children.push(...filhos); },
    removeChild(child) { this.children.splice(this.children.indexOf(child), 1); },
    replaceChildren() { this.children = []; },
    setAttribute(n, v) { this[n] = v; },
    addEventListener(n, fn) { this[n] = fn; },
  };
}

async function ambiente(estado = {}) {
  const ids = new Map();
  const get = id => {
    if (!ids.has(id)) ids.set(id, elemento());
    return ids.get(id);
  };
  const chamadas = { fetch: [], permissoes: [], acoes: [], clipboard: [] };
  const controles = { autorizar: true, status: 200, falhar: false, clipboard: true, mensagem: { ok: true } };
  vm.runInNewContext(readFileSync(arquivo, 'utf8'), {
    URL, crypto: { randomUUID }, document: { getElementById: get, createElement: elemento },
    navigator: { clipboard: { async writeText(v) {
      if (!controles.clipboard) throw new Error('sem permissão');
      chamadas.clipboard.push(v);
    } } },
    fetch: async (u, o) => {
      chamadas.fetch.push([u, o]);
      if (controles.falhar) throw new Error('Falha de rede');
      return { ok: controles.status === 200, status: controles.status };
    },
    chrome: {
      storage: { local: {
        async get(keys) { return Object.fromEntries(keys.map(key => [key, estado[key]])); },
        async set(values) { Object.assign(estado, values); }
      } },
      permissions: { async request(p) { chamadas.permissoes.push(p.origins[0]); return controles.autorizar; } },
      runtime: { getManifest: () => ({ version: '0.3.0' }), async sendMessage(m) {
        chamadas.acoes.push(m);
        if (controles.mensagem === null) throw new Error('falha ao atualizar');
        return controles.mensagem;
      } }
    }
  }, { filename: arquivo });
  await new Promise(setImmediate);
  return { get, chamadas, controles, estado };
}

test('pareamento pede permissão para HTTPS e conserva o mesmo identificador ao testar', async () => {
  const a = await ambiente();
  assert.equal(a.get('servidor').value, 'http://127.0.0.1:7878');
  a.get('servidor').value = 'http://tars.example.test';
  a.get('token').value = 'token-ficticio';
  await a.get('salvar').click();
  assert.match(a.get('estado').textContent, /HTTPS/);
  a.get('servidor').value = 'https://tars.example.test/painel';
  await a.get('salvar').click();
  assert.equal(a.estado.token, undefined);
  a.get('servidor').value = 'https://tars.example.test';
  a.get('token').value = '';
  await a.get('salvar').click();
  assert.match(a.get('estado').textContent, /Cole o token/);
  a.get('token').value = 'token-ficticio';
  a.controles.autorizar = false;
  await a.get('testar').click();
  assert.equal(a.chamadas.fetch.length, 0);
  assert.equal(a.estado.token, undefined);
  a.controles.autorizar = true;
  await a.get('salvar').click();
  const pareamento = a.estado.pareamento;
  assert.ok(pareamento);
  await a.get('testar').click();
  assert.equal(a.estado.pareamento, pareamento);
  assert.equal(a.chamadas.fetch[0][0], 'https://tars.example.test/captura/pendentes');
  assert.equal(a.chamadas.fetch[0][1].redirect, 'error');
  assert.equal(a.chamadas.fetch[0][1].headers['X-TARS-Token'], 'token-ficticio');
  a.controles.status = 401;
  await a.get('testar').click();
  assert.match(a.get('estado').textContent, /401/);
  a.controles.falhar = true;
  await a.get('testar').click();
  assert.match(a.get('estado').textContent, /Falha de rede/);
});

test('fila e quarentena permitem conferir e reenviar capturas sem expor o token no diagnóstico', async () => {
  const a = await ambiente({
    token: 'token-ficticio', servidor: 'https://tars.example.test',
    ultimos: { chamados: { linhas: 2 }, assinaturas: { erro: 'inválida' } },
    filaN: 3, filaRetentativa: { erro: 'fora de rede' }, detalheStatus: 'sessão expirada',
    quarentena: [
      { id: 'a', corpo: { fonte: 'eprotocolo' }, em: '2026-12-07', motivo: 'HTML recusado' },
      { id: 'b', corpo: { fonte: 'workflow' }, em: '2026-12-07', motivo: 'Origem recusada' },
    ]
  });
  assert.equal(a.get('token').value, 'token-ficticio');
  assert.match(a.get('statusDetalhe').textContent, /fila: 3.*fora de rede/);
  assert.equal(a.get('capturasRecusadas').hidden, false);
  const primeiro = a.get('quarentena').children[0];
  assert.match(primeiro.children[0].textContent, /eProtocolo.*HTML recusado/);
  primeiro.children[1].click();
  await new Promise(setImmediate);
  assert.equal(a.chamadas.acoes[0].id, 'a');
  assert.equal(a.chamadas.acoes[0].acao, 'reenviar');
  a.controles.mensagem = null;
  a.get('reenviarFila').click({ currentTarget: a.get('reenviarFila') });
  await new Promise(setImmediate);
  assert.match(a.get('estadoFila').textContent, /Não foi possível/);
  assert.equal(a.get('reenviarFila').disabled, false);
  await a.get('copiarDiagnostico').click();
  assert.doesNotMatch(a.chamadas.clipboard[0], /token-ficticio|HTML recusado/);
  a.controles.clipboard = false;
  await a.get('copiarDiagnostico').click();
  assert.match(a.get('estadoDiagnostico').textContent, /Ctrl\+C/);
});
