<script>
  import { onMount } from 'svelte';
  import { ArrowUpRight, CalendarDays, GitBranch, History, RotateCcw, Sparkles } from '@lucide/svelte';

  let { api, carregar, abrirVinculo, formatos, painel } = $props();
  let dados = $state(null);
  let rodando = $state(false);
  let desfazendo = $state('');
  let mostraHistorico = $state(false);
  let erro = $state('');
  let aviso = $state('');
  let projetoFiltro = $state('');
  const fontes = { tars: 'Tarefa', conecta: 'E-mail', agenda: 'Agenda', workflow: 'Workflow', eprotocolo: 'eProtocolo' };
  const acao = { vincular: 'Vínculo criado ou atualizado', desfazer: 'Vínculo desfeito', manual: 'Movimento manual' };
  const projetoNome = id => painel.projetos.find(p => p.id === id)?.nome ?? 'Sem projeto';
  let v = $derived((painel.organizacao ?? dados?.vinculos ?? []).filter(v => !projetoFiltro || v.projeto === projetoFiltro));

  async function atualizar() {
    dados = await api('/api/organizacao');
  }
  onMount(() => { atualizar().catch(e => erro = e.message); });

  async function organizar() {
    rodando = true;
    erro = '';
    aviso = '';
    try {
      const r = await api('/api/organizacao/rodar', {});
      if (r.analisadas) {
        aviso = r.analisadas + ' atividades analisadas · ' + r.alteradas + ' vínculos criados ou atualizados.';
      } else if (!r.aviso) {
        aviso = 'Os vínculos já estão atualizados.';
      }
      if (r.aviso) aviso = [aviso, r.aviso].filter(Boolean).join(' ');
      await Promise.all([atualizar(), carregar()]);
    } catch (e) { erro = e.message; }
    finally { rodando = false; }
  }

  async function desfazer(origem) {
    desfazendo = origem;
    erro = '';
    aviso = '';
    try {
      await api('/api/organizacao/desfazer', { origem });
      aviso = 'Vínculo desfeito. A atividade fica fora dos próximos ciclos automáticos.';
      await Promise.all([atualizar(), carregar()]);
    } catch (e) { erro = e.message; }
    finally { desfazendo = ''; }
  }
</script>

<section class="painel organizacao-area" aria-label="Relações automáticas">
  <div class="secao-cab">
    <div><h2><GitBranch size={19} /> Vínculos de trabalho</h2>
      <p>{painel.demo ? 'Demonstração com dados fictícios.' : dados?.ativa ? 'Análise automática ativa nesta conta.' : 'A análise automática usa a IA configurada no modo equipe.'}</p>
    </div>
    <button class="botao primario" disabled={rodando || !!desfazendo || !dados} onclick={organizar}><Sparkles size={16} />{rodando ? 'Organizando…' : 'Organizar agora'}</button>
  </div>
  <div class="organizacao-filtros">
    <div class="filtros" aria-label="Visão de organização">
      <button class:selecionado={!mostraHistorico} aria-pressed={!mostraHistorico} onclick={() => mostraHistorico = false}>Vínculos ativos</button>
      <button class:selecionado={mostraHistorico} aria-pressed={mostraHistorico} onclick={() => { mostraHistorico = true; atualizar().catch(e => erro = e.message); }}><History size={15} />Histórico</button>
    </div>
    {#if !mostraHistorico && painel.projetos.length}
      <label>Projeto <select bind:value={projetoFiltro}><option value="">Todos os projetos</option>{#each painel.projetos as p (p.id)}<option value={p.id}>{p.nome}</option>{/each}</select></label>
    {/if}
  </div>
  {#if erro}<p class="erro erro-assistente" role="alert">{erro}</p>{/if}
  {#if aviso}<p class="vazio" role="status">{aviso}</p>{/if}
  {#if mostraHistorico}
    <ol class="linhas organizacao-linhas">
      {#each dados?.historico ?? [] as r}
        <li><div><strong>{r.titulo}</strong><p>{acao[r.acao]}{r.projeto ? ' · ' + r.projeto : ''}{r.tarefa ? ' · ' + r.tarefa : ''}</p><small>{r.motivo}</small></div><time datetime={new Date(r.em).toISOString()}>{formatos.registro.format(new Date(r.em))}</time></li>
      {:else}<li class="vazio">O histórico aparecerá conforme os vínculos forem alterados.</li>{/each}
    </ol>
  {:else}
    <ul class="linhas organizacao-linhas">
      {#each v as item (item.origem)}
        <li>
          <div>
            <button class="botao texto" onclick={() => abrirVinculo(item)}>{item.titulo}<ArrowUpRight size={14} /></button>
            <p>{fontes[item.fonte] ?? item.fonte} · {projetoNome(item.projeto)}{item.nomeTarefa ? ' · ' + item.nomeTarefa : ''}</p>
            <small>{item.motivo}</small>
            {#if item.inicio}<small><CalendarDays size={13} /> {formatos.registro.format(new Date(item.inicio))}</small>{/if}
          </div>
          <button class="botao discreto" disabled={rodando || !!desfazendo} onclick={() => desfazer(item.origem)} aria-label={'Desfazer vínculo: ' + item.titulo}><RotateCcw size={15} />Desfazer vínculo</button>
        </li>
      {:else}<li class="vazio">{dados ? 'Nenhum vínculo nesta visão.' : 'Carregando vínculos…'}</li>{/each}
    </ul>
  {/if}
</section>
