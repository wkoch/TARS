<script>
  import { onMount } from 'svelte';
  import ConsumoIA from './ConsumoIA.svelte';
  import { ArrowUpRight, BarChart3, CalendarDays, Check, Copy, Mail, MessageSquare, Send, Trash2, Users, Zap } from '@lucide/svelte';

  let { api, admin = false } = $props();
  let contas = $state([]);
  let convite = $state(null);
  let convidar = $state({ nome: '', usuario: '', email: '', perfil: 'usuario' });
  let remover = $state(null);
  let aba = $state('relatorio');
  let abaAdmin = $state('contas');
  let filtros = $state({ usuario: '', atividade: '', projeto: '', estado: '' });
  let relatorio = $state(null);
  let conversa = $state([]);
  let pergunta = $state('');
  let escolha = $state({ itens: [], pessoas: [], titulo: '', inicio: '', minutos: 30, motivo: '' });
  let rascunho = $state(null);
  let erro = $state('');
  let aviso = $state('');
  let carregando = $state(true);
  let ocupado = $state(false);
  const estados = { fila: 'Na fila', foco: 'Em foco', urgente: 'Fazer agora', delegada: 'Delegada', concluida: 'Concluída', fora: 'Fora da fila' };
  const exemplos = [
    'Quem está trabalhando no projeto de contrato de Office?',
    'Quero reunir todos amanhã 15h.',
  ];

  onMount(() => carregar().catch(e => erro = e.message).finally(() => carregando = false));

  async function carregar() {
    if (admin) contas = await api('/api/admin/contas');
    else relatorio = await api('/api/chefia/relatorio?' + new URLSearchParams(filtros));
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

  function perguntar(evento) {
    evento.preventDefault();
    const texto = pergunta.trim();
    if (!texto || ocupado) return;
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
  <div class="filtros equipe-abas">
    <button class:selecionado={aba === 'relatorio'} aria-pressed={aba === 'relatorio'} onclick={() => { aba = 'relatorio'; if (!relatorio) operar(carregar); }}><BarChart3 size={17} />Andamento</button>
    <button class:selecionado={aba === 'chat'} aria-pressed={aba === 'chat'} onclick={() => aba = 'chat'}><MessageSquare size={17} />Chat da chefia</button>
  </div>
  {#if aba === 'relatorio'}
    <section class="painel equipe-caixa">
      <div class="secao-cab"><div><h2><BarChart3 size={19} /> Andamento das atividades</h2></div><button class="botao discreto" disabled={ocupado} onclick={() => operar(carregar)}>Atualizar</button></div>
      <form class="filtro-equipe" onsubmit={e => { e.preventDefault(); operar(carregar); }}>
        <label>Pessoa <select aria-label="Pessoa" bind:value={filtros.usuario}><option value="">Todas</option>{#each relatorio?.pessoas ?? [] as p (p.usuario)}<option value={p.usuario}>{p.nome}</option>{/each}</select></label>
        <label>Atividade <input type="search" bind:value={filtros.atividade} placeholder="Título ou referência" /></label>
        <label>Projeto <select aria-label="Projeto" bind:value={filtros.projeto}><option value="">Todos</option>{#each relatorio?.projetos ?? [] as projeto}<option>{projeto}</option>{/each}</select></label>
        <label>Estado <select aria-label="Estado" bind:value={filtros.estado}><option value="">Em acompanhamento</option>{#each Object.entries(estados) as [id, nome]}<option value={id}>{nome}</option>{/each}</select></label>
        <button class="botao primario" disabled={ocupado}>Filtrar</button>
      </form>
      {#if relatorio}
        <ul class="placar-equipe" aria-label="Contagem por estado">
          {#each ['fila','foco','urgente','delegada','concluida'] as id}<li><span>{estados[id]}</span><strong>{relatorio.contagem[id]}</strong></li>{/each}
        </ul>
        <div class="pessoas-equipe"><strong>Painéis individuais</strong>
          <div>{#each relatorio.pessoas as p (p.usuario)}
            <a class="botao discreto" href={'/?ver=' + encodeURIComponent(p.usuario) + '#hoje'}>{p.nome} <ArrowUpRight size={15} /></a>
          {/each}</div>
        </div>
        <div class="tabela-equipe">
          <table>
            <thead><tr><th>Atividade</th><th>Pessoa</th><th>Projeto</th><th>Estado</th></tr></thead>
            <tbody>
              {#each relatorio.atividades as i (i.usuario + '/' + i.id)}
                <tr><td><strong>{i.titulo}</strong>{#if i.responsavel}<small>Com {i.responsavel}{i.retorno ? ' · retorno ' + i.retorno.split('-').reverse().join('/') : ''}</small>{/if}</td><td>{i.pessoa}</td><td>{i.nomeProjeto || '—'}</td><td><span class={'estado-equipe ' + i.estado}>{estados[i.estado]}</span></td></tr>
              {:else}<tr><td colspan="4">Nenhuma atividade para esses filtros.</td></tr>{/each}
            </tbody>
          </table>
        </div>
      {:else}<p class="vazio">{carregando ? 'Carregando atividades…' : 'Atualize para consultar o andamento.'}</p>{/if}
    </section>
  {:else}
    <section class="painel chat-equipe">
      <div class="secao-cab"><div><h2><MessageSquare size={19} /> Chat da chefia</h2><p>Mencione um @usuário para delimitar a consulta. Sem menção, a busca abrange a equipe.</p></div></div>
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
