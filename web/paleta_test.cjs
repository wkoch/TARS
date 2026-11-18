const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

// Exercita os ouvintes do script embarcado com uma paleta e duas opções.
function paleta() {
  const eventos = new Map();
  const dlg = { open: true };
  function elemento(id) {
    const atributos = new Map();
    return {
      id, tagName: "A", cliques: 0,
      setAttribute: (nome, valor) => atributos.set(nome, valor),
      getAttribute: nome => atributos.get(nome),
      removeAttribute: nome => atributos.delete(nome),
      scrollIntoView() {},
      click() { this.cliques++; },
      closest() { return null; }
    };
  }
  const campo = elemento("paleta-q");
  campo.value = "";
  const opcoes = [elemento(""), elemento("")];
  const document = {
    body: { addEventListener() {} },
    addEventListener(nome, fn) {
      if (!eventos.has(nome)) eventos.set(nome, []);
      eventos.get(nome).push(fn);
    },
    getElementById: id => ({ "dlg-paleta": dlg, "paleta-q": campo })[id] || null,
    querySelector: seletor => seletor.startsWith("dialog[open]") && dlg.open ? dlg : null,
    querySelectorAll: seletor => seletor === "#paleta-r .op" ? opcoes : []
  };
  const script = fs.readFileSync(path.join(__dirname, "static", "tars.js"), "utf8");
  vm.runInNewContext(script, { document, window: { addEventListener() {} } });
  function enviar(nome, ev) {
    for (const fn of eventos.get(nome)) fn(ev);
  }
  function tecla(key, target) {
    const ev = { key, target, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; } };
    enviar("keydown", ev);
    return ev.defaultPrevented;
  }
  return { campo, opcoes, tecla, filtrar: () => enviar("input", { target: campo }) };
}

test("paleta anuncia a opção visível e respeita o controle que recebeu Tab", () => {
  const { campo, opcoes, tecla, filtrar } = paleta();
  filtrar();
  assert.equal(campo.getAttribute("aria-activedescendant"), opcoes[0].id);
  assert.equal(tecla("ArrowDown", campo), true);
  assert.equal(campo.getAttribute("aria-activedescendant"), opcoes[1].id);
  assert.equal(opcoes[1].getAttribute("aria-selected"), "true");
  assert.equal(tecla("Enter", campo), true);
  assert.equal(opcoes[1].cliques, 1);
  assert.equal(tecla("Enter", opcoes[0]), false);
  assert.equal(opcoes[1].cliques, 1);
  opcoes.forEach(opcao => { opcao.hidden = true; });
  filtrar();
  assert.equal(campo.getAttribute("aria-activedescendant"), undefined);
  assert.ok(opcoes.every(o => o.getAttribute("aria-selected") === "false"));
});
