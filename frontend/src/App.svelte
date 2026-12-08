<script>
  import { onMount, tick } from 'svelte';
  import Equipe from './Equipe.svelte';
  import Acesso from './Acesso.svelte';
  import {
    Activity, ArrowDownLeft, ArrowLeft, ArrowRight, ArrowUpRight, CalendarDays,
    Check, CheckCircle2, ChevronRight, CircleAlert, Clock3, Crosshair, Folder,
    Inbox, Laptop, ListTodo, Mail, Pencil, Plug, Plus, RefreshCw, Radio, Search,
    Send, Ticket, Workflow, X, Zap, Users, LogOut
  } from '@lucide/svelte';

  const fontes = {
    ticktick: { nome: 'TickTick', Icon: CheckCircle2 },
    workflow: { nome: 'Workflow', Icon: Ticket },
    eprotocolo: { nome: 'eProtocolo', Icon: Workflow },
    conecta: { nome: 'Conecta', Icon: Mail }
  };
  const nav = [
    { id: 'hoje', nome: 'Hoje', Icon: Crosshair },
    { id: 'fila', nome: 'Fila de entrada', Icon: Inbox },
    { id: 'delegacoes', nome: 'Delegações', Icon: Send },
    { id: 'projetos', nome: 'Projetos', Icon: Folder },
    { id: 'agenda', nome: 'Agenda', Icon: CalendarDays },
    { id: 'equipe', nome: 'Equipe', Icon: Users },
    { id: 'gestao', nome: 'Contas', Icon: Users },
    { id: 'integracoes', nome: 'Integrações', Icon: Plug }
  ];
  const h1 = { hoje: 'Meu trabalho', fila: 'Fila de entrada', delegacoes: 'Delegações', projetos: 'Projetos', agenda: 'Agenda', equipe: 'Equipe', gestao: 'Contas e convites', integracoes: 'Integrações' };
  const formatos = {
    longo: new Intl.DateTimeFormat('pt-BR', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' }),
    curto: new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: 'short', timeZone: 'UTC' }),
    dia: new Intl.DateTimeFormat('pt-BR', { weekday: 'short', timeZone: 'UTC' }),
    hora: new Intl.DateTimeFormat('pt-BR', {hour: '2-digit', minute: '2-digit', timeZone: 'America/Sao_Paulo'}),
    registro: new Intl.DateTimeFormat('pt-BR', {day:'2-digit',month:'short',hour:'2-digit',minute:'2-digit',timeZone:'America/Sao_Paulo'})
  };
  let pagina = $state('hoje');
  let sessao = $state(null);
  let eventos = $state([]);
  let agendaErro = $state('');
  let carregandoAgenda = $state(false);
  const ver = new URLSearchParams(location.search).get('ver') || '';
  let leitura = $derived(Boolean(ver && sessao?.conta?.perfil === 'chefia'));
  let navVisivel = $derived(nav.filter(n => {
    if (n.id === 'equipe') return !leitura && sessao?.conta?.perfil === 'chefia';
    if (n.id === 'gestao') return !leitura && sessao?.conta?.perfil === 'admin';
    if (n.id === 'integracoes') return !leitura;
    return true;
  }));
  let painel = $state(null);
  let integracoes = $state(null);
  let fonteSelecionada = $state('');
  let consulta = $state('');
  let projeto = $state('');
  let mostrarHistorico = $state(false);
  let aviso = $state('');
  let erro = $state('');
  let ocupado = $state(false);
  let sincronizando = $state(false);
  let carregando = $state(true);
  let pedidoPainel = 0;
  let avisoTimer;
  let dialog = $state(null);
  let modal = $state(null);
  let form = $state({});
  let erroModal = $state('');
  let pareamento = $state(null);
  let credenciais = $state({ usuario: '', senha: '', token: '', agendaLogin: '', agendaSenha: '', agendaURL: '' });

  let ativos = $derived(painel?.delegacoes.filter(d => !d.retornou) ?? []);
  let historico = $derived(painel?.delegacoes.filter(d => d.retornou) ?? []);
  let pendentes = $derived(painel ? [...painel.agora, ...painel.foco, ...painel.fila] : []);
  let vagas = $derived(painel ? Math.max(0, painel.limite - painel.foco.length) : 0);
  let sugestoes = $derived(painel?.fila.slice(0, vagas) ?? []);
  let semana = $derived(painel?.atividade ?? []);
  let entradasSemana = $derived(semana.reduce((total, d) => total + d.entradas, 0));
  let feitasSemana = $derived(semana.reduce((total, d) => total + d.feitas, 0));
  let maxGrafico = $derived(Math.max(4, Math.ceil(Math.max(0, ...semana.map(d => Math.max(d.entradas, d.feitas))) / 4) * 4));
  let fila = $derived(pendentes.filter(i =>
    (!fonteSelecionada || i.fonte === fonteSelecionada) &&
    (!consulta.trim() || (i.titulo + ' ' + (i.fonte === 'conecta' || i.fonte === 'ticktick' ? '' : i.referencia) + ' ' + i.detalhe).toLocaleLowerCase('pt-BR').includes(consulta.trim().toLocaleLowerCase('pt-BR')))
  ));
  let visiveisProjeto = $derived(pendentes.filter(i => i.projeto === projeto));
  let ultimaSync = $derived(Object.values(painel?.fontes ?? {}).sort().at(-1) ?? '');

  function data(d, formato = 'curto') {
    return d ? formatos[formato].format(new Date(d + 'T12:00:00Z')).replace(/\.(?=$|\s)/g, '') : '';
  }
  function hora(d) { return d ? formatos.hora.format(new Date(d)) : ''; }
  function iniciais(pessoa) {
    return pessoa.trim().split(/\s+/).slice(0, 2).map(n => [...n][0]).join('').toLocaleUpperCase('pt-BR');
  }
  function nomeProjeto(id) { return painel?.projetos.find(p => p.id === id)?.nome ?? 'Caixa de entrada'; }
  function linkTickTick(item) {
    return item.tickId && item.projeto
      ? 'https://ticktick.com/webapp/#p/' + encodeURIComponent(item.projeto) + '/tasks/' + encodeURIComponent(item.tickId)
      : 'https://ticktick.com/webapp/';
  }
  function fonteItem(i) { return fontes[i.fonte] ?? fontes.ticktick; }
  function nomeRetorno(d) {
    if (d.previsto < painel.hoje) return 'Em atraso';
    if (d.previsto === painel.hoje) return 'Hoje';
    return data(d.previsto);
  }
  function diaLocal(d) { return new Intl.DateTimeFormat('sv-SE', { timeZone: 'America/Sao_Paulo' }).format(d); }
  function rotuloTempo(i) {
    if (!i.ocorrido) return '';
    const t = new Date(i.ocorrido);
    const dia = diaLocal(t);
    return dia === painel.hoje ? hora(t) : data(dia);
  }

  async function api(url, corpo) {
    const resposta = await fetch(url, corpo === undefined ? {} : {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(corpo)
    });
    const dados = await resposta.json().catch(() => ({}));
    if (!resposta.ok) {
      if (resposta.status === 401 && sessao?.equipe && sessao.conta) {
        painel = null;
        integracoes = null;
        sessao = { equipe: true, conta: null };
      }
      throw new Error(dados.erro || 'O TARS não respondeu. Tente novamente.');
    }
    return dados;
  }

  async function carregar() {
    const pedido = ++pedidoPainel;
    const dados = await api(leitura ? '/api/chefia/painel?usuario=' + encodeURIComponent(ver) : '/api/painel');
    if (pedido === pedidoPainel) painel = dados;
  }

  async function carregarIntegracoes() {
    integracoes = await api('/api/integracoes');
    credenciais.usuario = integracoes.usuario;
    credenciais.agendaLogin = integracoes.agendaLogin || integracoes.usuario || '';
    credenciais.agendaURL = integracoes.agendaURL || '';
  }

  function paginaDoHash() {
    const hash = location.hash.slice(1);
    pagina = navVisivel.some(n => n.id === hash) ? hash : 'hoje';
    if (pagina === 'integracoes' && !integracoes) carregarIntegracoes().catch(e => erro = e.message);
    if (pagina === 'agenda') carregarAgenda();
    document.title = 'TARS · ' + h1[pagina];
  }

  onMount(() => {
    window.addEventListener('hashchange', paginaDoHash);
    api('/api/sessao').then(dados => {
      sessao = dados;
      if (!sessao.equipe || sessao.conta) iniciarPainel();
    }).catch(e => { erro = e.message; carregando = false; });
    const atualizador = window.setInterval(() => {
      if ((!sessao?.equipe || sessao?.conta) && painel && !document.hidden && !ocupado && !sincronizando) carregar().catch(() => {});
    }, 30_000);
    return () => {
      window.removeEventListener('hashchange', paginaDoHash);
      window.clearInterval(atualizador);
      window.clearTimeout(avisoTimer);
    };
  });

  async function iniciarPainel() {
    await tick();
    paginaDoHash();
    carregar().catch(e => erro = e.message).finally(() => carregando = false);
  }

  function autenticado(conta) {
    sessao = { equipe: true, conta };
    iniciarPainel();
  }

  async function sair() {
    try { await api('/api/auth/sair', {}); location.assign('/'); }
    catch (e) { erro = e.message; }
  }

  async function carregarAgenda() {
    carregandoAgenda = true;
    agendaErro = '';
    try { eventos = await api(leitura ? '/api/chefia/agenda?usuario=' + encodeURIComponent(ver) : '/api/agenda'); }
    catch (e) { agendaErro = e.message; }
    finally { carregandoAgenda = false; }
  }

  async function configurarAgenda(e) {
    e.preventDefault();
    if (ocupado) return;
    ocupado = true;
    erro = '';
    try {
      await api('/api/integracoes/agenda', { usuario: credenciais.agendaLogin, segredo: credenciais.agendaSenha, link: credenciais.agendaURL });
      credenciais.agendaSenha = '';
      await carregarIntegracoes();
      avisar('Agenda conectada. Abra Agenda para consultar os próximos eventos.');
    } catch (e) { erro = e.message; }
    finally { ocupado = false; }
  }

  function navegar(destino, manterProjeto = false) {
    if (destino === 'projetos' && !manterProjeto) projeto = '';
    if (destino === 'fila') { fonteSelecionada = ''; consulta = ''; }
    location.hash = destino;
    window.scrollTo({ top: 0, behavior: 'instant' });
  }

  function avisar(mensagem) {
    aviso = mensagem;
    window.clearTimeout(avisoTimer);
    avisoTimer = window.setTimeout(() => aviso = '', 4500);
  }

  async function acao(url, dados, sucesso, fechar = false) {
    if (ocupado) return;
    ocupado = true;
    erro = '';
    erroModal = '';
    try {
      await api(url, dados);
      if (fechar) dialog.close();
      avisar(sucesso);
      await carregar();
    } catch (e) {
      if (dialog?.open) erroModal = e.message;
      else erro = e.message;
    } finally {
      ocupado = false;
    }
  }

  async function sincronizar(qual) {
    if (sincronizando) return;
    sincronizando = true;
    erro = '';
    try {
      if (!integracoes) await carregarIntegracoes();
      const destinos = qual ? [qual] : ['ticktick', 'conecta'].filter(f => painel.demo || integracoes[f]);
      if (!destinos.length) throw new Error('Conecte o TickTick ou o Conecta para sincronizar.');
      const tentativas = await Promise.allSettled(destinos.map(f => api('/api/sync/' + f, {})));
      await carregar();
      const recusadas = tentativas.flatMap((t, i) => t.status === 'rejected' ? [fontes[destinos[i]].nome + ' · ' + t.reason.message] : []);
      if (recusadas.length) erro = recusadas.join(' ');
      else avisar('Dados atualizados.');
    } catch (e) { erro = e.message; }
    finally { sincronizando = false; }
  }

  async function configurar(fonte) {
    if (ocupado) return;
    ocupado = true;
    erro = '';
    try {
      if (fonte === 'extensao') {
        pareamento = await api('/api/integracoes/extensao', {});
      } else {
        const ticktick = fonte === 'ticktick';
        await api('/api/integracoes/' + fonte, { usuario: credenciais.usuario, segredo: ticktick ? credenciais.token : credenciais.senha });
        if (ticktick) credenciais.token = '';
        else credenciais.senha = '';
        await sincronizar(fonte);
      }
      await carregarIntegracoes();
    } catch (e) { erro = e.message; }
    finally { ocupado = false; }
  }

  async function abrir(tipo, item = null, d = null, urgente = false) {
    erroModal = '';
    modal = { tipo, item, d, urgente };
    form = {
      titulo: item && (tipo === 'tarefa' || tipo === 'renomearTarefa') ? item.titulo : '',
      projeto: projeto || '',
      descricao: '', prazo: '', pedido: '', nome: tipo === 'renomearProjeto' ? nomeProjeto(projeto) : '',
      pessoa: '', motivo: '', previsto: d?.previsto ?? painel?.hoje ?? '', resultado: ''
    };
    await tick();
    if (!dialog.open) dialog.showModal();
    else dialog.querySelector('[data-primeiro]')?.focus();
  }

  function definirFoco(item, foco, pedido = '', fechar = false) {
    return acao('/api/itens/' + item.id + '/foco', { foco, pedido },
      foco === 'agora' ? 'Adicionada a Fazer agora.' : foco === 'normal' ? 'Adicionada ao foco.' : 'Prioridade removida.', fechar);
  }

  function enviar(evento) {
    evento.preventDefault();
    if (!modal) return;
    const { tipo, item, d, urgente } = modal;
    switch (tipo) {
      case 'tarefa':
        return acao('/api/tarefas', { ...form, urgente, vincular: item?.id ?? 0 }, 'Tarefa criada no TickTick.', true);
      case 'projeto':
        return acao('/api/projetos', { nome: form.nome }, 'Projeto criado no TickTick.', true);
      case 'renomearProjeto':
        return acao('/api/projetos/' + encodeURIComponent(projeto) + '/renomear', { nome: form.nome }, 'Projeto renomeado.', true);
      case 'renomearTarefa':
        return acao('/api/itens/' + item.id + '/renomear', { titulo: form.titulo }, 'Tarefa renomeada.', true);
      case 'agora':
        return definirFoco(item, 'agora', form.pedido, true);
      case 'delegar':
        return acao('/api/itens/' + item.id + '/delegar', form, 'Delegação registrada.', true);
      case 'reagendar':
        return acao('/api/delegacoes/' + d.id + '/reagendar', form, 'Retorno reagendado.', true);
      case 'retorno':
        return acao('/api/delegacoes/' + d.id + '/retorno', form, 'Retorno registrado.', true);
    }
  }

  const nomesModal = {
    tarefa: 'Nova tarefa', projeto: 'Novo projeto', renomearProjeto: 'Renomear projeto', renomearTarefa: 'Renomear tarefa', agora: 'Fazer agora', delegar: 'Registrar delegação',
    reagendar: 'Reagendar retorno', retorno: 'Registrar retorno', item: 'Detalhes da atividade', delegacao: 'Acompanhar delegação'
  };
</script>

{#snippet selo(i)}
  {@const f = fonteItem(i)}
  <span class="fonte {i.fonte}"><f.Icon size={13} strokeWidth={1.9} />{f.nome}</span>
{/snippet}

{#snippet linha(i, contexto = 'fila')}
  {@const f = fonteItem(i)}
  <li class="linha">
    <span class="tipo-icone {i.fonte}"><f.Icon size={17} strokeWidth={1.8} /></span>
    <button class="linha-titulo" onclick={() => abrir('item', i)}>
      <span class="linha-texto">
        <strong>{i.titulo || 'Atividade sem título'}</strong>
        <span>{f.nome}{#if i.projeto} <span class="ponto-medio">·</span> {nomeProjeto(i.projeto)}{:else if i.fonte === 'workflow' || i.fonte === 'eprotocolo'} <span class="ponto-medio">·</span> {i.referencia}{/if}</span>
      </span>
      {#if contexto !== 'sugestao'}
        {#if i.ocorrido}<span class="hora">{rotuloTempo(i)}</span>{/if}
        <ChevronRight class="linha-abrir" size={17} aria-hidden="true" />
      {/if}
    </button>
    {#if contexto === 'sugestao' && !leitura}
      <button class="botao mini discreto" disabled={ocupado} onclick={() => definirFoco(i, 'normal')} aria-label={'Fixar no foco: ' + i.titulo}><Plus size={15} /> <span>Fixar</span></button>
    {/if}
  </li>
{/snippet}

{#snippet retornoLinha(d)}
  <li>
    <button class="retorno-linha" onclick={() => abrir('delegacao', d.item, d)}>
      <span class="avatar" data-cor={d.id % 3}>{iniciais(d.pessoa)}</span>
      <span class="retorno-texto"><strong>{d.pessoa}</strong><span>{d.item.titulo}</span></span>
      <span class="retorno-data">
        <span class:atrasado={d.previsto < painel.hoje} class:vence={d.previsto === painel.hoje}>{d.retornou ? 'Recebido' : nomeRetorno(d)}</span>
        {#if !d.retornou && d.previsto < painel.hoje}<small>{data(d.previsto)}</small>{/if}
      </span>
    </button>
  </li>
{/snippet}

{#if sessao?.equipe && !sessao.conta}
  <Acesso {api} {autenticado} />
{:else if sessao}
<aside class="lateral">
  <a class="marca" href="#hoje" aria-label="TARS, início"><img src="/favicon.svg" width="35" height="35" alt="" /><span>TARS<small>Área de trabalho</small></span></a>
  <nav aria-label="Navegação principal">
    {#each navVisivel as n (n.id)}
      <a class:atual={pagina === n.id} class:nav-rodape={n.id === 'integracoes'} href={'#' + n.id} onclick={(e) => { e.preventDefault(); navegar(n.id); }} aria-current={pagina === n.id ? 'page' : undefined}>
        <n.Icon size={19} strokeWidth={1.8} /><span>{n.nome}</span>
        {#if n.id === 'delegacoes' && ativos.length}<small>{ativos.length}</small>{/if}
      </a>
    {/each}
  </nav>
  <div class="estado-local"><Laptop size={16} /><span>{sessao.conta ? sessao.conta.nome : 'Servidor local'}</span>{#if sessao.conta}<button class="sair-equipe" aria-label="Sair da conta" onclick={sair}><LogOut size={17} /></button>{:else}<i aria-hidden="true"></i>{/if}</div>
</aside>

<main class="miolo" id="principal">
  <header class="topo">
    <div class="localizacao"><span>Área de trabalho</span><ChevronRight size={14} /><strong>{navVisivel.find(n => n.id === pagina)?.nome}</strong></div>
    <div class="topo-acoes">
      {#if painel?.demo}<span class="demo">Demonstração</span>{/if}
      {#if leitura}
        <span class="demo">Visualizando @{ver}</span><a class="botao discreto" href="/#equipe">Voltar à equipe</a>
      {:else}
      <button class="botao discreto" disabled={sincronizando || !painel} onclick={() => sincronizar()}>
        <RefreshCw size={16} class={sincronizando ? 'girando' : ''} /><span>{sincronizando ? 'Sincronizando' : 'Sincronizar'}</span>
      </button>
      <button class="botao primario" disabled={!painel} onclick={() => abrir('tarefa')}><Plus size={19} /><span>Nova tarefa</span></button>
      {/if}
    </div>
  </header>

  <div class="conteudo">
    <div class="cabecalho">
      <div>
        <h1>{h1[pagina]}</h1>
        {#if pagina === 'hoje' && painel}<p class="data-hoje"><CalendarDays size={16} />{data(painel.hoje, 'longo')}</p>{/if}
      </div>
      {#if pagina === 'hoje' && ultimaSync}
        <span class="atualizacao"><span></span>Última sincronização {diaLocal(new Date(ultimaSync)) === painel.hoje ? 'às ' + hora(ultimaSync) : formatos.registro.format(new Date(ultimaSync))}</span>
      {/if}
      {#if pagina === 'projetos' && painel && !leitura}
        <button class="botao discreto" onclick={() => abrir('projeto')}><Plus size={17} />Novo projeto</button>
      {/if}
    </div>

    {#if erro}
      <div class="erro" role="alert"><CircleAlert size={19} /><span>{erro}</span><button class="icone-btn" aria-label="Dispensar aviso" onclick={() => erro = ''}><X size={15} /></button></div>
    {/if}

    {#if pagina === 'gestao' || pagina === 'equipe'}
      <Equipe {api} admin={pagina === 'gestao'} />
    {:else if pagina === 'agenda'}
      <section class="painel pagina-lista agenda-lista">
        <div class="secao-cab"><div><h2><CalendarDays size={19} /> Próximos 15 dias</h2><p>Calendário do Conecta Webmail</p></div><button class="botao discreto" disabled={carregandoAgenda} onclick={carregarAgenda}>Atualizar</button></div>
        {#if agendaErro}<p class="vazio" role="status">{agendaErro} {#if !leitura}<a href="#integracoes">Abrir integrações</a>{/if}</p>
        {:else}
          <ul class="linhas">
            {#each eventos as evento}
              <li class="conta-linha"><div><strong>{evento.titulo}</strong><p>{formatos.registro.format(new Date(evento.inicio))} · {evento.diaInteiro ? 'Dia inteiro' : 'até ' + hora(evento.fim)}</p></div></li>
            {:else}<li class="vazio">{carregandoAgenda ? 'Consultando agenda…' : 'Nenhum evento nesse período.'}</li>{/each}
          </ul>
        {/if}
      </section>
    {:else if carregando}
      <div class="carregamento" role="status" aria-label="Carregando painel"><span></span><span></span><span></span></div>
    {:else if !painel}
      <button class="botao discreto" onclick={() => carregar().catch(e => erro = e.message)}>Recarregar painel</button>
    {:else if pagina === 'hoje'}
      <section class="urgente" aria-labelledby="titulo-agora">
        <div class="urgente-cab">
          <span class="urgente-icone"><Zap size={21} strokeWidth={1.9} /></span>
          <div><h2 id="titulo-agora">Fazer agora</h2>{#if !painel.agora.length}<p>Reserve este espaço para pedidos que precisam passar à frente.</p>{/if}</div>
          {#if !leitura}<button class="botao adicionar-urgente" onclick={() => abrir('tarefa', null, null, true)}><Plus size={17} /><span>Adicionar urgente</span></button>{/if}
        </div>
        {#if painel.agora.length}
          <ul aria-label="Prioridades imediatas" class="urgente-lista">
            {#each painel.agora as i (i.id)}
              <li>
                <button class="urgente-item" onclick={() => abrir('item', i)}>
                  <span><strong>{i.titulo}</strong><small>{i.pedido || fonteItem(i).nome}</small></span><ArrowUpRight size={21} />
                </button>
              </li>
            {/each}
          </ul>
        {/if}
      </section>

      <div class="grade">
        <section class="painel foco" aria-labelledby="titulo-foco">
          <div class="secao-cab">
            <div><h2 id="titulo-foco"><Crosshair size={19} />Foco de hoje</h2><p>Três atividades para tocar de cada vez.</p></div>
            <span class="contagem"><b>{painel.foco.length}</b> / {painel.limite} fixadas</span>
          </div>
          <ul class="linhas">
            {#each painel.foco as i (i.id)}{@render linha(i, 'foco')}{/each}
            {#each sugestoes as i (i.id)}{@render linha(i, 'sugestao')}{/each}
            {#if !painel.foco.length && !sugestoes.length}<li class="vazio">As próximas atividades aparecem aqui conforme as fontes recebem dados.</li>{/if}
          </ul>
          {#if sugestoes.length}
            <div class="secao-rodape"><Clock3 size={15} /> Sugestões pela atividade mais recente</div>
          {:else if painel.foco.length}
            <div class="secao-rodape"><Check size={15} /> As prioridades urgentes ficam acima e têm vagas próprias.</div>
          {/if}
        </section>

        <section class="painel retornos" aria-labelledby="titulo-retornos">
          <div class="secao-cab">
            <div><h2 id="titulo-retornos"><ArrowDownLeft size={19} />Próximos retornos</h2><p>{ativos.length ? ativos.length + (ativos.length === 1 ? ' delegação em aberto' : ' delegações em aberto') : 'Nenhuma delegação em aberto'}</p></div>
            <a class="icone-btn" href="#delegacoes" aria-label="Ver delegações"><ArrowUpRight size={18} /></a>
          </div>
          {#if ativos.length}
            <ul>{#each ativos.slice(0, 4) as d (d.id)}{@render retornoLinha(d)}{/each}</ul>
          {:else}<p class="vazio">Abra uma atividade para registrar com quem ela ficou e quando deve voltar.</p>{/if}
        </section>

        <section class="painel caixa" aria-labelledby="titulo-fila">
          <div class="secao-cab">
            <div><h2 id="titulo-fila"><Inbox size={19} />Fila de entrada</h2><p>Atividades recentes das suas fontes.</p></div>
            <a class="ver" href="#fila" onclick={(e) => {e.preventDefault(); navegar('fila');}}>Ver fila <ArrowRight size={16} /></a>
          </div>
          <ul class="linhas">
            {#each painel.fila.slice(0, 4) as i (i.id)}{@render linha(i)}{/each}
            {#if !painel.fila.length}<li class="vazio">Nenhuma atividade aguardando. <a href="#integracoes">Conectar fontes</a></li>{/if}
          </ul>
        </section>

        <section class="painel atividade" aria-labelledby="titulo-atividade">
          <div class="secao-cab"><div><h2 id="titulo-atividade"><Activity size={19} />Atividade</h2><p>Últimos sete dias</p></div></div>
          <div class="grafico" aria-label="Entradas e conclusões por dia">
            <div class="eixo" aria-hidden="true"><span>{maxGrafico}</span><span>{maxGrafico / 2}</span><span>0</span></div>
            <div class="barras">
              {#each semana as d (d.dia)}
                <div class="col-dia" title={data(d.dia) + ' · ' + d.entradas + ' entradas e ' + d.feitas + ' concluídas'} aria-label={data(d.dia) + ': ' + d.entradas + ' entradas, ' + d.feitas + ' concluídas'} role="img">
                  <div class="col-barras">
                    <span class="barra entradas" style:--altura={d.entradas / maxGrafico * 100 + '%'}></span>
                    <span class="barra feitas" style:--altura={d.feitas / maxGrafico * 100 + '%'}></span>
                  </div>
                  <span class:hoje={d.dia === painel.hoje}>{data(d.dia, 'dia')}</span>
                </div>
              {/each}
            </div>
          </div>
          <div class="legenda"><span><i></i><b>{entradasSemana}</b> entradas</span><span><i></i><b>{feitasSemana}</b> concluídas</span></div>
        </section>
      </div>

    {:else if pagina === 'fila'}
      <section class="painel pagina-lista" aria-labelledby="titulo-listagem">
        <div class="secao-cab lista-cab">
          <div><h2 id="titulo-listagem"><Inbox size={19} />Atividades</h2><p>Da mais recente para a mais antiga, após as prioridades fixadas.</p></div>
          <label class="busca"><Search size={17} /><input type="search" placeholder="Buscar atividade" bind:value={consulta} aria-label="Buscar atividade" /></label>
        </div>
        <div class="filtros" aria-label="Filtrar por fonte">
          <button class:selecionado={!fonteSelecionada} aria-pressed={!fonteSelecionada} onclick={() => fonteSelecionada = ''}>Todas</button>
          {#each Object.entries(fontes) as [id, f]}
            <button class:selecionado={fonteSelecionada === id} aria-pressed={fonteSelecionada === id} onclick={() => fonteSelecionada = id}><f.Icon size={14} />{f.nome}</button>
          {/each}
        </div>
        <ul class="linhas">
          {#each fila as i (i.id)}{@render linha(i)}{/each}
          {#if !fila.length}<li class="vazio">{consulta || fonteSelecionada ? 'Nenhuma atividade corresponde ao filtro.' : 'Nenhuma atividade em aberto.'}</li>{/if}
        </ul>
      </section>

    {:else if pagina === 'delegacoes'}
      <section class="painel pagina-lista" aria-labelledby="titulo-delegadas">
        <div class="secao-cab lista-cab">
          <div><h2 id="titulo-delegadas"><Send size={19} />{mostrarHistorico ? 'Retornos registrados' : 'Aguardando retorno'}</h2><p>{mostrarHistorico ? historico.length : ativos.length} atividades</p></div>
          <div class="filtros abas"><button class:selecionado={!mostrarHistorico} aria-pressed={!mostrarHistorico} onclick={() => mostrarHistorico = false}>Em aberto</button><button class:selecionado={mostrarHistorico} aria-pressed={mostrarHistorico} onclick={() => mostrarHistorico = true}>Histórico</button></div>
        </div>
        <ul class="linhas">
          {#each mostrarHistorico ? historico : ativos as d (d.id)}{@render retornoLinha(d)}{:else}
            <li class="vazio">{mostrarHistorico ? 'Nenhum retorno registrado.' : 'Abra uma atividade e use Delegar para começar um acompanhamento.'}</li>
          {/each}
        </ul>
      </section>

    {:else if pagina === 'projetos'}
      <section class="painel pagina-lista" aria-labelledby="titulo-projetos">
        <div class="secao-cab">
          <div>
            {#if projeto}<button class="botao texto" onclick={() => projeto = ''}><ArrowLeft size={16} /> Todos os projetos</button>{/if}
            <h2 id="titulo-projetos"><Folder size={19} />{projeto ? nomeProjeto(projeto) : 'Projetos do TickTick'}</h2>
          </div>
          {#if projeto}<div class="acoes-projeto">
            {#if !leitura}<button class="botao discreto" onclick={() => abrir('renomearProjeto')}><Pencil size={15} />Renomear</button>{/if}
            {#if !painel.demo}<a class="ver" href={'https://ticktick.com/webapp/#p/' + encodeURIComponent(projeto)} target="_blank" rel="noreferrer">Abrir no TickTick <ArrowUpRight size={16} /></a>{/if}
          </div>{/if}
        </div>
        <ul class="linhas">
          {#if projeto}
            {#each visiveisProjeto as i (i.id)}{@render linha(i)}{:else}<li class="vazio">Nenhuma atividade em aberto neste projeto.</li>{/each}
          {:else}
            {#each painel.projetos as p (p.id)}
              <li><button class="retorno-linha" onclick={() => projeto = p.id}><span class="tipo-icone ticktick"><Folder size={17} /></span><span class="retorno-texto"><strong>{p.nome}</strong><span>{pendentes.filter(i => i.projeto === p.id).length} atividades em aberto</span></span><ChevronRight size={17} /></button></li>
            {:else}<li class="vazio">Conecte o TickTick para ver seus projetos. <a href="#integracoes">Abrir integrações</a></li>{/each}
          {/if}
        </ul>
      </section>

    {:else if pagina === 'integracoes' && !leitura}
      <section class="painel pagina-lista" aria-labelledby="titulo-integracoes">
        <div class="secao-cab"><div><h2 id="titulo-integracoes"><Plug size={19} />Fontes de trabalho</h2><p>Conecte as fontes deste computador.</p></div></div>
        {#if painel.demo}<p class="vazio">Esta sessão usa dados de demonstração. Inicie o TARS em modo normal para conectar suas contas.</p>{/if}
        {#if integracoes && !integracoes.cofre && !painel.demo}<p class="vazio"><CircleAlert size={16} /> Desbloqueie o cofre de credenciais do sistema para salvar integrações.</p>{/if}
        {#each ['ticktick', 'conecta', 'extensao'] as f}
          {@const conf = f === 'extensao' ? { nome: 'Extensão de navegador', Icon: Radio } : fontes[f]}
          <div class="integracao">
            <span class="tipo-icone {f}"><conf.Icon size={18} /></span>
            <div class="integracao-conteudo">
              <h3>{conf.nome}</h3>
              <p>{f === 'ticktick' ? 'Tarefas e projetos pelo MCP oficial.' : f === 'conecta' ? 'Metadados da caixa de entrada por IMAP com TLS.' : 'eProtocolo e Workflow nas páginas que você abre.'}</p>
              {#if f === 'extensao'}
                <p class="estado-fonte">{painel.fontes.eprotocolo ? 'eProtocolo · ' + formatos.registro.format(new Date(painel.fontes.eprotocolo)) : 'eProtocolo · sem captura'} <br />{painel.fontes.workflow ? 'Workflow · ' + formatos.registro.format(new Date(painel.fontes.workflow)) : 'Workflow · sem captura'}</p>
                <button class="botao discreto" disabled={ocupado || painel.demo} onclick={() => configurar(f)}>Preparar extensão</button>
                {#if pareamento}
                  <div class="parear">
                    <p>Em <strong>Gerenciar extensões</strong> no Chrome ou Edge, ative o modo do desenvolvedor, carregue a pasta e cole o endereço e o token nas opções.</p>
                    <label>Pasta da extensão <input readonly value={pareamento.pasta} onclick={(e) => e.currentTarget.select()} /></label>
                    <label>Endereço do servidor <input readonly value={pareamento.servidor} onclick={(e) => e.currentTarget.select()} /></label>
                    {#if sessao?.equipe}<p>Em outro computador, baixe o ZIP abaixo e extraia na pasta instalada antes de recarregar o leitor.</p><a class="ver" href="/api/extensao.zip">Baixar leitor do navegador <ArrowUpRight size={15} /></a>{/if}
                    <label>Token de pareamento <input readonly value={pareamento.token} onclick={(e) => e.currentTarget.select()} /></label>
                    <button class="botao texto" onclick={() => pareamento = null}>Ocultar token</button>
                  </div>
                {/if}
              {:else}
                <p class="estado-fonte">{painel.erros[f] || (painel.fontes[f] ? 'Sincronizado em ' + formatos.registro.format(new Date(painel.fontes[f])) : 'Aguardando sincronização')}</p>
                <form class="integracao-form" onsubmit={(e) => { e.preventDefault(); configurar(f); }}>
                  {#if f === 'ticktick'}
                    <label>Token de API <input type="password" bind:value={credenciais.token} required autocomplete="off" disabled={painel.demo} /></label>
                    <a class="ver manual" href="https://help.ticktick.com/articles/7438129581631995904" target="_blank" rel="noreferrer">Obter token <ArrowUpRight size={15} /></a>
                  {:else}
                    <label>Login institucional <input bind:value={credenciais.usuario} required autocomplete="username" disabled={painel.demo} /></label>
                    <label>Senha <input type="password" bind:value={credenciais.senha} required autocomplete="current-password" disabled={painel.demo} /></label>
                    <small>IMAP · {integracoes?.host ?? 'expresso.pr.gov.br:993'} · SSL/TLS</small>
                  {/if}
                  <div class="form-acoes"><button class="botao primario" disabled={ocupado || painel.demo}>Salvar e sincronizar</button>
                    {#if integracoes?.[f]}<button type="button" class="botao discreto" disabled={sincronizando || ocupado} onclick={() => sincronizar(f)}>Sincronizar</button>{/if}
                  </div>
                </form>
              {/if}
            </div>
          </div>
        {/each}
        <div class="integracao">
          <span class="tipo-icone conecta"><CalendarDays size={18} /></span>
          <div class="integracao-conteudo">
            <h3>Agenda do Conecta</h3>
            <p>No Conecta, abra Agenda → opções do calendário → Links para este Calendário. Copie a URL CalDAV.</p>
            <form class="integracao-form" onsubmit={configurarAgenda}>
              <label>URL CalDAV <input bind:value={credenciais.agendaURL} required disabled={painel.demo} /></label>
              <label>Login institucional <input bind:value={credenciais.agendaLogin} required disabled={painel.demo} /></label>
              <label>Senha <input type="password" bind:value={credenciais.agendaSenha} required autocomplete="current-password" disabled={painel.demo} /></label>
              <div class="form-acoes"><button class="botao primario" disabled={ocupado || painel.demo}>Salvar calendário</button></div>
            </form>
          </div>
        </div>
      </section>
    {/if}
  </div>
</main>

<div class="avisos" role="status" aria-live="polite">{#if aviso}<p><CheckCircle2 size={19} />{aviso}</p>{/if}</div>

<dialog bind:this={dialog} closedby={ocupado ? "none" : "any"} aria-labelledby="modal-titulo" oncancel={(e) => { if (ocupado) e.preventDefault(); }}>
  {#if modal}
    <div class="modal-cab">
      <h2 id="modal-titulo">{modal.tipo === 'tarefa' && modal.urgente ? 'Nova tarefa urgente' : modal.tipo === 'tarefa' && modal.item ? 'Criar no TickTick' : nomesModal[modal.tipo]}</h2>
      <button class="icone-btn" aria-label="Fechar detalhes" disabled={ocupado} onclick={() => dialog.close()}><X size={22} /></button>
    </div>
    {#if erroModal}<p class="erro" role="alert"><CircleAlert size={18} />{erroModal}</p>{/if}
    {#if modal.tipo === 'item'}
      {@const i = modal.item}
      <div class="modal-corpo">
        {@render selo(i)}
        <h3>{i.titulo}</h3>
        {#if i.detalhe}<p class="detalhe">{i.detalhe}</p>{/if}
        <dl class="registro">
          {#if i.ocorrido}<div><dt>Atividade</dt><dd>{formatos.registro.format(new Date(i.ocorrido))}</dd></div>{/if}
          {#if i.prazo}<div><dt>Prazo</dt><dd>{data(i.prazo)}</dd></div>{/if}
          {#if i.pedido}<div><dt>Motivo da prioridade</dt><dd>{i.pedido}</dd></div>{/if}
          {#if i.link}<div><dt>Origem</dt><dd><a href={i.link} target="_blank" rel="noreferrer">Abrir {fonteItem(i).nome} <ArrowUpRight size={13} /></a></dd></div>{/if}
          {#if i.tickId && !painel.demo}<div><dt>TickTick</dt><dd><a href={linkTickTick(i)} target="_blank" rel="noreferrer">Abrir tarefa <ArrowUpRight size={13} /></a></dd></div>{/if}
        </dl>
        {#if !leitura}<div class="form-acoes">
          {#if i.foco}<button class="botao discreto" disabled={ocupado} onclick={() => definirFoco(i, '', '', true)}>Liberar prioridade</button>
          {:else}<button class="botao discreto" disabled={ocupado} onclick={() => definirFoco(i, 'normal', '', true)}><Crosshair size={16} /> Fixar no foco</button>{/if}
          {#if i.foco !== 'agora'}<button class="botao discreto" onclick={() => abrir('agora', i)}><Zap size={16} /> Fazer agora</button>{/if}
          <button class="botao discreto" onclick={() => abrir('delegar', i)}><Send size={16} /> Delegar</button>
          {#if i.fonte === 'ticktick'}<button class="botao discreto" onclick={() => abrir('renomearTarefa', i)}><Pencil size={16} /> Renomear</button>{/if}
          {#if !i.tickId}<button class="botao discreto" onclick={() => abrir('tarefa', i)}><Plus size={16} /> Criar no TickTick</button>{/if}
          <button class="botao primario" disabled={ocupado} onclick={() => acao('/api/itens/' + i.id + '/concluir', {}, 'Atividade concluída.', true)}><Check size={17} /> Concluir</button>
        </div>{/if}
      </div>
    {:else if modal.tipo === 'delegacao'}
      {@const d = modal.d}
      <div class="modal-corpo">
        <h3>{d.item.titulo}</h3>
        <dl class="registro">
          <div><dt>Com quem está</dt><dd>{d.pessoa}</dd></div>
          <div><dt>Delegada em</dt><dd>{formatos.registro.format(new Date(d.criado))}</dd></div>
          <div><dt>Retorno combinado</dt><dd>{data(d.previsto)}</dd></div>
          <div><dt>Motivo</dt><dd>{d.motivo}</dd></div>
          {#if d.retornou}<div><dt>Retorno em {formatos.registro.format(new Date(d.retornou))}</dt><dd>{d.resultado}</dd></div>{/if}
        </dl>
        {#if d.mudancas.length}
          <h4>Alterações de prazo</h4>
          <ul class="mudancas">{#each d.mudancas as m}<li><strong>{data(m.anterior)} → {data(m.novo)}</strong><span>{m.motivo}</span><small>{formatos.registro.format(new Date(m.em))}</small></li>{/each}</ul>
        {/if}
        {#if !d.retornou && !leitura}
          <div class="form-acoes"><button class="botao discreto" onclick={() => abrir('reagendar', d.item, d)}><CalendarDays size={16} /> Reagendar</button><button class="botao primario" onclick={() => abrir('retorno', d.item, d)}><ArrowDownLeft size={17} /> Registrar retorno</button></div>
        {/if}
      </div>
    {:else}
      <form class="modal-corpo campos" onsubmit={enviar}>
        {#if modal.tipo === 'tarefa'}
          {#if modal.item}<p>Revise os dados que serão enviados ao TickTick.</p>{/if}
          <label>Título <input data-primeiro bind:value={form.titulo} required maxlength="250" /></label>
          <label>Projeto <select bind:value={form.projeto}><option value="">Caixa de entrada do TickTick</option>{#each painel?.projetos ?? [] as p (p.id)}<option value={p.id}>{p.nome}</option>{/each}</select></label>
          <label>Descrição opcional <textarea bind:value={form.descricao} rows="3" maxlength="4000"></textarea></label>
          <label>Prazo opcional <input type="date" bind:value={form.prazo} /></label>
        {:else if modal.tipo === 'projeto' || modal.tipo === 'renomearProjeto'}
          <label>Nome do projeto <input data-primeiro bind:value={form.nome} required maxlength="120" /></label>
        {:else if modal.tipo === 'renomearTarefa'}
          <label>Título <input data-primeiro bind:value={form.titulo} required maxlength="250" /></label>
        {/if}
        {#if modal.tipo === 'agora' || modal.urgente}
          <label>Motivo ou quem pediu <input data-primeiro={modal.tipo === 'agora' ? '' : undefined} bind:value={form.pedido} maxlength="300" placeholder="Opcional" /></label>
        {/if}
        {#if modal.tipo === 'delegar'}
          <label>Pessoa responsável <input data-primeiro bind:value={form.pessoa} required maxlength="120" /></label>
        {/if}
        {#if modal.tipo === 'delegar' || modal.tipo === 'reagendar'}
          <label>Data combinada de retorno <input data-primeiro={modal.tipo === 'reagendar' ? '' : undefined} type="date" bind:value={form.previsto} required /></label>
          <label>{modal.tipo === 'reagendar' ? 'Motivo da alteração' : 'Motivo da delegação'} <textarea bind:value={form.motivo} rows="3" required maxlength="2000"></textarea></label>
        {/if}
        {#if modal.tipo === 'retorno'}
          <label>O que voltou e o que falta fazer <textarea data-primeiro bind:value={form.resultado} rows="4" required maxlength="2000"></textarea></label>
        {/if}
        <div class="form-acoes">
          <button type="button" class="botao discreto" disabled={ocupado} onclick={() => dialog.close()}>Cancelar</button>
          <button class="botao primario" disabled={ocupado}><Check size={17} />{ocupado ? 'Salvando…' : modal.tipo === 'tarefa' ? 'Criar tarefa' : modal.tipo === 'projeto' ? 'Criar projeto' : 'Salvar'}</button>
        </div>
      </form>
    {/if}
  {/if}
</dialog>

{:else if erro}<main class="acesso"><p class="erro" role="alert">{erro}</p></main>{/if}
