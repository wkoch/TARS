<script>
  import { Check, FileText, Mail } from '@lucide/svelte';
  let { item, leitura, ver, api, acao, ocupado, podeConcluir, formatos } = $props();
  let dados = $state(null);
  let erro = $state('');
  let tipo = $state('parcial');
  let texto = $state('');
  let finalizar = $state(false);
  let editor = $state(null);
  const nomes = { nota: 'Nota', parcial: 'Serviço parcial', conclusao: 'Nota de conclusão' };

  $effect(() => {
    const id = item.id;
    const url = leitura
      ? '/api/chefia/detalhes?usuario=' + encodeURIComponent(ver) + '&item=' + id
      : '/api/itens/' + id + '/detalhes';
    let ativo = true;
    dados = null;
    erro = '';
    api(url).then(r => { if (ativo) dados = r; }).catch(e => { if (ativo) erro = e.message; });
    return () => { ativo = false; };
  });

  async function salvar(e) {
    e.preventDefault();
    const id = item.id;
    const ok = await acao('/api/itens/' + id + '/notas', { tipo, texto, finalizar: finalizar && podeConcluir },
      finalizar && podeConcluir ? 'Atividade concluída com nota.' : 'Registro salvo.', finalizar && podeConcluir);
    if (!ok) return;
    texto = '';
    finalizar = false;
    try { dados = await api('/api/itens/' + id + '/detalhes'); }
    catch(e) { erro = e.message; }
  }

  async function mudarClasse(classe) {
    const id = item.id;
    if (await acao('/api/itens/' + id + '/triagem', { classe }, 'Classificação atualizada no TARS.')) {
      try { dados = await api('/api/itens/' + id + '/detalhes'); }
      catch(e) { erro = e.message; }
    }
  }
</script>

{#if erro}<p class="aviso-assistente" role="alert">{erro}</p>{/if}
{#if dados?.correio}
  <section class="registro-extra" aria-label="Prévia do e-mail">
    <h4><Mail size={15} />Prévia do e-mail</h4>
    {#if dados.correio.texto}<p class="detalhe previa-email">{dados.correio.texto}</p>
    {:else}<p>Prévia indisponível. Abra a mensagem no Conecta.</p>{/if}
    <div class="sinais-email">
      {#if dados.correio.direto}<span>Para você</span>{/if}
      {#if dados.correio.copia}<span>Em cópia</span>{/if}
      {#if dados.correio.mencao}<span>Menciona você</span>{/if}
      {#if dados.correio.manual === 'importante'}<span>Importante</span>{/if}
      {#if dados.correio.manual === 'ruido' || (!dados.correio.manual && dados.correio.ruido && !dados.correio.direto && !dados.correio.mencao)}<span>Possível ruído</span>{/if}
    </div>
    {#if !leitura}
      <label class="triagem-controle">Classificação no TARS
        <select disabled={ocupado} value={dados.correio.manual ?? ''} onchange={(e) => mudarClasse(e.currentTarget.value)}>
          <option value="">Automática</option><option value="manter">Manter na fila</option>
          <option value="importante">Importante</option><option value="ruido">Possível ruído</option>
        </select>
      </label>
    {/if}
  </section>
{/if}
<section class="registro-extra" aria-label="Histórico de trabalho">
  <h4><FileText size={15} />Histórico de trabalho</h4>
  {#if dados?.notas?.length}
    <ol class="notas-atividade">
      {#each dados.notas as n (n.id)}
        <li><header><strong>{nomes[n.tipo]}{n.autor ? ' · ' + n.autor : ''}</strong><time datetime={new Date(n.criado).toISOString()}>{formatos.registro.format(new Date(n.criado))}</time></header><p>{n.texto}</p></li>
      {/each}
    </ol>
  {:else if dados}<p>Nenhum registro ainda.</p>{/if}
  {#if !leitura && !item.removido && dados}
    <details class="registro-formulario" ontoggle={(e) => { if (e.currentTarget.open) { editor?.focus({ preventScroll: true }); e.currentTarget.querySelector('form')?.scrollIntoView({ block: 'nearest' }); } }}>
      <summary>Registrar trabalho</summary>
      <form class="campos" onsubmit={salvar}>
        <label>Tipo de registro
          <select bind:value={tipo} onchange={() => finalizar = false}>
            {#each Object.entries(nomes) as [valor, nome]}<option value={valor}>{nome}</option>{/each}
          </select>
        </label>
        <label>O que foi feito ou precisa ficar registrado<textarea bind:this={editor} bind:value={texto} rows="3" maxlength="4000" required></textarea></label>
        {#if tipo === 'conclusao' && podeConcluir}<label class="concluir-com-nota"><input type="checkbox" bind:checked={finalizar} />Marcar a atividade como concluída</label>{/if}
        <div class="form-acoes"><button class="botao primario" disabled={ocupado || !texto.trim()}><Check size={16} />Salvar registro</button></div>
      </form>
    </details>
  {/if}
</section>
