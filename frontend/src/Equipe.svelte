<script>
  import { onMount, tick, untrack } from 'svelte';
  import PainelChefia from './PainelChefia.svelte';
  import ConsumoIA from './ConsumoIA.svelte';
  import { ArrowUpRight, BarChart3, CalendarDays, Check, Copy, Mail, MessageSquare, Send, Trash2, Users, Zap } from '@lucide/svelte';

  let { api, admin = false, usuario = '' } = $props();
  const chavePreferencias = untrack(() => 'tars:chefia:' + usuario);
  const preferencias = untrack(() => {
    if (admin) return {};
    try { return JSON.parse(sessionStorage.getItem(chavePreferencias)) ?? {}; }
    catch { return {}; }
  });
  let contas = $state([]);
  let convite = $state(null);
  let convidar = $state({ nome: '', usuario: '', email: '', perfil: 'usuario' });
  let remover = $state(null);
  let aba = $state(['resumo','atividades','chat'].includes(preferencias.aba) ? preferencias.aba : 'resumo');
  let abaAdmin = $state('contas');
  let filtros = $state({ usuario: '', atividade: '', projeto: '', estado: '', sinal: '', ...(preferencias.filtros ?? {}) });
  let relatorio = $state(null);
  let conversa = $state([]);
  let pergunta = $state('');
  let escopoChat = $state('');
  let escolha = $state({ itens: [], pessoas: [], titulo: '', inicio: '', minutos: 30, motivo: '' });
  let rascunho = $state(null);
  let prioridadeDireta = $state(null);
  let motivoDireto = $state('');
  let campoMotivo = $state(null);
  let origemDireta;
  let mudaFiltro = 0;
  let erro = $state('');
  let aviso = $state('');
  let carregando = $state(true);
  let ocupado = $state(false);
  const estados = { fila: 'Na fila', foco: 'Em foco', urgente: 'Fazer agora', delegada: 'Delegada', concluida: 'Concluída', fora: 'Fora da fila', arquivada: 'Projeto arquivado' };
  const exemplos = [
    'Quem está trabalhando no projeto de contrato de Office?',
    'Quero reunir todos amanhã 15h.',
  ];

  $effect(() => {
    if (!admin) {
      try { sessionStorage.setItem(chavePreferencias, JSON.stringify({ aba, filtros: { ...filtros } })); }
      catch { /* O painel funciona com o armazenamento indisponível. */ }
    }
  });

  onMount(() => carregar().catch(e => erro = e.message).finally(() => carregando = false));

  async function carregar() {
    if (admin) contas = await api('/api/admin/contas');
    else {
      const pedido = ++mudaFiltro;
      const dados = await api('/api/chefia/relatorio?' + new URLSearchParams(filtros));
      if (pedido === mudaFiltro) relatorio = dados;
    }
  }

  async function operar(acao) {
    if (ocupado) return;
    ocupado = true;
    erro = '';
    aviso = '';
    try { await acao(); }
    catch (e) { erro = e.message; }
    finally { ocupado = false; }
  }

  function gerar(evento) {
    evento.preventDefault();
    operar(async () => {
      convite = null;
      convite = await api('/api/admin/convite', convidar);
      convidar = { nome: '', usuario: '', email: '', perfil: 'usuario' };
      await carregar();
    });
  }

  function excluir() {
    operar(async () => {
      await api('/api/admin/remover', { usuario: remover.usuario });
      remover = null;
      aviso = 'Acesso revogado.';
      await carregar();
    });
  }

  function mailto(c) {
    const a = new URLSearchParams({
      subject: 'Convite para a equipe no TARS',
      body: 'Olá! Use este link pessoal para ativar sua conta no TARS em até 72 horas:\n\n' + c.link
    });
    return 'mailto:' + encodeURIComponent(c.email) + '?' + a.toString().replaceAll('+', '%20');
  }

  async function copiar() {
    try { await navigator.clipboard.writeText(convite.link); aviso = 'Link copiado.'; }
    catch { erro = 'Selecione o link e copie-o pelo navegador.'; }
  }

  function filtrarPor(sinal) {
    aba = 'atividades';
    filtros.sinal = sinal;
    filtros.estado = sinal === 'concluida' ? 'concluida' : '';
    operar(carregar);
  }

  function priorizar(item) {
    origemDireta = document.activeElement;
    operar(async () => {
      prioridadeDireta = await api('/api/chefia/prioridade', { usuario: item.usuario, item: item.id });
      motivoDireto = '';
      await tick();
      campoMotivo?.focus();
      campoMotivo?.scrollIntoView({ block: 'nearest' });
    });
  }

  async function fecharPrioridade() {
    prioridadeDireta = null;
    await tick();
    if (origemDireta?.isConnected) origemDireta.focus();
  }

  function aplicarDireta(e) {
    e.preventDefault();
    if (!prioridadeDireta) return;
    operar(async () => {
      await api('/api/chefia/aplicar', { id: prioridadeDireta.id, itens: prioridadeDireta.itens.map(i => i.id), motivo: motivoDireto });
      const pessoa = prioridadeDireta.itens[0].pessoa;
      await fecharPrioridade();
      aviso = 'Pedido enviado a Fazer agora de ' + pessoa + '.';
      await carregar();
    });
  }

  function perguntar(evento) {
    evento.preventDefault();
    let texto = pergunta.trim();
    if (!texto || ocupado) return;
    if (escopoChat && !/(^|\s)@[a-z][a-z0-9_-]*/i.test(texto)) texto += ' @' + escopoChat;
    pergunta = '';
    operar(async () => {
      conversa = [...conversa, { pergunta: texto }];
      const retorno = await api('/api/chefia/chat', { pergunta: texto });
      conversa = [...conversa, retorno];
      rascunho = retorno.rascunho || null;
      if (rascunho) escolha = {
        itens: [], pessoas: rascunho.pessoas?.map(p => p.usuario) || [],
        titulo: rascunho.titulo || '', inicio: rascunho.inicio || '', minutos: 30, motivo: rascunho.motivo || ''
      };
    });
  }

  function aplicar(evento) {
    evento.preventDefault();
    operar(async () => {
      await api('/api/chefia/aplicar', { ...escolha, id: rascunho.id });
      const mensagem = rascunho.tipo === 'prioridade' ? 'A prioridade aparece em Fazer agora para a pessoa selecionada.' : 'Evento criado na agenda do Conecta.';
      rascunho = null;
      conversa = [...conversa, { resposta: mensagem }];
      await carregar();
    });
  }
</script>

{#if erro}<div class="erro" role="alert">{erro}</div>{/if}
{#if aviso}<p class="equipe-aviso" role="status"><Check size={16} />{aviso}</p>{/if}
{#if admin}
  <div class="filtros equipe-abas">
    <button class:selecionado={abaAdmin === 'contas'} aria-pressed={abaAdmin === 'contas'} onclick={() => abaAdmin = 'contas'}><Users size={17} />Contas</button>
    <button class:selecionado={abaAdmin === 'consumo'} aria-pressed={abaAdmin === 'consumo'} onclick={() => abaAdmin = 'consumo'}><BarChart3 size={17} />Consumo de IA</button>
  </div>
  {#if abaAdmin === 'consumo'}
    <ConsumoIA {api} />
  {:else}
  <div class="equipe-grade admin-grade">
    <section class="painel equipe-caixa">
      <div class="secao-cab"><div><h2><Mail size={19} /> Convidar pessoa</h2><p>O link é pessoal e vale por 72 horas.</p></div></div>
      <form class="equipe-form" onsubmit={gerar}>
        <label>Nome <input bind:value={convidar.nome} required maxlength="100" /></label>
        <label>Usuário <input bind:value={convidar.usuario} required minlength="2" maxlength="32" placeholder="ana-silva" /></label>
        <label>E-mail <input type="email" bind:value={convidar.email} required maxlength="254" /></label>
        <label>Perfil <select aria-label="Perfil" bind:value={convidar.perfil}><option value="usuario">Usuário</option><option value="chefia">Chefia</option></select></label>
        <div class="form-acoes"><button class="botao primario" disabled={ocupado}><Mail size={15} />Gerar convite</button></div>
      </form>
      {#if convite}
        <div class="equipe-form link-convite">
          <label>Link do convite <input readonly value={convite.link} onclick={e => e.currentTarget.select()} /></label>
          <div class="form-acoes"><button class="botao discreto" onclick={copiar}><Copy size={15} />Copiar</button><a class="botao primario" href={mailto(convite)}><Mail size={15} />Abrir e-mail</a></div>
        </div>
      {/if}
    </section>
    <section class="painel equipe-caixa">
      <div class="secao-cab"><div><h2><Users size={19} /> Contas</h2><p>{contas.length} {contas.length === 1 ? 'conta' : 'contas'}</p></div></div>
      <ul class="linhas">
        {#each contas as c (c.usuario)}
          <li class="conta-linha">
            <div><strong>{c.nome}</strong><p>@{c.usuario} · {c.perfil === 'admin' ? 'Administrador' : c.perfil === 'chefia' ? 'Chefia' : 'Usuário'}{c.pendente ? ' · Convite pendente' : ''}</p></div>
            {#if c.perfil !== 'admin'}
              {#if remover?.usuario === c.usuario}
                <div class="form-acoes"><button class="botao discreto" onclick={() => remover = null}>Cancelar</button><button class="botao remover" disabled={ocupado} onclick={excluir}>Revogar acesso</button></div>
              {:else}
                <button class="icone-btn" aria-label={'Remover ' + c.nome} onclick={() => remover = c}><Trash2 size={17} /></button>
              {/if}
            {/if}
          </li>
        {:else}<li class="vazio">{carregando ? 'Carregando contas…' : 'Nenhuma conta disponível.'}</li>{/each}
      </ul>
    </section>
  </div>
  {/if}
{:else}
  <div class="filtros equipe-abas" aria-label="Visão da equipe">
    <button class:selecionado={aba === 'resumo'} aria-pressed={aba === 'resumo'} onclick={() => { aba = 'resumo'; filtros.estado = ''; filtros.sinal = ''; operar(carregar); }}><BarChart3 size={17} />Visão geral</button>
    <button class:selecionado={aba === 'atividades'} aria-pressed={aba === 'atividades'} onclick={() => aba = 'atividades'}><Users size={17} />Atividades</button>
    <button class:selecionado={aba === 'chat'} aria-pressed={aba === 'chat'} onclick={() => aba = 'chat'}><MessageSquare size={17} />Chat da chefia</button>
  </div>
  {#if aba !== 'chat'}
    {#if prioridadeDireta}
      {@const i = prioridadeDireta.itens[0]}
      <form class="painel gestora-decisao campos" aria-label="Revisar pedido de prioridade" onsubmit={aplicarDireta}>
        <div><h2><Zap size={17} />Pedir prioridade</h2><p><strong>{i.titulo}</strong> vai para <strong>Fazer agora</strong> de {i.pessoa}.</p></div>
        <label>Motivo do pedido<input bind:this={campoMotivo} bind:value={motivoDireto} maxlength="230" required /></label>
        <div class="form-acoes"><button type="button" class="botao discreto" disabled={ocupado} onclick={fecharPrioridade}>Cancelar</button><button class="botao primario" disabled={ocupado || !motivoDireto.trim()}>Confirmar pedido</button></div>
      </form>
    {/if}
    <PainelChefia {relatorio} bind:filtros modo={aba} {ocupado} {carregando} carregar={() => operar(carregar)} {filtrarPor} {priorizar} />
  {:else}
    <section class="painel chat-equipe chat-gestora">
      <div class="secao-cab"><div><h2><MessageSquare size={19} /> Chat da chefia</h2><p>Consulte andamento, prepare prioridades ou proponha uma reunião.</p></div></div>
      <label class="gestora-escopo">Consultar <select bind:value={escopoChat}><option value="">Toda a equipe</option>
        {#each relatorio?.pessoas ?? [] as p (p.usuario)}<option value={p.usuario}>{p.nome} · @{p.usuario}</option>{/each}
      </select></label>
      <div class="conversa" aria-live="polite">
        {#each conversa as m}
          {#if m.pergunta}<p class="pergunta-equipe">{m.pergunta}</p>
          {:else}
            <article class="resposta-equipe">
              <p>{m.resposta}</p>
              {#if m.avisoIA}<small>{m.avisoIA}</small>{/if}
              {#if m.itens}
                <ul>{#each m.itens as i (i.usuario + '/' + i.id)}<li><strong>{i.titulo}</strong><span>@{i.usuario} · {estados[i.estado]}{i.nomeProjeto ? ' · ' + i.nomeProjeto : ''}</span></li>{/each}</ul>
              {/if}
            </article>
          {/if}
        {:else}
          <div class="exemplos-chat">
            {#each exemplos as exemplo}<button class="botao discreto" onclick={() => pergunta = exemplo}>{exemplo}</button>{/each}
          </div>
        {/each}
      </div>
      {#if rascunho}
        <form class="revisao-equipe" onsubmit={aplicar}>
          {#if rascunho.tipo === 'prioridade'}
            <h3><Zap size={18} /> Priorizar para @{rascunho.usuario}</h3>
            <div class="selecao-equipe">
              {#each rascunho.itens as i (i.id)}
                <label><input type="checkbox" value={i.id} bind:group={escolha.itens} /> <span>{i.titulo}</span></label>
              {/each}
            </div>
            <label>Motivo <input bind:value={escolha.motivo} maxlength="150" required /></label>
          {:else}
            <h3><CalendarDays size={18} /> Agendar reunião</h3>
            <label>Título <input bind:value={escolha.titulo} maxlength="150" required /></label>
            <label>Início em horário de Brasília <input type="datetime-local" bind:value={escolha.inicio} required /></label>
            <label>Duração em minutos <input type="number" min="15" max="480" bind:value={escolha.minutos} required /></label>
            <div class="selecao-equipe">
              {#each rascunho.pessoas as p (p.usuario)}<label><input type="checkbox" value={p.usuario} bind:group={escolha.pessoas} /> <span>{p.nome}</span></label>{/each}
            </div>
          {/if}
          <div class="form-acoes"><button type="button" class="botao discreto" disabled={ocupado} onclick={() => rascunho = null}>Cancelar</button><button class="botao primario" disabled={ocupado || (rascunho.tipo === 'prioridade' ? !escolha.itens.length : !escolha.pessoas.length)}><Check size={17} />{rascunho.tipo === 'prioridade' ? 'Aplicar prioridade' : 'Criar no Conecta'}</button></div>
        </form>
      {/if}
      <form class="perguntar-equipe" onsubmit={perguntar}>
        <label>Pergunta ou pedido <textarea rows="2" maxlength="1000" bind:value={pergunta} placeholder="Como está o projeto do @william?" required></textarea></label>
        <button class="botao primario" disabled={ocupado || !pergunta.trim()}><Send size={16} />{ocupado ? 'Aguarde…' : 'Enviar'}</button>
      </form>
    </section>
  {/if}
{/if}
