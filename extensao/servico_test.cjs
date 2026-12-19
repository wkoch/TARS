const { test } = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const path = require("node:path");
const crypto = require("node:crypto");
function ambiente(fetchImpl) {
 const estado = { fila: [], filaN: 0, token: "falso" };
 const eventos = {};
 const alarmes = [];
 const listener = nome => ({addListener(fn) { eventos[nome]=fn; }});
 const contexto = { crypto, AbortController, setTimeout, clearTimeout, fetch: fetchImpl,
  chrome: { storage: { local: {
   async get(chaves) { const out={};for(const k of chaves)out[k]=structuredClone(estado[k]);return out; },
   async set(valores) { Object.assign(estado,structuredClone(valores)); }
  } }, runtime: { onMessage:listener("mensagem"),onInstalled:listener("instalacao"),onStartup:listener("inicio"),getURL: nome => "chrome-extension://teste/" + nome }, alarms:{ onAlarm:listener("alarme"),create(nome,opcoes){alarmes.push({nome,opcoes});} } }
 };
 vm.createContext(contexto);
 vm.runInContext(fs.readFileSync(path.join(__dirname,"servico.js"),"utf8"),contexto,{filename:path.join(__dirname,"servico.js")});
 return { estado, eventos, alarmes, rodar: codigo => vm.runInContext(codigo,contexto) };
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

test("sem token conserva a captura e orienta a configuração",async()=>{
 let chamadas=0;
 const a=ambiente(async()=>{chamadas++;throw Error("não deveria enviar");});
 a.estado.token="";
 const r=await a.rodar("enviarAoTars({id:1})");
 assert.equal(r.ok,false);assert.equal(chamadas,0);assert.equal(a.estado.filaN,1);
 assert.match(a.estado.detalheStatus,/configure o token/);
});
test("erro HTTP preserva o lote e captura ignorada não recua o último resultado",async()=>{
 let falhar=true;
 const a=ambiente(async()=>falhar?{ok:false,status:503}:{ok:true,json:async()=>({capturas:[{lista:"chamados",linhas:1,ignorada:true}]})});
 a.estado.ultimos={chamados:{quando:"2026-11-14T10:00:00Z",linhas:4,erro:null}};
 assert.equal((await a.rodar("enviarAoTars({id:1})")).ok,false);
 assert.equal(a.estado.filaN,1);falhar=false;
 assert.equal((await a.rodar("descarregarFila(true)")).ok,true);
 assert.equal(a.estado.filaN,0);assert.equal(a.estado.ultimos.chamados.linhas,4);
});
test("detalhe usa apenas GET de visualização e o token fica na requisição local",async()=>{
 const chamadas=[];
 const a=ambiente(async(url,op)=>{
  chamadas.push({url,op});
  if(url.endsWith("/captura/pendentes"))return{ok:true,json:async()=>({iids:[9000001]})};
  if(url.startsWith("https://expresso.pr.gov.br/"))return{ok:true,text:async()=>"Dados da Ocorrência: chamado inventado"};
  return{ok:true,json:async()=>({capturas:[{lista:"chamado_detalhe",linhas:1}]})};
 });
 await a.rodar("rotinaDetalhe()");
 assert.equal(chamadas.length,3);
 assert.equal(chamadas[1].url,"https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&iid=9000001&activity_id=984");
 assert.equal(chamadas[1].op.method,"GET");assert.equal(chamadas[1].op.credentials,"include");
 assert.equal(chamadas[1].op.headers,undefined);
 assert.equal(chamadas[2].url,"http://127.0.0.1:7878/captura");
 assert.equal(chamadas[2].op.headers["X-TARS-Token"],"falso");
 const corpo=JSON.parse(chamadas[2].op.body);
 assert.equal(corpo.url,chamadas[1].url);assert.match(corpo.partes.detalhe,/chamado inventado/);
 assert.equal(a.estado.ultimos.chamado_detalhe.linhas,1);
});
test("sessão expirada interrompe os detalhes restantes",async()=>{
 let detalhes=0,posts=0;
 const a=ambiente(async(url,op)=>{
  if(op.method==="POST")posts++;
  if(url.endsWith("/captura/pendentes"))return{ok:true,json:async()=>({iids:[9000001,9000002]})};
  detalhes++;return{ok:true,text:async()=>"Faça login"};
 });
 await a.rodar("rotinaDetalhe()");
 assert.equal(detalhes,1);assert.equal(posts,0);assert.match(a.estado.detalheStatus,/sessão.*expirada/);
});
test("identificador adulterado não permite consultar outra atividade",async()=>{
 let chamadas=0;
 const a=ambiente(async()=>{chamadas++;throw Error("não deveria consultar");});
 const r=await a.rodar('buscarDetalheChamado("9000001&activity_id=974")');
 assert.equal(r.ok,false);assert.equal(chamadas,0);
});
test("eventos recebem capturas e mantêm alarme de dez minutos",async()=>{
 const a=ambiente(async()=>({ok:true,json:async()=>({capturas:[]})}));
 a.eventos.instalacao();a.eventos.inicio();
 assert.equal(a.alarmes.length,2);assert.equal(a.alarmes[0].opcoes.periodInMinutes,10);
 assert.equal(a.eventos.mensagem({tipo:"desconhecido"},{},()=>{}),false);
 a.eventos.alarme({name:"outro"});
 const r=await new Promise(resolve=>{assert.equal(a.eventos.mensagem({tipo:"captura",corpo:{id:1}},{},resolve),true);});
 assert.equal(r.ok,true);assert.equal(a.estado.filaN,0);
});

test("diagnóstico admite somente estrutura, nunca dados arbitrários", async()=>{
 const a=ambiente(async()=>({ok:true,status:200,json:async()=>({capturas:[]})}));
 await a.rodar('guardarDiagnostico({estrutura:{fonte:"eprotocolo",pronta:"complete",quadro:"principal",estado:"captura preparada",token:"segredo",url:"https://ficticio/?chave=segredo",tabelas:[{id:"tabela_minhas_pendencias_protocolos",linhas:10,colunas:13,texto:"segredo"},{id:"segredo",linhas:1,colunas:1}]}},{tab:{id:3},frameId:0})');
 const d=a.estado.diagnosticos[0];assert.equal(d.tabelas.length,1);assert.equal(d.tabelas[0].linhas,10);
 assert.doesNotMatch(JSON.stringify(d),/segredo|https|token/);
 await a.rodar('enviarAoTars({fonte:"eprotocolo",partes:{}})');
 assert.equal(a.estado.envios.eprotocolo.estado,'TARS recebeu');
 assert.equal(a.estado.envios.eprotocolo.http,200);
});

test("captura antiga recusada permanece em quarentena e não bloqueia a seguinte", async () => {
 const enviados = [];
 const a = ambiente(async (_url, op) => {
  const id = JSON.parse(op.body).id;
  enviados.push(id);
  if (id === 1) return {ok: false, status: 422};
  return {ok: true, status: 200, json: async () => ({capturas: []})};
 });
 a.estado.fila = [{ corpo: { id: 1, partes: { detalhe: "conteúdo fictício" } } }];
 a.estado.filaN = 1;
 await Promise.all([a.rodar("enviarAoTars({id:2})"), a.rodar("enviarAoTars({id:3})")]);
 assert.deepEqual(enviados, [1, 2, 3]);
 assert.equal(a.estado.filaN, 0);
 const [recusada] = a.estado.quarentena;
 assert.equal(recusada.http, 422);
 assert.equal(recusada.corpo.partes.detalhe, "conteúdo fictício");
 assert.match(recusada.motivo, /ler esta captura/);
 assert.doesNotMatch(JSON.stringify(a.estado.envios), /conteúdo fictício/);

 const b = ambiente(async (_url, op) => {
  enviados.push(JSON.parse(op.body).id);
  return {ok: true, status: 200, json: async () => ({capturas: []})};
 });
 Object.assign(b.estado, structuredClone(a.estado));
 await b.rodar("descarregarFila()");
 assert.deepEqual(enviados, [1, 2, 3]);
 assert.equal(b.estado.quarentena[0].id, recusada.id);
 const msg = {tipo: "quarentena", acao: "reenviar", id: recusada.id};
 assert.equal(b.eventos.mensagem(msg, {url:"https://exemplo.invalid/"}, () => {}), false);
 const resposta = await new Promise(resolve => {
  assert.equal(b.eventos.mensagem(msg, {url:"chrome-extension://teste/opcoes.html"}, resolve), true);
 });
 assert.equal(resposta.ok, true);
 assert.equal(b.estado.quarentena.length, 0);
 assert.deepEqual(enviados, [1, 2, 3, 1]);
});

test("falhas recuperáveis preservam a fila e respeitam a espera entre tentativas", async () => {
 for (const status of [401, 403, 408, 429, 503]) {
  let chamadas = 0;
  const a = ambiente(async () => {
   chamadas++;
   if (chamadas === 1) return {ok: false, status, headers: {get: () => "120"}};
   return {ok: true, status: 200, json: async () => ({capturas: []})};
  });
  await a.rodar("enviarAoTars({id:1})");
  await a.rodar("descarregarFila()");
  assert.equal(chamadas, 1);
  assert.equal(a.estado.filaN, 1);
  assert.equal(a.estado.quarentena, undefined);
  assert.ok(a.estado.filaRetentativa.ate > Date.now());
  if (status === 429) assert.equal(a.estado.filaRetentativa.ate - a.estado.filaRetentativa.em, 120000);
  a.estado.filaRetentativa.ate = Date.now() - 1;
  await a.rodar("descarregarFila()");
  assert.equal(chamadas, 2);
  assert.equal(a.estado.filaN, 0);
 }
});

test("aviso de relógio guarda a captura, inclusive para exclusão explícita", async () => {
 const a = ambiente(async () => ({ok: true, status: 200, json: async () => ({
  capturas: [{lista: "chamados", ignorada: true, aviso: "Confira o relógio."}]
 })}));
 const resultado = await a.rodar("enviarAoTars({id:1})");
 assert.equal(resultado.ok, false);
 assert.equal(a.estado.filaN, 0);
 assert.equal(a.estado.quarentena.length, 1);
 assert.equal(a.estado.ultimos, undefined);
 await a.rodar("resolverQuarentena('excluir', " + JSON.stringify(a.estado.quarentena[0].id) + ")");
 assert.equal(a.estado.quarentena.length, 0);
});

test("mudar o pareamento preserva capturas antigas sem entregá-las a outra conta", async () => {
 const chamadas = [];
 const a = ambiente(async (url, op) => {
   chamadas.push([url, op.headers["X-TARS-Token"], op.redirect]);
   return {ok: true, json: async () => ({capturas: []})};
 });
 a.estado.pareamento = "primeira-conta";
 await a.rodar("enfileirar({id:1})");
 Object.assign(a.estado, {pareamento: "segunda-conta", servidor: "https://tars.example.test", token: "outro-token"});
 await a.rodar("enviarAoTars({id:2})");
 assert.deepEqual(chamadas, [["https://tars.example.test/captura", "outro-token", "error"]]);
 assert.equal(a.estado.quarentena[0].corpo.id, 1);
});

test("rotina de detalhes para diante de resposta recusada ou rede indisponível", async () => {
 let modo="recusada";
 const chamadas=[];
 const a=ambiente(async (url)=>{
   chamadas.push(url);
   if(modo==="rede") throw Error("offline");
   return {ok:false,status:401};
 });
 await a.rodar("rotinaDetalhe()");
 assert.equal(chamadas.length,1);
 modo="rede";
 await a.rodar("rotinaDetalhe()");
 assert.equal(chamadas.length,2);
 assert.ok(chamadas.every(url=>url.endsWith("/captura/pendentes")));
 a.estado.token="";
 await a.rodar("rotinaDetalhe()");
 assert.equal(chamadas.length,2);
});
