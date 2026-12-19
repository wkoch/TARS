const {test}=require('node:test');
const assert=require('node:assert/strict');
const vm=require('node:vm');
const fs=require('node:fs');
const path=require('node:path');
const arquivo=path.join(__dirname,'conteudo.js');
function ambiente(opcoes={}){
 let callback, change, id=0;const timers=new Map(),mensagens=[];
 const clone={querySelectorAll:()=>[],outerHTML:'<div>lista fictícia</div>'};
 const tabela={rows:[{cells:Array(13)},{cells:Array(13)}],closest:()=>null,parentElement:null,cloneNode:()=>clone};
 const doc={readyState:'complete',documentElement:{},getElementById:k=>k===(opcoes.tabela??'tabela_minhas_pendencias_protocolos')?tabela:null,
  querySelector:s=>s==='#codLocal'?{value:doc.local}:opcoes.formulario?.[s]||null,local:'sintetico-a',
  createElement:opcoes.criarElemento||(()=>({...clone,appendChild(){}})),createTreeWalker:opcoes.walker||(()=>({nextNode:()=>false})),addEventListener(n,fn){if(n==='change')change=fn;}};
 tabela.parentElement={querySelectorAll:()=>[],parentElement:null};
 const contexto={document:doc,window:{},location:opcoes.local||{hostname:'www.eprotocolo.pr.gov.br',href:'https://www.eprotocolo.pr.gov.br/spiweb/telaInicial.do?segredo=ficticio'},NodeFilter:{SHOW_COMMENT:128},
  MutationObserver:class{constructor(fn){callback=fn;}observe(){}},setTimeout(fn){timers.set(++id,fn);return id;},clearTimeout(i){timers.delete(i);},
  chrome:{runtime:{sendMessage:async m=>{mensagens.push(m);return opcoes.resposta?opcoes.resposta(m):{ok:true};}}}};
 contexto.window.top=opcoes.frame?{}:contexto.window;
 if(opcoes.body) doc.body={cloneNode:()=>opcoes.body};
 if(opcoes.paginacao) tabela.parentElement.querySelectorAll=()=>[opcoes.paginacao];
 vm.runInNewContext(fs.readFileSync(arquivo,'utf8'),contexto,{filename:arquivo});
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

test('captura conteúdo de chamado e remove scripts, comentários e manipuladores ativos',()=>{
 const removidos=[], anexados=[], atributos=[];
 const parentNode={removeChild:n=>removidos.push(n)};
 const script={parentNode}, comentario={parentNode};
 const elemento={attributes:[{name:'onclick',value:"recusarTramitePendencia('123')"}],setAttribute:(k,v)=>atributos.push([k,v]),removeAttribute:k=>removidos.push(k)};
 const raiz={outerHTML:'<p>Dados da Ocorrência de teste</p>',
  querySelectorAll:s=>s==='*'?[elemento]:[script],appendChild:n=>anexados.push(n)};
 const a=ambiente({
  tabela:'table_elements_inbox',frame:true,
  local:{hostname:'expresso.pr.gov.br',href:'https://expresso.pr.gov.br/index.php?menuaction=workflow.run_activity.go&activity_id=984&iid=123'},
  body:raiz,criarElemento:()=>raiz,paginacao:{cloneNode:()=>({id:'paginacao'})},
  walker:()=>{let leu=false;return{currentNode:comentario,nextNode(){if(leu)return false;leu=true;return true;}};},
  formulario:{'#anoFiltro':{value:'2026'},'input[name="indProcessoLocal"]:checked':{value:'A'}}
 });
 a.disparar();
 const capt=a.mensagens.find(v=>v.tipo==='captura');
 assert.equal(capt.corpo.fonte,'workflow');
 assert.equal(capt.corpo.formulario.anoFiltro,'2026');
 assert.equal(capt.corpo.formulario.indProcessoLocal,'A');
 assert.match(capt.corpo.partes.detalhe,/Dados da Ocorrência/);
 assert.equal(anexados[0].id,'paginacao');
 assert.ok(removidos.includes(script)&&removidos.includes(comentario)&&removidos.includes('onclick'));
 assert.deepEqual(atributos[0],['data-tramite','123']);
});

test('tenta capturar novamente se a extensão não conseguiu guardar a primeira tentativa',async()=>{
 let tentativas=0;
 const a=ambiente({resposta:m=>m.tipo==='captura'?{guardada:++tentativas>1}:{ok:true}});
 a.disparar();
 await new Promise(setImmediate);
 a.mutar();
 a.disparar();
 assert.equal(tentativas,2);
});
