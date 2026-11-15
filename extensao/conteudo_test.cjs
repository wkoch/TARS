const {test}=require('node:test');
const assert=require('node:assert/strict');
const vm=require('node:vm');
const fs=require('node:fs');
const path=require('node:path');
function ambiente(){
 let callback, change, id=0;const timers=new Map(),mensagens=[];
 const clone={querySelectorAll:()=>[],outerHTML:'<div>lista fictícia</div>'};
 const tabela={rows:[{cells:Array(13)},{cells:Array(13)}],closest:()=>null,parentElement:null,cloneNode:()=>clone};
 const doc={readyState:'complete',documentElement:{},getElementById:k=>k==='tabela_minhas_pendencias_protocolos'?tabela:null,
  querySelector:s=>s==='#codLocal'?{value:doc.local}:null,local:'sintetico-a',
  createElement:()=>({...clone,appendChild(){}}),createTreeWalker:()=>({nextNode:()=>false}),addEventListener(n,fn){if(n==='change')change=fn;}};
 tabela.parentElement={querySelectorAll:()=>[],parentElement:null};
 const contexto={document:doc,window:{},location:{hostname:'www.eprotocolo.pr.gov.br',href:'https://www.eprotocolo.pr.gov.br/spiweb/telaInicial.do?segredo=ficticio'},NodeFilter:{SHOW_COMMENT:128},
  MutationObserver:class{constructor(fn){callback=fn;}observe(){}},setTimeout(fn){timers.set(++id,fn);return id;},clearTimeout(i){timers.delete(i);},
  chrome:{runtime:{sendMessage:async m=>{mensagens.push(m);return{ok:true};}}}};
 contexto.window.top=contexto.window;
 vm.runInNewContext(fs.readFileSync(path.join(__dirname,'conteudo.js'),'utf8'),contexto);
 return {doc,mensagens,mutar:()=>callback(),change:()=>change(),disparar(){const [i,fn]=timers.entries().next().value;timers.delete(i);fn();},timers};
}
test('mutações contínuas não cancelam coleta e filtros integram a identidade',()=>{
 const a=ambiente();const inicial=a.timers.keys().next().value;
 for(let i=0;i<1000;i++)a.mutar();
 assert.equal(a.timers.size,1);assert.equal(a.timers.keys().next().value,inicial);a.disparar();
 const capturas=()=>a.mensagens.filter(m=>m.tipo==='captura');
 assert.equal(capturas().length,1);
 a.mutar();a.disparar();assert.equal(capturas().length,1);
 a.doc.local='sintetico-b';a.change();a.disparar();assert.equal(capturas().length,2);
 const diag=a.mensagens.filter(m=>m.tipo==='diagnostico');
 assert.equal(diag[0].estrutura.tabelas[0].colunas,13);
 assert.doesNotMatch(JSON.stringify(diag),/segredo|sintetico-a|lista fictícia/);
});
