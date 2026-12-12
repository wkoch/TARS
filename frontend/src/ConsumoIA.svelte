<script>
  import { onMount } from 'svelte';
  import { CircleDollarSign, KeyRound, Pencil, RefreshCw, ShieldCheck } from '@lucide/svelte';

  let { api } = $props();
  let dados = $state(null);
  let alvo = $state(null);
  let valores = $state(['', '', '']);
  let confirmarZDR = $state(false);
  let chave = $state('');
  let erro = $state('');
  let aviso = $state('');
  let ocupado = $state(false);
  const periodos = ['Hoje', 'Semana atual', 'Mês atual'];
  const labels = ['Limite diário', 'Limite semanal', 'Limite mensal'];
  const nano = 1_000_000_000;
  const moeda = new Intl.NumberFormat('pt-BR', {
    style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: 9
  });
  const calendario = new Intl.DateTimeFormat('pt-BR', {day: 'numeric', month: 'short', timeZone: 'America/Sao_Paulo'});

  onMount(() => operar(carregar));

  function formatar(valor) { return moeda.format(valor / nano); }
  function paraEntrada(valor) {
    if (valor === null) return '';
    const fracao = String(valor % nano).padStart(9, '0').replace(/0+$/, '');
    return String(Math.floor(valor / nano)) + (fracao ? ',' + fracao : '');
  }

  async function carregar() {
    dados = await api('/api/admin/ia');
    confirmarZDR = dados.zdr;
  }

  async function operar(acao) {
    if (ocupado) return;
    ocupado = true;
    erro = '';
    aviso = '';
    try { await acao(); } catch (e) { erro = e.message; } finally { ocupado = false; }
  }

  function editar(conta) {
    alvo = conta;
    valores = conta.periodos.map(p => paraEntrada(p.limite));
  }

  function salvarLimites(evento) {
    evento.preventDefault();
    operar(async () => {
      await api('/api/admin/ia/limites', { usuario: alvo.usuario, valores });
      alvo = null;
      await carregar();
      aviso = 'Limites atualizados.';
    });
  }

  function salvarConfig(evento) {
    evento.preventDefault();
    operar(async () => {
      await api('/api/admin/ia/config', { chave, zdr: confirmarZDR });
      chave = '';
      await carregar();
      aviso = dados.zdr ? 'OpenRouter habilitado com ZDR obrigatório.' : 'Chamadas ao OpenRouter pausadas.';
    });
  }

  function reconciliar() {
    operar(async () => {
      const resultado = await api('/api/admin/ia/reconciliar', {});
      await carregar();
      aviso = resultado.reconciliadas > 0 ? 'Custos conciliados: ' + resultado.reconciliadas : 'Nenhum novo custo confirmado pelo OpenRouter.';
    });
  }
</script>

{#if erro}<p class="erro" role="alert">{erro}</p>{/if}
{#if aviso}<p class="equipe-aviso" role="status">{aviso}</p>{/if}

{#if dados}
  <div class="consumo-grade">
    <section class="painel equipe-caixa" aria-labelledby="consumo-titulo">
      <div class="secao-cab">
        <div><h2 id="consumo-titulo"><CircleDollarSign size={19} /> Consumo por pessoa</h2><p>Custos do OpenRouter em dólares. A semana começa na segunda-feira, no horário de Brasília.</p></div>
        <button class="botao discreto" disabled={ocupado} onclick={() => operar(carregar)}><RefreshCw size={15} /> Atualizar</button>
      </div>
      <div class="tabela-equipe tabela-consumo">
        <table>
          <thead><tr><th scope="col">Pessoa</th>{#each periodos as periodo, i}<th scope="col">{periodo}<small>Desde {calendario.format(new Date(dados.inicio[i] * 1000))}</small></th>{/each}<th scope="col">Limites</th></tr></thead>
          <tbody>
            {#each [{usuario: '', nome: 'Equipe', periodos: dados.equipe}, ...dados.contas] as conta}
              <tr class:total-equipe={!conta.usuario && !conta.removida}>
                <th scope="row"><strong>{conta.nome}</strong>{#if conta.removida}<small>Conta removida</small>{:else if conta.usuario}<small>@{conta.usuario}</small>{/if}</th>
                {#each conta.periodos as p}
                  <td>
                    <strong class="valor-ia">{formatar(p.cobrado)}</strong>
                    <small>{p.limite === null ? 'Sem limite' : 'Limite de ' + formatar(p.limite)}</small>
                    {#if p.reservado > 0}<small class="reserva-ia">{formatar(p.reservado)} reservados</small>{/if}
                  </td>
                {/each}
                <td>{#if !conta.removida}<button class="botao mini discreto" aria-label={'Editar limites: ' + conta.nome} disabled={ocupado} onclick={() => editar(conta)}><Pencil size={14} /> Editar</button>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if alvo}
        <form class="equipe-form limites-ia" onsubmit={salvarLimites}>
          <div><h3>Limites de {alvo.nome}</h3><p>Deixe um campo vazio para permitir gasto sem limite nesse período. Zero bloqueia o uso.</p></div>
          <div class="limites-campos">
            {#each labels as label, i}
              <label>{label} <input inputmode="decimal" bind:value={valores[i]} placeholder="Sem limite" maxlength="18" aria-label={label + ' em US$'} /></label>
            {/each}
          </div>
          <div class="form-acoes"><button type="button" class="botao discreto" disabled={ocupado} onclick={() => alvo = null}>Cancelar</button><button class="botao primario" disabled={ocupado}>Salvar limites</button></div>
        </form>
      {/if}
      {#if dados.pendentes > 0}
        <div class="secao-rodape custos-pendentes">
          <span>Chamadas com custo pendente: {dados.pendentes}. As reservas ocupam parte dos limites.</span>
          {#if dados.conciliaveis > 0}<button class="botao mini discreto" disabled={ocupado} onclick={reconciliar}>Reconciliar custos</button>{/if}
        </div>
      {/if}
    </section>
    <section class="painel equipe-caixa" aria-labelledby="openrouter-titulo">
      <div class="secao-cab">
        <div>
          <h2 id="openrouter-titulo"><ShieldCheck size={19} /> OpenRouter</h2>
          <p>Auto Router · {dados.zdr && dados.configurada ? 'Habilitado' : 'Pausado'}</p>
        </div>
      </div>
      <form class="equipe-form config-ia" onsubmit={salvarConfig}>
        <label>Chave de inferência <input type="password" bind:value={chave} maxlength="180" autocomplete="off" placeholder={dados.configurada ? 'Chave já salva no cofre' : 'sk-or-v1-…'} /></label>
        <label class="zdr-escolha"><input type="checkbox" bind:checked={confirmarZDR} /><span>Confirmei <strong>ZDR only</strong> em todos os grupos de modelos, sem Safety Retention. Desativei os logs de conteúdo, o cache de respostas e os plugins padrão no OpenRouter.</span></label>
        <div class="form-acoes config-ia-acoes">
          {#if !dados.configurada}<a href="https://openrouter.ai/settings/keys" target="_blank" rel="noreferrer">Criar chave no OpenRouter</a>{/if}
          <a href="https://openrouter.ai/settings/privacy" target="_blank" rel="noreferrer">Privacidade no OpenRouter</a>
          <button class="botao primario" disabled={ocupado}><KeyRound size={16} /> Salvar configuração</button>
        </div>
      </form>
    </section>
  </div>
{:else if !erro}
  <p class="vazio" role="status">Carregando consumo da equipe…</p>
{/if}
