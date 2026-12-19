<script>
  import { tick } from 'svelte';
  import { ArrowUpRight, Check, FileText, MessageSquare, Paperclip, Send, Sparkles, X } from '@lucide/svelte';
  let { api, abrir, carregar } = $props();
  let pergunta = $state('');
  let turnos = $state([]);
  let ocupado = $state(false);
  let erro = $state('');
  let fim = $state(null);
  let campo = $state(null);
  let seletorArquivos = $state(null);
  let anexos = $state([]);
  let lendoArquivos = $state(false);
  const bytes = new TextEncoder();
  const formatos = ['.txt', '.csv', '.tsv', '.md', '.json', '.log'];

  async function anexar(e) {
    const input = e.currentTarget;
    const arquivos = [...input.files];
    input.value = '';
    if (!arquivos.length) return;
    erro = '';
    lendoArquivos = true;
    try {
      if (anexos.length + arquivos.length > 3) throw new Error('Anexe até três arquivos.');
      const novos = [];
      for (const arq of arquivos) {
        if (!formatos.some(ext => arq.name.toLowerCase().endsWith(ext))) throw new Error('Use TXT, CSV, TSV, MD, JSON ou LOG.');
        if (arq.size > 24 * 1024 + 3) throw new Error('O texto de cada arquivo deve ter até 12 KiB.');
        const raw = new Uint8Array(await arq.arrayBuffer());
        const bom = raw[0] === 255 && raw[1] === 254 ? 'utf-16le' : raw[0] === 254 && raw[1] === 255 ? 'utf-16be' : '';
        let texto;
        try { texto = new TextDecoder(bom || 'utf-8', {fatal: true}).decode(raw); }
        catch { texto = new TextDecoder('windows-1252').decode(raw); }
        if (!texto.trim() || /[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f]/.test(texto)) throw new Error('Um arquivo está vazio ou não contém texto legível.');
        const tamanho = bytes.encode(texto).length;
        if (tamanho > 12 * 1024) throw new Error('O texto de cada arquivo deve ter até 12 KiB.');
        novos.push({ nome: arq.name, texto, tamanho });
      }
      const juntos = [...anexos, ...novos];
      if (juntos.reduce((n, a) => n + a.tamanho, 0) > 24 * 1024) throw new Error('Use até 24 KiB de texto no total.');
      anexos = juntos;
    } catch (e) { erro = e.message; }
    finally { lendoArquivos = false; }
  }

  const exemplos = ['Qual atividade devo fazer agora?', 'Mostre meus e-mails diretos', 'Crie uma tarefa Revisar o plano de trabalho'];
  const rotulos = {
    item: 'Atividade', projeto: 'Projeto', secao: 'Seção', delegacao: 'Delegação', titulo: 'Título',
    descricao: 'Descrição', prazo: 'Prazo', prioridade: 'Prioridade', foco: 'Foco', pedido: 'Pedido',
    classe: 'Classificação', pessoa: 'Pessoa', motivo: 'Motivo', previsto: 'Retorno combinado', resultado: 'Resultado',
    tipo: 'Tipo de registro', texto: 'Texto', finalizar: 'Concluir junto', nome: 'Nome', cor: 'Cor',
    vincular: 'Atividade de origem', inicio: 'Início', minutos: 'Duração em minutos', emails: 'Participantes',
    remover: 'Remover', urgente: 'Urgente', arquivar: 'Arquivar', concluida: 'Concluída', id: 'Subtarefa'
  };
  const valores = { agora:'Fazer agora', normal:'Fixar no foco', ruido:'Possível ruído', manter:'Manter na fila',
    importante:'Importante', nota:'Nota', parcial:'Serviço parcial', conclusao:'Nota de conclusão' };

  async function enviar(texto = pergunta) {
    texto = texto.trim();
    if ((!texto && !anexos.length) || ocupado || lendoArquivos) return;
    ocupado = true;
    erro = '';
    try {
      const historico = turnos.slice(-4).map(t => ({ pergunta: t.pergunta, resposta: t.resposta }));
      const resposta = await api('/api/assistente/chat', { pergunta: texto, historico, anexos: anexos.map(({nome, texto}) => ({nome, texto})) });
      turnos = [...turnos, { ...resposta, pergunta: texto || 'Analise os anexos desta conversa.', arquivos: anexos.map(a => a.nome), estado: '' }];
      pergunta = '';
      await tick();
      fim?.scrollIntoView({ block: 'nearest' });
    } catch (e) { erro = e.message; }
    finally { ocupado = false; }
  }

  async function aplicar(turno) {
    if (ocupado) return;
    ocupado = true;
    erro = '';
    try {
      await api('/api/assistente/aplicar', { id: turno.proposta.id });
      turno.estado = 'Alteração aplicada.';
      await carregar();
    } catch (e) {
      erro = e.message;
      if (!turno.estado) turno.estado = 'Proposta encerrada. Peça uma nova se necessário.';
    } finally { ocupado = false; }
  }
</script>

<section class="painel assistente-pessoal" aria-label="Conversa com o TARS">
  <div class="secao-cab">
    <div><h2><MessageSquare size={19} /> Seu espaço de trabalho</h2><p>Consulte suas fontes e prepare alterações nas suas atividades.</p></div>
    {#if turnos.length}
      <button class="botao discreto" disabled={ocupado} onclick={() => { turnos = []; anexos = []; erro = ''; campo?.focus(); }}>Nova conversa</button>
    {/if}
  </div>
  <div class="assistente-conversa" role="log" aria-live="polite" aria-label="Mensagens">
    {#if !turnos.length}
      <div class="assistente-inicio">
        <Sparkles size={24} />
        <h3>Como posso ajudar no seu trabalho?</h3>
        <div class="exemplos-chat">{#each exemplos as exemplo (exemplo)}<button class="botao discreto" disabled={ocupado} onclick={() => enviar(exemplo)}>{exemplo}<ArrowUpRight size={15} /></button>{/each}</div>
      </div>
    {/if}
    {#each turnos as turno, indice (indice)}
      <article class="assistente-turno">
        <div class="pergunta-pessoal">{turno.pergunta}
          {#if turno.arquivos?.length}<ul class="anexos-enviados" aria-label="Arquivos usados">{#each turno.arquivos as nome}<li><FileText size={13} />{nome}</li>{/each}</ul>{/if}
        </div>
        <div class="resposta-pessoal">
          <p>{turno.resposta}</p>
          {#if turno.aviso}<p class="aviso-assistente">{turno.aviso}</p>{/if}
          {#if turno.itens?.length}
            <ul class="fontes-assistente" aria-label="Atividades da resposta">
              {#each turno.itens as i (i.id)}
                <li><button onclick={() => abrir('item', i)}>{i.titulo}<ArrowUpRight size={14} /></button></li>
              {/each}
            </ul>
          {/if}
          {#if turno.proposta}
            <section class="proposta-pessoal" aria-label="Proposta de alteração">
              <h4>{turno.proposta.titulo}</h4>
              <dl>{#each turno.proposta.campos ?? [] as c}<div><dt>{rotulos[c.nome] ?? c.nome}</dt><dd>{valores[c.valor] ?? (c.valor || 'Limpar campo')}</dd></div>{/each}</dl>
              {#if turno.estado}<p class="aviso-assistente">{turno.estado}</p>
              {:else}<div class="form-acoes">
                <button class="botao discreto" disabled={ocupado} onclick={() => turno.estado = 'Proposta descartada.'}>Descartar</button>
                <button class="botao primario" disabled={ocupado} onclick={() => aplicar(turno)}><Check size={16} />Confirmar alteração</button>
              </div>{/if}
            </section>
          {/if}
        </div>
      </article>
    {/each}
    {#if ocupado}<p class="aviso-assistente" role="status">Consultando seu espaço…</p>{/if}
    <div bind:this={fim}></div>
  </div>
  {#if erro}<div class="erro erro-assistente" role="alert">{erro}<button class="icone-btn" aria-label="Dispensar erro" onclick={() => erro = ''}><X size={16} /></button></div>{/if}
  {#if anexos.length}
    <ul class="anexos-chat" aria-label="Arquivos na conversa">
      {#each anexos as anexo, i}
        <li><FileText size={15} /><span>{anexo.nome}</span><small>{Math.ceil(anexo.tamanho / 1024)} KiB</small>
          <button class="icone-btn" type="button" disabled={ocupado || lendoArquivos} aria-label={'Remover anexo: ' + anexo.nome} onclick={() => anexos = anexos.filter((_, indice) => indice !== i)}><X size={14} /></button>
        </li>
      {/each}
    </ul>
  {/if}
  <form class="assistente-enviar" onsubmit={(e) => { e.preventDefault(); enviar(); }}>
    <label>Mensagem<textarea rows="2" maxlength="1600" bind:this={campo} bind:value={pergunta} placeholder="Pergunte ou peça uma ação…"></textarea></label>
    <input class="arquivo-chat" bind:this={seletorArquivos} type="file" aria-label="Arquivos de texto para o chat" accept={formatos.join(',')} multiple onchange={anexar} />
    <button type="button" class="botao discreto" disabled={ocupado || lendoArquivos || anexos.length >= 3} onclick={() => seletorArquivos?.click()} title="TXT, CSV, TSV, MD, JSON e LOG"><Paperclip size={16} />{lendoArquivos ? 'Lendo…' : 'Anexar'}</button>
    <button class="botao primario" disabled={ocupado || lendoArquivos || (!pergunta.trim() && !anexos.length)}><Send size={16} />Enviar</button>
  </form>
</section>
