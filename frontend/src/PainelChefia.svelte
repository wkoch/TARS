<script>
  import { ArrowRight, ArrowUpRight, CalendarClock, CheckCircle2, Clock3, ListFilter, RefreshCw, Users, Zap } from '@lucide/svelte';
  let { relatorio, filtros = $bindable(), modo, ocupado, carregando, carregar, filtrarPor, priorizar } = $props();
  const estados = { fila:'Na fila', foco:'Em foco', urgente:'Fazer agora', delegada:'Delegada', concluida:'Concluída', fora:'Fora da fila', arquivada:'Projeto arquivado' };
  const atalhos = [
    {sigla:'retorno', campo:'retornos', nome:'Retornos a cobrar', Icon:Clock3 },
    {sigla:'prazo', campo:'prazos', nome:'Prazos hoje ou vencidos', Icon:CalendarClock },
    {sigla:'urgente', campo:'urgentes', nome:'Fazer agora', Icon:Zap },
    {sigla:'concluida', campo:'concluidas', nome:'Concluídas em 7 dias', Icon:CheckCircle2 }
  ];
  const nomeSinal = { retorno:'Retornos a cobrar', prazo:'Prazos hoje ou vencidos', urgente:'Fazer agora',
    concluidas:'Concluídas em 7 dias', concluida:'Concluídas em 7 dias', atencao:'Todos os alertas' };
  const formatos = new Intl.DateTimeFormat('pt-BR', { day:'2-digit', month:'short', timeZone:'UTC' });
  const dataCurta = d => d ? formatos.format(new Date(d + 'T12:00:00Z')).replaceAll('.','') : '';
  const podePriorizar = i => i.estado === 'fila' || i.estado === 'foco';
  const painel = (u, i = null) => '/?ver=' + encodeURIComponent(u) + (i ? '&item=' + i : '') + '#hoje';
  const siglas = n => n.trim().split(/\s+/).slice(0, 2).map(p => [...p][0]).join('').toLocaleUpperCase('pt-BR');
  let maxAtividades = $derived(Math.max(1, ...(relatorio?.equipe ?? []).map(p => p.indicadores.abertas + p.indicadores.recebidas)));
  let filtroAtivo = $derived(Boolean(filtros.usuario || filtros.projeto || filtros.atividade || filtros.estado || filtros.sinal));
  function sinal(i) {
    if (i.tipo === 'urgente') return 'Prioridade imediata';
    const hoje = i.data === relatorio?.hoje;
    if (i.tipo === 'retorno') return hoje ? 'Retorno hoje' : 'Retorno atrasado';
    return hoje ? 'Vence hoje' : 'Prazo vencido';
  }
</script>

<section class="painel gestora-filtros" aria-label="Filtros de gestão">
  <form onsubmit={(e) => { e.preventDefault(); carregar(); }}>
    <label>Pessoa<select bind:value={filtros.usuario} onchange={() => filtros.projeto = ''}><option value="">Toda a equipe</option>{#each relatorio?.pessoas ?? [] as p (p.usuario)}<option value={p.usuario}>{p.nome}</option>{/each}</select></label>
    <label>Projeto<select bind:value={filtros.projeto}><option value="">Todos os projetos</option>{#each relatorio?.projetos ?? [] as p (p)}<option>{p}</option>{/each}</select></label>
    <label>Buscar atividade<input type="search" bind:value={filtros.atividade} placeholder="Título ou referência" /></label>
    {#if modo === 'atividades'}
      <label>Estado<select bind:value={filtros.estado} onchange={() => filtros.sinal = ''}><option value="">Estados ativos e concluídas</option>{#each Object.entries(estados) as [k,n]}<option value={k}>{n}</option>{/each}</select></label>
    {/if}
    <button class="botao primario" disabled={ocupado}><ListFilter size={16} />Filtrar</button>
    {#if filtroAtivo}<button type="button" class="botao texto" disabled={ocupado} onclick={() => { Object.assign(filtros,{usuario:'',projeto:'',atividade:'',estado:'',sinal:''}); carregar(); }}>Limpar</button>{/if}
  </form>
</section>

{#if !relatorio}
  <p class="painel vazia-gestora" role="status">{carregando ? 'Carregando o trabalho da equipe…' : 'Use Filtrar para consultar a equipe.'}</p>
{:else if modo !== 'atividades'}
  <section class="painel gestora-indicadores" aria-label="Indicadores de acompanhamento">
    {#each atalhos as a (a.sigla)}
      <button onclick={() => filtrarPor(a.sigla)} disabled={ocupado}>
        <span class="gestora-medida" class:precisa-atencao={['prazo','retorno'].includes(a.sigla) && relatorio.resumo[a.campo]}><a.Icon size={17} />{a.nome}</span>
        <span><strong>{relatorio.resumo[a.campo]}</strong><ArrowRight size={16} /></span>
      </button>
    {/each}
  </section>

  <div class="gestora-grade">
    <section class="painel gestora-alertas" aria-labelledby="agora-gestora">
      <div class="secao-cab">
        <div><h2 id="agora-gestora">O que pede atenção</h2><p>Retornos e prazos mais próximos, seguidos das prioridades imediatas.</p></div>
        <button class="icone-btn" title="Atualizar equipe" aria-label="Atualizar equipe" onclick={carregar} disabled={ocupado}><RefreshCw size={17} /></button>
      </div>
      <ul class="linhas">
        {#each relatorio.alertas.slice(0, 7) as i (i.usuario + '/' + i.id)}
          <li class="gestora-alerta">
            <div class="gestora-alerta-corpo">
              <div class="gestora-sinais"><span data-tipo={i.tipo}>{sinal(i)}</span>{#if i.data}<span>{dataCurta(i.data)}</span>{/if}</div>
              <a class="gestora-atividade" href={painel(i.usuario, i.id)}>{i.titulo}<ArrowUpRight size={14} /></a>
              <p>{i.pessoa}{i.nomeProjeto ? ' · ' + i.nomeProjeto : ''}{i.responsavel ? ' · Com ' + i.responsavel : ''}</p>
              {#if i.tipo === 'prazo' && i.retorno && i.retorno <= relatorio.hoje}<p>Retorno {dataCurta(i.retorno)}</p>{/if}
              {#if i.tipo === 'retorno' && i.prazo && i.prazo <= relatorio.hoje}<p>Prazo {dataCurta(i.prazo)}</p>{/if}
            </div>
            {#if podePriorizar(i)}
              <button class="botao mini discreto" disabled={ocupado} onclick={() => priorizar(i)} aria-label={'Pedir prioridade: ' + i.titulo}><Zap size={15} />Pedir prioridade</button>
            {/if}
          </li>
        {:else}
          <li class="vazia-gestora"><CheckCircle2 size={23} /><strong>Sem alertas nesta visão</strong><span>Novos prazos e retornos aparecem conforme a equipe trabalha.</span></li>
        {/each}
      </ul>
      {#if relatorio.alertas.length > 7}<button class="botao texto gestora-rodape" onclick={() => filtrarPor('atencao')}>Ver todos os alertas <ArrowRight size={15} /></button>{/if}
    </section>
    <section class="painel gestora-pessoas" aria-labelledby="pessoas-gestora">
      <div class="secao-cab"><div><h2 id="pessoas-gestora"><Users size={19} />Carga por pessoa</h2><p>{relatorio.resumo.abertas} em aberto · {relatorio.resumo.delegadas} delegadas</p></div></div>
      <ul class="linhas">
        {#each relatorio.equipe as p (p.usuario)}
          {@const emFoco = p.indicadores.emFoco + p.indicadores.urgentes}
          <li class="gestora-pessoa">
            <div class="gestora-pessoa-cab">
              <span class="avatar" aria-hidden="true">{siglas(p.nome)}</span>
              <span><a href={painel(p.usuario)}>{p.nome} <ArrowUpRight size={13} /></a><small>@{p.usuario}</small></span>
              <strong>{p.indicadores.abertas + p.indicadores.recebidas} <small>em aberto</small></strong>
            </div>
            <div class="gestora-barra" aria-hidden="true">
              <span style:width={emFoco / maxAtividades * 100 + '%'}></span>
              <span style:width={p.indicadores.delegadas / maxAtividades * 100 + '%'}></span>
              <span style:width={(p.indicadores.abertas - emFoco - p.indicadores.delegadas + p.indicadores.recebidas) / maxAtividades * 100 + '%'}></span>
            </div>
            <p>{emFoco} em foco · {p.indicadores.delegadas} delegadas{p.indicadores.recebidas ? ' · ' + p.indicadores.recebidas + ' recebidas' : ''} · {p.indicadores.concluidas} concluídas em 7 dias</p>
          </li>
        {:else}<li class="vazia-gestora">Nenhuma pessoa corresponde aos filtros.</li>{/each}
      </ul>
    </section>
  </div>
{:else}
  <section class="painel gestora-tabela" aria-labelledby="atividades-gestora">
    <div class="secao-cab"><div><h2 id="atividades-gestora">Andamento das atividades</h2>
      <p>{#if filtros.sinal}<strong>{nomeSinal[filtros.sinal]}</strong> · {/if}{relatorio.total} {relatorio.total === 1 ? 'atividade' : 'atividades'}{relatorio.total > relatorio.atividades.length ? ' · exibindo as primeiras 300' : ''}</p>
    </div>{#if filtros.sinal}<button class="botao discreto" onclick={() => { filtros.sinal = ''; carregar(); }}>Limpar indicador</button>{/if}</div>
    <div class="tabela-equipe">
      <table>
        <thead><tr><th scope="col">Atividade</th><th scope="col">Pessoa e projeto</th><th scope="col">Prazo ou retorno</th><th scope="col">Estado</th><th scope="col">Ações</th></tr></thead>
        <tbody>
          {#each relatorio.atividades as i (i.usuario + '/' + i.id)}
            <tr>
              <td><a class="gestora-atividade" href={painel(i.usuario, i.id)}>{i.titulo}<ArrowUpRight size={14} /></a>{#if i.responsavel}<small>Com {i.responsavel}</small>{/if}</td>
              <td><a href={painel(i.usuario)}>{i.pessoa}</a><small>{i.nomeProjeto || 'Sem projeto'}</small></td>
              <td>
                {#if i.prazo}<span class="gestora-data" class:gestora-vencido={i.estado !== 'concluida' && i.prazo < relatorio.hoje}>Prazo {dataCurta(i.prazo)}</span>{/if}
                {#if i.retorno}<span class="gestora-data" class:gestora-vencido={i.retorno < relatorio.hoje}>Retorno {dataCurta(i.retorno)}</span>{/if}
                {#if !i.retorno && !i.prazo}<span aria-label="Sem data">—</span>{/if}
              </td>
              <td><span class={'estado-equipe ' + i.estado}>{estados[i.estado]}</span></td>
              <td>{#if podePriorizar(i)}<button class="botao mini discreto" disabled={ocupado} onclick={() => priorizar(i)} aria-label={'Pedir prioridade: ' + i.titulo}><Zap size={15} />Pedir prioridade</button>{/if}</td>
            </tr>
          {:else}<tr><td colspan="5">Nenhuma atividade para esses filtros.</td></tr>{/each}
        </tbody>
      </table>
    </div>
  </section>
{/if}
