/* Auditoria TARS: execute SOMENTE contra uma demonstração descartável.
 * Requer Playwright já instalado, sem alterar dependências do aplicativo.
 * TARS_AUDIT_SYNTHETIC=1 PLAYWRIGHT_MODULE=... CHROMIUM_EXECUTABLE=... node reproduzir.cjs
 * Cada caso espera o comportamento correto; falha reproduz o defeito.
 */
const fs = require('node:fs');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const base = process.env.TARS_AUDIT_BASE || 'http://127.0.0.1:7890';
const parsed = new URL(base);
if (process.env.TARS_AUDIT_SYNTHETIC !== '1' || parsed.hostname !== '127.0.0.1' || !parsed.port || parsed.port === '7878') {
  throw new Error('Use TARS_AUDIT_SYNTHETIC=1 e uma instância fictícia em porta diferente de 7878.');
}
const results = [];
(async () => {
  const browser = await chromium.launch({headless: true, ...(process.env.CHROMIUM_EXECUTABLE ? {executablePath: process.env.CHROMIUM_EXECUTABLE} : {})});
  const context = await browser.newContext({viewport: {width: 1440, height: 900}, locale: 'pt-BR', timezoneId: 'America/Sao_Paulo'});
  await context.route('**/*', r => new URL(r.request().url()).origin === base ? r.continue() : r.abort());
  let page = await context.newPage();
  page.setDefaultTimeout(6000);
  const pause = () => page.waitForTimeout(300);
  const goto = async route => { await page.goto(base + route); await pause(); };
  const assert = (condition, message) => { if (!condition) throw new Error(message); };
  await goto('/');
  if (new URL(page.url()).pathname === '/entrar') {
    const password = process.env.TARS_AUDIT_PASSWORD || 'SenhaFicticia2026!';
    await page.locator('[name=senha]').fill(password);
    if (await page.locator('[name=confirmacao]').count()) await page.locator('[name=confirmacao]').fill(password);
    await page.locator('button[type=submit]').click();
    await pause();
  }
  await goto('/config?aba=geral');
  assert(/demonstração|demonstra[cç][aã]o/i.test(await page.locator('main [name=nome]').inputValue()), 'A instância não está identificada como demonstração.');
  async function test(name, run) {
    await page.close(); page = await context.newPage(); page.setDefaultTimeout(6000);
    try { const detail = await run(); results.push({name, status: 'pass', detail}); }
    catch (error) { results.push({name, status: 'fail', error: error.message.replace(/csrf=[^&\s]+/g, 'csrf=[omitido]')}); }
  }
  async function createItem(title) {
    await goto('/'); await page.locator('.lateral [data-abre=dlg-novo]').click();
    await page.locator('#dlg-novo .novo-item [name=titulo]').fill(title);
    await page.locator('#dlg-novo .novo-item button[type=submit]').click(); await pause();
    assert(new URL(page.url()).pathname.startsWith('/item/'), 'Criação não abriu a página do item.');
    return new URL(page.url()).pathname;
  }
  const runId = Date.now(); let item, item2;
  await test('Preparar dois itens sintéticos', async () => { item = await createItem('QA regressão A '+runId); item2 = await createItem('QA regressão B '+runId); });
  await test('Prazo: salvar em página inteira reflete no chip', async () => {
    await goto(item); await page.locator('main button[popovertarget^=pop-prazo-]').click();
    await page.locator('main input[type=date][name=prazo]').fill('2026-12-21');
    await page.getByRole('button', {name:'Salvar prazo', exact:true}).click(); await pause();
    assert((await page.locator('main button[popovertarget^=pop-prazo-]').innerText()).includes('21/12'), 'Data persistida, chip continua desatualizado.');
  });
  await test('Prazo: atalho Hoje vence o valor antigo', async () => {
    await goto(item); await page.locator('main button[popovertarget^=pop-prazo-]').click();
    const today = await page.getByRole('button', {name:'Hoje', exact:true}).getAttribute('value');
    await page.getByRole('button', {name:'Hoje', exact:true}).click(); await pause(); await goto(item);
    assert(await page.locator('main input[type=date][name=prazo]').inputValue() === today, 'Atalho não substituiu a data anterior.');
  });
  await test('Prazo: Tirar o prazo limpa o campo persistido', async () => {
    await goto(item); await page.locator('main button[popovertarget^=pop-prazo-]').click();
    await page.getByRole('button', {name:'Tirar o prazo', exact:true}).click(); await pause(); await goto(item);
    assert(await page.locator('main input[type=date][name=prazo]').inputValue() === '', 'Tirar o prazo manteve a data anterior.');
  });
  await test('Item: última seleção prevalece sobre resposta atrasada', async () => {
    await goto('/fila?q='+encodeURIComponent('QA regressão'));
    await page.route('**'+item+'?painel=1', async r => { await new Promise(resolve => setTimeout(resolve, 1400)); await r.continue(); });
    await page.locator('main a[data-painel][href="'+item+'"]').click(); await page.waitForTimeout(100); await page.keyboard.press('Escape');
    await page.locator('main a[data-painel][href="'+item2+'"]').click(); await page.waitForTimeout(1800);
    assert(await page.locator('#painel [name=pronto_quando]').getAttribute('id') === 'pq-'+item2.split('/').pop(), 'O painel exibiu o item anterior.');
  });
  for (const kind of ['semana','mes']) await test('Editor mostra campos coerentes com agenda '+kind, async () => {
    await goto('/ia/prompts'); await page.getByText('Novo prompt', {exact:true}).click();
    const form = page.locator('form[action="/ia/prompts"]'); const name = 'QA agenda '+kind+' '+runId;
    await form.locator('[name=nome]').fill(name); await form.locator('[name=texto]').fill('Somente dados fictícios.');
    await form.locator('[name=quando]').selectOption(kind); await form.locator('[name=hora]').fill('13:45');
    if (kind === 'semana') { await form.locator('[name=dia_semana][value="1"]').uncheck(); await form.locator('[name=dia_semana][value="3"]').check(); await form.locator('[name=dia_semana][value="5"]').check(); }
    else await form.locator('[name=dia_mes]').fill('21');
    await form.locator('[name=ativo]').uncheck(); await form.getByRole('button', {name:'Salvar prompt'}).click(); await pause();
    await page.locator('tbody tr').filter({hasText:name}).getByRole('link',{name:'Editar',exact:true}).click(); await pause();
    const actual = kind === 'semana' ? await page.locator('form[action="/ia/prompts"] [name=dia_semana]:checked').evaluateAll(es=>es.map(e=>e.value).join(',')) : await page.locator('form[action="/ia/prompts"] [name=dia_mes]').inputValue();
    const mode = await page.locator('form[action="/ia/prompts"] [name=quando]').inputValue();
    const hourField = page.locator('form[action="/ia/prompts"] [name=hora]');
    const inactiveSimpleFields = !await hourField.isVisible() || await hourField.isDisabled();
    assert(mode === 'avancado' ? inactiveSimpleFields : actual === (kind === 'semana' ? '3,5' : '21'), 'Campos simples divergentes ('+JSON.stringify(actual)+'); o cron avançado original continua preservado');
  });
  await test('Configuração rejeita NaN', async () => {
    await goto('/config?aba=score'); const form = page.locator('form[hx-post="/config/pesos"]'); const input=form.locator('input').first(); const old=await input.inputValue(); let message;
    try { await input.fill('NaN'); await form.getByRole('button',{name:'Salvar pesos'}).click(); await pause(); message=await form.locator('.status').innerText(); }
    finally { await input.fill(old); await form.getByRole('button',{name:'Salvar pesos'}).click(); await pause(); }
    assert(/número|inválid|erro/i.test(message), 'NaN aceito: '+message);
  });
  await test('Configuração rejeita horário impossível', async () => {
    await goto('/config?aba=dia'); const form=page.locator('form[hx-post="/config/foco"]'); const input=form.locator('[name=abrir]'); const old=await input.inputValue(); let value;
    try {
      assert(await input.getAttribute('type') === 'time', 'O campo deve usar a validação nativa de hora.');
      // O navegador recusa 99:99 em type=time. Contorna-se só essa barreira
      // no DOM de teste para conferir também a rejeição no servidor.
      await input.evaluate(element => { element.type = 'text'; });
      await input.fill('99:99');
      await form.getByRole('button',{name:'Salvar',exact:true}).click(); await pause();
      assert(/hora|HH:MM|inválid/i.test(await form.locator('.status.erro').innerText()), 'Servidor não explicou a rejeição.');
      await page.reload(); value=await input.inputValue();
    }
    finally { await input.fill(old); await form.getByRole('button',{name:'Salvar',exact:true}).click(); await pause(); }
    assert(value!=='99:99', 'Horário inválido persistiu.');
  });
  const output = process.env.TARS_AUDIT_OUTPUT;
  if (output) fs.writeFileSync(output, JSON.stringify(results,null,2));
  console.log(JSON.stringify(results,null,2)); await browser.close();
  process.exitCode = results.some(r=>r.status==='fail') ? 1 : 0;
})().catch(error => { console.error(error.message); process.exitCode=2; });
