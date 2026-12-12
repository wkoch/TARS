<script>
  import { tick } from 'svelte';
  import {
    Archive, ArrowLeft, CalendarDays, Check, CheckCircle2, ChevronRight, Circle, Ellipsis,
    Flag, Folder, Inbox, Kanban, List, ListTodo, Pencil, Plus, RotateCcw, Search, Send, Trash2, X
  } from '@lucide/svelte';

  let { painel, pagina, projeto, leitura, ocupado, buscaTarefas, carregar, avisar, api,
    abrir, abrirVinculo, acao, concluir, lixeira, data, consumirBusca } = $props();

  const abas = [
    { id: 'caixa', nome: 'Caixa de entrada', Icon: Inbox },
    { id: 'prazos', nome: 'Prazos', Icon: CalendarDays },
    { id: 'todas', nome: 'Todas', Icon: ListTodo },
    { id: 'concluidas', nome: 'Concluídas', Icon: CheckCircle2 },
    { id: 'lixeira', nome: 'Lixeira', Icon: Trash2 }
  ];
  const prioridades = ['Normal', 'Baixa', 'Média', 'Alta'];
  const ordemData = (a, b) => (a.prazo || '9999-12-31').localeCompare(b.prazo || '9999-12-31');
  const normalizar = s => s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLocaleLowerCase('pt-BR');
  const caminhoProjeto = id => '#projetos/' + encodeURIComponent(id);
  const rotaSecoes = id => '/api/projetos/' + encodeURIComponent(id) + '/secoes';

  let aba = $state('caixa');
  let busca = $state('');
  let prioridade = $state(0);
  let ordem = $state('recente');
  let quadro = $state(false);
  const fontesVinculo = { tars: 'Tarefa', conecta: 'E-mail', agenda: 'Agenda', workflow: 'Workflow', eprotocolo: 'eProtocolo' };
  let modoProjeto = $state('abertas');
  let expandirArquivados = $state(false);
  let buscaInput = $state(null);
  let tituloInput = $state(null);
  let secaoInput = $state(null);
  let cancelarSecao = $state(null);
  let acionadorSecao;
  let editor = $state(null);
  let formularioSecao = $state(null);
  let salvarEmCurso = $state(false);
  let erroInline = $state('');

  let atual = $derived(painel.projetos.find(p => p.id === projeto));
  let ativos = $derived(painel.projetos.filter(p => !p.arquivado));
  let arquivados = $derived(painel.projetos.filter(p => p.arquivado));
  let mapaProjetos = $derived(new Map(painel.projetos.map(p => [p.id, p])));
  let delegadas = $derived(new Map(painel.delegacoes.filter(d => !d.retornou).map(d => [d.item.id, d])));
  let porProjeto = $derived(painel.tarefas.reduce((mapa, t) => {
    if (t.removido) return mapa;
    const contagem = mapa.get(t.projeto) ?? { abertas: 0, concluidas: 0 };
    contagem[t.concluido ? 'concluidas' : 'abertas']++;
    mapa.set(t.projeto, contagem);
    return mapa;
  }, new Map()));
  let destaArea = $derived(atual
    ? painel.tarefas.filter(t => t.projeto === atual.id && !t.removido)
    : painel.tarefas.filter(t => aba === 'lixeira' ? t.removido : !t.removido && !mapaProjetos.get(t.projeto)?.arquivado));
  let atrasadas = $derived(painel.tarefas.filter(t =>
    !t.removido && !t.concluido && !mapaProjetos.get(t.projeto)?.arquivado && t.prazo && t.prazo < painel.hoje
  ).length);
  let escopo = $derived(atual ? modoProjeto : aba);
  let visiveis = $derived(destaArea.filter(t => {
    if (escopo === 'concluidas' ? !t.concluido : escopo !== 'lixeira' && t.concluido) return false;
    if (escopo === 'caixa' && t.projeto || escopo === 'prazos' && !t.prazo) return false;
    if (prioridade && t.prioridade !== prioridade) return false;
    const texto = busca.trim();
    return !texto || normalizar([t.titulo, t.detalhe, mapaProjetos.get(t.projeto)?.nome ?? ''].join(' ')).includes(normalizar(texto));
  }).sort((a, b) => {
    if (ordem === 'prioridade') return b.prioridade - a.prioridade;
    if (escopo === 'prazos' || ordem === 'prazo') return ordemData(a, b);
    if (escopo === 'concluidas') return b.concluido - a.concluido;
    return 0;
  }));
  let grupos = $derived.by(() => {
    if (atual && modoProjeto === 'abertas') {
      const secoes = painel.secoes.filter(s => s.projeto === atual.id);
      const grupoInicial = { id: 0, nome: secoes.length ? 'Sem seção' : 'Tarefas' };
      const incluirInicial = !secoes.length || destaArea.some(t => !t.concluido && t.secao === 0);
      return (incluirInicial ? [grupoInicial, ...secoes] : secoes)
        .map(secao => ({ ...secao, itens: visiveis.filter(t => t.secao === secao.id) }));
    }
    if (escopo === 'prazos') {
      return [
        { id: -1, nome: 'Atrasadas', itens: visiveis.filter(t => t.prazo < painel.hoje) },
        { id: -2, nome: 'Hoje', itens: visiveis.filter(t => t.prazo === painel.hoje) },
        { id: -3, nome: 'Mais adiante', itens: visiveis.filter(t => t.prazo > painel.hoje) }
      ].filter(g => g.itens.length);
    }
    return [{ id: 0, nome: '', itens: visiveis }];
  });
  let relacoes = $derived((painel.organizacao ?? []).filter(v => atual && v.projeto === atual.id &&
    (v.fonte !== 'tars' || v.tarefa)));
  let podeCriar = $derived(!leitura && !atual?.arquivado && (atual ? modoProjeto === 'abertas' : aba !== 'concluidas' && aba !== 'lixeira'));

  $effect(() => {
    if (buscaTarefas && buscaInput) {
      buscaInput.focus();
      consumirBusca();
    }
  });

  function escolherAba(id) {
    aba = id;
    mudarEscopo();
  }

  function mudarEscopo() {
    busca = '';
    prioridade = 0;
    ordem = 'recente';
    editor = null;
    formularioSecao = null;
    erroInline = '';
  }

  async function adicionar(grupo) {
    editor = { grupo, titulo: '', prazo: grupo === -2 ? painel.hoje : '', prioridade: 0 };
    erroInline = '';
    await tick();
    tituloInput?.focus();
  }

  async function fecharRapido() {
    const grupo = editor?.grupo;
    editor = null;
    erroInline = '';
    await tick();
    (document.querySelector('[data-adicionar-grupo="' + grupo + '"]') ?? buscaInput)?.focus();
  }

  function atalhoEdicao(e) {
    if (e.key !== 'Escape' || salvarEmCurso) return;
    if (editor && e.target.closest?.('.tarefa-rapida')) fecharRapido();
    if (formularioSecao && e.target.closest?.('.secao-editor')) fecharSecao();
  }

  function amanha(hoje) {
    const dia = new Date(hoje + 'T12:00:00Z');
    dia.setUTCDate(dia.getUTCDate() + 1);
    return dia.toISOString().slice(0, 10);
  }

  async function salvarRapido(e) {
    e.preventDefault();
    if (salvarEmCurso || !editor?.titulo.trim()) return;
    const rascunho = editor;
    salvarEmCurso = true;
    erroInline = '';
    try {
      await api('/api/tarefas', {
        titulo: rascunho.titulo, projeto: atual?.id ?? '', secao: atual ? rascunho.grupo : 0,
        prazo: rascunho.prazo, prioridade: rascunho.prioridade
      });
      rascunho.titulo = '';
      avisar('Tarefa criada.');
      await carregar();
    } catch (err) {
      erroInline = err.message;
    } finally {
      salvarEmCurso = false;
      await tick();
      tituloInput?.focus();
    }
  }

  async function editarSecao(s, evento, remover = false) {
    const controle = evento.currentTarget;
    const menu = controle.closest('details');
    acionadorSecao = menu?.querySelector('summary') ?? controle;
    if (menu) menu.open = false;
    formularioSecao = { id: s?.id ?? 0, nome: s?.nome ?? '', remover };
    erroInline = '';
    await tick();
    (remover ? cancelarSecao : secaoInput)?.focus();
  }

  async function focarAcionadorSecao() {
    await tick();
    (acionadorSecao?.isConnected ? acionadorSecao : buscaInput)?.focus();
  }

  function fecharSecao() {
    formularioSecao = null;
    erroInline = '';
    return focarAcionadorSecao();
  }

  async function enviarSecao(e) {
    e.preventDefault();
    if (salvarEmCurso || !formularioSecao) return;
    salvarEmCurso = true;
    erroInline = '';
    const { id, nome, remover } = formularioSecao;
    const caminho = rotaSecoes(atual.id) + (id ? '/' + id : '') + (remover ? '/remover' : '');
    try {
      await api(caminho, { nome });
      formularioSecao = null;
      if (remover && editor?.grupo === id) editor = null;
      await carregar();
      avisar(remover ? 'Seção removida. As tarefas continuam no projeto.' : id ? 'Seção atualizada.' : 'Seção criada.');
      await focarAcionadorSecao();
    } catch (err) {
      erroInline = err.message;
    } finally {
      salvarEmCurso = false;
    }
  }

  function alterarArquivo() {
    const alvo = atual;
    const rota = '/api/projetos/' + encodeURIComponent(alvo.id) + '/arquivo';
    const desfazer = alvo.arquivado ? null : () => acao(rota, { arquivar: false }, 'Projeto reativado.');
    return acao(rota, { arquivar: !alvo.arquivado }, alvo.arquivado ? 'Projeto reativado.' : 'Projeto arquivado.', false, desfazer);
  }

  async function alternarConclusao(t, e) {
    const linha = e.currentTarget.closest('li');
    const vizinha = linha.nextElementSibling ?? linha.previousElementSibling;
    if (t.concluido) await acao('/api/tarefas/' + t.id + '/reabrir', {}, 'Tarefa reaberta.');
    else await concluir(t);
    await tick();
    if (!linha.isConnected && document.activeElement === document.body) {
      (vizinha?.querySelector('.tarefa-check') ?? buscaInput)?.focus();
    }
  }

  function vazioDoEscopo() {
    if (busca.trim() || prioridade) return ['Nenhuma tarefa encontrada', 'Altere a busca ou limpe os filtros.'];
    if (escopo === 'concluidas') return ['Nenhuma tarefa concluída', 'As tarefas concluídas aparecem aqui e podem ser reabertas.'];
    if (escopo === 'prazos') return ['Sem prazos em aberto', 'Defina um prazo em uma tarefa para vê-la aqui.'];
    if (escopo === 'lixeira') return ['Lixeira vazia', 'As tarefas removidas aparecem aqui e podem ser restauradas.'];
    return [atual ? 'Nenhuma tarefa nesta seção' : 'Nenhuma tarefa por aqui', podeCriar ? 'Adicione uma tarefa para começar.' : ''];
  }
</script>

<svelte:window onkeydown={atalhoEdicao} />

{#snippet linhaProjeto(p)}
  {@const total = porProjeto.get(p.id) ?? { abertas: 0, concluidas: 0 }}
  <li>
    <a class="projeto-linha" href={caminhoProjeto(p.id)} onclick={() => mudarEscopo()}>
      <span class="tipo-icone tars"><Folder size={19} /></span>
      <span class="projeto-texto"><strong><span class="cor-projeto" style:--cor={p.cor}></span>{p.nome}</strong>{#if p.descricao}<span>{p.descricao}</span>{/if}</span>
      <span class="projeto-progresso">
        {#if total.abertas + total.concluidas}
          <progress max={total.abertas + total.concluidas} value={total.concluidas} aria-label="Progresso do projeto"></progress>
          <span>{total.concluidas} de {total.abertas + total.concluidas} concluídas</span>
        {:else}<span>Sem tarefas</span>{/if}
      </span>
      <ChevronRight size={17} />
    </a>
  </li>
{/snippet}

{#snippet linhaTarefa(t)}
  {@const subs = painel.subtarefas[t.id] ?? []}
  {@const delegada = delegadas.get(t.id)}
  {@const atrasada = !t.concluido && t.prazo && t.prazo < painel.hoje}
  <li class="tarefa-linha" class:feita={t.concluido} class:removida={t.removido}>
    {#if t.removido}
      <Trash2 size={16} class="tarefa-estado" aria-hidden="true" />
    {:else if delegada}
      <Send size={16} class="tarefa-estado" aria-hidden="true" />
    {:else if leitura || atual?.arquivado}
      {#if t.concluido}<CheckCircle2 size={19} class="tarefa-estado" aria-label="Concluída" />{:else}<Circle size={19} class="tarefa-estado" aria-label="Em aberto" />{/if}
    {:else}
      <button class="tarefa-check" data-prioridade={t.prioridade} disabled={ocupado || salvarEmCurso}
        aria-label={(t.concluido ? 'Reabrir: ' : 'Concluir: ') + t.titulo}
        onclick={(e) => alternarConclusao(t, e)}>
        <Check size={13} />
      </button>
    {/if}
    <button class="tarefa-abrir" onclick={() => abrir('item', t)}>
      <strong>{t.titulo}</strong>
      {#if t.detalhe}<span class="tarefa-descricao">{t.detalhe}</span>{/if}
      {#if t.prazo || t.prioridade || subs.length || (t.projeto && !atual) || delegada || t.foco === 'agora'}
        <span class="tarefa-meta">
          {#if t.prazo}<span class:atrasado={atrasada}><CalendarDays size={13} />{atrasada && escopo !== 'prazos' ? 'Atrasada · ' : ''}{t.prazo === painel.hoje ? 'Hoje' : data(t.prazo)}</span>{/if}
          {#if t.prioridade}<span data-prioridade={t.prioridade}><Flag size={12} />{prioridades[t.prioridade]}</span>{/if}
          {#if subs.length}<span><ListTodo size={13} />{subs.filter(s => s.concluida).length}/{subs.length} subtarefas</span>{/if}
          {#if t.projeto && !atual}<span><Folder size={13} />{mapaProjetos.get(t.projeto)?.nome}</span>{/if}
          {#if delegada}<span><Send size={13} />Com {delegada.pessoa}</span>{/if}
          {#if t.foco === 'agora'}<span class="meta-foco">Fazer agora</span>{/if}
        </span>
      {/if}
    </button>
    {#if t.removido && !leitura}
      <button class="icone-btn" disabled={ocupado} aria-label={'Restaurar: ' + t.titulo} title="Restaurar tarefa" onclick={() => lixeira(t, false)}><RotateCcw size={16} /></button>
    {/if}
  </li>
{/snippet}

{#snippet criarAqui(grupo)}
  {#if editor && editor.grupo === grupo}
    <form class="tarefa-rapida" aria-label="Criação rápida de tarefa" onsubmit={salvarRapido}>
      <input class="titulo-rapido" bind:this={tituloInput} bind:value={editor.titulo} aria-label="Título da nova tarefa"
        placeholder="O que precisa ser feito?" maxlength="250" required disabled={salvarEmCurso} />
      <div class="rapida-opcoes">
        <label>Prazo<input type="date" aria-label="Prazo da nova tarefa" bind:value={editor.prazo} required={grupo === -2} disabled={salvarEmCurso} /></label>
        <label>Prioridade<select aria-label="Prioridade da nova tarefa" bind:value={editor.prioridade} disabled={salvarEmCurso}>
          {#each prioridades as nome, valor (valor)}<option value={valor}>{nome}</option>{/each}
        </select></label>
      </div>
      <div class="rapida-acoes">
        <button type="button" class="botao texto" aria-pressed={editor.prazo === painel.hoje} disabled={salvarEmCurso} onclick={() => editor.prazo = painel.hoje}>Hoje</button>
        <button type="button" class="botao texto" aria-pressed={editor.prazo === amanha(painel.hoje)} disabled={salvarEmCurso} onclick={() => editor.prazo = amanha(painel.hoje)}>Amanhã</button>
        <button type="button" class="botao discreto" disabled={salvarEmCurso} onclick={fecharRapido}>Cancelar</button>
        <button class="botao primario" disabled={salvarEmCurso || !editor.titulo.trim()}>{salvarEmCurso ? 'Adicionando…' : 'Adicionar'}</button>
      </div>
    </form>
  {:else}
    <button class="adicao-linha" data-adicionar-grupo={grupo} onclick={() => adicionar(grupo)} disabled={salvarEmCurso}><Plus size={17} /> Adicionar tarefa</button>
  {/if}
{/snippet}

{#snippet editorSecao()}
  <form class="secao-editor" aria-label="Edição de seção" onsubmit={enviarSecao}>
    {#if formularioSecao.remover}
      <p>Remover <strong>{formularioSecao.nome}</strong>? As tarefas continuarão neste projeto, sem seção.</p>
    {:else}
      <label>{formularioSecao.id ? 'Editar nome da seção' : 'Nome da seção'}
        <input bind:this={secaoInput} bind:value={formularioSecao.nome} maxlength="120" required disabled={salvarEmCurso} />
      </label>
    {/if}
    <div class="form-acoes">
      <button type="button" class="botao discreto" disabled={salvarEmCurso} bind:this={cancelarSecao} onclick={fecharSecao}>Cancelar</button>
      <button class="botao primario" disabled={salvarEmCurso}>{formularioSecao.remover ? 'Remover seção' : 'Salvar seção'}</button>
    </div>
  </form>
{/snippet}

{#if pagina === 'projetos' && !atual}
  <div class="cabecalho tarefas-cab"><div><h1>Projetos</h1><p>Organize suas tarefas por área ou etapa de trabalho.</p></div>
    {#if !leitura}<button class="botao primario" onclick={() => abrir('projeto')}><Plus size={17} />Novo projeto</button>{/if}
  </div>
  <section class="painel projetos-lista" aria-label="Projetos ativos">
    {#if ativos.length}
      <ul>{#each ativos as p (p.id)}{@render linhaProjeto(p)}{/each}</ul>
    {:else}
      <div class="tarefas-vazio"><Folder size={25} /><h2>Nenhum projeto ativo</h2>
        {#if !leitura}<p>Crie um projeto para agrupar tarefas que têm um objetivo em comum.</p>{/if}
      </div>
    {/if}
  </section>
  {#if arquivados.length}
    <details class="painel projetos-arquivados" bind:open={expandirArquivados}>
      <summary><Archive size={16} /> Projetos arquivados <span>{arquivados.length}</span></summary>
      <ul>{#each arquivados as p (p.id)}{@render linhaProjeto(p)}{/each}</ul>
    </details>
  {/if}
{:else}
  {#if atual}<a class="voltar-projetos" href="#projetos"><ArrowLeft size={15} />Todos os projetos</a>{/if}
  <div class="cabecalho tarefas-cab">
    <div class="tarefas-titulo">
      <h1>{#if atual}<span class="cor-projeto" style:--cor={atual.cor}></span>{/if}{atual?.nome ?? 'Tarefas'}</h1>
      {#if atual?.descricao}<p>{atual.descricao}</p>{/if}
      {#if atual?.arquivado}<p class="projeto-arquivado"><Archive size={15} />Projeto arquivado</p>{/if}
    </div>
    {#if atual && !leitura}
      <div class="projeto-acoes">
        {#if atual.arquivado}
          <button class="botao discreto" disabled={ocupado} onclick={alterarArquivo}><RotateCcw size={16} />Reativar projeto</button>
        {:else}
          <button class="botao discreto" onclick={(e) => editarSecao(null, e)}><Plus size={16} />Nova seção</button>
          <details class="acoes-menu">
            <summary class="icone-btn" aria-label="Opções do projeto" title="Opções do projeto"><Ellipsis size={19} /></summary>
            <div>
              <button onclick={(e) => { e.currentTarget.closest('details').open = false; abrir('editarProjeto'); }}><Pencil size={15} />Editar projeto</button>
              <button disabled={ocupado} onclick={(e) => { e.currentTarget.closest('details').open = false; alterarArquivo(); }}><Archive size={15} />Arquivar projeto</button>
            </div>
          </details>
        {/if}
      </div>
    {/if}
  </div>

  <section class="painel tarefas-area" aria-label={atual ? 'Tarefas do projeto' : 'Área de tarefas'}>
    <div class="tarefas-barra">
      <div class="tarefas-abas" aria-label={atual ? 'Situação das tarefas' : 'Visões de tarefas'}>
        {#if atual}
          <button aria-pressed={modoProjeto === 'abertas'} onclick={() => { modoProjeto = 'abertas'; mudarEscopo(); }}>Em aberto <small>{porProjeto.get(atual.id)?.abertas ?? 0}</small></button>
          <button aria-pressed={modoProjeto === 'concluidas'} onclick={() => { modoProjeto = 'concluidas'; mudarEscopo(); }}>Concluídas <small>{porProjeto.get(atual.id)?.concluidas ?? 0}</small></button>
        {:else}
          {#each abas as a (a.id)}
            <button aria-pressed={aba === a.id} onclick={() => escolherAba(a.id)}><a.Icon size={16} />{a.nome}
              {#if a.id === 'prazos' && atrasadas}<small class="prazo-alerta" title="Tarefas em atraso">{atrasadas}</small>{/if}
            </button>
          {/each}
        {/if}
      </div>
      {#if atual && modoProjeto === 'abertas'}
        <div class="alternar-quadro" aria-label="Layout do projeto">
          <button class="icone-btn" title="Lista" aria-label="Lista" aria-pressed={!quadro} onclick={() => quadro = false}><List size={17} /></button>
          <button class="icone-btn" title="Quadro" aria-label="Quadro" aria-pressed={quadro} onclick={() => quadro = true}><Kanban size={17} /></button>
        </div>
      {/if}
    </div>

    <div class="tarefas-filtros">
      <label class="busca"><Search size={17} /><input bind:this={buscaInput} type="search" bind:value={busca} aria-label="Buscar tarefas" aria-keyshortcuts="Alt+/" placeholder="Buscar tarefas" /><kbd aria-hidden="true">Alt+/</kbd></label>
      <label class="controle-filtro"><Flag size={15} /><select aria-label="Filtrar por prioridade" bind:value={prioridade}>
        <option value={0}>Todas as prioridades</option>
        {#each prioridades.slice(1) as nome, i (nome)}<option value={i + 1}>{nome}</option>{/each}
      </select></label>
      <label class="controle-filtro"><List size={16} /><select aria-label="Ordenar tarefas" bind:value={ordem}>
        <option value="recente">{escopo === 'prazos' ? 'Mais próximas' : escopo === 'concluidas' ? 'Últimas concluídas' : 'Mais recentes'}</option>
        {#if escopo !== 'prazos'}<option value="prazo">Por prazo</option>{/if}
        <option value="prioridade">Por prioridade</option>
      </select></label>
    </div>

    {#if erroInline}<div class="erro erro-tarefa" role="alert">{erroInline}<button class="icone-btn" aria-label="Dispensar erro" onclick={() => erroInline = ''}><X size={16} /></button></div>{/if}
    {#if formularioSecao?.id === 0}{@render editorSecao()}{/if}
    {#if podeCriar && !atual && escopo === 'prazos'}<div class="atalho-prazo">{@render criarAqui(-2)}</div>{/if}

    <div class="tarefas-grupos" class:quadro={quadro && atual && modoProjeto === 'abertas'}>
      {#each grupos as grupo (grupo.id)}
        <section class="tarefas-grupo" aria-label={grupo.nome || 'Lista de tarefas'}>
          {#if grupo.nome}
            <div class="grupo-cab">
              <h2>{grupo.nome}<small>{grupo.itens.length}</small></h2>
              {#if atual && grupo.id > 0 && !atual.arquivado && !leitura}
                <details class="acoes-menu">
                  <summary class="icone-btn" aria-label={'Opções de ' + grupo.nome} title="Opções da seção"><Ellipsis size={17} /></summary>
                  <div>
                    <button onclick={(e) => editarSecao(grupo, e)}><Pencil size={14} />Renomear seção</button>
                    <button onclick={(e) => editarSecao(grupo, e, true)}><Trash2 size={14} />Remover seção</button>
                  </div>
                </details>
              {/if}
            </div>
          {/if}
          {#if grupo.id > 0 && formularioSecao?.id === grupo.id}{@render editorSecao()}{/if}
          {#if grupo.itens.length}
            <ul>{#each grupo.itens as t (t.id)}{@render linhaTarefa(t)}{/each}</ul>
          {:else if atual && modoProjeto === 'abertas'}
            <p class="secao-vazia">{busca.trim() || prioridade ? 'Nenhuma tarefa corresponde aos filtros.' : 'Nenhuma tarefa'}</p>
          {/if}
          {#if podeCriar && escopo !== 'prazos'}{@render criarAqui(grupo.id)}{/if}
        </section>
      {/each}
      {#if !visiveis.length && (!atual || modoProjeto !== 'abertas')}
        {@const [titulo, texto] = vazioDoEscopo()}
        <div class="tarefas-vazio">
          {#if busca.trim() || prioridade}<Search size={24} />{:else if escopo === 'prazos'}<CalendarDays size={24} />{:else}<ListTodo size={24} />{/if}
          <h2>{titulo}</h2>{#if texto}<p>{texto}</p>{/if}
          {#if busca.trim() || prioridade}<button class="botao discreto" onclick={() => { busca = ''; prioridade = 0; }}>Limpar filtros</button>{/if}
        </div>
      {/if}
    </div>
  </section>
  {#if relacoes.length}
    <section class="painel relacoes-projeto" aria-label="Atividades relacionadas">
      <div class="secao-cab"><h2>Atividades relacionadas</h2>{#if !leitura}<a class="ver" href="#organizacao">Ver vínculos <ChevronRight size={16} /></a>{/if}</div>
      <ul class="linhas organizacao-linhas">{#each relacoes.slice(0, 20) as v (v.origem)}
        <li><div><button class="botao texto" onclick={() => abrirVinculo(v)}>{v.titulo}<ChevronRight size={15} /></button>
          <p>{fontesVinculo[v.fonte] ?? v.fonte}{v.nomeTarefa ? ' · ' + v.nomeTarefa : ''}</p></div></li>
      {/each}</ul>
    </section>
  {/if}
{/if}
