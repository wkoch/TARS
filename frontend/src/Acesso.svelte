<script>
  import { ArrowRight } from '@lucide/svelte';
  let { api, autenticado } = $props();
  let usuario = $state('');
  let senha = $state('');
  let erro = $state('');
  let ocupado = $state(false);
  const token = location.hash.startsWith('#convite/') ? location.hash.slice(9) : '';
  if (token) history.replaceState(null, '', location.pathname);

  async function enviar(e) {
    e.preventDefault();
    erro = '';
    ocupado = true;
    try { autenticado(await api('/api/auth/' + (token ? 'ativar' : 'entrar'), { usuario, senha, token })); }
    catch (e) { erro = e.message; }
    finally { senha = ''; ocupado = false; }
  }
</script>

<main class="acesso">
  <div class="acesso-marca"><img src="/favicon.svg" width="37" height="37" alt="" /><strong>TARS</strong></div>
  <form class="painel acesso-form" onsubmit={enviar}>
    <h1>{token ? 'Ativar sua conta' : 'Entrar no TARS'}</h1>
    {#if token}<p>Crie uma senha pessoal para aceitar o convite.</p>{/if}
    {#if erro}<p class="erro" role="alert">{erro}</p>{/if}
    {#if !token}<label>Usuário <input bind:value={usuario} required autocomplete="username" /></label>{/if}
    <label>Senha <input type="password" bind:value={senha} minlength="12" required autocomplete={token ? 'new-password' : 'current-password'} /></label>
    <button class="botao primario" disabled={ocupado}>{token ? 'Ativar conta' : 'Entrar'} <ArrowRight size={17} /></button>
  </form>
</main>
