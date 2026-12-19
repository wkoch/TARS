<script>
  import { onMount, tick } from 'svelte';
  import Equipe from './Equipe.svelte';
  import Acesso from './Acesso.svelte';
  import Tarefas from './Tarefas.svelte';
  import Assistente from './Assistente.svelte';
  import Organizacao from './Organizacao.svelte';
  import Recebidas from './Recebidas.svelte';
  import RegistroAtividade from './RegistroAtividade.svelte';
  import Plano from './Plano.svelte';
  import {
    Activity, ArrowDownLeft, ArrowLeft, ArrowRight, ArrowUpRight, CalendarDays,
    Check, CheckCircle2, ChevronRight, CircleAlert, Clock3, Crosshair, Folder,
    Inbox, Laptop, ListTodo, Mail, Pencil, Plug, Plus, RefreshCw, Radio, Search,
    Send, Ticket, Workflow, X, Zap, Users, UserRound, LogOut, MessageSquare, Sparkles, GitBranch
  } from '@lucide/svelte';

  const fontes = {
    tars: { nome: 'Tarefa', Icon: ListTodo },
    workflow: { nome: 'Workflow', Icon: Ticket },
    eprotocolo: { nome: 'eProtocolo', Icon: Workflow },
    conecta: { nome: 'Conecta', Icon: Mail }
  };
  const nav = [
    { id: 'hoje', nome: 'Hoje', Icon: Crosshair },
    { id: 'fila', nome: 'Fila de entrada', Icon: Inbox },
    { id: 'delegacoes', nome: 'Delegações', Icon: Send },
    { id: 'tarefas', nome: 'Tarefas', Icon: ListTodo },
    { id: 'projetos', nome: 'Projetos', Icon: Folder },
    { id: 'organizacao', nome: 'Organização', Icon: GitBranch },
    { id: 'assistente', nome: 'Chat do TARS', Icon: MessageSquare },
    { id: 'agenda', nome: 'Agenda', Icon: CalendarDays },
    { id: 'equipe', nome: 'Equipe', Icon: Users },
    { id: 'gestao', nome: 'Contas', Icon: Users },
    { id: 'integracoes', nome: 'Integrações', Icon: Plug }
  ];
  const h1 = { hoje: 'Meu trabalho', fila: 'Fila de entrada', delegacoes: 'Delegações', tarefas: 'Tarefas', projetos: 'Projetos', organizacao: 'Organização automática', assistente: 'Chat do TARS', agenda: 'Agenda', equipe: 'Gestão da equipe', gestao: 'Contas e convites', integracoes: 'Integrações' };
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
  const atividadeVisualizada = Number(new URLSearchParams(location.search).get('item'));
  let leitura = $derived(Boolean(ver && sessao?.conta?.perfil === 'chefia'));
  let navVisivel = $derived(nav.filter(n => {
    if (n.id === 'equipe') return !leitura && sessao?.conta?.perfil === 'chefia';
    if (n.id === 'gestao') return !leitura && sessao?.conta?.perfil === 'admin';
    if (n.id === 'integracoes' || n.id === 'assistente' || n.id === 'organizacao') return !leitura;
    return true;
  }));
  let painel = $state(null);
  let integracoes = $state(null);
  let fonteSelecionada = $state('');
  let consulta = $state('');
  let filtroCorreio = $state('');
  let verConcluidas = $state(false);
  let analiseIA = $state(null);
  let analisando = $state(false);
  let analiseErro = $state('');
  let projeto = $state('');
  let abaDelegacao = $state('enviadas');
  let recebidas = $state([]);
  let destinatarios = $state([]);
  let carregandoDestinatarios = $state(false);
  let modoDestinatario = $state('terceiro');
  let erroDestinatarios = $state('');
  let aviso = $state('');
  let desfazer = $state(null);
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
  let novaSubtarefa = $state('');
  let pareamento = $state(null);
  let credenciais = $state({ usuario: '', nome: '', senha: '', agendaLogin: '', agendaSenha: '', agendaURL: '' });

  let pendentesRecebidas = $derived(recebidas.filter(d => !d.retornou));
  let novasRecebidas = $derived(pendentesRecebidas.filter(d => !d.aceita).length);
  let ativos = $derived(painel?.delegacoes.filter(d => !d.retornou) ?? []);
  let historico = $derived(painel?.delegacoes.filter(d => d.retornou) ?? []);
  let pendentes = $derived(painel ? [...painel.agora, ...painel.foco, ...painel.fila] : []);
  let vagas = $derived(painel ? Math.max(0, painel.limite - painel.foco.length) : 0);
  let sugestoes = $derived.by(() => {
    if (!leitura || !painel || !vagas) return [];
    return (painel.sugestoes ?? []).slice(0, vagas);
  });
  let filaVisivel = $derived(painel?.fila.filter(i => !correioOculto(painel.correio?.[i.id])) ?? []);
  let semana = $derived(painel?.atividade ?? []);
  let entradasSemana = $derived(semana.reduce((total, d) => total + d.entradas, 0));
  let feitasSemana = $derived(semana.reduce((total, d) => total + d.feitas, 0));
  let maxGrafico = $derived(Math.max(4, Math.ceil(Math.max(0, ...semana.map(d => Math.max(d.entradas, d.feitas))) / 4) * 4));
  let fila = $derived((verConcluidas ? painel?.concluidas ?? [] : pendentes).filter(i =>
    (!fonteSelecionada || i.fonte === fonteSelecionada) && filtroEmail(i) &&
    (!consulta.trim() || (i.titulo + ' ' + (i.fonte === 'conecta' || i.fonte === 'tars' ? '' : i.referencia) + ' ' + i.detalhe).toLocaleLowerCase('pt-BR').includes(consulta.trim().toLocaleLowerCase('pt-BR')))
  ));
  let projetoAtual = $derived(painel?.projetos.find(p => p.id === projeto));
  let itemAtual = $derived(painel?.tarefas.find(i => i.id === modal?.item?.id) ?? modal?.item);
  let secoesFormulario = $derived(painel?.secoes.filter(s => s.projeto === form.projeto) ?? []);
  let buscaTarefas = $state(false);
  let ultimaSync = $derived(Object.values(painel?.fontes ?? {}).sort().at(-1) ?? '');

  function correioOculto(c) { return c?.manual === 'ruido' || (!c?.manual && c?.ruido && !c.direto && !c.mencao); }
  function filtroEmail(i) {
    const c = painel?.correio?.[i.id];
    switch (filtroCorreio) {
      case 'direto': return c?.direto && !correioOculto(c);
      case 'mencao': return c?.mencao && !correioOculto(c);
      case 'importante': return c?.manual === 'importante';
      case 'ruido': return correioOculto(c);
      default: return verConcluidas || !correioOculto(c);
    }
  }

  async function analisarFoco() {
    if (analisando) return;
    analisando = true;
    analiseErro = '';
    try { analiseIA = await api('/api/assistente/foco', {}); }
    catch (e) { analiseErro = e.message; }
    finally { analisando = false; }
  }

  async function aceitarTriagem(r) {
    const ok = await acao('/api/itens/' + r.id + '/triagem', { classe: r.classe }, 'Classificação atualizada no TARS.');
    if (ok) analiseIA.emails = analiseIA.emails.filter(s => s.id !== r.id);
  }

  function data(d, formato = 'curto') {
    return d ? formatos[formato].format(new Date(d + 'T12:00:00Z')).replace(/\.(?=$|\s)/g, '') : '';
  }
  function hora(d) { return d ? formatos.hora.format(new Date(d)) : ''; }
  function iniciais(pessoa) {
    return pessoa.trim().split(/\s+/).slice(0, 2).map(n => [...n][0]).join('').toLocaleUpperCase('pt-BR');
  }
  function nomeProjeto(id) { return painel?.projetos.find(p => p.id === id)?.nome ?? 'Caixa de entrada'; }
  function fonteItem(i) { return fontes[i.fonte] ?? fontes.tars; }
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

  async function carregarRecebidas() {
    if (sessao?.equipe && sessao.conta && !leitura) recebidas = await api('/api/delegacoes/recebidas');
  }

  async function carregarDestinatarios() {
    carregandoDestinatarios = true;
    erroDestinatarios = '';
    try { destinatarios = await api('/api/delegacoes/destinatarios'); }
    catch(e) { erroDestinatarios = e.message; }
    finally { carregandoDestinatarios = false; }
  }

  async function carregarIntegracoes() {
    integracoes = await api('/api/integracoes');
    credenciais.usuario = integracoes.usuario;
    credenciais.nome = integracoes.nomeCorreio || '';
    credenciais.agendaLogin = integracoes.agendaLogin || integracoes.usuario || '';
    credenciais.agendaURL = integracoes.agendaURL || '';
  }

  function paginaDoHash() {
    const [destino, id] = location.hash.slice(1).split('/');
    pagina = navVisivel.some(n => n.id === destino) ? destino : 'hoje';
    projeto = '';
    if (pagina === 'projetos' && id) {
      try { projeto = decodeURIComponent(id); } catch {}
    }
    if (pagina === 'integracoes' && !integracoes) carregarIntegracoes().catch(e => erro = e.message);
    if (pagina === 'agenda') carregarAgenda();
    if (pagina === 'delegacoes') carregarRecebidas().catch(e => erro = e.message);
    document.title = 'TARS · ' + h1[pagina];
    window.scrollTo({ top: 0, behavior: 'instant' });
  }

  onMount(() => {
    window.addEventListener('hashchange', paginaDoHash);
    api('/api/sessao').then(dados => {
      sessao = dados;
      if (!sessao.equipe || sessao.conta) iniciarPainel();
    }).catch(e => { erro = e.message; carregando = false; });
    const atualizador = window.setInterval(() => {
      if ((!sessao?.equipe || sessao?.conta) && painel && !document.hidden && !ocupado && !sincronizando) {
        carregar().catch(() => {});
        carregarRecebidas().catch(() => {});
      }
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
    if (pagina !== 'delegacoes') carregarRecebidas().catch(() => {});
    carregar().then(() => {
      if (leitura && Number.isSafeInteger(atividadeVisualizada) && atividadeVisualizada > 0) {
        const delegacao = painel.delegacoes.find(d => d.item.id === atividadeVisualizada && !d.retornou);
        return delegacao ? abrir('delegacao', delegacao.item, delegacao) : abrirVinculo({ item: atividadeVisualizada });
      }
    }).catch(e => erro = e.message).finally(() => carregando = false);
  }

  function autenticado(conta) {
    sessao = { equipe: true, conta };
    iniciarPainel();
  }

  async function sair() {
    try { await api('/api/auth/sair', {}); sessionStorage.removeItem('tars:chefia:' + (sessao?.conta?.usuario ?? '')); location.assign('/'); }
    catch (e) { erro = e.message; }
  }

  async function abrirVinculo(v) {
    if (!v.item) { if (dialog?.open) dialog.close(); navegar('agenda'); return; }
    try {
      const rota = leitura ? '/api/chefia/detalhes?usuario=' + encodeURIComponent(ver) + '&item=' + v.item : '/api/itens/' + v.item + '/detalhes';
      const dados = await api(rota);
      await abrir('item', dados.item);
    } catch (e) { erro = e.message; }
  }

  function abrirItemPlano(item, corrigir = false) {
    const d = ativos.find(d => d.id === item.delegacao);
    const i = d?.item ?? pendentes.find(i => i.id === item.id);
    if (i) return abrir(corrigir ? 'corrigirPlano' : d ? 'delegacao' : 'item', i, d ?? null);
  }

  function atualizarPreferencia(id, dados) {
    return acao('/api/plano/preferencias/' + id, dados, dados.esquecer ? 'Preferência esquecida.' : 'Preferência atualizada.');
  }

  function registrarCobranca(item) {
    return acao('/api/plano/corrigir', {item: item.id, delegacao: item.delegacao, acao: 'cobrada'},
      'Cobrança registrada. O TARS acompanha o próximo retorno.');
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

  function navegar(destino) {
    if (destino === 'fila') { fonteSelecionada = ''; consulta = ''; filtroCorreio = ''; verConcluidas = false; }
    location.hash = destino;
  }

  function atalho(e) {
    if (e.defaultPrevented || e.repeat || e.isComposing || !e.altKey || e.ctrlKey || e.metaKey ||
        dialog?.open || !painel || e.target.closest?.('input, textarea, select, [contenteditable]')) return;
    if (e.key.toLowerCase() === 'q' && !leitura) {
      e.preventDefault();
      abrir('tarefa');
    }
    if (e.key === '/') {
      e.preventDefault();
      if (pagina !== 'tarefas' && !projetoAtual) navegar('tarefas');
      buscaTarefas = true;
    }
  }

  function avisar(mensagem, recuperar = null) {
    aviso = mensagem;
    desfazer = recuperar;
    window.clearTimeout(avisoTimer);
    avisoTimer = window.setTimeout(() => { aviso = ''; desfazer = null; }, recuperar ? 8000 : 4500);
  }

  async function acao(url, dados, sucesso, fechar = false, recuperar = null) {
    if (ocupado) return;
    ocupado = true;
    erro = '';
    erroModal = '';
    try {
      const resposta = await api(url, dados);
      if (fechar) dialog.close();
      avisar(sucesso, recuperar);
      await carregar();
      return resposta;
    } catch (e) {
      if (dialog?.open) erroModal = e.message;
      else erro = e.message;
    } finally {
      ocupado = false;
    }
  }

  function concluir(i, fechar = false) {
    const reabrir = i.tarefa ? () => acao('/api/tarefas/' + i.id + '/reabrir', {}, 'Tarefa reaberta.') : null;
    return acao('/api/itens/' + i.id + '/concluir', {}, i.tarefa ? 'Tarefa concluída.' : 'Atividade concluída.', fechar, reabrir);
  }

  function lixeira(i, remover, fechar = false) {
    const recuperar = remover ? () => lixeira(i, false) : null;
    return acao('/api/tarefas/' + i.id + '/lixeira', { remover }, remover ? 'Tarefa movida para a lixeira.' : 'Tarefa restaurada.', fechar, recuperar);
  }

  async function subtarefa(s = null, remover = false) {
    const dados = s ? { ...s, concluida: !s.concluida, remover } : { titulo: novaSubtarefa };
    if (!s && !novaSubtarefa.trim()) return;
    const resposta = await acao('/api/tarefas/' + itemAtual.id + '/subtarefas', dados,
      remover ? 'Subtarefa removida.' : s ? 'Subtarefa atualizada.' : 'Subtarefa adicionada.');
    if (!s && resposta) novaSubtarefa = '';
    return resposta;
  }

  async function sincronizar(qual) {
    if (sincronizando) return;
    sincronizando = true;
    erro = '';
    try {
      if (!integracoes) await carregarIntegracoes();
      const destinos = qual ? [qual] : ['conecta'].filter(f => painel.demo || integracoes[f]);
      if (!destinos.length) throw new Error('Configure o Conecta em Integrações para sincronizar o correio.');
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
        await api('/api/integracoes/' + fonte, { usuario: credenciais.usuario, segredo: credenciais.senha, nome: credenciais.nome });
        credenciais.senha = '';
        await sincronizar(fonte);
      }
      await carregarIntegracoes();
    } catch (e) { erro = e.message; }
    finally { ocupado = false; }
  }

  async function abrir(tipo, item = null, d = null, urgente = false) {
    erroModal = '';
    modal = { tipo, item, d, urgente };
    if (tipo === 'delegar') {
      modoDestinatario = sessao?.equipe ? 'conta' : 'terceiro';
      if (sessao?.equipe) carregarDestinatarios();
    }
    novaSubtarefa = '';
    const editando = tipo === 'editarTarefa';
    form = {
      titulo: item && (tipo === 'tarefa' || editando) ? item.titulo : '',
      projeto: editando ? item.projeto : projetoAtual && !projetoAtual.arquivado ? projeto : '',
      secao: editando ? item.secao : 0, prioridade: editando ? item.prioridade : 0,
      descricao: editando ? item.detalhe : tipo === 'editarProjeto' ? projetoAtual.descricao : '',
      prazo: editando ? item.prazo : '', pedido: '',
      nome: tipo === 'editarProjeto' ? projetoAtual.nome : '',
      cor: tipo === 'editarProjeto' && /^#[0-9a-f]{6}$/i.test(projetoAtual.cor) ? projetoAtual.cor : '#6759cc',
      pessoa: '', destinatario: '', motivo: '', previsto: d?.previsto ?? painel?.hoje ?? '', resultado: '',
      acaoPlano: 'priorizar', textoPlano: '', lembrarPlano: false
    };
    await tick();
    if (!dialog.open) dialog.showModal();
    else dialog.querySelector('[data-primeiro]')?.focus();
  }

  function definirFoco(item, foco, pedido = '', fechar = false) {
    return acao('/api/itens/' + item.id + '/foco', { foco, pedido },
      foco === 'agora' ? 'Adicionada a Fazer agora.' : foco === 'normal' ? 'Adicionada ao foco.' : 'Atividade retirada do foco.', fechar);
  }

  async function enviar(evento) {
    evento.preventDefault();
    if (!modal) return;
    const { tipo, item, d, urgente } = modal;
    switch (tipo) {
      case 'tarefa':
        return acao('/api/tarefas', { ...form, urgente, vincular: item?.id ?? 0 }, 'Tarefa criada.', true);
      case 'editarTarefa':
        return acao('/api/tarefas/' + item.id, form, 'Tarefa atualizada.', true);
      case 'projeto': {
        const resposta = await acao('/api/projetos', form, 'Projeto criado.', true);
        if (resposta) navegar('projetos/' + encodeURIComponent(resposta.id));
        return;
      }
      case 'editarProjeto':
        return acao('/api/projetos/' + encodeURIComponent(projeto), form, 'Projeto atualizado.', true);
      case 'agora':
        return definirFoco(item, 'agora', form.pedido, true);
      case 'delegar':
        return acao('/api/itens/' + item.id + '/delegar', {
          pessoa: modoDestinatario === 'terceiro' ? form.pessoa : '',
          destinatario: modoDestinatario === 'conta' ? form.destinatario : '',
          motivo: form.motivo, previsto: form.previsto
        }, modoDestinatario === 'conta' ? 'Delegação enviada à conta escolhida.' : 'Delegação registrada.', true);
      case 'reagendar':
        return acao('/api/delegacoes/' + d.id + '/reagendar', form, 'Retorno reagendado.', true);
      case 'retorno':
        return acao('/api/delegacoes/' + d.id + '/retorno', form, 'Retorno registrado.', true);
      case 'corrigirPlano':
        return acao('/api/plano/corrigir', {item: item.id, delegacao: d?.id ?? 0, acao: form.acaoPlano, texto: form.textoPlano, lembrar: form.lembrarPlano},
          form.lembrarPlano ? 'Plano corrigido e preferência registrada.' : 'Plano corrigido para hoje.', true);
    }
  }

  const nomesModal = {
    tarefa: 'Nova tarefa', projeto: 'Novo projeto', editarProjeto: 'Editar projeto', editarTarefa: 'Editar tarefa', agora: 'Fazer agora', delegar: 'Registrar delegação',
    reagendar: 'Reagendar retorno', retorno: 'Registrar retorno', item: 'Detalhes da atividade', delegacao: 'Acompanhar delegação',
    corrigirPlano: 'Corrigir prioridade'
  };
</script>

{#snippet selo(i)}
  {@const f = fonteItem(i)}
  <span class="fonte {i.fonte}"><f.Icon size={13} strokeWidth={1.9} />{f.nome}</span>
{/snippet}

{#snippet linha(i, contexto = 'fila')}
  {@const f = fonteItem(i)}
  {@const c = painel?.correio?.[i.id]}
  {@const motivo = contexto === 'sugestao' ? analiseIA?.foco.find(s => s.id === i.id)?.motivo : ''}
  <li class="linha">
    <span class="tipo-icone {i.fonte}"><f.Icon size={17} strokeWidth={1.8} /></span>
    <button class="linha-titulo" onclick={() => abrir('item', i)}>
      <span class="linha-texto">
        <strong>{i.titulo || 'Atividade sem título'}</strong>
        <span>{f.nome}{#if i.projeto} <span class="ponto-medio">·</span> {nomeProjeto(i.projeto)}{:else if i.fonte === 'workflow' || i.fonte === 'eprotocolo'} <span class="ponto-medio">·</span> {i.referencia}{/if}</span>
        {#if c?.direto || c?.mencao || c?.manual === 'importante'}
          <span class="linha-sinais">{c?.direto ? 'Para você' : ''}{c?.direto && c?.mencao ? ' · ' : ''}{c?.mencao ? 'Menciona você' : ''}{c?.manual === 'importante' ? (c.direto || c.mencao ? ' · Importante' : 'Importante') : ''}</span>
        {/if}
        {#if motivo}<span class="linha-sinais">{motivo}</span>{/if}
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
      <span class="retorno-texto"><strong>{d.pessoa}</strong><span>{d.item.titulo}</span>
        {#if pagina === 'delegacoes' && d.destinatario && !d.retornou}<span>{d.aceita ? 'Aceita no TARS' : 'Aguardando aceite no TARS'}</span>{/if}
      </span>
      <span class="retorno-data">
        <span class:atrasado={d.previsto < painel.hoje} class:vence={d.previsto === painel.hoje}>{d.retornou ? 'Recebido' : nomeRetorno(d)}</span>
        {#if !d.retornou && d.previsto < painel.hoje}<small>{data(d.previsto)}</small>{/if}
      </span>
    </button>
  </li>
{/snippet}

<svelte:window onkeydown={atalho} />

{#if sessao?.equipe && !sessao.conta}
  <Acesso {api} {autenticado} />
{:else if sessao}
<aside class="lateral">
  <a class="marca" href="#hoje" aria-label="TARS, início"><img src="/favicon.svg" width="35" height="35" alt="" /><span>TARS<small>Área de trabalho</small></span></a>
  <nav aria-label="Navegação principal">
    {#each navVisivel as n (n.id)}
      <a class:atual={pagina === n.id && !projeto} class:nav-rodape={n.id === 'integracoes'} href={'#' + n.id} onclick={(e) => { e.preventDefault(); navegar(n.id); }} aria-current={pagina === n.id && !projeto ? 'page' : undefined}>
        <n.Icon size={19} strokeWidth={1.8} /><span>{n.nome}</span>
        {#if n.id === 'delegacoes' && (ativos.length || novasRecebidas)}<small>{novasRecebidas || ativos.length}</small>{/if}
      </a>
      {#if n.id === 'projetos' && painel?.projetos.some(p => !p.arquivado)}
        <div class="atalhos-projeto">
          {#each painel.projetos.filter(p => !p.arquivado).slice(0, 5) as p (p.id)}
            <a href={'#projetos/' + encodeURIComponent(p.id)} class:atual={projeto === p.id} aria-current={projeto === p.id ? 'page' : undefined} title={p.nome}>
              <span class="cor-projeto" style:--cor={p.cor}></span><span>{p.nome}</span>
            </a>
          {/each}
        </div>
      {/if}

    {/each}
  </nav>
</aside>

<main class="miolo" id="principal">
  <header class="topo">
    <div class="localizacao"><span>Área de trabalho</span><ChevronRight size={14} /><strong>{navVisivel.find(n => n.id === pagina)?.nome}</strong></div>
    <div class="sessao-topo" role="group" aria-label="Sessão do TARS">
      {#if sessao.conta}
        <UserRound size={18} aria-hidden="true" />
        <div class="sessao-identidade">
          <strong title={sessao.conta.nome}>{sessao.conta.nome}</strong>
          <small title={'@' + sessao.conta.usuario}>@{sessao.conta.usuario}</small>
        </div>
        <button class="icone-btn" aria-label="Sair da conta" title="Sair da conta" onclick={sair}><LogOut size={17} /></button>
      {:else}
        <Laptop size={18} aria-hidden="true" />
        <div class="sessao-identidade">
          <strong>{painel?.demo ? 'Demonstração' : 'Modo local'}</strong>
          <small>{painel?.demo ? 'Dados fictícios' : 'Sem login'}</small>
        </div>
      {/if}
    </div>
    <div class="topo-acoes">
      {#if leitura}
        <span class="demo">Visualizando @{ver}</span><a class="botao discreto" href="/#equipe">Voltar à equipe</a>
      {:else}
      <button class="botao discreto" disabled={sincronizando || !painel} onclick={() => sincronizar()}>
        <RefreshCw size={16} class={sincronizando ? 'girando' : ''} /><span>{sincronizando ? 'Sincronizando' : 'Sincronizar'}</span>
      </button>
      <button class="botao primario" aria-keyshortcuts="Alt+Q" disabled={!painel} onclick={() => abrir('tarefa')}><Plus size={19} /><span>Nova tarefa</span><kbd aria-hidden="true">Alt+Q</kbd></button>
      {/if}
    </div>
  </header>

  <div class="conteudo">
    {#if !painel || (pagina !== 'tarefas' && pagina !== 'projetos')}<div class="cabecalho">
      <div>
        <h1>{h1[pagina]}</h1>
        {#if pagina === 'hoje' && painel}<p class="data-hoje"><CalendarDays size={16} />{data(painel.hoje, 'longo')}</p>{/if}
      </div>
      {#if pagina === 'hoje' && ultimaSync}
        <span class="atualizacao"><span></span>Última sincronização {diaLocal(new Date(ultimaSync)) === painel.hoje ? 'às ' + hora(ultimaSync) : formatos.registro.format(new Date(ultimaSync))}</span>
      {/if}
    </div>{/if}

    {#if erro}
      <div class="erro" role="alert"><CircleAlert size={19} /><span>{erro}</span><button class="icone-btn" aria-label="Dispensar aviso" onclick={() => erro = ''}><X size={15} /></button></div>
    {/if}

    {#if pagina === 'gestao' || pagina === 'equipe'}
      <Equipe {api} admin={pagina === 'gestao'} usuario={sessao.conta?.usuario ?? ''} />
    {:else if pagina === 'agenda'}
      <section class="painel pagina-lista agenda-lista">
        <div class="secao-cab"><div><h2><CalendarDays size={19} /> Próximos 15 dias</h2><p>Calendário do Conecta Webmail</p></div><button class="botao discreto" disabled={carregandoAgenda} onclick={carregarAgenda}>Atualizar</button></div>
        {#if agendaErro}<p class="vazio" role="status">{agendaErro} {#if !leitura}<a href="#integracoes">Abrir integrações</a>{/if}</p>
        {:else}
          <ul class="linhas">
            {#each eventos as evento}
              {@const vinculo = painel?.organizacao?.find(v => v.origem === evento.organizacao)}
              <li class="conta-linha"><div><strong>{evento.titulo}</strong><p>{formatos.registro.format(new Date(evento.inicio))} · {evento.diaInteiro ? 'Dia inteiro' : 'até ' + hora(evento.fim)}</p>
                {#if vinculo}<p class="linha-sinais">{vinculo.projeto ? nomeProjeto(vinculo.projeto) : ''}{vinculo.projeto && vinculo.nomeTarefa ? ' · ' : ''}{vinculo.nomeTarefa}</p>{/if}
              </div></li>
            {:else}<li class="vazio">{carregandoAgenda ? 'Consultando agenda…' : 'Nenhum evento nesse período.'}</li>{/each}
          </ul>
        {/if}
      </section>
    {:else if carregando}
      <div class="carregamento" role="status" aria-label="Carregando painel"><span></span><span></span><span></span></div>
    {:else if !painel}
      <button class="botao discreto" onclick={() => carregar().catch(e => erro = e.message)}>Recarregar painel</button>
    {:else if pagina === 'organizacao' && !leitura}
      <Organizacao {api} {carregar} {painel} {abrirVinculo} {formatos} />
    {:else if pagina === 'assistente' && !leitura}
      <Assistente {api} {abrir} {carregar} />
    {:else if pagina === 'hoje'}
      {#if !leitura && painel.plano}
        <Plano plano={painel.plano} {ocupado} {data} {hora} {fonteItem} {atualizarPreferencia}
          {registrarCobranca}
          abrirAtividade={abrirItemPlano} abrirMensagem={(item) => abrirVinculo({item})}
          corrigir={(item) => abrirItemPlano(item, true)} />
      {/if}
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
            <div><h2 id="titulo-foco"><Crosshair size={19} />Foco de hoje</h2><p>{leitura ? 'Três atividades para tocar de cada vez.' : 'Atividades fixadas por você.'}</p></div>
            <span class="contagem"><b>{painel.foco.length}</b> / {painel.limite} fixadas</span>
          </div>
          <ul class="linhas">
            {#each painel.foco as i (i.id)}{@render linha(i, 'foco')}{/each}
            {#each sugestoes as i (i.id)}{@render linha(i, 'sugestao')}{/each}
            {#if !painel.foco.length && !sugestoes.length}<li class="vazio">Abra uma atividade para fixá-la aqui.</li>{/if}
          </ul>
        </section>

        <section class="painel retornos" aria-labelledby="titulo-retornos">
          <div class="secao-cab">
            <div><h2 id="titulo-retornos"><ArrowDownLeft size={19} />Próximos retornos</h2><p>{ativos.length ? ativos.length + (ativos.length === 1 ? ' delegação em aberto' : ' delegações em aberto') : 'Nenhuma delegação em aberto'}</p></div>
            <a class="icone-btn" href="#delegacoes" aria-label="Ver delegações"><ArrowUpRight size={18} /></a>
          </div>
          {#if ativos.length}
            <ul>{#each ativos.slice(0, 4) as d (d.id)}{@render retornoLinha(d)}{/each}</ul>
          {:else}<p class="vazio">Abra uma atividade para registrar com quem ela ficou e quando deve voltar.</p>{/if}
          {#if !leitura && pendentesRecebidas.length}
            <div class="recebidas-hoje">
              <div><h3>Delegações recebidas</h3><p>{pendentesRecebidas.length} em aberto{novasRecebidas ? ' · ' + novasRecebidas + ' aguardando aceite' : ''}</p></div>
              <button class="botao discreto" onclick={() => { abaDelegacao = 'recebidas'; navegar('delegacoes'); }}>Ver recebidas <ArrowRight size={15} /></button>
            </div>
          {/if}
        </section>

        <section class="painel caixa" aria-labelledby="titulo-fila">
          <div class="secao-cab">
            <div><h2 id="titulo-fila"><Inbox size={19} />Fila de entrada</h2><p>Atividades recentes das suas fontes.</p></div>
            <a class="ver" href="#fila" onclick={(e) => {e.preventDefault(); navegar('fila');}}>Ver fila <ArrowRight size={16} /></a>
          </div>
          <ul class="linhas">
            {#each filaVisivel.slice(0, 4) as i (i.id)}{@render linha(i)}{/each}
            {#if !filaVisivel.length}<li class="vazio">Nenhuma atividade aguardando. <a href="#integracoes">Conectar fontes</a></li>{/if}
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
          <div><h2 id="titulo-listagem"><Inbox size={19} />Atividades</h2><p>Consulte as entradas das fontes e o trabalho concluído.</p></div>
          <label class="busca"><Search size={17} /><input type="search" placeholder="Buscar atividade" bind:value={consulta} aria-label="Buscar atividade" /></label>
        </div>
        <div class="fila-opcoes">
          <div class="filtros" aria-label="Situação da atividade">
            <button aria-pressed={!verConcluidas} class:selecionado={!verConcluidas} onclick={() => verConcluidas = false}>Em aberto</button>
            <button aria-pressed={verConcluidas} class:selecionado={verConcluidas} onclick={() => { verConcluidas = true; filtroCorreio = ''; }}>Concluídas</button>
          </div>
          {#if !verConcluidas}
            <label>Triagem de e-mails <select bind:value={filtroCorreio} onchange={() => fonteSelecionada = filtroCorreio ? 'conecta' : ''}>
              <option value="">Fila normal</option><option value="direto">Para você</option>
              <option value="mencao">Menciona você</option><option value="importante">Importantes</option><option value="ruido">Possível ruído</option>
            </select></label>
            {#if !leitura}<button class="botao discreto" disabled={analisando} onclick={analisarFoco}><Sparkles size={16} />{analisando ? 'Analisando…' : 'Analisar e-mails com IA'}</button>{/if}
          {/if}
        </div>
        {#if analiseErro || analiseIA?.aviso}<p class="vazio" role="status">{analiseErro || analiseIA.aviso}</p>{/if}
        {#if analiseIA && !verConcluidas && !leitura}
          <section class="propostas-triagem" aria-label="Sugestões para e-mails">
            <h3>Sugestões de triagem</h3>
            {#each analiseIA.emails as s (s.id)}
              {@const item = pendentes.find(i => i.id === s.id)}
              {#if item}<div><button class="botao texto" onclick={() => abrir('item', item)}>{item.titulo}</button>
                <p>{s.motivo}</p><button class="botao discreto" disabled={ocupado} onclick={() => aceitarTriagem(s)}>{s.classe === 'ruido' ? 'Marcar como ruído' : 'Marcar importante'}</button>
              </div>{/if}
            {:else}<p>{analiseIA.modo === 'ia' ? 'Nenhuma classificação adicional sugerida.' : 'A triagem local está ativa. Configure o OpenRouter no modo equipe para receber sugestões da IA.'}</p>{/each}
          </section>
        {/if}
        <div class="filtros" aria-label="Filtrar por fonte">
          <button class:selecionado={!fonteSelecionada} aria-pressed={!fonteSelecionada} onclick={() => { fonteSelecionada = ''; filtroCorreio = ''; }}>Todas</button>
          {#each Object.entries(fontes) as [id, f]}
            <button class:selecionado={fonteSelecionada === id} aria-pressed={fonteSelecionada === id} onclick={() => { fonteSelecionada = id; if (id !== 'conecta') filtroCorreio = ''; }}><f.Icon size={14} />{f.nome}</button>
          {/each}
        </div>
        <ul class="linhas">
          {#each fila as i (i.id)}{@render linha(i)}{/each}
          {#if !fila.length}<li class="vazio">{consulta || fonteSelecionada ? 'Nenhuma atividade corresponde ao filtro.' : 'Nenhuma atividade em aberto.'}</li>{/if}
        </ul>
      </section>

    {:else if pagina === 'delegacoes'}
      <div class="filtros equipe-abas" aria-label="Visão de delegações">
        <button aria-pressed={abaDelegacao === 'enviadas'} class:selecionado={abaDelegacao === 'enviadas'} onclick={() => abaDelegacao = 'enviadas'}><Send size={15} />Em aberto</button>
        {#if sessao?.equipe && !leitura}
          <button aria-pressed={abaDelegacao === 'recebidas'} class:selecionado={abaDelegacao === 'recebidas'} onclick={() => { abaDelegacao = 'recebidas'; carregarRecebidas().catch(e => erro = e.message); }}><Inbox size={15} />Recebidas{novasRecebidas ? ' · ' + novasRecebidas : ''}</button>
        {/if}
        <button aria-pressed={abaDelegacao === 'historico'} class:selecionado={abaDelegacao === 'historico'} onclick={() => abaDelegacao = 'historico'}><Clock3 size={15} />Histórico</button>
      </div>
      {#if abaDelegacao === 'recebidas' && !leitura}
        <Recebidas {api} registros={recebidas} carregar={carregarRecebidas} hoje={painel.hoje} {data} {formatos} />
      {:else}
        <section class="painel pagina-lista" aria-labelledby="titulo-delegadas">
          <div class="secao-cab lista-cab">
            <div><h2 id="titulo-delegadas"><Send size={19} />{abaDelegacao === 'historico' ? 'Retornos registrados' : 'Aguardando retorno'}</h2><p>{abaDelegacao === 'historico' ? historico.length : ativos.length} atividades</p></div>
          </div>
          <ul class="linhas">
            {#each abaDelegacao === 'historico' ? historico : ativos as d (d.id)}{@render retornoLinha(d)}{:else}
              <li class="vazio">{abaDelegacao === 'historico' ? 'Nenhum retorno registrado.' : 'Abra uma atividade e use Delegar para começar um acompanhamento.'}</li>
            {/each}
          </ul>
        </section>
      {/if}

    {:else if pagina === 'projetos' || pagina === 'tarefas'}
      {#key pagina + '/' + projeto}<Tarefas {painel} {pagina} {projeto} {leitura} {ocupado} {buscaTarefas} {carregar} {avisar} {api}
        {abrir} {abrirVinculo} {acao} {concluir} {lixeira} {data} consumirBusca={() => buscaTarefas = false} />{/key}

    {:else if pagina === 'integracoes' && !leitura}
      <section class="painel pagina-lista" aria-labelledby="titulo-integracoes">
        <div class="secao-cab"><div><h2 id="titulo-integracoes"><Plug size={19} />Fontes de trabalho</h2><p>Conecte as fontes deste computador.</p></div></div>
        {#if painel.demo}
          <p class="vazio">Esta sessão usa dados de demonstração. Inicie o TARS em modo normal para conectar suas contas.</p>
        {:else if !sessao.equipe}
          <p class="vazio">O login e a configuração do OpenRouter ficam no modo equipe. <a href="https://github.com/wkoch/TARS/blob/tars-v2/docs/equipe.md" target="_blank" rel="noreferrer">Ver como ativar o modo equipe</a></p>
        {/if}
        {#if integracoes && !integracoes.cofre && !painel.demo}<p class="vazio"><CircleAlert size={16} /> Desbloqueie o cofre de credenciais do sistema para salvar integrações.</p>{/if}
        {#each ['conecta', 'extensao'] as f}
          {@const conf = f === 'extensao' ? { nome: 'Extensão de navegador', Icon: Radio } : fontes[f]}
          <div class="integracao">
            <span class="tipo-icone {f}"><conf.Icon size={18} /></span>
            <div class="integracao-conteudo">
              <h3>{conf.nome}</h3>
              <p>{f === 'conecta' ? 'Metadados da caixa de entrada por IMAP com TLS.' : 'eProtocolo e Workflow nas páginas que você abre.'}</p>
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
                  <label>Login institucional <input bind:value={credenciais.usuario} required autocomplete="username" disabled={painel.demo} /></label>
                  <label>Nome para identificar menções <input bind:value={credenciais.nome} maxlength="120" disabled={painel.demo} /></label>
                  <label>Senha <input type="password" bind:value={credenciais.senha} required autocomplete="current-password" disabled={painel.demo} /></label>
                  <small>IMAP · {integracoes?.host ?? 'expresso.pr.gov.br:993'} · SSL/TLS</small>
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

<div class="avisos" role="status" aria-live="polite">{#if aviso}<p><CheckCircle2 size={19} />{aviso}{#if desfazer}<button type="button" onclick={desfazer} disabled={ocupado}>Desfazer</button>{/if}</p>{/if}</div>

<dialog bind:this={dialog} closedby={ocupado ? "none" : "any"} aria-labelledby="modal-titulo" oncancel={(e) => { if (ocupado) e.preventDefault(); }}>
  {#if modal}
    <div class="modal-cab">
      <h2 id="modal-titulo">{modal.tipo === 'tarefa' && modal.urgente ? 'Nova tarefa urgente' : modal.tipo === 'tarefa' && modal.item ? 'Transformar em tarefa' : nomesModal[modal.tipo]}</h2>
      <button class="icone-btn" aria-label="Fechar detalhes" disabled={ocupado} onclick={() => dialog.close()}><X size={22} /></button>
    </div>
    {#if erroModal}<p class="erro" role="alert"><CircleAlert size={18} />{erroModal}</p>{/if}
    {#if modal.tipo === 'item'}
      {@const i = itemAtual}
      {@const arquivado = painel.projetos.some(p => p.id === i.projeto && p.arquivado)}
      {@const delegada = ativos.some(d => d.item.id === i.id)}
      {@const listaSubtarefas = painel.subtarefas[i.id] ?? []}
      {@const vinculo = painel.organizacao?.find(v => v.item === i.id)}
      {@const relacionadas = painel.organizacao?.filter(v => v.tarefa === i.id) ?? []}
      <div class="modal-corpo">
        {@render selo(i)}
        <h3>{i.titulo}</h3>
        {#if i.detalhe}<p class="detalhe">{i.detalhe}</p>{/if}
        <dl class="registro">
          {#if i.ocorrido}<div><dt>Atividade</dt><dd>{formatos.registro.format(new Date(i.ocorrido))}</dd></div>{/if}
          {#if i.prazo}<div><dt>Prazo</dt><dd>{data(i.prazo)}</dd></div>{/if}
          {#if i.pedido}<div><dt>Motivo do foco</dt><dd>{i.pedido}</dd></div>{/if}
          {#if i.link}<div><dt>Origem</dt><dd><a href={i.link} target="_blank" rel="noreferrer">Abrir {fonteItem(i).nome} <ArrowUpRight size={13} /></a></dd></div>{/if}
          {#if i.tarefa}<div><dt>Projeto</dt><dd>{nomeProjeto(i.projeto)}</dd></div>{/if}
          {#if i.prioridade}<div><dt>Prioridade</dt><dd>{['','Baixa','Média','Alta'][i.prioridade]}</dd></div>{/if}
        </dl>
        {#if i.tarefa && (listaSubtarefas.length || (!leitura && !arquivado && !i.concluido && !i.removido))}
          <section class="subtarefas" aria-label="Subtarefas">
            <h4>Subtarefas {#if listaSubtarefas.length}<small>{listaSubtarefas.filter(s => s.concluida).length}/{listaSubtarefas.length}</small>{/if}</h4>
            <ul>
              {#each listaSubtarefas as s (s.id)}
                <li>
                  <label class:concluida={s.concluida}><input type="checkbox" checked={s.concluida}
                    disabled={ocupado || leitura || arquivado || i.concluido || i.removido}
                    onchange={async (e) => { const controle = e.currentTarget; if (!await subtarefa(s)) controle.checked = s.concluida; }} />{s.titulo}</label>
                  {#if !leitura && !arquivado && !i.concluido && !i.removido}
                    <button class="icone-btn" aria-label={'Remover subtarefa: ' + s.titulo} disabled={ocupado} onclick={() => subtarefa(s, true)}><X size={14} /></button>
                  {/if}
                </li>
              {/each}
            </ul>
            {#if !leitura && !arquivado && !i.concluido && !i.removido}
              <form class="nova-subtarefa" onsubmit={(e) => { e.preventDefault(); subtarefa(); }}>
                <input aria-label="Nova subtarefa" placeholder="Adicionar subtarefa" maxlength="250" bind:value={novaSubtarefa} />
                <button class="botao discreto" aria-label="Adicionar subtarefa" disabled={ocupado || !novaSubtarefa.trim()}><Plus size={16} /></button>
              </form>
            {/if}
          </section>
        {/if}
        {#if vinculo || relacionadas.length}
          <section class="registro-extra" aria-label="Vínculos automáticos">
            <h4><GitBranch size={15} />Vínculos automáticos</h4>
            {#if vinculo}
              {#if vinculo.projeto}<p><a href={'#projetos/' + encodeURIComponent(vinculo.projeto)} onclick={() => dialog.close()}>{nomeProjeto(vinculo.projeto)}</a></p>{/if}
              {#if vinculo.tarefa}<button class="botao texto" onclick={() => abrirVinculo({item:vinculo.tarefa})}>{vinculo.nomeTarefa}<ArrowUpRight size={14} /></button>{/if}
              <p>{vinculo.motivo}</p>
            {/if}
            {#if relacionadas.length}
              <ul class="fontes-assistente" aria-label="Atividades relacionadas a esta tarefa">
                {#each relacionadas as rel (rel.origem)}
                  <li><button onclick={() => abrirVinculo(rel)}>{rel.titulo}<ArrowUpRight size={14} /></button></li>
                {/each}
              </ul>
            {/if}
          </section>
        {/if}
        {#key i.id}<RegistroAtividade item={i} {leitura} {ver} {api} {acao} {ocupado} {formatos} podeConcluir={!arquivado && !i.concluido && !i.removido && !delegada} />{/key}
        {#if !leitura}<div class="form-acoes">
          {#if i.removido}
            <button class="botao primario" disabled={ocupado} onclick={() => lixeira(i, false, true)}>Restaurar tarefa</button>
          {:else if !arquivado}
            {#if !i.concluido && !delegada}
              {#if i.foco}<button class="botao discreto" disabled={ocupado} onclick={() => definirFoco(i, '', '', true)}>Retirar do foco</button>
              {:else}<button class="botao discreto" disabled={ocupado} onclick={() => definirFoco(i, 'normal', '', true)}><Crosshair size={16} /> Fixar no foco</button>{/if}
              {#if i.foco !== 'agora'}<button class="botao discreto" disabled={ocupado} onclick={() => abrir('agora', i)}><Zap size={16} /> Fazer agora</button>{/if}
              <button class="botao discreto" disabled={ocupado} onclick={() => abrir('corrigirPlano', i)}><Pencil size={16} /> Corrigir prioridade</button>
              <button class="botao discreto" disabled={ocupado} onclick={() => abrir('delegar', i)}><Send size={16} /> Delegar</button>
              {#if !i.tarefa}<button class="botao discreto" disabled={ocupado} onclick={() => abrir('tarefa', i)}><Plus size={16} /> Transformar em tarefa</button>{/if}
            {/if}
            {#if i.tarefa}
              <button class="botao discreto" disabled={ocupado} onclick={() => abrir('editarTarefa', i)}><Pencil size={16} /> Editar</button>
              {#if !delegada}<button class="botao discreto" disabled={ocupado} onclick={() => lixeira(i, true, true)}>Mover para a lixeira</button>{/if}
            {/if}
            {#if i.tarefa && i.concluido}
              <button class="botao primario" disabled={ocupado} onclick={() => acao('/api/tarefas/' + i.id + '/reabrir', {}, 'Tarefa reaberta.', true)}>Reabrir</button>
            {:else if !delegada && !i.concluido}
              <button class="botao primario" disabled={ocupado} onclick={() => concluir(i, true)}><Check size={17} /> Concluir</button>
            {/if}
          {/if}
        </div>{/if}
      </div>
    {:else if modal.tipo === 'delegacao'}
      {@const d = modal.d}
      <div class="modal-corpo">
        <h3>{d.item.titulo}</h3>
        <dl class="registro">
          <div><dt>Com quem está</dt><dd>{d.pessoa}{d.destinatario ? ' · @' + d.destinatario : ' · terceiro'}</dd></div>
          {#if d.destinatario}<div><dt>Recebimento</dt><dd>{d.aceita ? 'Aceita em ' + formatos.registro.format(new Date(d.aceita)) : 'Aguardando aceite'}</dd></div>{/if}
          <div><dt>Delegada em</dt><dd>{formatos.registro.format(new Date(d.criado))}</dd></div>
          <div><dt>Retorno combinado</dt><dd>{data(d.previsto)}</dd></div>
          <div><dt>Motivo</dt><dd>{d.motivo}</dd></div>
          {#if d.retornou}<div><dt>Retorno em {formatos.registro.format(new Date(d.retornou))}</dt><dd>{d.resultado}</dd></div>{/if}
        </dl>
        {#if d.mudancas.length}
          <h4>Alterações de prazo</h4>
          <ul class="mudancas">{#each d.mudancas as m}<li><strong>{data(m.anterior)} → {data(m.novo)}</strong><span>{m.motivo}</span><small>{formatos.registro.format(new Date(m.em))}</small></li>{/each}</ul>
        {/if}
        {#key d.item.id}<RegistroAtividade item={d.item} {leitura} {ver} {api} {acao} {ocupado} {formatos} podeConcluir={false} />{/key}
        {#if leitura}<button class="botao discreto" onclick={() => abrir('item', d.item)}>Ver atividade de origem <ArrowUpRight size={15} /></button>{/if}
        {#if !d.retornou && !leitura}
          <div class="form-acoes"><button class="botao discreto" onclick={() => abrir('corrigirPlano', d.item, d)}><Pencil size={16} /> Corrigir prioridade</button><button class="botao discreto" onclick={() => abrir('reagendar', d.item, d)}><CalendarDays size={16} /> Reagendar</button><button class="botao primario" onclick={() => abrir('retorno', d.item, d)}><ArrowDownLeft size={17} /> Registrar retorno</button></div>
        {/if}
      </div>
    {:else}
      <form class="modal-corpo campos" onsubmit={enviar}>
        {#if modal.tipo === 'tarefa' || modal.tipo === 'editarTarefa'}
          <label>Título <input data-primeiro bind:value={form.titulo} required maxlength="250" /></label>
          <label>Descrição <textarea bind:value={form.descricao} rows="3" maxlength="4000"></textarea></label>
          <div class="campos-dupla">
            <label>Projeto <select bind:value={form.projeto} onchange={() => form.secao = 0}><option value="">Caixa de entrada</option>{#each painel?.projetos.filter(p => !p.arquivado) ?? [] as p (p.id)}<option value={p.id}>{p.nome}</option>{/each}</select></label>
            {#if secoesFormulario.length}<label>Seção <select bind:value={form.secao}><option value={0}>Sem seção</option>{#each secoesFormulario as s (s.id)}<option value={s.id}>{s.nome}</option>{/each}</select></label>{/if}
            <label>Prazo <input type="date" bind:value={form.prazo} /></label>
            <label>Prioridade <select bind:value={form.prioridade}><option value={0}>Normal</option><option value={1}>Baixa</option><option value={2}>Média</option><option value={3}>Alta</option></select></label>
          </div>
        {:else if modal.tipo === 'projeto' || modal.tipo === 'editarProjeto'}
          <label>Nome do projeto <input data-primeiro bind:value={form.nome} required maxlength="120" /></label>
          <label>Descrição <textarea bind:value={form.descricao} rows="3" maxlength="2000"></textarea></label>
          <label class="escolher-cor">Cor do projeto <input type="color" bind:value={form.cor} /></label>
        {/if}
        {#if modal.tipo === 'agora' || modal.urgente}
          <label>Motivo ou quem pediu <input data-primeiro={modal.tipo === 'agora' ? '' : undefined} bind:value={form.pedido} maxlength="300" placeholder="Opcional" /></label>
        {/if}
        {#if modal.tipo === 'delegar'}
          {#if sessao?.equipe}
            <label>Tipo de destinatário <select data-primeiro bind:value={modoDestinatario}><option value="conta">Conta do TARS</option><option value="terceiro">Terceiro sem conta</option></select></label>
          {/if}
          {#if modoDestinatario === 'conta'}
            <label>Conta responsável <select bind:value={form.destinatario} required disabled={carregandoDestinatarios}>
              <option value="">{carregandoDestinatarios ? 'Carregando contas…' : 'Selecione uma pessoa'}</option>
              {#each destinatarios as c (c.usuario)}<option value={c.usuario}>{c.nome} · @{c.usuario}</option>{/each}
            </select></label>
            {#if erroDestinatarios}<p role="alert">{erroDestinatarios}</p>{/if}
          {:else}
            <label>Pessoa responsável <input data-primeiro={!sessao?.equipe ? '' : undefined} bind:value={form.pessoa} required maxlength="120" /></label>
          {/if}
        {/if}
        {#if modal.tipo === 'delegar' || modal.tipo === 'reagendar'}
          <label>Data combinada de retorno <input data-primeiro={modal.tipo === 'reagendar' ? '' : undefined} type="date" bind:value={form.previsto} required /></label>
          <label>{modal.tipo === 'reagendar' ? 'Motivo da alteração' : 'Motivo da delegação'} <textarea bind:value={form.motivo} rows="3" required maxlength="2000"></textarea></label>
        {/if}
        {#if modal.tipo === 'retorno'}
          <label>O que voltou e o que falta fazer <textarea data-primeiro bind:value={form.resultado} rows="4" required maxlength="2000"></textarea></label>
        {/if}
        {#if modal.tipo === 'corrigirPlano'}
          <p>{modal.item.titulo}</p>
          <label>Alteração no plano <select data-primeiro bind:value={form.acaoPlano}><option value="priorizar">Priorizar hoje</option><option value="adiar">Adiar até amanhã</option></select></label>
          <label>O que o TARS deve considerar <textarea bind:value={form.textoPlano} required={form.lembrarPlano} rows="3" maxlength="400" placeholder="Descreva o motivo ou o critério"></textarea></label>
          <label class="lembrar-plano"><input type="checkbox" bind:checked={form.lembrarPlano} /> Lembrar para casos semelhantes</label>
        {/if}
        <div class="form-acoes">
          <button type="button" class="botao discreto" disabled={ocupado} onclick={() => dialog.close()}>Cancelar</button>
          <button class="botao primario" disabled={ocupado || (modal.tipo === 'delegar' && modoDestinatario === 'conta' && !form.destinatario)}><Check size={17} />{ocupado ? 'Salvando…' : modal.tipo === 'tarefa' ? 'Criar tarefa' : modal.tipo === 'projeto' ? 'Criar projeto' : 'Salvar'}</button>
        </div>
      </form>
    {/if}
  {/if}
</dialog>

{:else if erro}<main class="acesso"><p class="erro" role="alert">{erro}</p></main>{/if}
