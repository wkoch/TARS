const { test } = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const path = require("node:path");
const crypto = require("node:crypto");
function ambiente(fetchImpl) {
 const estado = { fila: [], filaN: 0, token: "falso" };
 const listener = { addListener() {} };
 const contexto = { crypto, AbortController, setTimeout, clearTimeout, fetch: fetchImpl,
  chrome: { storage: { local: {
   async get(chaves) { const out={};for(const k of chaves)out[k]=structuredClone(estado[k]);return out; },
   async set(valores) { Object.assign(estado,structuredClone(valores)); }
  } }, runtime: { onMessage:listener,onInstalled:listener,onStartup:listener }, alarms:{ onAlarm:listener,create(){} } }
 };
 vm.createContext(contexto);
 vm.runInContext(fs.readFileSync(path.join(__dirname,"servico.js"),"utf8"),contexto);
 return { estado, rodar: codigo => vm.runInContext(codigo,contexto) };
}
test("duas capturas simultâneas permanecem na fila offline",async()=>{
 const a=ambiente(async()=>{throw Error("offline");});
 await a.rodar("Promise.all([enviarAoTars({id:1}),enviarAoTars({id:2})])");
 assert.equal(a.estado.filaN,2);
 assert.deepEqual(Array.from(a.estado.fila,x=>x.corpo.id),[1,2]);
});
test("a captura só sai do storage depois da confirmação",async()=>{
 let liberar;const pendente=new Promise(r=>liberar=r);
 const a=ambiente(async()=>{await pendente;return{ok:true,json:async()=>({capturas:[]})};});
 await a.rodar("enfileirar({id:1})");
 const envio=a.rodar("descarregarFila()");
 await new Promise(r=>setImmediate(r));
 assert.equal(a.estado.filaN,1);
 liberar();await envio;
 assert.equal(a.estado.filaN,0);
});
test("retoma após reinício com a mesma captura persistida",async()=>{
 const a=ambiente(async()=>{throw Error("interrompido");});
 await a.rodar("enviarAoTars({id:1})");
 const enviados=[];
 const b=ambiente(async(url,op)=>{enviados.push(JSON.parse(op.body).id);return{ok:true,json:async()=>({capturas:[]})};});
 b.estado.fila=structuredClone(a.estado.fila);b.estado.filaN=1;
 await b.rodar("descarregarFila()");assert.deepEqual(enviados,[1]);assert.equal(b.estado.filaN,0);
});

test("nova captura é persistida enquanto a rede aguarda",async()=>{
 let liberar;const pendente=new Promise(r=>liberar=r);
 const enviados=[];
 const a=ambiente(async(url,op)=>{enviados.push(JSON.parse(op.body).id);await pendente;return{ok:true,json:async()=>({capturas:[]})};});
 const um=a.rodar("enviarAoTars({id:1})");
 await new Promise(r=>setImmediate(r));
 const dois=a.rodar("enviarAoTars({id:2})");
 await new Promise(r=>setImmediate(r));
 assert.equal(a.estado.filaN,2);
 liberar();await Promise.all([um,dois]);
 assert.deepEqual(enviados,[1,2]);assert.equal(a.estado.filaN,0);
});
