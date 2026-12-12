<script>
  import { ArrowDownLeft, ArrowUpRight, Clipboard, Clock3, Pencil, Sparkles } from '@lucide/svelte';

  let { plano, ocupado, abrirAtividade, abrirMensagem, corrigir, registrarCobranca, atualizarPreferencia, data, hora, fonteItem } = $props();
  let editando = $state(0);
  let texto = $state('');
  let copia = $state('');

  function editar(p) {
    editando = p.id;
    texto = p.texto;
  }

  async function salvar(e, id) {
    e.preventDefault();
    if (await atualizarPreferencia(id, { texto })) editando = 0;
  }

  async function copiar(rascunho) {
    try {
      await navigator.clipboard.writeText(rascunho);
      copia = 'Rascunho copiado.';
    } catch {
      copia = 'Selecione o texto do rascunho para copiar.';
    }
  }
</script>

<section class="painel plano" aria-labelledby="titulo-plano">
  <header class="secao-cab plano-cab">
    <div>
      <h2 id="titulo-plano"><Sparkles size={19} />Plano do TARS</h2>
      {#if plano.agenda.ocupadoAte}
        <p>Agenda ocupada até {hora(plano.agenda.ocupadoAte)}</p>
      {:else if plano.agenda.livreAte}
        <p>Próximo compromisso às {hora(plano.agenda.livreAte)}</p>
      {/if}
    </div>
    <span class="contagem">{plano.modo === 'ia' ? 'Analisado pela IA' : 'Análise local'}</span>
  </header>

  {#if plano.itens.length}
    <ol class="linhas plano-itens" role="list" aria-label="Providências em ordem de prioridade">
      {#each plano.itens as item, indice (item.id)}
        {@const preferencia = plano.preferencias?.find(p => p.id === item.preferencia)}
        <li class:primeira={!indice} class="plano-linha">
          <div class="plano-contexto">
            <p class="plano-ordem">{#if indice === 0}{'Primeiro · '}{/if}<span>{fonteItem(item).nome}</span></p>
            <h3>{item.acao}</h3>
            {#if item.titulo !== item.acao}<p class="plano-titulo">{item.titulo}</p>{/if}
            <p class="plano-motivo">{item.motivo}</p>
            {#if item.resultado}<p class="plano-motivo">Retorno registrado · {item.resultado}</p>{/if}
            {#if item.analise && item.analise !== item.motivo}<p class="plano-motivo">{item.analise}</p>{/if}
            {#if item.responsavel || item.prazo}
              <p class="plano-datas">
                {#if item.responsavel}<span>{item.responsavel} · retorno {data(item.retorno)}</span>{/if}
                {#if item.prazo}<span>Prazo {data(item.prazo)}</span>{/if}
              </p>
            {/if}
            {#if preferencia}<p class="plano-motivo">Preferência aplicada · {preferencia.texto}</p>{/if}
            {#if item.mensagem}
              <button class="botao texto mensagem" onclick={() => abrirMensagem(item.mensagem)}><ArrowUpRight size={15} /> Ver e-mail relacionado <span>{item.assunto}</span></button>
            {/if}
            {#if item.rascunho}
              <details class="rascunho">
                <summary>Rascunho de cobrança</summary>
                <p>{item.rascunho}</p>
                <div class="rascunho-acoes">
                  <button class="botao discreto" onclick={() => copiar(item.rascunho)}><Clipboard size={15} /> Copiar rascunho</button>
                  <button class="botao texto" disabled={ocupado} onclick={() => registrarCobranca(item)}>Registrar cobrança feita</button>
                </div>
              </details>
            {/if}
          </div>
          <div class="plano-acoes">
            <button class="botao discreto" onclick={() => abrirAtividade(item)}>
              {#if item.delegacao}<ArrowDownLeft size={16} /> Acompanhar delegação
              {:else}<ArrowUpRight size={16} /> Abrir atividade{/if}
            </button>
            <button class="botao texto" disabled={ocupado} onclick={() => corrigir(item)}><Pencil size={15} /> Corrigir prioridade</button>
          </div>
        </li>
      {/each}
    </ol>
  {:else}
    <p class="vazio">As próximas providências aparecem aqui quando houver atividades para tocar ou retornos para acompanhar.</p>
  {/if}

  {#if plano.aviso}<p class="secao-rodape" role="status">{plano.aviso}</p>{/if}
  <div role="status" class="plano-copia">{copia}</div>
  {#if plano.preferencias?.length}
    <details class="plano-preferencias">
      <summary>Preferências aprendidas</summary>
      <ul>
        {#each plano.preferencias as p (p.id)}
          <li>
            {#if editando === p.id}
              <form class="campos" onsubmit={(e) => salvar(e, p.id)}>
                <label>Preferência <textarea bind:value={texto} required maxlength="400" rows="2"></textarea></label>
                <div class="plano-acoes">
                  <button class="botao primario" disabled={ocupado}>Salvar preferência</button>
                  <button type="button" class="botao discreto" onclick={() => editando = 0}>Cancelar</button>
                </div>
              </form>
            {:else}
              <p>{p.texto}</p>
              <div class="plano-acoes">
                <button class="botao texto" disabled={ocupado} onclick={() => editar(p)}>Editar</button>
                <button class="botao texto" disabled={ocupado} onclick={() => atualizarPreferencia(p.id, { esquecer: true })}>Esquecer</button>
              </div>
            {/if}
          </li>
        {/each}
      </ul>
      {#if plano.modo === 'local'}<p class="plano-motivo"><Clock3 size={14} /> A IA reaplica as preferências quando estiver disponível.</p>{/if}
    </details>
  {/if}
</section>

<style>
  .plano { margin-bottom: 20px; }
  .plano-cab { flex-wrap: wrap; }
  .plano-itens { margin: 0; padding: 0; list-style: none; }
  .plano-linha {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: start;
    gap: 4px 20px;
    padding: 12px 17px;
  }
  .plano-linha.primeira { background: var(--lavanda); }
  .plano-contexto, .plano-preferencias { overflow-wrap: anywhere; }
  .plano-ordem, .plano-motivo, .plano-datas { color: var(--suave); font-size: 13px; }
  .plano-ordem { color: var(--roxo); font-weight: 730; }
  .plano-ordem span { color: var(--suave); font-weight: 500; }
  .plano-linha h3 { font-size: 17px; line-height: 1.25; margin: 3px 0; }
  .plano-linha.primeira h3 { font-size: 20px; }
  .plano-titulo { font-weight: 650; }
  .plano-datas, .plano-acoes, .rascunho-acoes { display: flex; flex-wrap: wrap; gap: 4px 12px; align-items: center; }
  .plano-acoes { justify-content: flex-end; }
  .plano-datas { margin-top: 4px; }
  .mensagem { display: flex; flex-wrap: wrap; text-align: left; }
  .mensagem span { color: var(--suave); font-weight: 500; }
  .rascunho { margin-top: 6px; }
  .rascunho summary, .plano-preferencias summary { width: fit-content; cursor: pointer; color: var(--roxo); font-weight: 650; }
  .rascunho p { max-width: 65ch; margin: 6px 0; white-space: pre-wrap; }
  .plano-preferencias { border-top: 1px solid var(--linha); padding: 10px 17px; }
  .plano-preferencias li { padding: 8px 0; }
  .plano-preferencias li + li { border-top: 1px solid var(--linha); }
  .plano-preferencias .plano-motivo { display: flex; align-items: center; gap: 6px; }
  .plano-copia:not(:empty) { padding: 6px 17px; color: var(--suave); font-size: 13px; }
  @media (max-width: 800px) {
    .plano-linha { grid-template-columns: minmax(0, 1fr); }
    .plano-acoes { justify-content: flex-start; }
  }
</style>
