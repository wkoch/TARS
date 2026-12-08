<script>
  import { tick } from 'svelte';
  import { Check, ChevronRight, Clock3, CornerDownLeft, FileText, Inbox, RefreshCw } from '@lucide/svelte';
  let { api, registros, carregar, hoje, data, formatos } = $props();
  let ativa = $state(null);
  let notas = $state([]);
  let modo = $state('');
  let texto = $state('');
  let erro = $state('');
  let ocupado = $state(false);
  let aviso = $state('');
  let incluirHistorico = $state(false);
  let editor = $state(null);
  let selecionada = $derived(registros.find(d => chave(d) === ativa));
  let visiveis = $derived(registros.filter(d => incluirHistorico || !d.retornou));
  function chave(d) { return d.donoId + '/' + d.id; }
  function estado(d) { return d.retornou ? 'Devolvida' : d.aceita ? 'Em andamento' : 'Aguardando aceite'; }
  async function historico(d) {
    const atual = chave(d);
    const dados = await api('/api/delegacoes/recebidas/acao', { id: d.id, dono: d.dono, donoId:d.donoId, acao: 'historico' });
    if (ativa === atual) notas = dados;
  }
  async function abrir(d) {
    ativa = ativa === chave(d) ? null : chave(d);
    modo = '';
    texto = '';
    erro = '';
    notas = [];
    if (!ativa) return;
    try { await historico(d); } catch (e) { erro = e.message; }
  }
  async function atualizar() {
    ocupado = true;
    erro = '';
    try { await carregar(); } catch (e) { erro = e.message; }
    finally { ocupado = false; }
  }
  async function editar(acao) {
    modo = acao;
    await tick();
    editor?.focus();
  }
  async function agir(acao) {
    if (ocupado || !selecionada) return;
    const d = selecionada;
    ocupado = true;
    erro = '';
    aviso = '';
    try {
      await api('/api/delegacoes/recebidas/acao', { id: d.id, dono: d.dono, donoId:d.donoId, acao, texto });
      aviso = acao === 'devolver' ? 'Atividade devolvida com o resultado.' : acao === 'aceitar' ? 'Delegação aceita.' : 'Andamento compartilhado.';
      modo = '';
      texto = '';
      if (acao === 'devolver') incluirHistorico = true;
      await carregar();
      await historico(d);
    } catch (e) { erro = e.message; }
    finally { ocupado = false; }
  }
</script>

<section class="painel recebidas" aria-label="Delegações recebidas">
  <div class="secao-cab">
    <div><h2><Inbox size={19} />Delegações recebidas</h2><p>Trabalho compartilhado por outras pessoas da equipe.</p></div>
    <button class="botao discreto" disabled={ocupado} onclick={atualizar}><RefreshCw size={15} />Atualizar</button>
  </div>
  <label class="recebidas-historico"><input type="checkbox" bind:checked={incluirHistorico} /> Mostrar devolvidas</label>
  {#if erro}<p class="erro recebidas-retorno" role="alert">{erro}</p>{/if}
  {#if aviso}<p class="equipe-aviso recebidas-retorno" role="status">{aviso}</p>{/if}
  <ul class="linhas">
    {#each visiveis as d (chave(d))}
      <li>
        <button class="recebida-linha" aria-expanded={ativa === chave(d)} onclick={() => abrir(d)}>
          <span><strong>{d.item.titulo}</strong><small>De {d.nomeDono} · @{d.dono}</small></span>
          <span><small>{estado(d)}</small><span class:atrasada={!d.retornou && d.previsto < hoje}><Clock3 size={14} />{!d.retornou && d.previsto < hoje ? 'Retorno atrasado' : !d.retornou && d.previsto === hoje ? 'Retorno hoje' : 'Retorno combinado'} · {data(d.previsto)}</span></span>
          <ChevronRight size={17} />
        </button>
        {#if ativa === chave(d)}
          <div class="recebida-detalhe">
            <p class="detalhe"><strong>Pedido</strong> {d.motivo}</p>
            {#if d.item.detalhe}<p class="detalhe">{d.item.detalhe}</p>{/if}
            {#if d.item.link}<p><a href={d.item.link} target="_blank" rel="noreferrer">Abrir na fonte</a></p>{/if}
            {#if d.retornou}<p><strong>Devolução</strong> {d.resultado}</p>{/if}
            {#if notas.length}
              <ol class="notas-atividade" aria-label="Histórico desta delegação">
                {#each notas as n (n.id)}
                  <li><header><strong>{n.autor}</strong><time datetime={new Date(n.criado).toISOString()}>{formatos.registro.format(new Date(n.criado))}</time></header><p>{n.texto}</p></li>
                {/each}
              </ol>
            {/if}
            {#if !d.retornou}
              {#if modo}
                <form class="campos" onsubmit={(e) => { e.preventDefault(); agir(modo); }}>
                  <label>{modo === 'devolver' ? 'Resultado da devolução' : 'Andamento'}<textarea bind:this={editor} bind:value={texto} maxlength="2000" rows="3" required></textarea></label>
                  <div class="form-acoes">
                    <button class="botao discreto" type="button" disabled={ocupado} onclick={() => { modo = ''; texto = ''; }}>Cancelar</button>
                    <button class="botao primario" disabled={ocupado || !texto.trim()}>{modo === 'devolver' ? 'Confirmar devolução' : 'Salvar andamento'}</button>
                  </div>
                </form>
              {:else}
                <div class="form-acoes">
                  {#if !d.aceita}<button class="botao primario" disabled={ocupado} onclick={() => agir('aceitar')}><Check size={16} />Aceitar delegação</button>{/if}
                  <button class="botao discreto" disabled={ocupado} onclick={() => editar('parcial')}><FileText size={16} />Registrar andamento</button>
                  <button class="botao discreto" disabled={ocupado} onclick={() => editar('devolver')}><CornerDownLeft size={16} />Devolver</button>
                </div>
              {/if}
            {/if}
          </div>
        {/if}
      </li>
    {:else}<li class="vazio">Você não tem delegações recebidas nesta visão.</li>{/each}
  </ul>
</section>
